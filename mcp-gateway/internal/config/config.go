package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr           string
	DataDir        string
	DBPath         string
	ArtifactsDir   string
	SecretKey      string
	Token          string
	CallbackURL    string
	CallbackToken  string
	MaxArtifactMB  int
	IdleTimeout    time.Duration
	RequestTimeout time.Duration
}

func Load() Config {
	// shortcut: 未配置 secret 时用开发默认密钥并告警，生产必须显式设置 PLUGENTO_MCP_GATEWAY_SECRET_KEY。
	secret := strings.TrimSpace(os.Getenv("PLUGENTO_MCP_GATEWAY_SECRET_KEY"))
	if secret == "" {
		secret = "plugento-mcp-gateway-dev-secret-change-me"
	}
	dataDir := strings.TrimSpace(os.Getenv("PLUGENTO_MCP_GATEWAY_DATA_DIR"))
	if dataDir == "" {
		dataDir = "./data"
	}
	addr := strings.TrimSpace(os.Getenv("PLUGENTO_MCP_GATEWAY_ADDR"))
	if addr == "" {
		addr = ":9100"
	}
	maxArtifactMB := intEnv("PLUGENTO_MCP_GATEWAY_MAX_ARTIFACT_MB", 20)
	if maxArtifactMB <= 0 {
		maxArtifactMB = 20
	}
	idleSeconds := intEnv("PLUGENTO_MCP_GATEWAY_IDLE_SECONDS", 600)
	if idleSeconds <= 0 {
		idleSeconds = 600
	}
	requestTimeoutSeconds := intEnv("PLUGENTO_MCP_GATEWAY_REQUEST_TIMEOUT_SECONDS", 120)
	if requestTimeoutSeconds <= 0 {
		requestTimeoutSeconds = 120
	}
	token := strings.TrimSpace(os.Getenv("PLUGENTO_MCP_GATEWAY_TOKEN"))
	callbackToken := strings.TrimSpace(os.Getenv("PLUGENTO_MCP_GATEWAY_CALLBACK_TOKEN"))
	if callbackToken == "" {
		callbackToken = token
	}
	return Config{
		Addr:           addr,
		DataDir:        dataDir,
		DBPath:         filepath.Join(dataDir, "mcp-gateway.db"),
		ArtifactsDir:   filepath.Join(dataDir, "artifacts"),
		SecretKey:      secret,
		Token:          token,
		CallbackURL:    strings.TrimSpace(os.Getenv("PLUGENTO_MCP_GATEWAY_CALLBACK_URL")),
		CallbackToken:  callbackToken,
		MaxArtifactMB:  maxArtifactMB,
		IdleTimeout:    time.Duration(idleSeconds) * time.Second,
		RequestTimeout: time.Duration(requestTimeoutSeconds) * time.Second,
	}
}

func intEnv(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}
