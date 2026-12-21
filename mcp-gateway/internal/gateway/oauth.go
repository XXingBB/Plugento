package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
)

type oauthTokenEntry struct {
	accessToken string
	expiresAt   time.Time
}

// oauthToken 按 Server 的 OAuth/OBO 配置换取上游令牌，并按 (server, flow, 用户) 缓存到过期前。
func (g *Gateway) oauthToken(ctx context.Context, serverID int64, cfg domain.OAuthConfig, secretEnc string,
	userID int64, userToken string) (string, error) {
	cacheKey := fmt.Sprintf("%d|%s|%s|%d|%s", serverID, cfg.Flow, cfg.UserIDParam, userID, tokenDigest(userToken))
	now := time.Now()
	if g.rdb != nil {
		cacheCtx, cancelCache := context.WithTimeout(ctx, 2*time.Second)
		cached, err := g.rdb.Get(cacheCtx, g.key("oauth_token:", cacheKey)).Result()
		cancelCache()
		if err == nil && cached != "" {
			return cached, nil
		}
	} else {
		g.oauthMu.Lock()
		if entry, ok := g.oauthTokens[cacheKey]; ok && now.Before(entry.expiresAt.Add(-15*time.Second)) {
			g.oauthMu.Unlock()
			return entry.accessToken, nil
		}
		g.oauthMu.Unlock()
	}

	clientSecret := ""
	if strings.TrimSpace(secretEnc) != "" {
		plain, err := g.box.Decrypt(secretEnc)
		if err != nil {
			return "", fmt.Errorf("解密 OAuth clientSecret 失败：%w", err)
		}
		clientSecret = plain
	}
	form := url.Values{}
	form.Set("client_id", cfg.ClientID)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	if cfg.Scope != "" {
		form.Set("scope", cfg.Scope)
	}
	if cfg.Audience != "" {
		form.Set("audience", cfg.Audience)
	}
	switch cfg.Flow {
	case "client_credentials":
		form.Set("grant_type", "client_credentials")
	case "token_exchange":
		if strings.TrimSpace(userToken) == "" {
			return "", fmt.Errorf("OAuth token_exchange 缺少用户令牌（userToken）")
		}
		form.Set("grant_type", "urn:ietf:params:oauth:grant-type:token-exchange")
		form.Set("subject_token", userToken)
		form.Set("subject_token_type", "urn:ietf:params:oauth:token-type:access_token")
	case "obo":
		if strings.TrimSpace(userToken) != "" {
			form.Set("grant_type", "urn:ietf:params:oauth:grant-type:token-exchange")
			form.Set("subject_token", userToken)
			form.Set("subject_token_type", "urn:ietf:params:oauth:token-type:access_token")
		} else {
			form.Set("grant_type", "client_credentials")
			if cfg.UserIDParam != "" && userID > 0 {
				form.Set(cfg.UserIDParam, strconv.FormatInt(userID, 10))
			}
		}
	default:
		return "", fmt.Errorf("不支持的 OAuth flow：%s", cfg.Flow)
	}

	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("构造 OAuth 令牌请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := g.httpCli.Do(req)
	if err != nil {
		return "", fmt.Errorf("OAuth 令牌请求失败：%w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OAuth 令牌端点返回 HTTP %d：%s", resp.StatusCode, truncateText(strings.TrimSpace(string(raw)), 200))
	}
	var payload struct {
		AccessToken string          `json:"access_token"`
		ExpiresIn   json.RawMessage `json:"expires_in"`
		Error       string          `json:"error"`
		ErrorDesc   string          `json:"error_description"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", fmt.Errorf("解析 OAuth 令牌响应失败：%w", err)
	}
	if payload.AccessToken == "" {
		message := payload.Error
		if payload.ErrorDesc != "" {
			message += "：" + payload.ErrorDesc
		}
		if message == "" {
			message = "响应缺少 access_token"
		}
		return "", fmt.Errorf("OAuth 令牌换取失败：%s", message)
	}
	expiresIn := parseExpiresIn(payload.ExpiresIn)
	if expiresIn <= 0 {
		expiresIn = 300
	}
	if g.rdb != nil {
		if ttl := expiresIn - 15; ttl > 0 {
			cacheCtx, cancelCache := context.WithTimeout(ctx, 2*time.Second)
			if err := g.rdb.Set(cacheCtx, g.key("oauth_token:", cacheKey), payload.AccessToken,
				time.Duration(ttl)*time.Second).Err(); err != nil {
				log.Printf("[mcp-gateway] Redis 写入 OAuth 令牌缓存失败: %v", err)
			}
			cancelCache()
		}
	} else {
		g.oauthMu.Lock()
		g.oauthTokens[cacheKey] = oauthTokenEntry{
			accessToken: payload.AccessToken,
			expiresAt:   now.Add(time.Duration(expiresIn) * time.Second),
		}
		g.oauthMu.Unlock()
	}
	return payload.AccessToken, nil
}

func (g *Gateway) clearOAuthCache() {
	g.oauthMu.Lock()
	g.oauthTokens = make(map[string]oauthTokenEntry)
	g.oauthMu.Unlock()
	if g.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var cursor uint64
	for {
		keys, next, err := g.rdb.Scan(ctx, cursor, g.key("oauth_token:")+"*", 200).Result()
		if err != nil {
			log.Printf("[mcp-gateway] 清理 Redis OAuth 令牌缓存失败: %v", err)
			return
		}
		if len(keys) > 0 {
			if err := g.rdb.Del(ctx, keys...).Err(); err != nil {
				log.Printf("[mcp-gateway] 清理 Redis OAuth 令牌缓存失败: %v", err)
				return
			}
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

func parseExpiresIn(raw json.RawMessage) int64 {
	if len(raw) == 0 {
		return 0
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err == nil {
		if value, err := number.Int64(); err == nil {
			return value
		}
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		if value, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
			return value
		}
	}
	return 0
}

func tokenDigest(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return base64.RawURLEncoding.EncodeToString(sum[:8])
}
