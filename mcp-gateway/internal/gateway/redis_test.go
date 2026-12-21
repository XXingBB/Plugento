package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/xiaou61/plugento/mcp-gateway/internal/config"
	"github.com/xiaou61/plugento/mcp-gateway/internal/crypto"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

var (
	redisOnce         sync.Once
	testRedisURLValue string
	testRedisErr      error
	testRedisCmd      *exec.Cmd
	testRedisDir      string
)

func findRedisServer() string {
	// Windows 上 scoop 的 shims/redis-server.exe 在 Go 里启动会失败，优先找真实安装目录。
	if home, err := os.UserHomeDir(); err == nil {
		matches, _ := filepath.Glob(filepath.Join(home, "scoop", "apps", "redis", "*", "redis-server.exe"))
		if len(matches) > 0 {
			sort.Strings(matches)
			return matches[len(matches)-1]
		}
	}
	if path, err := exec.LookPath("redis-server"); err == nil {
		lower := strings.ToLower(filepath.ToSlash(path))
		if !strings.HasSuffix(lower, ".shim") && !strings.Contains(lower, "/shims/") {
			return path
		}
	}
	return ""
}

// redisURLForTest 优先读 MCP_GATEWAY_TEST_REDIS_URL；否则尝试拉起本机 redis-server（临时端口、不落盘）。
func redisURLForTest(t *testing.T) string {
	t.Helper()
	redisOnce.Do(func() {
		if url := strings.TrimSpace(os.Getenv("MCP_GATEWAY_TEST_REDIS_URL")); url != "" {
			testRedisURLValue = url
			return
		}
		if testing.Short() {
			testRedisErr = fmt.Errorf("short 模式跳过")
			return
		}
		bin := findRedisServer()
		if bin == "" {
			testRedisErr = fmt.Errorf("未找到 redis-server")
			return
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			testRedisErr = err
			return
		}
		port := ln.Addr().(*net.TCPAddr).Port
		_ = ln.Close()
		dir, err := os.MkdirTemp("", "mgw-redis-*")
		if err != nil {
			testRedisErr = err
			return
		}
		testRedisDir = dir
		cmd := exec.Command(bin, "--port", fmt.Sprint(port), "--bind", "127.0.0.1",
			"--save", "", "--appendonly", "no", "--dir", dir)
		if err := cmd.Start(); err != nil {
			testRedisErr = err
			return
		}
		testRedisCmd = cmd
		client := redis.NewClient(&redis.Options{Addr: fmt.Sprintf("127.0.0.1:%d", port)})
		defer client.Close()
		ready := false
		for i := 0; i < 50; i++ {
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			err := client.Ping(ctx).Err()
			cancel()
			if err == nil {
				ready = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !ready {
			testRedisErr = fmt.Errorf("redis-server 未就绪")
			return
		}
		testRedisURLValue = fmt.Sprintf("redis://127.0.0.1:%d/0", port)
	})
	if testRedisURLValue == "" {
		t.Skipf("没有可用 Redis（设置 MCP_GATEWAY_TEST_REDIS_URL 或安装 redis-server）：%v", testRedisErr)
	}
	return testRedisURLValue
}

func stopTestRedis() {
	if testRedisCmd != nil && testRedisCmd.Process != nil {
		_ = testRedisCmd.Process.Kill()
		_, _ = testRedisCmd.Process.Wait()
		testRedisCmd = nil
	}
	if testRedisDir != "" {
		_ = os.RemoveAll(testRedisDir)
		testRedisDir = ""
	}
}

func testRedisPrefix(t *testing.T) string {
	t.Helper()
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	return "mgwtest:" + name + ":" + newID()[:8] + ":"
}

func newRedisTestGateway(t *testing.T, redisURL, prefix string, mutate func(*config.Config)) *testEnv {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{
		Addr:           "127.0.0.1:0",
		DataDir:        dir,
		DBPath:         filepath.Join(dir, "mcp-gateway.db"),
		ArtifactsDir:   filepath.Join(dir, "artifacts"),
		SecretKey:      "test-secret-key",
		Token:          "svc-token",
		CallbackToken:  "svc-token",
		MaxArtifactMB:  5,
		IdleTimeout:    0,
		RequestTimeout: 30 * time.Second,
		RedisURL:       redisURL,
		RedisPrefix:    prefix,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	st, err := store.OpenRedis(redisURL, prefix)
	if err != nil {
		t.Fatalf("open redis store: %v", err)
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

func waitRedisSubscribers(t *testing.T, gw *Gateway, want int64) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		counts, err := gw.rdb.PubSubNumSub(ctx, gw.key("events"), gw.key("control")).Result()
		cancel()
		if err == nil && counts[gw.key("events")] >= want && counts[gw.key("control")] >= want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("等待 Redis 订阅就绪超时（期望每个频道至少 %d 个订阅者）", want)
}

func waitUntil(t *testing.T, timeout time.Duration, check func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if check() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待超时：%s", message)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func TestRedisSharedStateAcrossInstances(t *testing.T) {
	redisURL := redisURLForTest(t)
	prefix := testRedisPrefix(t)
	noGovernance := func(cfg *config.Config) {
		cfg.RateLimitPerMinute = 0
		cfg.CircuitFailureThreshold = 0
		cfg.HealthInterval = 0
	}
	envA := newRedisTestGateway(t, redisURL, prefix, noGovernance)
	envB := newRedisTestGateway(t, redisURL, prefix, noGovernance)
	waitRedisSubscribers(t, envA.gw, 2)

	// 配置共享：A 创建，B 可见；重复 ref 冲突
	if status, raw := envA.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create on A failed: %d %s", status, raw)
	}
	status, raw := envB.request(t, http.MethodGet, "/admin/api/servers", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"total":1`) || !strings.Contains(string(raw), `"ref":"fake"`) {
		t.Fatalf("server created on A should be visible on B: %d %s", status, raw)
	}
	if status, _ := envB.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusConflict {
		t.Fatalf("duplicate ref on B expected 409, got %d", status)
	}
	status, raw = envB.request(t, http.MethodPost, "/admin/api/servers/fake/refresh", "svc-token", map[string]any{})
	if status != http.StatusOK || !strings.Contains(string(raw), `"toolCount":3`) {
		t.Fatalf("refresh on B failed: %d %s", status, raw)
	}
	_, raw = envA.request(t, http.MethodGet, "/admin/api/servers/fake", "svc-token", nil)
	if !strings.Contains(string(raw), `"toolCount":3`) {
		t.Fatalf("tools cached by B should be visible on A: %s", raw)
	}

	// 实时事件跨实例：A 调用，B 的订阅者收到
	chB, cancelB := envB.gw.hub.Subscribe()
	defer cancelB()
	status, raw = envA.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "runId": "run-1", "sessionId": "20", "toolCallId": "call-1",
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hi"},
	})
	if status != http.StatusOK {
		t.Fatalf("call on A failed: %d %s", status, raw)
	}
	events := readEventUntil(t, chB, "call.completed")
	if len(events) < 2 || events[0].Type != "call.started" || events[len(events)-1].Type != "call.completed" {
		t.Fatalf("B should receive call events from A: %+v", events)
	}
	if events[0].Data["serverRef"] != "fake" || events[len(events)-1].Data["runId"] != "run-1" {
		t.Fatalf("unexpected remote event payload: %+v", events)
	}

	// 调用日志共享 + 过滤 + 详情
	status, raw = envB.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"workspaceId": 1, "runId": "run-2", "serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "yo"},
	})
	if status != http.StatusOK {
		t.Fatalf("call on B failed: %d %s", status, raw)
	}
	status, raw = envA.request(t, http.MethodGet, "/admin/api/calls?page=1&size=20", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"total":2`) {
		t.Fatalf("calls from A and B should be listed on A: %d %s", status, raw)
	}
	var callsPayload struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &callsPayload)
	if len(callsPayload.Items) != 2 {
		t.Fatalf("expected 2 call items, got %s", raw)
	}
	status, raw = envA.request(t, http.MethodGet, "/admin/api/calls?runId=run-2&toolCallId=", "svc-token", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), `"total":1`) || !strings.Contains(string(raw), "run-2") {
		t.Fatalf("runId filter on A failed: %d %s", status, raw)
	}
	if status, raw := envA.request(t, http.MethodGet, "/admin/api/calls/"+callsPayload.Items[0].ID, "svc-token", nil); status != http.StatusOK || !strings.Contains(string(raw), `"id"`) {
		t.Fatalf("call detail on A failed: %d %s", status, raw)
	}
	_, raw = envB.request(t, http.MethodGet, "/admin/api/overview", "svc-token", nil)
	if !strings.Contains(string(raw), `"calls":2`) {
		t.Fatalf("overview calls count should be shared: %s", raw)
	}

	// PATCH 在 A 生效并在 B 可见（客户端缓存失效由控制消息广播）
	status, raw = envA.request(t, http.MethodPatch, "/admin/api/servers/fake", "svc-token", map[string]any{"enabled": false})
	if status != http.StatusOK {
		t.Fatalf("patch failed: %d %s", status, raw)
	}
	status, raw = envB.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
		"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "x"},
	})
	var resp callResponse
	_ = json.Unmarshal(raw, &resp)
	if status != http.StatusOK || !resp.IsError || !strings.Contains(resp.Content, "已停用") {
		t.Fatalf("disabled state should be shared to B: %d %s", status, raw)
	}

	// 活跃调用数共享，实例崩溃遗留的旧条目在读时清理
	envA.gw.callStarted("probe-call")
	_, raw = envB.request(t, http.MethodGet, "/admin/api/overview", "svc-token", nil)
	if !strings.Contains(string(raw), `"activeCalls":1`) {
		t.Fatalf("activeCalls should be shared: %s", raw)
	}
	envA.gw.callEnded("probe-call")
	_, raw = envB.request(t, http.MethodGet, "/admin/api/overview", "svc-token", nil)
	if !strings.Contains(string(raw), `"activeCalls":0`) {
		t.Fatalf("activeCalls should drop after call end: %s", raw)
	}
}

