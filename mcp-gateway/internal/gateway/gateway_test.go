package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/config"
	"github.com/xiaou61/plugento/mcp-gateway/internal/crypto"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

func TestMain(m *testing.M) {
	if os.Getenv("MCP_GATEWAY_FAKE_STDIO") == "1" {
		runFakeStdioServer()
		os.Exit(0)
	}
	code := m.Run()
	stopTestRedis()
	os.Exit(code)
}

func runFakeStdioServer() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			continue
		}
		if req.Method == "notifications/initialized" {
			continue
		}
		result := map[string]any{}
		switch req.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": "2025-06-18",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "fake", "version": "0.1.0"},
			}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{
				{
					"name": "echo", "description": "回显文本",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
					"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false},
				},
				{
					"name": "write_file", "description": "写产物文件",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
					"annotations": map[string]any{"readOnlyHint": false, "destructiveHint": true},
				},
				{
					"name": "fail", "description": "返回错误",
					"inputSchema": map[string]any{"type": "object"},
				},
			}}
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &params)
			switch params.Name {
			case "echo":
				text := fmt.Sprint(params.Arguments["text"])
				result = map[string]any{
					"content":           []map[string]any{{"type": "text", "text": "echo:" + text}},
					"structuredContent": map[string]any{"echo": text},
					"isError":           false,
				}
			case "write_file":
				text := fmt.Sprint(params.Arguments["text"])
				dir := os.Getenv("PLUGENTO_ARTIFACT_DIR")
				_ = os.WriteFile(filepath.Join(dir, "out.txt"), []byte(text), 0o644)
				result = map[string]any{
					"content": []map[string]any{{"type": "text", "text": "已生成产物"}},
					"structuredContent": map[string]any{
						"artifacts": []map[string]any{{"file": "out.txt", "name": "结果.txt"}},
					},
					"isError": false,
				}
			case "fail":
				result = map[string]any{
					"content": []map[string]any{{"type": "text", "text": "boom"}},
					"isError": true,
				}
			default:
				_ = encoder.Encode(map[string]any{
					"jsonrpc": "2.0", "id": req.ID,
					"error": map[string]any{"code": -32601, "message": "unknown tool"},
				})
				continue
			}
		}
		_ = encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}
}

type testEnv struct {
	gw  *Gateway
	srv *httptest.Server
	cfg config.Config
}

func newTestGateway(t *testing.T, callbackURL string) *testEnv {
	return newTestGatewayWithConfig(t, callbackURL, nil)
}

