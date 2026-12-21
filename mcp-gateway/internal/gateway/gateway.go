package gateway

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/xiaou61/plugento/mcp-gateway/internal/config"
	"github.com/xiaou61/plugento/mcp-gateway/internal/crypto"
	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
	"github.com/xiaou61/plugento/mcp-gateway/internal/hub"
	"github.com/xiaou61/plugento/mcp-gateway/internal/mcp"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

var (
	refPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	envPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	maxRefLen  = 64
)

type clientKey struct {
	serverID    int64
	workspaceID int64
}

type managedClient struct {
	mu       sync.Mutex
	client   mcp.Client
	lastUsed time.Time
}

type rateWindow struct {
	windowStart time.Time
	count       int
}

type circuitState struct {
	failures  int
	openUntil time.Time
	lastError string
}

type pubMessage struct {
	channel string
	payload []byte
}

// remoteEvent 是经 Redis Pub/Sub 转发的事件信封，Origin 用于避免发布实例重复投递。
type remoteEvent struct {
	Origin  string          `json:"origin"`
	Payload json.RawMessage `json:"payload"`
}

type controlMessage struct {
	Type     string `json:"type"`
	ServerID int64  `json:"serverId"`
	OAuth    bool   `json:"oauth"`
}

// Gateway 是 MCP 网关核心：管理 MCP Server 登记，按需创建/缓存传输客户端并代理工具调用。
// 配置 Redis 后，配置/日志/实时事件/限流/熔断/OAuth 令牌缓存/活跃调用数在实例间共享（见 store.RedisStore）。
type Gateway struct {
	cfg         config.Config
	store       store.Backend
	box         *crypto.Box
	httpCli     *http.Client
	hub         *hub.Hub
	active      atomic.Int64
	clientsMu   sync.Mutex
	clients     map[clientKey]*managedClient
	rateMu      sync.Mutex
	rates       map[int64]*rateWindow
	circuitMu   sync.Mutex
	circuits    map[int64]*circuitState
	oauthMu     sync.Mutex
	oauthTokens map[string]oauthTokenEntry
	rdb         *redis.Client
	prefix      string
	instanceID  string
	pubCh       chan pubMessage
	stopSub     context.CancelFunc
}

func New(cfg config.Config, st store.Backend, box *crypto.Box) (*Gateway, error) {
	transport := &http.Transport{
		MaxIdleConns:        64,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}
	g := &Gateway{
		cfg:         cfg,
		store:       st,
		box:         box,
		httpCli:     &http.Client{Transport: transport},
		hub:         hub.New(),
		clients:     make(map[clientKey]*managedClient),
		rates:       make(map[int64]*rateWindow),
		circuits:    make(map[int64]*circuitState),
		oauthTokens: make(map[string]oauthTokenEntry),
	}
	if err := os.MkdirAll(cfg.ArtifactsDir, 0o755); err != nil {
		return nil, err
	}
	if rs, ok := st.(*store.RedisStore); ok {
		g.rdb = rs.Client()
		g.prefix = rs.Prefix()
		g.instanceID = newID()
		g.pubCh = make(chan pubMessage, 256)
		subCtx, cancel := context.WithCancel(context.Background())
		g.stopSub = cancel
		go g.pubLoop(subCtx)
		go g.subscribeLoop(subCtx)
	}
	go g.reapIdleLoop()
	go g.healthLoop()
	return g, nil
}

func (g *Gateway) key(parts ...string) string {
	return g.prefix + strings.Join(parts, "")
}

// publish 先投递本实例订阅者，再经 Redis Pub/Sub 转发给其他实例（异步队列满时丢弃，不阻塞数据面）。
func (g *Gateway) publish(eventType string, data any) {
	payload := hub.Marshal(eventType, data)
	if payload == nil {
		return
	}
	g.hub.PublishRaw(payload)
	if g.rdb == nil {
		return
	}
	envelope, err := json.Marshal(remoteEvent{Origin: g.instanceID, Payload: payload})
	if err != nil {
		return
	}
	select {
	case g.pubCh <- pubMessage{channel: g.key("events"), payload: envelope}:
	default:
	}
}

