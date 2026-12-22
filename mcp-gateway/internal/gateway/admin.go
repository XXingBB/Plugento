package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

func (g *Gateway) handleAdmin(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/api/"), "/")
	parts := []string{}
	if rest != "" {
		parts = strings.Split(rest, "/")
	}
	switch {
	case rest == "stream" && r.Method == http.MethodGet:
		g.handleEventStream(w, r)
	case rest == "overview":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		g.adminOverview(w, r)
	case rest == "servers":
		switch r.Method {
		case http.MethodGet:
			g.adminListServers(w, r)
		case http.MethodPost:
			g.adminCreateServer(w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case len(parts) == 2 && parts[0] == "servers":
		ref := parts[1]
		switch r.Method {
		case http.MethodGet:
			g.adminGetServer(w, r, ref)
		case http.MethodPatch:
			g.adminUpdateServer(w, r, ref)
		case http.MethodDelete:
			g.adminDeleteServer(w, r, ref)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "refresh" && r.Method == http.MethodPost:
		g.adminRefreshServer(w, r, parts[1])
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "tools" && r.Method == http.MethodGet:
		g.adminServerTools(w, r, parts[1])
	case len(parts) == 4 && parts[0] == "servers" && parts[2] == "tools" && parts[3] == "call" && r.Method == http.MethodPost:
		g.adminCallTool(w, r, parts[1])
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "oauth":
		switch r.Method {
		case http.MethodGet:
			g.adminGetOAuth(w, r, parts[1])
		case http.MethodPut:
			g.adminSaveOAuth(w, r, parts[1])
		case http.MethodDelete:
			g.adminDeleteOAuth(w, r, parts[1])
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "credentials":
		switch r.Method {
		case http.MethodGet:
			g.adminGetWorkspaceCredentials(w, r, parts[1])
		case http.MethodPut:
			g.adminSaveWorkspaceCredentials(w, r, parts[1])
		case http.MethodDelete:
			g.adminDeleteWorkspaceCredentials(w, r, parts[1])
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case rest == "calls" && r.Method == http.MethodGet:
		g.adminListCalls(w, r)
	case len(parts) == 2 && parts[0] == "calls" && r.Method == http.MethodGet:
		g.adminGetCall(w, r, parts[1])
	default:
		writeError(w, http.StatusNotFound, "未知管理接口")
	}
}

func (g *Gateway) adminOverview(w http.ResponseWriter, r *http.Request) {
	servers, err := g.store.ListServers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	enabled := 0
	for _, server := range servers {
		if server.Enabled {
			enabled++
		}
	}
	calls, _ := g.store.CountCallLogs()
	recent, _, _ := g.store.ListCallLogs(10, 0, "", "", "", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"servers":        len(servers),
		"serversEnabled": enabled,
		"calls":          calls,
		"activeCalls":    g.activeCount(),
		"recentCalls":    recent,
	})
}

func (g *Gateway) handleEventStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "当前连接不支持流式响应")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	ch, cancel := g.hub.Subscribe()
	defer cancel()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case payload, ok := <-ch:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (g *Gateway) adminListServers(w http.ResponseWriter, r *http.Request) {
	servers, err := g.store.ListServers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]ServerView, 0, len(servers))
	for _, server := range servers {
		items = append(items, g.viewOf(server))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (g *Gateway) adminCreateServer(w http.ResponseWriter, r *http.Request) {
	var input domain.ServerInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	server, err := g.createServer(input)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "UNIQUE constraint failed") || errors.Is(err, store.ErrConflict) {
			status = http.StatusConflict
			err = errors.New("serverRef 已存在：" + strings.TrimSpace(input.Ref))
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(server))
}

func (g *Gateway) adminGetServer(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(server))
}

func (g *Gateway) adminUpdateServer(w http.ResponseWriter, r *http.Request, ref string) {
	var input domain.ServerInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	updated, err := g.updateServer(ref, input)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(updated))
}

func (g *Gateway) adminDeleteServer(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := g.store.DeleteServerByRef(ref); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	g.invalidateServer(server.ID, false)
	w.WriteHeader(http.StatusNoContent)
}

func (g *Gateway) adminRefreshServer(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := g.fetchTools(r.Context(), server, 0); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	updated, err := g.store.GetServerByRef(ref)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(updated))
}

func (g *Gateway) adminServerTools(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ref":            server.Ref,
		"tools":          server.Tools,
		"toolsFetchedAt": server.ToolsFetchedAt,
		"lastError":      server.LastError,
		"lastCheckedAt":  server.LastCheckedAt,
	})
}

