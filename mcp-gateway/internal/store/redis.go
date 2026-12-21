package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
)

// RedisStore 用 Redis 保存网关配置、工作区凭据、OAuth 配置与调用日志，供多个 mcp-gateway 实例共享。
// Key 布局（均带 prefix）：servers:byref(hash ref→id)、servers:next、server:<id>、wscreds:<serverID>(hash)、
// oauth:<serverID>、calls(zset)、call:<id>。
type RedisStore struct {
	rdb    *redis.Client
	prefix string
}

func OpenRedis(url, prefix string) (*RedisStore, error) {
	opts, err := redis.ParseURL(strings.TrimSpace(url))
	if err != nil {
		return nil, fmt.Errorf("解析 Redis URL 失败：%w", err)
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = "mgw:"
	}
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("连接 Redis 失败：%w", err)
	}
	return &RedisStore{rdb: rdb, prefix: prefix}, nil
}

func (s *RedisStore) Client() *redis.Client { return s.rdb }
func (s *RedisStore) Prefix() string        { return s.prefix }
func (s *RedisStore) Close() error          { return s.rdb.Close() }

func (s *RedisStore) k(parts ...string) string {
	return s.prefix + strings.Join(parts, "")
}

func (s *RedisStore) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// storedServer 保留 domain.Server 隐藏的两个密文字段（domain.Server 的 json 标签为 "-"）。
type storedServer struct {
	domain.Server
	SecretHeadersEnc string `json:"secretHeadersEnc"`
	SecretEnvEnc     string `json:"secretEnvEnc"`
}

func wrapServer(server domain.Server) storedServer {
	return storedServer{Server: server, SecretHeadersEnc: server.SecretHeadersEnc, SecretEnvEnc: server.SecretEnvEnc}
}

func (ss storedServer) unwrap() domain.Server {
	server := ss.Server
	server.SecretHeadersEnc = ss.SecretHeadersEnc
	server.SecretEnvEnc = ss.SecretEnvEnc
	return server
}

func (s *RedisStore) serverKey(id int64) string {
	return s.k("server:", strconv.FormatInt(id, 10))
}

func (s *RedisStore) ListServers() ([]domain.Server, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	refs, err := s.rdb.HKeys(ctx, s.k("servers:byref")).Result()
	if err != nil {
		return nil, err
	}
	sort.Strings(refs)
	out := make([]domain.Server, 0, len(refs))
	for _, ref := range refs {
		server, err := s.GetServerByRef(ref)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, server)
	}
	return out, nil
}

func (s *RedisStore) GetServerByRef(ref string) (domain.Server, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	rawID, err := s.rdb.HGet(ctx, s.k("servers:byref"), strings.TrimSpace(ref)).Result()
	if errors.Is(err, redis.Nil) {
		return domain.Server{}, ErrNotFound
	}
	if err != nil {
		return domain.Server{}, err
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return domain.Server{}, ErrNotFound
	}
	return s.GetServerByID(id)
}

func (s *RedisStore) GetServerByID(id int64) (domain.Server, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	raw, err := s.rdb.Get(ctx, s.serverKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return domain.Server{}, ErrNotFound
	}
	if err != nil {
		return domain.Server{}, err
	}
	var stored storedServer
	if err := json.Unmarshal(raw, &stored); err != nil {
		return domain.Server{}, err
	}
	return stored.unwrap(), nil
}

var createServerScript = redis.NewScript(`
if redis.call('HEXISTS', KEYS[1], ARGV[1]) == 1 then
  return 0
end
redis.call('HSET', KEYS[1], ARGV[1], ARGV[2])
redis.call('SET', KEYS[2], ARGV[3])
return 1
`)

func (s *RedisStore) CreateServer(server domain.Server) (domain.Server, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	id, err := s.rdb.Incr(ctx, s.k("servers:next")).Result()
	if err != nil {
		return domain.Server{}, err
	}
	now := time.Now().UTC()
	server.ID = id
	server.CreatedAt = now
	server.UpdatedAt = now
	if server.Tools == nil {
		server.Tools = []domain.Tool{}
	}
	raw, err := json.Marshal(wrapServer(server))
	if err != nil {
		return domain.Server{}, err
	}
	created, err := createServerScript.Run(ctx, s.rdb,
		[]string{s.k("servers:byref"), s.serverKey(id)},
		server.Ref, strconv.FormatInt(id, 10), raw).Int()
	if err != nil {
		return domain.Server{}, err
	}
	if created != 1 {
		return domain.Server{}, fmt.Errorf("%w: UNIQUE constraint failed: mcp_servers.ref", ErrConflict)
	}
	return s.GetServerByID(id)
}

