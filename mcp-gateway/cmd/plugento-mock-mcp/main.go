// plugento-mock-mcp 是用于联调与演示的 Mock MCP Server：
// 暴露 Streamable HTTP MCP 端点（/mcp，若干工具）与模拟 OAuth 令牌端点（/oauth/token），
// 方便在 Plugento MCP 网关里验证工具发现/调用、SSE 流转、限流熔断、凭据/OAuth 注入与产物回调。
package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	mockProtocolVersion = "2025-06-18"
	mockServerName      = "plugento-mock-mcp"
	mockServerVersion   = "0.1.0"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func main() {
	addr := strings.TrimSpace(os.Getenv("PLUGENTO_MOCK_MCP_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:9200"
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           newHandler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("[mock-mcp] listening on %s (MCP=/mcp, OAuth=/oauth/token, health=/healthz)", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务异常: %v", err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", handleHealth)
	mux.HandleFunc("/mcp", handleMCP)
	mux.HandleFunc("/oauth/token", handleOAuthToken)
	return mux
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "server": mockServerName})
}

func handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "读取请求体失败"})
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求体不是合法 JSON-RPC"})
		return
	}
	// 通知（如 notifications/initialized）没有 id，按 MCP Streamable HTTP 返回 202
	if len(req.ID) == 0 || req.Method == "notifications/initialized" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeResult := func(result any) {
		writeJSON(w, http.StatusOK, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}
	writeRPCError := func(code int, message string) {
		writeJSON(w, http.StatusOK, map[string]any{
			"jsonrpc": "2.0", "id": req.ID,
			"error": map[string]any{"code": code, "message": message},
		})
	}
	switch req.Method {
	case "initialize":
		writeResult(map[string]any{
			"protocolVersion": mockProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": mockServerName, "version": mockServerVersion},
		})
	case "ping":
		writeResult(map[string]any{})
	case "tools/list":
		writeResult(map[string]any{"tools": mockTools()})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			writeRPCError(-32602, "tools/call 参数不合法")
			return
		}
		if params.Arguments == nil {
			params.Arguments = map[string]any{}
		}
		result, rpcErr := callMockTool(r, params.Name, params.Arguments)
		if rpcErr != nil {
			writeRPCError(rpcErr.Code, rpcErr.Message)
			return
		}
		writeResult(result)
	default:
		writeRPCError(-32601, "unknown method: "+req.Method)
	}
}

func mockTools() []map[string]any {
	readOnly := map[string]any{"readOnlyHint": true, "destructiveHint": false}
	writable := map[string]any{"readOnlyHint": false, "destructiveHint": false}
	return []map[string]any{
		{
			"name":        "echo",
			"description": "回显输入文本（只读，用于连通性与流转图测试）",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{"text": map[string]any{"type": "string", "description": "要回显的文本"}},
				"required":   []string{"text"},
			},
			"annotations": readOnly,
		},
		{
			"name":        "get_time",
			"description": "返回服务器当前时间（UTC / Unix 毫秒 / 本地时区，只读）",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			"annotations": readOnly,
		},
		{
			"name":        "whoami",
			"description": "返回本次请求的 Authorization 与请求头，用于验证静态密钥、工作区凭据与 OAuth/OBO 令牌注入",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			"annotations": readOnly,
		},
		{
			"name":        "add",
			"description": "计算两个数字之和（只读）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"a": map[string]any{"type": "number", "description": "加数 a"},
					"b": map[string]any{"type": "number", "description": "加数 b"},
				},
				"required": []string{"a", "b"},
			},
			"annotations": readOnly,
		},
		{
			"name":        "slow",
			"description": "等待指定秒数后返回（最多 30 秒，用于测试 SSE 实时流转、activeCalls 与超时）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"seconds": map[string]any{"type": "number", "description": "等待秒数，默认 2，最大 30"},
					"message": map[string]any{"type": "string", "description": "返回的附加消息"},
				},
			},
			"annotations": readOnly,
		},
		{
			"name":        "fail",
			"description": "返回 isError=true 的业务失败（用于测试失败日志与流转图，不计入熔断）",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			"annotations": writable,
		},
		{
			"name":        "error",
			"description": "返回 JSON-RPC 协议错误（用于测试连续失败触发熔断，默认阈值 5 次）",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
			"annotations": writable,
		},
		{
			"name":        "make_artifact",
			"description": "生成一个文本产物并经网关上传回调（需要真实 Run 上下文，例如从工作台对话调用）",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name":    map[string]any{"type": "string", "description": "产物文件名，默认 mock-artifact.txt"},
					"content": map[string]any{"type": "string", "description": "产物文本内容"},
				},
			},
			"annotations": writable,
		},
	}
}