func newTestGatewayWithConfig(t *testing.T, callbackURL string, mutate func(*config.Config)) *testEnv {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{
		Addr:           "127.0.0.1:0",
		DataDir:        dir,
		DBPath:         filepath.Join(dir, "mcp-gateway.db"),
		ArtifactsDir:   filepath.Join(dir, "artifacts"),
		SecretKey:      "test-secret-key",
		Token:          "svc-token",
		CallbackURL:    callbackURL,
		CallbackToken:  "svc-token",
		MaxArtifactMB:  5,
		IdleTimeout:    0,
		RequestTimeout: 30 * time.Second,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	box, err := crypto.NewBox(cfg.SecretKey)
	if err != nil {
		t.Fatalf("new box: %v", err)
	}
	gw, err := New(cfg, st, box)
	if err != nil {
		t.Fatalf("new gateway: %v", err)
	}
	ts := httptest.NewServer(gw.Handler())
	t.Cleanup(func() {
		gw.Close()
		ts.Close()
		_ = st.Close()
	})
	return &testEnv{gw: gw, srv: ts, cfg: cfg}
}

func (e *testEnv) request(t *testing.T, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, raw
}

func fakeStdioInput(ref string) map[string]any {
	return map[string]any{
		"ref": ref, "name": "假 MCP", "transport": "stdio",
		"command":        []string{os.Args[0]},
		"cwd":            ".",
		"env":            map[string]string{"MCP_GATEWAY_FAKE_STDIO": "1"},
		"secretEnv":      map[string]string{"FAKE_TOKEN": "s3cret-value"},
		"timeoutSeconds": 20,
	}
}

func TestAuthAndServerCRUD(t *testing.T) {
	env := newTestGateway(t, "")
	if status, _ := env.request(t, http.MethodGet, "/admin/api/servers", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", status)
	}
	status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake"))
	if status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	if strings.Contains(string(raw), "s3cret-value") {
		t.Fatalf("secret env leaked in response: %s", raw)
	}
	var view ServerView
	_ = json.Unmarshal(raw, &view)
	if view.Ref != "fake" || view.ToolCount != 0 || len(view.SecretEnvKeys) != 1 || view.SecretEnvKeys[0] != "FAKE_TOKEN" {
		t.Fatalf("unexpected view: %+v", view)
	}
	status, raw = env.request(t, http.MethodPost, "/admin/api/servers/fake/refresh", "svc-token", map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("refresh failed: %d %s", status, raw)
	}
	_ = json.Unmarshal(raw, &view)
	if view.ToolCount != 3 {
		t.Fatalf("expected 3 tools after refresh, got %d (%s)", view.ToolCount, raw)
	}
	if status, _ := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusConflict {
		t.Fatalf("duplicate ref expected 409, got %d", status)
	}
	status, raw = env.request(t, http.MethodPatch, "/admin/api/servers/fake", "svc-token", map[string]any{"name": "改名"})
	if status != http.StatusOK || !strings.Contains(string(raw), "改名") {
		t.Fatalf("patch failed: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodGet, "/admin/api/servers", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"total":1`) {
		t.Fatalf("list failed: %d %s", status, raw)
	}
	if status, _ := env.request(t, http.MethodDelete, "/admin/api/servers/fake", "svc-token", nil); status != http.StatusNoContent {
		t.Fatalf("delete expected 204, got %d", status)
	}
	if status, _ := env.request(t, http.MethodGet, "/admin/api/servers/fake", "svc-token", nil); status != http.StatusNotFound {
		t.Fatalf("get after delete expected 404, got %d", status)
	}
}

func TestDataPlaneListCallAndLogs(t *testing.T) {
	env := newTestGateway(t, "")
	if status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	if status, _ := env.request(t, http.MethodPost, "/v1/mcp/tools/list", "", map[string]any{"serverRef": "fake"}); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token")
	}
	status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/list", "svc-token",
		map[string]any{"workspaceId": 1, "serverRef": "fake"})
	if status != http.StatusOK || !strings.Contains(string(raw), `"echo"`) || !strings.Contains(string(raw), `"write_file"`) {
		t.Fatalf("tools/list failed: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "runId": "10", "sessionId": "20", "toolCallId": "call-1",
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hello"},
	})
	if status != http.StatusOK {
		t.Fatalf("call failed: %d %s", status, raw)
	}
	var resp callResponse
	_ = json.Unmarshal(raw, &resp)
	if resp.IsError || resp.Content != "echo:hello" || !strings.Contains(string(resp.StructuredContent), "hello") {
		t.Fatalf("unexpected call response: %+v (%s)", resp, raw)
	}
	status, raw = env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "runId": "10", "serverRef": "fake", "tool": "fail",
	})
	_ = json.Unmarshal(raw, &resp)
	if status != http.StatusOK || !resp.IsError || resp.Content != "boom" {
		t.Fatalf("expected tool error response, got %d %s", status, raw)
	}
	if status, _ := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"serverRef": "missing", "tool": "echo",
	}); status != http.StatusNotFound {
		t.Fatalf("unknown server expected 404, got %d", status)
	}
	status, raw = env.request(t, http.MethodGet, "/admin/api/calls?page=1&size=20", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"total":2`) {
		t.Fatalf("calls list failed: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodGet, "/admin/api/calls?runId=10&toolCallId=call-1", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"total":1`) {
		t.Fatalf("calls runId/toolCallId filter failed: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodGet, "/admin/api/overview", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"servers":1`) || !strings.Contains(string(raw), `"calls":2`) {
		t.Fatalf("overview failed: %d %s", status, raw)
	}
	if _, raw := env.request(t, http.MethodPatch, "/admin/api/servers/fake", "svc-token", map[string]any{"enabled": false}); !strings.Contains(string(raw), `"enabled":false`) {
		t.Fatalf("disable failed: %s", raw)
	}
	if status, _ := env.request(t, http.MethodPost, "/v1/mcp/tools/list", "svc-token",
		map[string]any{"serverRef": "fake"}); status != http.StatusConflict {
		t.Fatalf("disabled list expected 409, got %d", status)
	}
	status, raw = env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "x"},
	})
	_ = json.Unmarshal(raw, &resp)
	if status != http.StatusOK || !resp.IsError || !strings.Contains(resp.Content, "已停用") {
		t.Fatalf("disabled call expected error text, got %d %s", status, raw)
	}
}

