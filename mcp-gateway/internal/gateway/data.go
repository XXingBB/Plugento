package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
	"github.com/xiaou61/plugento/mcp-gateway/internal/mcp"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

type listRequest struct {
	WorkspaceID int64  `json:"workspaceId"`
	ServerRef   string `json:"serverRef"`
	UserID      int64  `json:"userId"`
	UserToken   string `json:"userToken"`
}

type callRequest struct {
	WorkspaceID int64           `json:"workspaceId"`
	SessionID   string          `json:"sessionId"`
	RunID       string          `json:"runId"`
	ToolCallID  string          `json:"toolCallId"`
	ServerRef   string          `json:"serverRef"`
	Tool        string          `json:"tool"`
	Arguments   json.RawMessage `json:"arguments"`
	UserID      int64           `json:"userId"`
	UserToken   string          `json:"userToken"`
}

type artifactRef struct {
	File string `json:"file"`
	Name string `json:"name"`
}

type callResponse struct {
	Content           string          `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	Artifacts         []artifactRef   `json:"artifacts"`
	IsError           bool            `json:"isError"`
	Error             string          `json:"error,omitempty"`
}

func (g *Gateway) handleData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	switch r.URL.Path {
	case "/v1/mcp/tools/list":
		g.handleToolsList(w, r)
	case "/v1/mcp/tools/call":
		g.handleToolsCall(w, r)
	default:
		writeError(w, http.StatusNotFound, "未知数据面接口")
	}
}

func (g *Gateway) handleToolsList(w http.ResponseWriter, r *http.Request) {
	var req listRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	if strings.TrimSpace(req.ServerRef) == "" {
		writeError(w, http.StatusBadRequest, "serverRef 不能为空")
		return
	}
	server, err := g.store.GetServerByRef(req.ServerRef)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+req.ServerRef)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !server.Enabled {
		writeError(w, http.StatusConflict, "MCP Server 已停用："+server.Ref)
		return
	}
	userCtx := mcp.WithUserContext(r.Context(), mcp.UserContext{UserID: req.UserID, UserToken: req.UserToken})
	tools, err := g.fetchTools(userCtx, server, req.WorkspaceID)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"serverRef": server.Ref, "tools": tools})
}

func (g *Gateway) handleToolsCall(w http.ResponseWriter, r *http.Request) {
	var req callRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	req.ServerRef = strings.TrimSpace(req.ServerRef)
	req.Tool = strings.TrimSpace(req.Tool)
	if req.ServerRef == "" || req.Tool == "" {
		writeError(w, http.StatusBadRequest, "serverRef 与 tool 不能为空")
		return
	}
	g.serveToolsCall(w, r, req)
}

// serveToolsCall 承接数据面 tools/call 与管理端「试调用」：统一经过限流、熔断、凭据/OAuth、产物回调、调用日志与 SSE 事件。
func (g *Gateway) serveToolsCall(w http.ResponseWriter, r *http.Request, req callRequest) {
	if len(req.Arguments) == 0 || strings.TrimSpace(string(req.Arguments)) == "null" {
		req.Arguments = json.RawMessage("{}")
	}
	server, err := g.store.GetServerByRef(req.ServerRef)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+req.ServerRef)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	started := time.Now()
	callID := newID()
	baseLog := domain.CallLog{
		ID: callID, WorkspaceID: req.WorkspaceID, RunID: req.RunID, SessionID: req.SessionID,
		ToolCallID: req.ToolCallID, ServerRef: server.Ref, ServerName: server.Name,
		ToolName: req.Tool, RequestSummary: truncateText(string(req.Arguments), 500),
		TS: started,
	}
	g.publish("call.started", map[string]any{
		"id": callID, "serverRef": server.Ref, "serverName": server.Name,
		"transport": server.Transport, "toolName": req.Tool,
		"workspaceId": req.WorkspaceID, "runId": req.RunID, "toolCallId": req.ToolCallID,
	})
	fail := func(status int, message string, content string) {
		baseLog.Status = "FAILED"
		baseLog.DurationMs = time.Since(started).Milliseconds()
		baseLog.ErrorMessage = truncateText(message, 500)
		baseLog.ResponseSummary = truncateText(content, 500)
		g.recordCall(baseLog)
		g.publish("call.failed", map[string]any{
			"id": callID, "serverRef": server.Ref, "serverName": server.Name,
			"toolName": req.Tool, "status": "FAILED", "error": baseLog.ErrorMessage,
			"durationMs": baseLog.DurationMs, "workspaceId": req.WorkspaceID, "runId": req.RunID,
		})
		writeJSON(w, status, callResponse{Content: content, IsError: true, Artifacts: []artifactRef{}, Error: message})
	}
	if !server.Enabled {
		fail(http.StatusOK, "MCP Server 已停用："+server.Ref, "MCP Server 已停用："+server.Ref)
		return
	}
	if !g.allowRate(server.ID) {
		fail(http.StatusTooManyRequests, "触发限流：每分钟最多 "+strconv.Itoa(g.cfg.RateLimitPerMinute)+" 次",
			"MCP Server 触发限流，请稍后重试")
		return
	}
	if open, remaining, lastErr := g.circuitOpen(server.ID); open {
		message := "MCP Server 熔断中，约 " + strconv.Itoa(int(remaining.Seconds())+1) + " 秒后重试"
		if lastErr != "" {
			message += "（最近错误：" + lastErr + "）"
		}
		fail(http.StatusServiceUnavailable, message, message)
		return
	}
	g.callStarted(callID)
	defer g.callEnded(callID)
	timeoutCtx, cancel := context.WithTimeout(r.Context(), g.requestTimeout(server))
	defer cancel()
	callCtx := mcp.WithUserContext(timeoutCtx, mcp.UserContext{UserID: req.UserID, UserToken: req.UserToken})
	mc, err := g.clientFor(server, req.WorkspaceID)
	if err != nil {
		fail(http.StatusOK, err.Error(), "工具执行失败："+err.Error())
		return
	}
	mc.mu.Lock()
	result, err := mc.client.CallTool(callCtx, req.Tool, req.Arguments)
	mc.mu.Unlock()
	if err != nil {
		g.recordFailure(server.ID, err.Error())
		fail(http.StatusOK, err.Error(), "工具执行失败："+err.Error())
		return
	}
	g.recordSuccess(server.ID)
	if result.IsError {
		content := result.Content
		if strings.TrimSpace(content) == "" {
			content = "工具返回错误"
		}
		baseLog.Status = "FAILED"
		baseLog.DurationMs = time.Since(started).Milliseconds()
		baseLog.ErrorMessage = truncateText(content, 500)
		baseLog.ResponseSummary = truncateText(content, 500)
		g.recordCall(baseLog)
		g.publish("call.failed", map[string]any{
			"id": callID, "serverRef": server.Ref, "serverName": server.Name,
			"toolName": req.Tool, "status": "FAILED", "error": baseLog.ErrorMessage,
			"durationMs": baseLog.DurationMs, "workspaceId": req.WorkspaceID, "runId": req.RunID,
		})
		writeJSON(w, http.StatusOK, callResponse{
			Content: content, StructuredContent: result.StructuredContent, IsError: true, Artifacts: []artifactRef{},
		})
		return
	}
	var artifacts []artifactRef
	structured := result.StructuredContent
	if len(structured) > 0 {
		refs, rewritten, err := g.uploadArtifacts(callCtx, server, req, structured)
		if err != nil {
			fail(http.StatusOK, err.Error(), "产物上传失败："+err.Error())
			return
		}
		if refs != nil {
			artifacts = refs
			structured = rewritten
		}
	}
	if artifacts == nil {
		artifacts = []artifactRef{}
	}
	artifactNames := make([]string, 0, len(artifacts))
	for _, ref := range artifacts {
		artifactNames = append(artifactNames, ref.Name)
	}
	baseLog.Status = "SUCCESS"
	baseLog.DurationMs = time.Since(started).Milliseconds()
	baseLog.ResponseSummary = truncateText(result.Content, 500)
	baseLog.Artifacts = artifactNames
	g.recordCall(baseLog)
	g.publish("call.completed", map[string]any{
		"id": callID, "serverRef": server.Ref, "serverName": server.Name,
		"toolName": req.Tool, "status": "SUCCESS", "durationMs": baseLog.DurationMs,
		"artifacts": artifactNames, "workspaceId": req.WorkspaceID, "runId": req.RunID,
	})
	writeJSON(w, http.StatusOK, callResponse{
		Content: result.Content, StructuredContent: structured, Artifacts: artifacts, IsError: false,
	})
}

func (g *Gateway) recordCall(entry domain.CallLog) {
	if entry.ID == "" {
		entry.ID = newID()
	}
	if entry.TS.IsZero() {
		entry.TS = time.Now().UTC()
	}
	if err := g.store.InsertCallLog(entry); err != nil {
		log.Printf("[mcp-gateway] 写入调用日志失败: %v", err)
	}
}

func guessMime(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".xlsx"):
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case strings.HasSuffix(lower, ".csv"):
		return "text/csv"
	case strings.HasSuffix(lower, ".pdf"):
		return "application/pdf"
	case strings.HasSuffix(lower, ".json"):
		return "application/json"
	case strings.HasSuffix(lower, ".txt"), strings.HasSuffix(lower, ".md"):
		return "text/plain; charset=utf-8"
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	default:
		return "application/octet-stream"
	}
}