func TestRedisSharedRateLimitAndCircuitBreaker(t *testing.T) {
	redisURL := redisURLForTest(t)
	if time.Now().Second() >= 58 {
		time.Sleep(time.Second)
	}

	ratePrefix := testRedisPrefix(t)
	rateCfg := func(cfg *config.Config) {
		cfg.RateLimitPerMinute = 1
		cfg.CircuitFailureThreshold = 0
		cfg.HealthInterval = 0
	}
	envA := newRedisTestGateway(t, redisURL, ratePrefix, rateCfg)
	envB := newRedisTestGateway(t, redisURL, ratePrefix, rateCfg)
	waitRedisSubscribers(t, envA.gw, 2)
	if status, raw := envA.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	callBody := map[string]any{"serverRef": "fake", "tool": "echo", "arguments": map[string]any{"text": "hi"}}
	if status, raw := envA.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", callBody); status != http.StatusOK {
		t.Fatalf("first call on A should pass: %d %s", status, raw)
	}
	status, raw := envB.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", callBody)
	if status != http.StatusTooManyRequests || !strings.Contains(string(raw), "限流") {
		t.Fatalf("second call on B should hit shared rate limit, got %d %s", status, raw)
	}

	circuitPrefix := testRedisPrefix(t)
	circuitCfg := func(cfg *config.Config) {
		cfg.RateLimitPerMinute = 0
		cfg.CircuitFailureThreshold = 2
		cfg.CircuitCooldown = 80 * time.Millisecond
		cfg.HealthInterval = 0
	}
	envC := newRedisTestGateway(t, redisURL, circuitPrefix, circuitCfg)
	envD := newRedisTestGateway(t, redisURL, circuitPrefix, circuitCfg)
	waitRedisSubscribers(t, envC.gw, 2)
	if status, raw := envC.request(t, http.MethodPost, "/admin/api/servers", "svc-token", fakeStdioInput("fake")); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	for i, env := range []*testEnv{envC, envD} {
		status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
			"serverRef": "fake", "tool": "not-exist",
		})
		var resp callResponse
		_ = json.Unmarshal(raw, &resp)
		if status != http.StatusOK || !resp.IsError {
			t.Fatalf("upstream failure #%d unexpected: %d %s", i, status, raw)
		}
	}
	status, raw = envC.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", callBody)
	if status != http.StatusServiceUnavailable || !strings.Contains(string(raw), "熔断") {
		t.Fatalf("circuit opened by failures on C+D should block C: %d %s", status, raw)
	}
	_, raw = envD.request(t, http.MethodGet, "/admin/api/servers/fake", "svc-token", nil)
	if !strings.Contains(string(raw), `"circuitOpen":true`) {
		t.Fatalf("circuit state should be visible on D: %s", raw)
	}
	time.Sleep(120 * time.Millisecond)
	if status, raw := envD.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", callBody); status != http.StatusOK || strings.Contains(string(raw), "熔断") {
		t.Fatalf("half-open trial on D should pass: %d %s", status, raw)
	}
	_, raw = envC.request(t, http.MethodGet, "/admin/api/servers/fake", "svc-token", nil)
	if !strings.Contains(string(raw), `"circuitOpen":false`) {
		t.Fatalf("circuit should close across instances after success: %s", raw)
	}
}