func TestHTTPMCPServerAndSecretHeader(t *testing.T) {
	const secretAuth = "Bearer top-secret-token"
	var sawSession, sawProtocol string
	mcpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != secretAuth {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Header.Get("X-Extra") != "yes" {
			http.Error(w, "missing extra header", http.StatusBadRequest)
			return
		}
		sawSession = r.Header.Get("Mcp-Session-Id")
		sawProtocol = r.Header.Get("MCP-Protocol-Version")
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &req)
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "sess-123")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"tools": []map[string]any{{
					"name": "http_ping", "description": "ping",
					"inputSchema": map[string]any{"type": "object"},
					"annotations": map[string]any{"readOnlyHint": true},
				}}},
			})
		case "tools/call":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n",
				fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"pong"}],"structuredContent":{"ok":true},"isError":false}}`, string(req.ID)))
		default:
			http.Error(w, "unknown method", http.StatusNotFound)
		}
	}))
	defer mcpServer.Close()

	env := newTestGateway(t, "")
	status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", map[string]any{
		"ref": "remote", "name": "远程 MCP", "transport": "http", "url": mcpServer.URL,
		"headers":       map[string]string{"X-Extra": "yes"},
		"secretHeaders": map[string]string{"Authorization": secretAuth},
	})
	if status != http.StatusOK || strings.Contains(string(raw), "top-secret-token") {
		t.Fatalf("create remote failed or leaked secret: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodPost, "/admin/api/servers/remote/refresh", "svc-token", map[string]any{})
	if status != http.StatusOK || !strings.Contains(string(raw), "http_ping") {
		t.Fatalf("refresh remote failed: %d %s", status, raw)
	}
	if sawSession != "sess-123" || sawProtocol != "2025-06-18" {
		t.Fatalf("session/protocol headers not propagated: session=%q protocol=%q", sawSession, sawProtocol)
	}
	status, raw = env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "serverRef": "remote", "tool": "http_ping", "arguments": map[string]any{},
	})
	var resp callResponse
	_ = json.Unmarshal(raw, &resp)
	if status != http.StatusOK || resp.IsError || resp.Content != "pong" {
		t.Fatalf("remote call failed: %d %s", status, raw)
	}
}

func TestArtifactUploadCallback(t *testing.T) {
	var gotRunID, gotServerRef, gotName, gotFile string
	callback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer svc-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotRunID = r.FormValue("runId")
		gotServerRef = r.FormValue("serverRef")
		gotName = r.FormValue("name")
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		defer file.Close()
		raw, _ := io.ReadAll(file)
		gotFile = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"file": "gateway-run-1/abc__结果.txt", "name": "结果.txt"})
	}))
	defer callback.Close()

	env := newTestGateway(t, callback.URL)
	if status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 7, "sessionId": "8", "runId": "9", "toolCallId": "call-9",
		"serverRef": "fake", "tool": "write_file", "arguments": map[string]any{"text": "payload-123"},
	})
	if status != http.StatusOK {
		t.Fatalf("call failed: %d %s", status, raw)
	}
	var resp callResponse
	_ = json.Unmarshal(raw, &resp)
	if resp.IsError || len(resp.Artifacts) != 1 || resp.Artifacts[0].File != "gateway-run-1/abc__结果.txt" {
		t.Fatalf("unexpected artifact response: %+v (%s)", resp, raw)
	}
	if gotRunID != "9" || gotServerRef != "fake" || gotName != "结果.txt" || gotFile != "payload-123" {
		t.Fatalf("callback payload mismatch: run=%q server=%q name=%q file=%q", gotRunID, gotServerRef, gotName, gotFile)
	}
	if !strings.Contains(string(resp.StructuredContent), "gateway-run-1/abc__结果.txt") ||
		strings.Contains(string(resp.StructuredContent), "out.txt") {
		t.Fatalf("structuredContent not rewritten: %s", resp.StructuredContent)
	}
	// 产物文件上传成功后应从网关临时目录清理
	entries, _ := os.ReadDir(filepath.Join(env.cfg.ArtifactsDir, "server-1"))
	if len(entries) != 0 {
		t.Fatalf("expected artifact temp dir cleaned, found %d files", len(entries))
	}
}

func TestArtifactCallbackNotConfigured(t *testing.T) {
	env := newTestGateway(t, "")
	if status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "runId": "1", "serverRef": "fake", "tool": "write_file",
		"arguments": map[string]any{"text": "x"},
	})
	var resp callResponse
	_ = json.Unmarshal(raw, &resp)
	if status != http.StatusOK || !resp.IsError || !strings.Contains(resp.Content, "产物上传失败") {
		t.Fatalf("expected artifact failure without callback, got %d %s", status, raw)
	}
}

type eventEnvelope struct {
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

func readEventUntil(t *testing.T, ch <-chan []byte, stopType string) []eventEnvelope {
	t.Helper()
	out := make([]eventEnvelope, 0)
	deadline := time.After(3 * time.Second)
	for {
		select {
		case payload := <-ch:
			var event eventEnvelope
			if err := json.Unmarshal(payload, &event); err != nil {
				t.Fatalf("bad event payload: %v", err)
			}
			out = append(out, event)
			if event.Type == stopType {
				return out
			}
		case <-deadline:
			t.Fatalf("timeout waiting for event %s, got %+v", stopType, out)
		}
	}
}

func TestCallEventsAndEventStream(t *testing.T) {
	env := newTestGateway(t, "")
	if status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	ch, cancel := env.gw.hub.Subscribe()
	defer cancel()

	status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "runId": "10", "sessionId": "20", "toolCallId": "call-1",
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hi"},
	})
	if status != http.StatusOK {
		t.Fatalf("call failed: %d %s", status, raw)
	}
	events := readEventUntil(t, ch, "call.completed")
	if len(events) < 2 || events[0].Type != "call.started" || events[1].Type != "call.completed" {
		t.Fatalf("unexpected events: %+v", events)
	}
	if events[0].Data["serverRef"] != "fake" || events[0].Data["toolName"] != "echo" {
		t.Fatalf("unexpected started data: %+v", events[0].Data)
	}
	if events[1].Data["status"] != "SUCCESS" || events[1].Data["runId"] != "10" {
		t.Fatalf("unexpected completed data: %+v", events[1].Data)
	}

	status, raw = env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "runId": "10", "serverRef": "fake", "tool": "fail",
	})
	if status != http.StatusOK || !strings.Contains(string(raw), "boom") {
		t.Fatalf("fail call unexpected: %d %s", status, raw)
	}
	failed := readEventUntil(t, ch, "call.failed")
	if len(failed) < 2 || failed[len(failed)-1].Data["status"] != "FAILED" {
		t.Fatalf("unexpected failed events: %+v", failed)
	}

	ctx, cancelStream := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelStream()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, env.srv.URL+"/admin/api/stream", nil)
	if err != nil {
		t.Fatalf("new stream request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer svc-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("stream request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream response unexpected: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	scanner := bufio.NewScanner(resp.Body)
	foundEvent := false
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), "call.completed") || strings.Contains(scanner.Text(), "call.failed") {
			foundEvent = true
			break
		}
	}
	if !foundEvent {
		t.Fatalf("SSE stream did not replay call events")
	}
}

func TestRateLimit(t *testing.T) {
	env := newTestGatewayWithConfig(t, "", func(cfg *config.Config) {
		cfg.RateLimitPerMinute = 2
		cfg.CircuitFailureThreshold = 0
		cfg.HealthInterval = 0
	})
	if status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	for i := 0; i < 2; i++ {
		status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
			"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hi"},
		})
		if status != http.StatusOK {
			t.Fatalf("call %d failed: %d %s", i, status, raw)
		}
	}
	status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hi"},
	})
	if status != http.StatusTooManyRequests || !strings.Contains(string(raw), "限流") {
		t.Fatalf("expected rate limit 429, got %d %s", status, raw)
	}
}

func TestCircuitBreaker(t *testing.T) {
	env := newTestGatewayWithConfig(t, "", func(cfg *config.Config) {
		cfg.RateLimitPerMinute = 0
		cfg.CircuitFailureThreshold = 2
		cfg.CircuitCooldown = 80 * time.Millisecond
		cfg.HealthInterval = 0
	})
	if status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	for i := 0; i < 2; i++ {
		status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
			"serverRef": "fake", "tool": "not-exist",
		})
		var resp callResponse
		_ = json.Unmarshal(raw, &resp)
		if status != http.StatusOK || !resp.IsError {
			t.Fatalf("expected upstream error #%d, got %d %s", i, status, raw)
		}
	}
	status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hi"},
	})
	if status != http.StatusServiceUnavailable || !strings.Contains(string(raw), "熔断") {
		t.Fatalf("expected circuit open 503, got %d %s", status, raw)
	}
	_, raw = env.request(t, http.MethodGet, "/admin/api/servers/fake", "svc-token", nil)
	if !strings.Contains(string(raw), `"circuitOpen":true`) {
		t.Fatalf("server view should expose circuitOpen: %s", raw)
	}
	time.Sleep(120 * time.Millisecond)
	status, raw = env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hi"},
	})
	if status != http.StatusOK || strings.Contains(string(raw), "熔断") {
		t.Fatalf("expected half-open trial success, got %d %s", status, raw)
	}
	_, raw = env.request(t, http.MethodGet, "/admin/api/servers/fake", "svc-token", nil)
	if !strings.Contains(string(raw), `"circuitOpen":false`) {
		t.Fatalf("circuit should close after success: %s", raw)
	}
}

func TestAdminToolCall(t *testing.T) {
	env := newTestGateway(t, "")
	if status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	status, raw := env.request(t, http.MethodPost, "/admin/api/servers/fake/tools/call", "svc-token", map[string]any{
		"tool": "echo", "arguments": map[string]any{"text": "admin"},
	})
	var resp callResponse
	_ = json.Unmarshal(raw, &resp)
	if status != http.StatusOK || resp.IsError || resp.Content != "echo:admin" {
		t.Fatalf("admin tool call failed: %d %s", status, raw)
	}
	// 未传 arguments 时按空对象处理
	status, raw = env.request(t, http.MethodPost, "/admin/api/servers/fake/tools/call", "svc-token", map[string]any{"tool": "echo"})
	_ = json.Unmarshal(raw, &resp)
	if status != http.StatusOK || resp.IsError || !strings.HasPrefix(resp.Content, "echo:") {
		t.Fatalf("admin tool call without arguments failed: %d %s", status, raw)
	}
	if status, _ := env.request(t, http.MethodPost, "/admin/api/servers/fake/tools/call", "svc-token", map[string]any{}); status != http.StatusBadRequest {
		t.Fatalf("missing tool expected 400, got %d", status)
	}
	if status, _ := env.request(t, http.MethodPost, "/admin/api/servers/missing/tools/call", "svc-token", map[string]any{"tool": "echo"}); status != http.StatusNotFound {
		t.Fatalf("missing server expected 404, got %d", status)
	}
	// 管理端试调用与数据面共用调用日志
	status, raw = env.request(t, http.MethodGet, "/admin/api/calls?page=1&size=20", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"total":2`) {
		t.Fatalf("admin tool calls should be logged: %d %s", status, raw)
	}
}