func (s *RedisStore) UpdateServer(server domain.Server) (domain.Server, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	rawID, err := s.rdb.HGet(ctx, s.k("servers:byref"), server.Ref).Result()
	if errors.Is(err, redis.Nil) {
		return domain.Server{}, ErrNotFound
	}
	if err != nil {
		return domain.Server{}, err
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return domain.Server{}, ErrNotFound
	}
	existing, err := s.GetServerByID(id)
	if err != nil {
		return domain.Server{}, err
	}
	server.ID = id
	server.CreatedAt = existing.CreatedAt
	server.UpdatedAt = time.Now().UTC()
	raw, err := json.Marshal(wrapServer(server))
	if err != nil {
		return domain.Server{}, err
	}
	if err := s.rdb.Set(ctx, s.serverKey(id), raw, 0).Err(); err != nil {
		return domain.Server{}, err
	}
	return s.GetServerByID(id)
}

// updateServer 用 WATCH 乐观锁对单个 Server 做读改写，避免多实例并发探测/写错误互相覆盖。
func (s *RedisStore) updateServer(id int64, mutate func(*domain.Server)) error {
	key := s.serverKey(id)
	for attempt := 0; attempt < 3; attempt++ {
		ctx, cancel := s.ctx()
		err := s.rdb.Watch(ctx, func(tx *redis.Tx) error {
			raw, err := tx.Get(ctx, key).Bytes()
			if errors.Is(err, redis.Nil) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			var stored storedServer
			if err := json.Unmarshal(raw, &stored); err != nil {
				return err
			}
			mutate(&stored.Server)
			updated, err := json.Marshal(stored)
			if err != nil {
				return err
			}
			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				pipe.Set(ctx, key, updated, 0)
				return nil
			})
			return err
		}, key)
		cancel()
		if !errors.Is(err, redis.TxFailedErr) {
			return err
		}
	}
	return redis.TxFailedErr
}

func (s *RedisStore) SetServerTools(id int64, tools []domain.Tool, lastError string, checkedAt *time.Time) error {
	if tools == nil {
		tools = []domain.Tool{}
	}
	return s.updateServer(id, func(server *domain.Server) {
		server.Tools = tools
		server.ToolsFetchedAt = checkedAt
		server.LastError = lastError
		server.LastCheckedAt = checkedAt
		server.UpdatedAt = time.Now().UTC()
	})
}

func (s *RedisStore) RecordServerError(id int64, message string, checkedAt *time.Time) error {
	return s.updateServer(id, func(server *domain.Server) {
		server.LastError = message
		server.LastCheckedAt = checkedAt
		server.UpdatedAt = time.Now().UTC()
	})
}

func (s *RedisStore) DeleteServerByRef(ref string) error {
	ctx, cancel := s.ctx()
	defer cancel()
	ref = strings.TrimSpace(ref)
	rawID, err := s.rdb.HGet(ctx, s.k("servers:byref"), ref).Result()
	if errors.Is(err, redis.Nil) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return ErrNotFound
	}
	_, err = s.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, s.serverKey(id), s.k("wscreds:", strconv.FormatInt(id, 10)), s.k("oauth:", strconv.FormatInt(id, 10)))
		pipe.HDel(ctx, s.k("servers:byref"), ref)
		return nil
	})
	return err
}

// ---------- Workspace credentials ----------

type storedWorkspaceCreds struct {
	Headers string `json:"h"`
	Env     string `json:"e"`
}

func (s *RedisStore) wsCredsKey(serverID int64) string {
	return s.k("wscreds:", strconv.FormatInt(serverID, 10))
}

func (s *RedisStore) GetWorkspaceCredentials(serverID, workspaceID int64) (WorkspaceCredentials, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	raw, err := s.rdb.HGet(ctx, s.wsCredsKey(serverID), strconv.FormatInt(workspaceID, 10)).Bytes()
	if errors.Is(err, redis.Nil) {
		return WorkspaceCredentials{}, nil
	}
	if err != nil {
		return WorkspaceCredentials{}, err
	}
	var stored storedWorkspaceCreds
	if err := json.Unmarshal(raw, &stored); err != nil {
		return WorkspaceCredentials{}, err
	}
	return WorkspaceCredentials{SecretHeadersEnc: stored.Headers, SecretEnvEnc: stored.Env, Found: true}, nil
}

func (s *RedisStore) UpsertWorkspaceCredentials(serverID, workspaceID int64, headersEnc, envEnc string) error {
	ctx, cancel := s.ctx()
	defer cancel()
	raw, err := json.Marshal(storedWorkspaceCreds{Headers: headersEnc, Env: envEnc})
	if err != nil {
		return err
	}
	return s.rdb.HSet(ctx, s.wsCredsKey(serverID), strconv.FormatInt(workspaceID, 10), raw).Err()
}

func (s *RedisStore) DeleteWorkspaceCredentials(serverID, workspaceID int64) error {
	ctx, cancel := s.ctx()
	defer cancel()
	return s.rdb.HDel(ctx, s.wsCredsKey(serverID), strconv.FormatInt(workspaceID, 10)).Err()
}

// ---------- OAuth config ----------

type storedOAuth struct {
	domain.OAuthConfig
	ClientSecretEnc string `json:"clientSecretEnc"`
}

func (s *RedisStore) oauthKey(serverID int64) string {
	return s.k("oauth:", strconv.FormatInt(serverID, 10))
}

