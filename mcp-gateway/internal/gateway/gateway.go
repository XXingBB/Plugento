package gateway

import (
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/config"
	"github.com/xiaou61/plugento/mcp-gateway/internal/crypto"
	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
	"github.com/xiaou61/plugento/mcp-gateway/internal/mcp"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

var (
	refPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	envPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	maxRefLen  = 64
)

type managedClient struct {
	mu       sync.Mutex
	client   mcp.Client
	lastUsed time.Time
}

// Gateway 是 MCP 网关核心：管理 MCP Server 登记，按需创建/缓存传输客户端并代理工具调用。
type Gateway struct {
	cfg       config.Config
	store     *store.Store
	box       *crypto.Box
	httpCli   *http.Client
	clientsMu sync.Mutex
	clients   map[int64]*managedClient
}

func New(cfg config.Config, st *store.Store, box *crypto.Box) (*Gateway, error) {
	transport := &http.Transport{
		MaxIdleConns:        64,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}
	g := &Gateway{
		cfg:     cfg,
		store:   st,
		box:     box,
		httpCli: &http.Client{Transport: transport},
		clients: make(map[int64]*managedClient),
	}
	if err := os.MkdirAll(cfg.ArtifactsDir, 0o755); err != nil {
		return nil, err
	}
	go g.reapIdleLoop()
	return g, nil
}

func (g *Gateway) Close() {
	g.clientsMu.Lock()
	defer g.clientsMu.Unlock()
	for id, mc := range g.clients {
		_ = mc.client.Close()
		delete(g.clients, id)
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
	for id, mc := range g.clients {
		if mc.mu.TryLock() {
			if now.Sub(mc.lastUsed) > g.cfg.IdleTimeout {
				_ = mc.client.Close()
				delete(g.clients, id)
			}
			mc.mu.Unlock()
		}
	}
}

func (g *Gateway) dropClient(id int64) {
	g.clientsMu.Lock()
	defer g.clientsMu.Unlock()
	if mc, ok := g.clients[id]; ok {
		_ = mc.client.Close()
		delete(g.clients, id)
	}
}

func (g *Gateway) clientFor(server domain.Server) (*managedClient, error) {
	g.clientsMu.Lock()
	defer g.clientsMu.Unlock()
	if mc, ok := g.clients[server.ID]; ok && !mc.client.Closed() {
		mc.lastUsed = time.Now()
		return mc, nil
	}
	if mc, ok := g.clients[server.ID]; ok {
		_ = mc.client.Close()
		delete(g.clients, server.ID)
	}
	client, err := g.newClient(server)
	if err != nil {
		return nil, err
	}
	mc := &managedClient{client: client, lastUsed: time.Now()}
	g.clients[server.ID] = mc
	return mc, nil
}

func (g *Gateway) newClient(server domain.Server) (mcp.Client, error) {
	secretHeaders, err := g.decryptMap(server.SecretHeadersEnc)
	if err != nil {
		return nil, fmt.Errorf("解密 MCP Server secretHeaders 失败：%w", err)
	}
	secretEnv, err := g.decryptMap(server.SecretEnvEnc)
	if err != nil {
		return nil, fmt.Errorf("解密 MCP Server secretEnv 失败：%w", err)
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
	return ServerView{
		ID: server.ID, Ref: server.Ref, Name: server.Name, Transport: server.Transport,
		URL: server.URL, Headers: headers, SecretHeaderKeys: secretHeaderKeys,
		Command: command, Cwd: server.Cwd, Env: env, SecretEnvKeys: secretEnvKeys,
		TimeoutSeconds: server.TimeoutSeconds, Enabled: server.Enabled,
		Tools: tools, ToolCount: len(tools), ToolsFetchedAt: server.ToolsFetchedAt,
		LastError: server.LastError, LastCheckedAt: server.LastCheckedAt,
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
	g.dropClient(updated.ID)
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