func callMockTool(r *http.Request, name string, args map[string]any) (map[string]any, *rpcError) {
	switch name {
	case "echo":
		text, _ := args["text"].(string)
		return mockTextResult("echo: "+text, map[string]any{"echo": text}, false), nil
	case "get_time":
		now := time.Now()
		zone, _ := now.Zone()
		return mockTextResult(now.UTC().Format(time.RFC3339), map[string]any{
			"utc":       now.UTC().Format(time.RFC3339),
			"unixMs":    now.UnixMilli(),
			"localTime": now.Format(time.RFC3339),
			"localZone": zone,
		}, false), nil
	case "whoami":
		auth := r.Header.Get("Authorization")
		headers := make(map[string][]string, len(r.Header))
		for key, values := range r.Header {
			headers[key] = append([]string(nil), values...)
		}
		text := "authorization=" + auth
		if strings.TrimSpace(auth) == "" {
			text = "authorization=(未携带 Authorization)"
		}
		return mockTextResult(text, map[string]any{"authorization": auth, "headers": headers}, false), nil
	case "add":
		a, _ := args["a"].(float64)
		b, _ := args["b"].(float64)
		sum := a + b
		return mockTextResult(fmt.Sprintf("%g + %g = %g", a, b, sum), map[string]any{"a": a, "b": b, "sum": sum}, false), nil
	case "slow":
		secs := 2.0
		if value, ok := args["seconds"].(float64); ok {
			secs = value
		}
		if secs < 0 {
			secs = 0
		}
		if secs > 30 {
			secs = 30
		}
		message, _ := args["message"].(string)
		if strings.TrimSpace(message) == "" {
			message = "慢工具完成"
		}
		timer := time.NewTimer(time.Duration(secs * float64(time.Second)))
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-r.Context().Done():
			return nil, &rpcError{Code: -32001, Message: "请求已取消或超时"}
		}
		return mockTextResult(fmt.Sprintf("已等待 %.1f 秒：%s", secs, message), map[string]any{
			"sleptSeconds": secs, "message": message,
		}, false), nil
	case "fail":
		return mockTextResult("模拟工具业务失败（isError=true），用于测试失败日志与流转图", nil, true), nil
	case "error":
		return nil, &rpcError{Code: -32000, Message: "模拟上游协议错误（用于测试熔断）"}
	case "make_artifact":
		fileName, _ := args["name"].(string)
		if strings.TrimSpace(fileName) == "" {
			fileName = "mock-artifact.txt"
		}
		content, _ := args["content"].(string)
		if content == "" {
			content = "hello from " + mockServerName + "\n"
		}
		encoded := base64.StdEncoding.EncodeToString([]byte(content))
		message := fmt.Sprintf("已生成产物：%s（%d 字节）", fileName, len(content))
		return mockTextResult(message, map[string]any{
			"message": message,
			"artifacts": []map[string]any{{
				"name":        fileName,
				"contentType": "text/plain; charset=utf-8",
				"dataBase64":  encoded,
			}},
		}, false), nil
	default:
		return nil, &rpcError{Code: -32602, Message: "未知工具：" + name}
	}
}

func mockTextResult(text string, structured map[string]any, isError bool) map[string]any {
	result := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}
	if structured != nil {
		result["structuredContent"] = structured
	}
	return result
}

// handleOAuthToken 模拟 OAuth 令牌端点：支持 client_credentials 与 RFC 8693 token-exchange（含 OBO 用户参数）。
func handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "invalid_request", "error_description": "只支持 POST"})
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "error_description": "表单解析失败"})
		return
	}
	clientID := strings.TrimSpace(r.PostForm.Get("client_id"))
	if clientID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_client", "error_description": "缺少 client_id"})
		return
	}
	grantType := strings.TrimSpace(r.PostForm.Get("grant_type"))
	var token string
	var subject string
	switch grantType {
	case "client_credentials":
		paramName, subjectValue := firstSubjectParam(r.PostForm)
		token = "mock-cc"
		if subjectValue != "" {
			token = "mock-cc-" + subjectValue
			subject = paramName + "=" + subjectValue
		}
	case "urn:ietf:params:oauth:grant-type:token-exchange":
		subjectToken := strings.TrimSpace(r.PostForm.Get("subject_token"))
		if subjectToken == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "error_description": "缺少 subject_token"})
			return
		}
		token = "mock-ex-" + shortDigest(subjectToken)
		subject = "subject_token=" + shortDigest(subjectToken)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported_grant_type", "error_description": "不支持的 grant_type：" + grantType})
		return
	}
	log.Printf("[mock-mcp] issued token grant_type=%s client_id=%s subject=%s", grantType, clientID, subject)
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   3600,
		"scope":        r.PostForm.Get("scope"),
	})
}

var oauthKnownFields = map[string]bool{
	"grant_type": true, "client_id": true, "client_secret": true, "scope": true, "audience": true,
	"subject_token": true, "subject_token_type": true, "requested_token_type": true,
}

// firstSubjectParam 取第一个非标准的用户参数（如 requested_subject / login_hint）作为 OBO 主体。
func firstSubjectParam(form map[string][]string) (string, string) {
	keys := make([]string, 0, len(form))
	for key := range form {
		if oauthKnownFields[key] {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if value := strings.TrimSpace(firstValue(form[key])); value != "" {
			return key, sanitizeTokenPart(value)
		}
	}
	return "", ""
}

func firstValue(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func sanitizeTokenPart(value string) string {
	var b strings.Builder
	for _, ch := range value {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
			b.WriteRune(ch)
		} else {
			b.WriteString(strconv.Itoa(int(ch)))
		}
	}
	return b.String()
}

func shortDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:4])
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