type adminToolCallInput struct {
	Tool        string          `json:"tool"`
	Arguments   json.RawMessage `json:"arguments"`
	WorkspaceID int64           `json:"workspaceId"`
	RunID       string          `json:"runId"`
	SessionID   string          `json:"sessionId"`
	ToolCallID  string          `json:"toolCallId"`
	UserID      int64           `json:"userId"`
	UserToken   string          `json:"userToken"`
}

// adminCallTool 供管理端按 Server 试调用单个工具；与数据面共用限流/熔断/凭据/OAuth/日志/事件链路。
func (g *Gateway) adminCallTool(w http.ResponseWriter, r *http.Request, ref string) {
	var input adminToolCallInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	tool := strings.TrimSpace(input.Tool)
	if tool == "" {
		writeError(w, http.StatusBadRequest, "tool 不能为空")
		return
	}
	g.serveToolsCall(w, r, callRequest{
		WorkspaceID: input.WorkspaceID, SessionID: input.SessionID, RunID: input.RunID,
		ToolCallID: input.ToolCallID, ServerRef: ref, Tool: tool, Arguments: input.Arguments,
		UserID: input.UserID, UserToken: input.UserToken,
	})
}

type oauthConfigInput struct {
	Flow         string  `json:"flow"`
	TokenURL     string  `json:"tokenUrl"`
	ClientID     string  `json:"clientId"`
	ClientSecret *string `json:"clientSecret"`
	Scope        string  `json:"scope"`
	Audience     string  `json:"audience"`
	UserIDParam  string  `json:"userIdParam"`
}

func (g *Gateway) adminGetOAuth(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	cfg, secretEnc, found, err := g.store.GetOAuth(server.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":      found,
		"flow":            cfg.Flow,
		"tokenUrl":        cfg.TokenURL,
		"clientId":        cfg.ClientID,
		"scope":           cfg.Scope,
		"audience":        cfg.Audience,
		"userIdParam":     cfg.UserIDParam,
		"hasClientSecret": secretEnc != "",
	})
}

func (g *Gateway) adminSaveOAuth(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if server.Transport != domain.TransportHTTP {
		writeError(w, http.StatusBadRequest, "OAuth/OBO 目前仅支持 HTTP 传输的 MCP Server")
		return
	}
	var input oauthConfigInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	flow := strings.ToLower(strings.TrimSpace(input.Flow))
	if flow != "client_credentials" && flow != "token_exchange" && flow != "obo" {
		writeError(w, http.StatusBadRequest, "OAuth flow 只支持 client_credentials / token_exchange / obo")
		return
	}
	tokenURL := strings.TrimSpace(input.TokenURL)
	if !strings.HasPrefix(tokenURL, "http://") && !strings.HasPrefix(tokenURL, "https://") {
		writeError(w, http.StatusBadRequest, "tokenUrl 必须是合法的 http(s) URL")
		return
	}
	clientID := strings.TrimSpace(input.ClientID)
	if clientID == "" {
		writeError(w, http.StatusBadRequest, "clientId 不能为空")
		return
	}
	_, existingSecretEnc, _, err := g.store.GetOAuth(server.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	secretEnc := existingSecretEnc
	if input.ClientSecret != nil && strings.TrimSpace(*input.ClientSecret) != "" {
		secretEnc, err = g.box.Encrypt(strings.TrimSpace(*input.ClientSecret))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	cfg := domain.OAuthConfig{
		Flow: flow, TokenURL: tokenURL, ClientID: clientID,
		Scope: strings.TrimSpace(input.Scope), Audience: strings.TrimSpace(input.Audience),
		UserIDParam: strings.TrimSpace(input.UserIDParam),
	}
	if err := g.store.UpsertOAuth(server.ID, cfg, secretEnc); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	g.invalidateServer(server.ID, true)
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":      true,
		"flow":            cfg.Flow,
		"tokenUrl":        cfg.TokenURL,
		"clientId":        cfg.ClientID,
		"scope":           cfg.Scope,
		"audience":        cfg.Audience,
		"userIdParam":     cfg.UserIDParam,
		"hasClientSecret": secretEnc != "",
	})
}