func (s *RedisStore) GetOAuth(serverID int64) (domain.OAuthConfig, string, bool, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	raw, err := s.rdb.Get(ctx, s.oauthKey(serverID)).Bytes()
	if errors.Is(err, redis.Nil) {
		return domain.OAuthConfig{}, "", false, nil
	}
	if err != nil {
		return domain.OAuthConfig{}, "", false, err
	}
	var stored storedOAuth
	if err := json.Unmarshal(raw, &stored); err != nil {
		return domain.OAuthConfig{}, "", false, err
	}
	return stored.OAuthConfig, stored.ClientSecretEnc, true, nil
}

func (s *RedisStore) UpsertOAuth(serverID int64, cfg domain.OAuthConfig, secretEnc string) error {
	ctx, cancel := s.ctx()
	defer cancel()
	raw, err := json.Marshal(storedOAuth{OAuthConfig: cfg, ClientSecretEnc: secretEnc})
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, s.oauthKey(serverID), raw, 0).Err()
}

func (s *RedisStore) DeleteOAuth(serverID int64) error {
	ctx, cancel := s.ctx()
	defer cancel()
	return s.rdb.Del(ctx, s.oauthKey(serverID)).Err()
}

// ---------- Call logs ----------

func (s *RedisStore) callKey(id string) string { return s.k("call:", id) }

func (s *RedisStore) InsertCallLog(entry domain.CallLog) error {
	if entry.Artifacts == nil {
		entry.Artifacts = []string{}
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	ctx, cancel := s.ctx()
	defer cancel()
	_, err = s.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, s.callKey(entry.ID), raw, 0)
		pipe.ZAdd(ctx, s.k("calls"), redis.Z{Score: float64(entry.TS.UnixNano()), Member: entry.ID})
		return nil
	})
	return err
}

func (s *RedisStore) getCallLogs(ctx context.Context, ids []string) ([]domain.CallLog, error) {
	if len(ids) == 0 {
		return []domain.CallLog{}, nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = s.callKey(id)
	}
	values, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	out := make([]domain.CallLog, 0, len(values))
	for _, value := range values {
		text, ok := value.(string)
		if !ok {
			continue
		}
		var entry domain.CallLog
		if err := json.Unmarshal([]byte(text), &entry); err != nil {
			continue
		}
		if entry.Artifacts == nil {
			entry.Artifacts = []string{}
		}
		out = append(out, entry)
	}
	return out, nil
}

func (s *RedisStore) ListCallLogs(limit, offset int, serverRef, status, runID, toolCallID string) ([]domain.CallLog, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	serverRef, status, runID, toolCallID = strings.TrimSpace(serverRef), strings.TrimSpace(status),
		strings.TrimSpace(runID), strings.TrimSpace(toolCallID)
	ctx, cancel := s.ctx()
	defer cancel()
	if serverRef == "" && status == "" && runID == "" && toolCallID == "" {
		total, err := s.rdb.ZCard(ctx, s.k("calls")).Result()
		if err != nil {
			return nil, 0, err
		}
		ids, err := s.rdb.ZRevRange(ctx, s.k("calls"), int64(offset), int64(offset+limit-1)).Result()
		if err != nil {
			return nil, 0, err
		}
		items, err := s.getCallLogs(ctx, ids)
		return items, total, err
	}
	// shortcut: 带过滤条件时按时间倒序分批扫描全部调用日志（Redis 无二级索引）；日志量级变大后需改索引结构。
	out := make([]domain.CallLog, 0)
	var total int64
	const batch = 200
	matched := 0
	for start := 0; ; start += batch {
		ids, err := s.rdb.ZRevRange(ctx, s.k("calls"), int64(start), int64(start+batch-1)).Result()
		if err != nil {
			return nil, 0, err
		}
		entries, err := s.getCallLogs(ctx, ids)
		if err != nil {
			return nil, 0, err
		}
		for _, entry := range entries {
			if serverRef != "" && entry.ServerRef != serverRef {
				continue
			}
			if status != "" && entry.Status != status {
				continue
			}
			if runID != "" && entry.RunID != runID {
				continue
			}
			if toolCallID != "" && entry.ToolCallID != toolCallID {
				continue
			}
			if matched >= offset && len(out) < limit {
				out = append(out, entry)
			}
			matched++
			total++
		}
		if len(ids) < batch {
			break
		}
	}
	return out, total, nil
}

func (s *RedisStore) GetCallLog(id string) (domain.CallLog, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	raw, err := s.rdb.Get(ctx, s.callKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return domain.CallLog{}, ErrNotFound
	}
	if err != nil {
		return domain.CallLog{}, err
	}
	var entry domain.CallLog
	if err := json.Unmarshal(raw, &entry); err != nil {
		return domain.CallLog{}, err
	}
	if entry.Artifacts == nil {
		entry.Artifacts = []string{}
	}
	return entry, nil
}

func (s *RedisStore) CountCallLogs() (int64, error) {
	ctx, cancel := s.ctx()
	defer cancel()
	return s.rdb.ZCard(ctx, s.k("calls")).Result()
}