func TestWorkspaceCredentialOverride(t *testing.T) {
	mcpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &req)
		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"tools": []map[string]any{{"name": "whoami", "description": "who", "inputSchema": map[string]any{"type": "object"}}}},
			})
		case "tools/call":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "auth=" + auth}},
					"isError": false,
				},
			})
		}
	}))
	defer mcpServer.Close()

	env := newTestGateway(t, "")
	status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", map[string]any{
		"ref": "remote", "name": "远程 MCP", "transport": "http", "url": mcpServer.URL,
		"secretHeaders": map[string]string{"Authorization": "Bearer default"},
	})
	if status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	callAuth := func(workspaceID int64) string {
		status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
			"workspaceId": workspaceID, "serverRef": "remote", "tool": "whoami", "arguments": map[string]any{},
		})
		var resp callResponse
		_ = json.Unmarshal(raw, &resp)
		if status != http.StatusOK || resp.IsError {
			t.Fatalf("call ws=%d failed: %d %s", workspaceID, status, raw)
		}
		return resp.Content
	}
	if got := callAuth(1); got != "auth=Bearer default" {
		t.Fatalf("expected default auth, got %q", got)
	}
	status, raw = env.request(t, http.MethodPut, "/admin/api/servers/remote/credentials", "svc-token", map[string]any{
		"workspaceId": 5, "secretHeaders": map[string]string{"Authorization": "Bearer ws5"},
	})
	if status != http.StatusOK {
		t.Fatalf("save credentials failed: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodGet, "/admin/api/servers/remote/credentials?workspaceId=5", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"configured":true`) ||
		!strings.Contains(string(raw), "Authorization") || strings.Contains(string(raw), "Bearer ws5") {
		t.Fatalf("credentials view unexpected: %d %s", status, raw)
	}
	if got := callAuth(5); got != "auth=Bearer ws5" {
		t.Fatalf("expected workspace 5 override, got %q", got)
	}
	if got := callAuth(1); got != "auth=Bearer default" {
		t.Fatalf("workspace 1 should keep default auth, got %q", got)
	}
	if status, _ := env.request(t, http.MethodDelete, "/admin/api/servers/remote/credentials?workspaceId=5", "svc-token", nil); status != http.StatusNoContent {
		t.Fatalf("delete credentials expected 204, got %d", status)
	}
	if got := callAuth(5); got != "auth=Bearer default" {
		t.Fatalf("after delete expected default auth, got %q", got)
	}
}

func TestOAuthClientCredentialsAndOBO(t *testing.T) {
	var mu sync.Mutex
	tokenForms := []map[string]string{}
	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form := map[string]string{}
		for key := range r.PostForm {
			form[key] = r.PostForm.Get(key)
		}
		mu.Lock()
		tokenForms = append(tokenForms, form)
		mu.Unlock()
		subject := r.PostForm.Get("requested_subject")
		token := "tok-cc"
		if subject != "" {
			token = "tok-obo-" + subject
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": token, "expires_in": 3600, "token_type": "Bearer"})
	}))
	defer tokenServer.Close()

	mcpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(body, &req)
		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"tools": []map[string]any{{"name": "whoami", "description": "who", "inputSchema": map[string]any{"type": "object"}}}},
			})
		case "tools/call":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "auth=" + auth}},
					"isError": false,
				},
			})
		}
	}))
	defer mcpServer.Close()

	env := newTestGateway(t, "")
	status, raw := env.request(t, http.MethodPost, "/admin/api/servers", "svc-token", map[string]any{
		"ref": "oauth-mcp", "name": "OAuth MCP", "transport": "http", "url": mcpServer.URL,
	})
	if status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodPut, "/admin/api/servers/oauth-mcp/oauth", "svc-token", map[string]any{
		"flow": "client_credentials", "tokenUrl": tokenServer.URL, "clientId": "cid",
		"clientSecret": "csec", "scope": "s1", "audience": "aud1",
	})
	if status != http.StatusOK {
		t.Fatalf("save oauth failed: %d %s", status, raw)
	}
	status, raw = env.request(t, http.MethodGet, "/admin/api/servers/oauth-mcp/oauth", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"configured":true`) ||
		!strings.Contains(string(raw), `"hasClientSecret":true`) || strings.Contains(string(raw), "csec") {
		t.Fatalf("oauth view unexpected: %d %s", status, raw)
	}
	callWho := func(workspaceID, userID int64, userToken string) callResponse {
		status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
			"workspaceId": workspaceID, "userId": userID, "userToken": userToken,
			"serverRef": "oauth-mcp", "tool": "whoami", "arguments": map[string]any{},
		})
		var resp callResponse
		_ = json.Unmarshal(raw, &resp)
		if status != http.StatusOK {
			t.Fatalf("call failed: %d %s", status, raw)
		}
		return resp
	}
	if resp := callWho(1, 42, ""); resp.IsError || resp.Content != "auth=Bearer tok-cc" {
		t.Fatalf("expected client_credentials token, got %+v", resp)
	}
	if resp := callWho(1, 42, ""); resp.IsError || resp.Content != "auth=Bearer tok-cc" {
		t.Fatalf("expected cached token, got %+v", resp)
	}
	mu.Lock()
	ccCalls := len(tokenForms)
	firstForm := tokenForms[0]
	mu.Unlock()
	if ccCalls != 1 {
		t.Fatalf("expected token cache hit (1 token request), got %d", ccCalls)
	}
	if firstForm["grant_type"] != "client_credentials" || firstForm["client_secret"] != "csec" ||
		firstForm["scope"] != "s1" || firstForm["audience"] != "aud1" {
		t.Fatalf("unexpected client_credentials form: %+v", firstForm)
	}

	status, raw = env.request(t, http.MethodPut, "/admin/api/servers/oauth-mcp/oauth", "svc-token", map[string]any{
		"flow": "obo", "tokenUrl": tokenServer.URL, "clientId": "cid", "userIdParam": "requested_subject",
	})
	if status != http.StatusOK {
		t.Fatalf("update oauth to obo failed: %d %s", status, raw)
	}
	if resp := callWho(1, 42, ""); resp.IsError || resp.Content != "auth=Bearer tok-obo-42" {
		t.Fatalf("expected obo token for user 42, got %+v", resp)
	}
	if resp := callWho(1, 43, ""); resp.IsError || resp.Content != "auth=Bearer tok-obo-43" {
		t.Fatalf("expected obo token for user 43, got %+v", resp)
	}
	mu.Lock()
	lastForm := tokenForms[len(tokenForms)-1]
	mu.Unlock()
	if lastForm["requested_subject"] != "43" || lastForm["client_secret"] != "csec" {
		t.Fatalf("unexpected obo form: %+v", lastForm)
	}

	// token_exchange 缺少用户令牌时给出明确错误
	status, raw = env.request(t, http.MethodPut, "/admin/api/servers/oauth-mcp/oauth", "svc-token", map[string]any{
		"flow": "token_exchange", "tokenUrl": tokenServer.URL, "clientId": "cid",
	})
	if status != http.StatusOK {
		t.Fatalf("update oauth to token_exchange failed: %d %s", status, raw)
	}
	if resp := callWho(1, 42, ""); !resp.IsError || !strings.Contains(resp.Content, "userToken") {
		t.Fatalf("expected missing userToken error, got %+v", resp)
	}
	if status, _ := env.request(t, http.MethodDelete, "/admin/api/servers/oauth-mcp/oauth", "svc-token", nil); status != http.StatusNoContent {
		t.Fatalf("delete oauth expected 204, got %d", status)
	}
	if resp := callWho(1, 42, ""); !resp.IsError {
		t.Fatalf("after delete oauth expected upstream unauthorized error, got %+v", resp)
	}
}