func TestRedisSharedCredentialsOAuthAndInvalidation(t *testing.T) {
	redisURL := redisURLForTest(t)
	prefix := testRedisPrefix(t)
	noGovernance := func(cfg *config.Config) {
		cfg.RateLimitPerMinute = 0
		cfg.CircuitFailureThreshold = 0
		cfg.HealthInterval = 0
	}
	envA := newRedisTestGateway(t, redisURL, prefix, noGovernance)
	envB := newRedisTestGateway(t, redisURL, prefix, noGovernance)
	waitRedisSubscribers(t, envA.gw, 2)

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
		token := "tok-cc"
		if subject := r.PostForm.Get("requested_subject"); subject != "" {
			token = "tok-obo-" + subject
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": token, "expires_in": 3600, "token_type": "Bearer"})
	}))
	defer tokenServer.Close()

	if status, raw := envA.request(t, http.MethodPost, "/admin/api/servers", "svc-token", map[string]any{
		"ref": "remote", "name": "远程 MCP", "transport": "http", "url": mcpServer.URL,
		"secretHeaders": map[string]string{"Authorization": "Bearer default"},
	}); status != http.StatusOK {
		t.Fatalf("create failed: %d %s", status, raw)
	}
	callContent := func(env *testEnv, workspaceID, userID int64, serverRef string) (int, callResponse) {
		status, raw := env.request(t, http.MethodPost, "/v1/mcp/tools/call", "svc-token", map[string]any{
			"workspaceId": workspaceID, "userId": userID, "serverRef": serverRef,
			"tool": "whoami", "arguments": map[string]any{},
		})
		var resp callResponse
		_ = json.Unmarshal(raw, &resp)
		return status, resp
	}
	if status, resp := callContent(envB, 1, 0, "remote"); status != http.StatusOK || resp.IsError || resp.Content != "auth=Bearer default" {
		t.Fatalf("B should use shared server credentials: %d %+v", status, resp)
	}
	if status, raw := envA.request(t, http.MethodPut, "/admin/api/servers/remote/credentials", "svc-token", map[string]any{
		"workspaceId": 5, "secretHeaders": map[string]string{"Authorization": "Bearer ws5"},
	}); status != http.StatusOK {
		t.Fatalf("save workspace credentials failed: %d %s", status, raw)
	}
	if status, resp := callContent(envB, 5, 0, "remote"); status != http.StatusOK || resp.IsError || resp.Content != "auth=Bearer ws5" {
		t.Fatalf("B should use workspace override saved on A: %d %+v", status, resp)
	}
	// B 已缓存 workspace=5 的客户端；A 更新凭据后应通过 Redis 控制消息让 B 丢弃旧客户端
	if status, raw := envA.request(t, http.MethodPut, "/admin/api/servers/remote/credentials", "svc-token", map[string]any{
		"workspaceId": 5, "secretHeaders": map[string]string{"Authorization": "Bearer ws5-new"},
	}); status != http.StatusOK {
		t.Fatalf("update workspace credentials failed: %d %s", status, raw)
	}
	waitUntil(t, 3*time.Second, func() bool {
		_, resp := callContent(envB, 5, 0, "remote")
		return resp.Content == "auth=Bearer ws5-new"
	}, "B 应通过控制消息失效客户端并使用新工作区凭据")

	// OAuth 共享：B 调用产生的令牌缓存可被 A 复用（令牌端点只请求一次）
	if status, raw := envA.request(t, http.MethodPost, "/admin/api/servers", "svc-token", map[string]any{
		"ref": "oauth-mcp", "name": "OAuth MCP", "transport": "http", "url": mcpServer.URL,
	}); status != http.StatusOK {
		t.Fatalf("create oauth server failed: %d %s", status, raw)
	}
	if status, raw := envA.request(t, http.MethodPut, "/admin/api/servers/oauth-mcp/oauth", "svc-token", map[string]any{
		"flow": "client_credentials", "tokenUrl": tokenServer.URL, "clientId": "cid", "clientSecret": "csec",
	}); status != http.StatusOK {
		t.Fatalf("save oauth failed: %d %s", status, raw)
	}
	waitUntil(t, 3*time.Second, func() bool {
		status, resp := callContent(envB, 1, 0, "oauth-mcp")
		return status == http.StatusOK && resp.Content == "auth=Bearer tok-cc"
	}, "B 应读取共享 OAuth 配置并换取令牌")
	if status, resp := callContent(envA, 1, 0, "oauth-mcp"); status != http.StatusOK || resp.Content != "auth=Bearer tok-cc" {
		t.Fatalf("A should reuse Redis token cache: %d %+v", status, resp)
	}
	mu.Lock()
	ccCount := len(tokenForms)
	mu.Unlock()
	if ccCount != 1 {
		t.Fatalf("expected shared token cache hit (1 token request), got %d", ccCount)
	}
	// A 更新 OAuth 配置 → B 应失效旧客户端与令牌缓存
	if status, raw := envA.request(t, http.MethodPut, "/admin/api/servers/oauth-mcp/oauth", "svc-token", map[string]any{
		"flow": "obo", "tokenUrl": tokenServer.URL, "clientId": "cid", "userIdParam": "requested_subject",
	}); status != http.StatusOK {
		t.Fatalf("update oauth failed: %d %s", status, raw)
	}
	waitUntil(t, 3*time.Second, func() bool {
		status, resp := callContent(envB, 1, 42, "oauth-mcp")
		return status == http.StatusOK && resp.Content == "auth=Bearer tok-obo-42"
	}, "B 应通过控制消息失效 OAuth 客户端并换取 OBO 令牌")
	mu.Lock()
	oboCount := len(tokenForms)
	lastForm := tokenForms[len(tokenForms)-1]
	mu.Unlock()
	if oboCount != 2 || lastForm["client_secret"] != "csec" || lastForm["requested_subject"] != "42" {
		t.Fatalf("unexpected token forms after update: count=%d last=%+v", oboCount, lastForm)
	}
	if status, _ := envA.request(t, http.MethodDelete, "/admin/api/servers/oauth-mcp/oauth", "svc-token", nil); status != http.StatusNoContent {
		t.Fatalf("delete oauth expected 204, got %d", status)
	}
	waitUntil(t, 3*time.Second, func() bool {
		status, resp := callContent(envB, 1, 42, "oauth-mcp")
		return status == http.StatusOK && resp.IsError
	}, "删除 OAuth 配置后 B 应回退为无 OAuth 请求头并失败")
}