func (g *Gateway) adminDeleteOAuth(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := g.store.DeleteOAuth(server.ID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	g.invalidateServer(server.ID, true)
	w.WriteHeader(http.StatusNoContent)
}

type workspaceCredentialsInput struct {
	WorkspaceID   int64              `json:"workspaceId"`
	SecretHeaders *map[string]string `json:"secretHeaders"`
	SecretEnv     *map[string]string `json:"secretEnv"`
}

func parseWorkspaceID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("workspaceId"))
	if raw == "" {
		if r.Method == http.MethodPut {
			return 0, nil
		}
		return 0, fmt.Errorf("缺少 workspaceId")
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("workspaceId 不合法")
	}
	return value, nil
}

func (g *Gateway) adminGetWorkspaceCredentials(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	workspaceID, err := parseWorkspaceID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	creds, err := g.store.GetWorkspaceCredentials(server.ID, workspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	headerKeys := []string{}
	envKeys := []string{}
	if creds.Found {
		if values, err := g.decryptMap(creds.SecretHeadersEnc); err == nil {
			for key := range values {
				headerKeys = append(headerKeys, key)
			}
			sort.Strings(headerKeys)
		}
		if values, err := g.decryptMap(creds.SecretEnvEnc); err == nil {
			for key := range values {
				envKeys = append(envKeys, key)
			}
			sort.Strings(envKeys)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspaceId":      workspaceID,
		"configured":       creds.Found,
		"secretHeaderKeys": headerKeys,
		"secretEnvKeys":    envKeys,
	})
}

func (g *Gateway) adminSaveWorkspaceCredentials(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var input workspaceCredentialsInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	if input.WorkspaceID <= 0 {
		writeError(w, http.StatusBadRequest, "workspaceId 必须大于 0")
		return
	}
	existing, err := g.store.GetWorkspaceCredentials(server.ID, input.WorkspaceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	headersEnc := existing.SecretHeadersEnc
	envEnc := existing.SecretEnvEnc
	if input.SecretHeaders != nil {
		if err := validateMapKeys(*input.SecretHeaders, "secretHeaders"); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		headersEnc, err = g.encryptMap(*input.SecretHeaders)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if input.SecretEnv != nil {
		if err := validateMapKeys(*input.SecretEnv, "secretEnv"); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		envEnc, err = g.encryptMap(*input.SecretEnv)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if headersEnc == "" && envEnc == "" {
		_ = g.store.DeleteWorkspaceCredentials(server.ID, input.WorkspaceID)
	} else if err := g.store.UpsertWorkspaceCredentials(server.ID, input.WorkspaceID, headersEnc, envEnc); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	g.invalidateServer(server.ID, false)
	writeJSON(w, http.StatusOK, map[string]any{
		"workspaceId": input.WorkspaceID,
		"configured":  headersEnc != "" || envEnc != "",
	})
}

func (g *Gateway) adminDeleteWorkspaceCredentials(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	workspaceID, err := parseWorkspaceID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := g.store.DeleteWorkspaceCredentials(server.ID, workspaceID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	g.invalidateServer(server.ID, false)
	w.WriteHeader(http.StatusNoContent)
}

func (g *Gateway) adminListCalls(w http.ResponseWriter, r *http.Request) {
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	size := parsePositiveInt(r.URL.Query().Get("size"), 20)
	if size > 100 {
		size = 100
	}
	items, total, err := g.store.ListCallLogs(size, (page-1)*size,
		r.URL.Query().Get("serverRef"), r.URL.Query().Get("status"),
		r.URL.Query().Get("runId"), r.URL.Query().Get("toolCallId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "size": size})
}

func (g *Gateway) adminGetCall(w http.ResponseWriter, r *http.Request, id string) {
	entry, err := g.store.GetCallLog(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "调用记录不存在："+id)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func parsePositiveInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

func (g *Gateway) fetchTools(ctx context.Context, server domain.Server, workspaceID int64) ([]domain.Tool, error) {
	mc, err := g.clientFor(server, workspaceID)
	if err != nil {
		now := time.Now()
		_ = g.store.SetServerTools(server.ID, server.Tools, err.Error(), &now)
		g.recordFailure(server.ID, err.Error())
		return nil, err
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, g.requestTimeout(server))
	defer cancel()
	mc.mu.Lock()
	tools, err := mc.client.ListTools(timeoutCtx)
	mc.mu.Unlock()
	now := time.Now()
	if err != nil {
		_ = g.store.RecordServerError(server.ID, err.Error(), &now)
		g.recordFailure(server.ID, err.Error())
		return nil, err
	}
	if err := g.store.SetServerTools(server.ID, tools, "", &now); err != nil {
		return nil, err
	}
	g.recordSuccess(server.ID)
	return tools, nil
}

func truncateText(text string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max]) + "…"
}