// invalidateServer 让本实例与其他实例丢弃该 Server 的缓存客户端；oauth 为真时同时清理 OAuth 令牌缓存。
func (g *Gateway) invalidateServer(serverID int64, oauth bool) {
	g.dropClient(serverID)
	if oauth {
		g.clearOAuthCache()
	}
	if g.rdb == nil {
		return
	}
	raw, err := json.Marshal(controlMessage{Type: "server.invalidate", ServerID: serverID, OAuth: oauth})
	if err != nil {
		return
	}
	select {
	case g.pubCh <- pubMessage{channel: g.key("control"), payload: raw}:
	default:
	}
}

func (g *Gateway) pubLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-g.pubCh:
			pubCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			if err := g.rdb.Publish(pubCtx, msg.channel, msg.payload).Err(); err != nil && ctx.Err() == nil {
				log.Printf("[mcp-gateway] Redis 发布失败（%s）: %v", msg.channel, err)
			}
			cancel()
		}
	}
}

func (g *Gateway) subscribeLoop(ctx context.Context) {
	eventsChannel, controlChannel := g.key("events"), g.key("control")
	for ctx.Err() == nil {
		pubsub := g.rdb.Subscribe(ctx, eventsChannel, controlChannel)
		for msg := range pubsub.Channel() {
			g.handleRemoteMessage(msg.Channel, []byte(msg.Payload))
		}
		_ = pubsub.Close()
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (g *Gateway) handleRemoteMessage(channel string, raw []byte) {
	switch channel {
	case g.key("events"):
		var envelope remoteEvent
		if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Origin == g.instanceID {
			return
		}
		g.hub.PublishRaw(envelope.Payload)
	case g.key("control"):
		var msg controlMessage
		if err := json.Unmarshal(raw, &msg); err != nil || msg.Type != "server.invalidate" {
			return
		}
		g.dropClient(msg.ServerID)
		if msg.OAuth {
			g.clearOAuthCache()
		}
	}
}

var rateLimitScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return count
`)

// allowRate 按 Server 做固定窗口（每分钟）限流；RateLimitPerMinute<=0 表示关闭。
func (g *Gateway) allowRate(serverID int64) bool {
	if g.cfg.RateLimitPerMinute <= 0 {
		return true
	}
	if g.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		key := g.key("rate:", strconv.FormatInt(serverID, 10), ":", strconv.FormatInt(time.Now().Unix()/60, 10))
		count, err := rateLimitScript.Run(ctx, g.rdb, []string{key}, 120000).Int64()
		if err != nil {
			log.Printf("[mcp-gateway] Redis 限流计数失败，按放行处理: %v", err)
			return true
		}
		return count <= int64(g.cfg.RateLimitPerMinute)
	}
	now := time.Now()
	g.rateMu.Lock()
	defer g.rateMu.Unlock()
	window := g.rates[serverID]
	if window == nil || now.Sub(window.windowStart) >= time.Minute {
		g.rates[serverID] = &rateWindow{windowStart: now, count: 1}
		return true
	}
	if window.count >= g.cfg.RateLimitPerMinute {
		return false
	}
	window.count++
	return true
}

var circuitCheckScript = redis.NewScript(`
local t = redis.call('TIME')
local nowMs = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local openUntil = tonumber(redis.call('HGET', KEYS[1], 'openUntil') or '0')
local failures = tonumber(redis.call('HGET', KEYS[1], 'failures') or '0')
local lastError = redis.call('HGET', KEYS[1], 'lastError') or ''
if openUntil > 0 and nowMs < openUntil then
  return {1, openUntil - nowMs, lastError}
end
if openUntil > 0 then
  local threshold = tonumber(ARGV[1])
  if failures >= threshold then failures = threshold - 1 end
  redis.call('HSET', KEYS[1], 'failures', failures, 'openUntil', 0)
end
return {0, 0, ''}
`)

var circuitFailureScript = redis.NewScript(`
local t = redis.call('TIME')
local nowMs = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local threshold = tonumber(ARGV[1])
local cooldownMs = tonumber(ARGV[2])
local failures = redis.call('HINCRBY', KEYS[1], 'failures', 1)
redis.call('HSET', KEYS[1], 'lastError', ARGV[3])
local openUntil = tonumber(redis.call('HGET', KEYS[1], 'openUntil') or '0')
if failures >= threshold and openUntil <= nowMs then
  redis.call('HSET', KEYS[1], 'openUntil', nowMs + cooldownMs)
  return 1
end
return 0
`)

func (g *Gateway) circuitKey(serverID int64) string {
	return g.key("circuit:", strconv.FormatInt(serverID, 10))
}

// circuitOpen 判断熔断状态；冷却到期后进入半开（保留一次试探机会）。Redis 模式下状态由各实例共享。
func (g *Gateway) circuitOpen(serverID int64) (bool, time.Duration, string) {
	if g.cfg.CircuitFailureThreshold <= 0 {
		return false, 0, ""
	}
	if g.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		vals, err := circuitCheckScript.Run(ctx, g.rdb, []string{g.circuitKey(serverID)},
			g.cfg.CircuitFailureThreshold).Slice()
		if err != nil {
			log.Printf("[mcp-gateway] Redis 熔断查询失败，按放行处理: %v", err)
			return false, 0, ""
		}
		if len(vals) == 3 {
			if code, _ := vals[0].(int64); code == 1 {
				remainingMs, _ := vals[1].(int64)
				lastErr, _ := vals[2].(string)
				return true, time.Duration(remainingMs) * time.Millisecond, lastErr
			}
		}
		return false, 0, ""
	}
	g.circuitMu.Lock()
	defer g.circuitMu.Unlock()
	state := g.circuits[serverID]
	if state == nil || state.openUntil.IsZero() {
		return false, 0, ""
	}
	now := time.Now()
	if now.Before(state.openUntil) {
		return true, time.Until(state.openUntil), state.lastError
	}
	// 冷却结束：半开，允许一次调用探测；若再失败会立即重新打开
	state.openUntil = time.Time{}
	if state.failures >= g.cfg.CircuitFailureThreshold {
		state.failures = g.cfg.CircuitFailureThreshold - 1
	}
	return false, 0, ""
}

func (g *Gateway) recordSuccess(serverID int64) {
	if g.cfg.CircuitFailureThreshold <= 0 {
		return
	}
	if g.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := g.rdb.Del(ctx, g.circuitKey(serverID)).Err(); err != nil {
			log.Printf("[mcp-gateway] Redis 熔断状态重置失败: %v", err)
		}
		return
	}
	g.circuitMu.Lock()
	delete(g.circuits, serverID)
	g.circuitMu.Unlock()
}

func (g *Gateway) recordFailure(serverID int64, message string) {
	if g.cfg.CircuitFailureThreshold <= 0 {
		return
	}
	cooldown := g.cfg.CircuitCooldown
	if cooldown <= 0 {
		cooldown = 30 * time.Second
	}
	lastError := truncateText(message, 200)
	if g.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		opened, err := circuitFailureScript.Run(ctx, g.rdb, []string{g.circuitKey(serverID)},
			g.cfg.CircuitFailureThreshold, cooldown.Milliseconds(), lastError).Int()
		if err != nil {
			log.Printf("[mcp-gateway] Redis 熔断记录失败: %v", err)
			return
		}
		if opened == 1 {
			log.Printf("[mcp-gateway] Server %d 熔断打开 %s（连续失败达到阈值 %d，最后错误：%s）",
				serverID, cooldown, g.cfg.CircuitFailureThreshold, lastError)
		}
		return
	}
	g.circuitMu.Lock()
	defer g.circuitMu.Unlock()
	state := g.circuits[serverID]
	if state == nil {
		state = &circuitState{}
		g.circuits[serverID] = state
	}
	state.failures++
	state.lastError = lastError
	if state.failures >= g.cfg.CircuitFailureThreshold && state.openUntil.IsZero() {
		state.openUntil = time.Now().Add(cooldown)
		log.Printf("[mcp-gateway] Server %d 熔断打开 %s（连续失败 %d 次，最后错误：%s）",
			serverID, cooldown, state.failures, state.lastError)
	}
}

func (g *Gateway) circuitSnapshot(serverID int64) (bool, int) {
	if g.cfg.CircuitFailureThreshold <= 0 {
		return false, 0
	}
	if g.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		vals, err := g.rdb.HMGet(ctx, g.circuitKey(serverID), "failures", "openUntil").Result()
		if err != nil || len(vals) != 2 {
			return false, 0
		}
		failures := 0
		if text, ok := vals[0].(string); ok {
			failures, _ = strconv.Atoi(text)
		}
		openUntilMs := int64(0)
		if text, ok := vals[1].(string); ok {
			openUntilMs, _ = strconv.ParseInt(text, 10, 64)
		}
		return openUntilMs > time.Now().UnixMilli(), failures
	}
	g.circuitMu.Lock()
	defer g.circuitMu.Unlock()
	state := g.circuits[serverID]
	if state == nil {
		return false, 0
	}
	return !state.openUntil.IsZero() && time.Now().Before(state.openUntil), state.failures
}

// callStarted / callEnded / activeCount 维护活跃调用数；Redis 模式下用 ZSET 记录进行中的 callId，
// 超过全局请求超时的残留条目（实例崩溃遗留）在读取时惰性清理。
func (g *Gateway) callStarted(callID string) {
	g.active.Add(1)
	if g.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := g.rdb.ZAdd(ctx, g.key("active"), redis.Z{Score: float64(time.Now().UnixMilli()), Member: callID}).Err(); err != nil {
		log.Printf("[mcp-gateway] Redis 活跃调用计数失败: %v", err)
	}
}

func (g *Gateway) callEnded(callID string) {
	g.active.Add(-1)
	if g.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := g.rdb.ZRem(ctx, g.key("active"), callID).Err(); err != nil {
		log.Printf("[mcp-gateway] Redis 活跃调用清理失败: %v", err)
	}
}

func (g *Gateway) activeTimeout() time.Duration {
	if g.cfg.RequestTimeout > 0 {
		return g.cfg.RequestTimeout
	}
	return 120 * time.Second
}

func (g *Gateway) activeCount() int64 {
	if g.rdb == nil {
		return g.active.Load()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cutoff := time.Now().Add(-g.activeTimeout()).UnixMilli()
	pipe := g.rdb.Pipeline()
	pipe.ZRemRangeByScore(ctx, g.key("active"), "-inf", strconv.FormatInt(cutoff, 10))
	card := pipe.ZCard(ctx, g.key("active"))
	if _, err := pipe.Exec(ctx); err != nil {
		return g.active.Load()
	}
	return card.Val()
}

func (g *Gateway) healthLoop() {
	if g.cfg.HealthInterval <= 0 {
		return
	}
	ticker := time.NewTicker(g.cfg.HealthInterval)
	defer ticker.Stop()
	for range ticker.C {
		g.probeServers()
	}
}

func (g *Gateway) probeServers() {
	servers, err := g.store.ListServers()
	if err != nil {
		return
	}
	for _, server := range servers {
		if !server.Enabled {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), g.requestTimeout(server))
		_, _ = g.fetchTools(ctx, server, 0)
		cancel()
	}
}

func (g *Gateway) Close() {
	if g.stopSub != nil {
		g.stopSub()
	}
	g.clientsMu.Lock()
	defer g.clientsMu.Unlock()
	for key, mc := range g.clients {
		_ = mc.client.Close()
		delete(g.clients, key)
	}
}

func (g *Gateway) reapIdleLoop() {
	interval := time.Minute
	if g.cfg.IdleTimeout > 0 && g.cfg.IdleTimeout < interval {
		interval = g.cfg.IdleTimeout / 2
		if interval < time.Second {
			interval = time.Second
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for range ticker.C {
		g.reapIdle()
	}
}

func (g *Gateway) reapIdle() {
	if g.cfg.IdleTimeout <= 0 {
		return
	}
	now := time.Now()
	g.clientsMu.Lock()
	defer g.clientsMu.Unlock()
	for key, mc := range g.clients {
		if mc.mu.TryLock() {
			if now.Sub(mc.lastUsed) > g.cfg.IdleTimeout {
				_ = mc.client.Close()
				delete(g.clients, key)
			}
			mc.mu.Unlock()
		}
	}
}

func (g *Gateway) dropClient(serverID int64) {
	g.clientsMu.Lock()
	defer g.clientsMu.Unlock()
	for key, mc := range g.clients {
		if key.serverID == serverID {
			_ = mc.client.Close()
			delete(g.clients, key)
		}
	}
}

// clientFor 按 (server, workspace) 复用客户端：存在工作区凭据覆盖时使用独立客户端，否则共用 Server 级默认客户端。
func (g *Gateway) clientFor(server domain.Server, workspaceID int64) (*managedClient, error) {
	effectiveWorkspace := int64(0)
	var workspaceCreds store.WorkspaceCredentials
	if workspaceID > 0 {
		creds, err := g.store.GetWorkspaceCredentials(server.ID, workspaceID)
		if err != nil {
			return nil, err
		}
		if creds.Found {
			effectiveWorkspace = workspaceID
			workspaceCreds = creds
		}
	}
	key := clientKey{serverID: server.ID, workspaceID: effectiveWorkspace}
	g.clientsMu.Lock()
	defer g.clientsMu.Unlock()
	if mc, ok := g.clients[key]; ok && !mc.client.Closed() {
		mc.lastUsed = time.Now()
		return mc, nil
	}
	if mc, ok := g.clients[key]; ok {
		_ = mc.client.Close()
		delete(g.clients, key)
	}
	client, err := g.newClient(server, workspaceCreds)
	if err != nil {
		return nil, err
	}
	mc := &managedClient{client: client, lastUsed: time.Now()}
	g.clients[key] = mc
	return mc, nil
}

func (g *Gateway) newClient(server domain.Server, workspaceCreds store.WorkspaceCredentials) (mcp.Client, error) {
	secretHeaders, err := g.decryptMap(server.SecretHeadersEnc)
	if err != nil {
		return nil, fmt.Errorf("解密 MCP Server secretHeaders 失败：%w", err)
	}
	secretEnv, err := g.decryptMap(server.SecretEnvEnc)
	if err != nil {
		return nil, fmt.Errorf("解密 MCP Server secretEnv 失败：%w", err)
	}
	if workspaceCreds.Found {
		overrideHeaders, err := g.decryptMap(workspaceCreds.SecretHeadersEnc)
		if err != nil {
			return nil, fmt.Errorf("解密工作区 secretHeaders 失败：%w", err)
		}
		overrideEnv, err := g.decryptMap(workspaceCreds.SecretEnvEnc)
		if err != nil {
			return nil, fmt.Errorf("解密工作区 secretEnv 失败：%w", err)
		}
		for key, value := range overrideHeaders {
			secretHeaders[key] = value
		}
		for key, value := range overrideEnv {
			secretEnv[key] = value
		}
	}
	switch server.Transport {
	case domain.TransportHTTP:
		headers := make(map[string]string, len(server.Headers)+len(secretHeaders))
		for key, value := range server.Headers {
			headers[key] = value
		}
		for key, value := range secretHeaders {
			headers[key] = value
		}
		oauthCfg, secretEnc, hasOAuth, err := g.store.GetOAuth(server.ID)
		if err != nil {
			return nil, fmt.Errorf("读取 OAuth 配置失败：%w", err)
		}
		if hasOAuth {
			provider := func(ctx context.Context) (map[string]string, error) {
				user := mcp.UserContextFrom(ctx)
				token, err := g.oauthToken(ctx, server.ID, oauthCfg, secretEnc, user.UserID, user.UserToken)
				if err != nil {
					return nil, err
				}
				return map[string]string{"Authorization": "Bearer " + token}, nil
			}
			return mcp.NewHTTPClientWithProvider(server.URL, headers, g.httpCli, provider), nil
		}
		return mcp.NewHTTPClient(server.URL, headers, g.httpCli), nil
	case domain.TransportStdio:
		artifactDir := g.serverArtifactDir(server.ID)
		if err := os.MkdirAll(artifactDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建 stdio 产物目录失败：%w", err)
		}
		env := buildStdioEnv(server.Env, secretEnv, artifactDir)
		cwd := g.resolveCwd(server.Cwd)
		return mcp.NewStdioClient(append([]string{}, server.Command...), cwd, env), nil
	default:
		return nil, fmt.Errorf("不支持的 MCP 传输类型：%s", server.Transport)
	}
}

func (g *Gateway) serverArtifactDir(serverID int64) string {
	return filepath.Join(g.cfg.ArtifactsDir, fmt.Sprintf("server-%d", serverID))
}

func (g *Gateway) resolveCwd(cwd string) string {
	cwd = strings.TrimSpace(cwd)
	if cwd == "" {
		return g.cfg.DataDir
	}
	if filepath.IsAbs(cwd) {
		return filepath.Clean(cwd)
	}
	return filepath.Clean(filepath.Join(g.cfg.DataDir, cwd))
}

var baseEnvKeys = map[string]bool{
	"PATH": true, "HOME": true, "LANG": true, "LC_ALL": true, "TZ": true,
	"TEMP": true, "TMP": true, "TMPDIR": true, "SYSTEMROOT": true, "SYSTEMDRIVE": true,
	"USERPROFILE": true, "COMSPEC": true, "WINDIR": true,
}

func buildStdioEnv(declared, secrets map[string]string, artifactDir string) []string {
	merged := map[string]string{}
	for _, kv := range os.Environ() {
		key, value, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if baseEnvKeys[strings.ToUpper(key)] {
			merged[key] = value
		}
	}
	for key, value := range declared {
		merged[key] = value
	}
	for key, value := range secrets {
		merged[key] = value
	}
	merged["PLUGENTO_ARTIFACT_DIR"] = artifactDir
	keys := make([]string, 0, len(merged))
	for key := range merged {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		env = append(env, key+"="+merged[key])
	}
	return env
}

func (g *Gateway) encryptMap(values map[string]string) (string, error) {
	if len(values) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return g.box.Encrypt(string(raw))
}

func (g *Gateway) decryptMap(cipherText string) (map[string]string, error) {
	out := map[string]string{}
	if strings.TrimSpace(cipherText) == "" {
		return out, nil
	}
	plain, err := g.box.Decrypt(cipherText)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(plain), &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]string{}
	}
	return out, nil
}

type ServerView struct {
	ID               int64             `json:"id"`
	Ref              string            `json:"ref"`
	Name             string            `json:"name"`
	Transport        string            `json:"transport"`
	URL              string            `json:"url"`
	Headers          map[string]string `json:"headers"`
	SecretHeaderKeys []string          `json:"secretHeaderKeys"`
	Command          []string          `json:"command"`
	Cwd              string            `json:"cwd"`
	Env              map[string]string `json:"env"`
	SecretEnvKeys    []string          `json:"secretEnvKeys"`
	TimeoutSeconds   int               `json:"timeoutSeconds"`
	Enabled          bool              `json:"enabled"`
	Tools            []domain.Tool     `json:"tools"`
	ToolCount        int               `json:"toolCount"`
	ToolsFetchedAt   *time.Time        `json:"toolsFetchedAt"`
	LastError        string            `json:"lastError"`
	LastCheckedAt    *time.Time        `json:"lastCheckedAt"`
	CircuitOpen      bool              `json:"circuitOpen"`
	CircuitFailures  int               `json:"circuitFailures"`
	OAuthConfigured  bool              `json:"oauthConfigured"`
	OAuthFlow        string            `json:"oauthFlow,omitempty"`
	CreatedAt        time.Time         `json:"createdAt"`
	UpdatedAt        time.Time         `json:"updatedAt"`
}

func (g *Gateway) viewOf(server domain.Server) ServerView {
	headers := server.Headers
	if headers == nil {
		headers = map[string]string{}
	}
	env := server.Env
	if env == nil {
		env = map[string]string{}
	}
	command := server.Command
	if command == nil {
		command = []string{}
	}
	tools := server.Tools
	if tools == nil {
		tools = []domain.Tool{}
	}
	secretHeaderKeys := make([]string, 0)
	if values, err := g.decryptMap(server.SecretHeadersEnc); err == nil {
		for key := range values {
			secretHeaderKeys = append(secretHeaderKeys, key)
		}
		sort.Strings(secretHeaderKeys)
	}
	secretEnvKeys := make([]string, 0)
	if values, err := g.decryptMap(server.SecretEnvEnc); err == nil {
		for key := range values {
			secretEnvKeys = append(secretEnvKeys, key)
		}
		sort.Strings(secretEnvKeys)
	}
	circuitOpen, circuitFailures := g.circuitSnapshot(server.ID)
	oauthFlow := ""
	if oauthCfg, _, found, err := g.store.GetOAuth(server.ID); err == nil && found {
		oauthFlow = oauthCfg.Flow
	}
	return ServerView{
		ID: server.ID, Ref: server.Ref, Name: server.Name, Transport: server.Transport,
		URL: server.URL, Headers: headers, SecretHeaderKeys: secretHeaderKeys,
		Command: command, Cwd: server.Cwd, Env: env, SecretEnvKeys: secretEnvKeys,
		TimeoutSeconds: server.TimeoutSeconds, Enabled: server.Enabled,
		Tools: tools, ToolCount: len(tools), ToolsFetchedAt: server.ToolsFetchedAt,
		LastError: server.LastError, LastCheckedAt: server.LastCheckedAt,
		CircuitOpen: circuitOpen, CircuitFailures: circuitFailures,
		OAuthConfigured: oauthFlow != "", OAuthFlow: oauthFlow,
		CreatedAt: server.CreatedAt, UpdatedAt: server.UpdatedAt,
	}
}

func validateServerInput(input *domain.ServerInput, creating bool, ref string) error {
	if creating {
		ref = strings.TrimSpace(input.Ref)
	}
	if ref == "" || len(ref) > maxRefLen || !refPattern.MatchString(ref) {
		return fmt.Errorf("serverRef 不合法：需为小写字母、数字、连字符组成（1~%d 字符）", maxRefLen)
	}
	transport := strings.ToLower(strings.TrimSpace(input.Transport))
	if transport != domain.TransportHTTP && transport != domain.TransportStdio {
		return fmt.Errorf("transport 只支持 http 或 stdio")
	}
	if creating && strings.TrimSpace(input.Name) == "" {
		return fmt.Errorf("名称不能为空")
	}
	if input.TimeoutSeconds != nil && (*input.TimeoutSeconds < 1 || *input.TimeoutSeconds > 3600) {
		return fmt.Errorf("timeoutSeconds 需在 1~3600 之间")
	}
	if transport == domain.TransportHTTP {
		url := strings.TrimSpace(input.URL)
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			return fmt.Errorf("HTTP 传输需要合法的 http(s) URL")
		}
		if err := validateMapKeys(input.Headers, "headers"); err != nil {
			return err
		}
		if err := validateMapKeys(input.SecretHeaders, "secretHeaders"); err != nil {
			return err
		}
	} else {
		if len(input.Command) == 0 || strings.TrimSpace(input.Command[0]) == "" {
			return fmt.Errorf("stdio 传输需要配置启动命令 command")
		}
		if err := validateMapKeys(input.Env, "env"); err != nil {
			return err
		}
		if err := validateMapKeys(input.SecretEnv, "secretEnv"); err != nil {
			return err
		}
	}
	return nil
}

func validateMapKeys(values map[string]string, field string) error {
	for key := range values {
		if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") {
			return fmt.Errorf("%s 存在非法 key", field)
		}
	}
	return nil
}

func (g *Gateway) createServer(input domain.ServerInput) (domain.Server, error) {
	if err := validateServerInput(&input, true, ""); err != nil {
		return domain.Server{}, err
	}
	transport := strings.ToLower(strings.TrimSpace(input.Transport))
	timeout := 60
	if input.TimeoutSeconds != nil {
		timeout = *input.TimeoutSeconds
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	secretHeadersEnc, err := g.encryptMap(input.SecretHeaders)
	if err != nil {
		return domain.Server{}, err
	}
	secretEnvEnc, err := g.encryptMap(input.SecretEnv)
	if err != nil {
		return domain.Server{}, err
	}
	server := domain.Server{
		Ref:              strings.TrimSpace(input.Ref),
		Name:             strings.TrimSpace(input.Name),
		Transport:        transport,
		URL:              strings.TrimSpace(input.URL),
		Headers:          nonNilMap(input.Headers),
		SecretHeadersEnc: secretHeadersEnc,
		Env:              nonNilMap(input.Env),
		SecretEnvEnc:     secretEnvEnc,
		Command:          nonNilStrings(input.Command),
		Cwd:              strings.TrimSpace(input.Cwd),
		TimeoutSeconds:   timeout,
		Enabled:          enabled,
	}
	if transport == domain.TransportStdio {
		server.URL = ""
		server.Headers = map[string]string{}
		server.SecretHeadersEnc = ""
	} else {
		server.Command = []string{}
		server.Cwd = ""
		server.Env = map[string]string{}
		server.SecretEnvEnc = ""
	}
	return g.store.CreateServer(server)
}

func (g *Gateway) updateServer(ref string, input domain.ServerInput) (domain.Server, error) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		return domain.Server{}, err
	}
	if strings.TrimSpace(input.Transport) != "" {
		merged := domain.ServerInput{Transport: input.Transport, URL: input.URL, Headers: input.Headers,
			SecretHeaders: input.SecretHeaders, Command: input.Command, Env: input.Env, SecretEnv: input.SecretEnv,
			TimeoutSeconds: input.TimeoutSeconds}
		if err := validateServerInput(&merged, false, ref); err != nil {
			return domain.Server{}, err
		}
		transport := strings.ToLower(strings.TrimSpace(input.Transport))
		if transport != server.Transport {
			server.Transport = transport
			if transport == domain.TransportHTTP {
				server.Command = []string{}
				server.Cwd = ""
				server.Env = map[string]string{}
				server.SecretEnvEnc = ""
			} else {
				server.URL = ""
				server.Headers = map[string]string{}
				server.SecretHeadersEnc = ""
			}
		}
	}
	if name := strings.TrimSpace(input.Name); name != "" {
		server.Name = name
	}
	if url := strings.TrimSpace(input.URL); url != "" {
		server.URL = url
	}
	if input.Headers != nil {
		server.Headers = nonNilMap(input.Headers)
	}
	if input.SecretHeaders != nil {
		enc, err := g.encryptMap(input.SecretHeaders)
		if err != nil {
			return domain.Server{}, err
		}
		server.SecretHeadersEnc = enc
	}
	if input.Command != nil {
		server.Command = nonNilStrings(input.Command)
	}
	if cwd := strings.TrimSpace(input.Cwd); cwd != "" {
		server.Cwd = cwd
	}
	if input.Env != nil {
		server.Env = nonNilMap(input.Env)
	}
	if input.SecretEnv != nil {
		enc, err := g.encryptMap(input.SecretEnv)
		if err != nil {
			return domain.Server{}, err
		}
		server.SecretEnvEnc = enc
	}
	if input.TimeoutSeconds != nil {
		server.TimeoutSeconds = *input.TimeoutSeconds
	}
	if input.Enabled != nil {
		server.Enabled = *input.Enabled
	}
	if err := validateServerInput(&domain.ServerInput{
		Ref: ref, Name: server.Name, Transport: server.Transport, URL: server.URL,
		Headers: server.Headers, Command: server.Command, Env: server.Env,
		TimeoutSeconds: &server.TimeoutSeconds,
	}, false, ref); err != nil {
		return domain.Server{}, err
	}
	if server.Transport == domain.TransportStdio {
		server.URL = ""
	} else {
		server.Command = []string{}
		server.Cwd = ""
	}
	updated, err := g.store.UpdateServer(server)
	if err != nil {
		return domain.Server{}, err
	}
	g.invalidateServer(updated.ID, false)
	return updated, nil
}

func nonNilMap(values map[string]string) map[string]string {
	if values == nil {
		return map[string]string{}
	}
	return values
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("/v1/mcp/", g.withToken(g.handleData))
	mux.HandleFunc("/admin/api/", g.withToken(g.handleAdmin))
	return mux
}

func (g *Gateway) withToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.cfg.Token != "" {
			header := r.Header.Get("Authorization")
			token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			if !strings.HasPrefix(header, "Bearer ") ||
				subtle.ConstantTimeCompare([]byte(token), []byte(g.cfg.Token)) != 1 {
				writeError(w, http.StatusUnauthorized, "未授权")
				return
			}
		}
		next(w, r)
	}
}

func (g *Gateway) requestTimeout(server domain.Server) time.Duration {
	timeout := 60
	if server.TimeoutSeconds > 0 {
		timeout = server.TimeoutSeconds
	}
	value := time.Duration(timeout) * time.Second
	if g.cfg.RequestTimeout > 0 && value > g.cfg.RequestTimeout {
		value = g.cfg.RequestTimeout
	}
	return value
}
