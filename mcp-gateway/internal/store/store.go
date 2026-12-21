package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	db *sql.DB
}

const schema = `
CREATE TABLE IF NOT EXISTS mcp_servers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ref TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  transport TEXT NOT NULL DEFAULT 'http',
  url TEXT NOT NULL DEFAULT '',
  headers_json TEXT NOT NULL DEFAULT '{}',
  secret_headers_enc TEXT NOT NULL DEFAULT '',
  command_json TEXT NOT NULL DEFAULT '[]',
  cwd TEXT NOT NULL DEFAULT '',
  env_json TEXT NOT NULL DEFAULT '{}',
  secret_env_enc TEXT NOT NULL DEFAULT '',
  timeout_seconds INTEGER NOT NULL DEFAULT 60,
  enabled INTEGER NOT NULL DEFAULT 1,
  tools_json TEXT NOT NULL DEFAULT '[]',
  tools_fetched_at TEXT NULL,
  last_error TEXT NOT NULL DEFAULT '',
  last_checked_at TEXT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS mcp_server_workspace_credentials (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  server_id INTEGER NOT NULL REFERENCES mcp_servers(id) ON DELETE CASCADE,
  workspace_id INTEGER NOT NULL,
  secret_headers_enc TEXT NOT NULL DEFAULT '',
  secret_env_enc TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL,
  UNIQUE(server_id, workspace_id)
);
CREATE TABLE IF NOT EXISTS mcp_server_oauth (
  server_id INTEGER PRIMARY KEY REFERENCES mcp_servers(id) ON DELETE CASCADE,
  flow TEXT NOT NULL,
  token_url TEXT NOT NULL,
  client_id TEXT NOT NULL,
  client_secret_enc TEXT NOT NULL DEFAULT '',
  scope TEXT NOT NULL DEFAULT '',
  audience TEXT NOT NULL DEFAULT '',
  user_id_param TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS mcp_call_logs (
  id TEXT PRIMARY KEY,
  ts TEXT NOT NULL,
  workspace_id INTEGER NOT NULL DEFAULT 0,
  run_id TEXT NOT NULL DEFAULT '',
  session_id TEXT NOT NULL DEFAULT '',
  tool_call_id TEXT NOT NULL DEFAULT '',
  server_ref TEXT NOT NULL DEFAULT '',
  server_name TEXT NOT NULL DEFAULT '',
  tool_name TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL,
  duration_ms INTEGER NOT NULL DEFAULT 0,
  error_message TEXT NOT NULL DEFAULT '',
  request_summary TEXT NOT NULL DEFAULT '',
  response_summary TEXT NOT NULL DEFAULT '',
  artifacts_json TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mcp_call_logs_ts ON mcp_call_logs(ts DESC);
CREATE INDEX IF NOT EXISTS idx_mcp_call_logs_server ON mcp_call_logs(server_ref);
`

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000;`); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func nowText() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func parseTime(text string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}
	}
	return t
}

func parseTimePtr(text sql.NullString) *time.Time {
	if !text.Valid || strings.TrimSpace(text.String) == "" {
		return nil
	}
	t := parseTime(text.String)
	if t.IsZero() {
		return nil
	}
	return &t
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func mustJSON(value any, fallback string) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return fallback
	}
	return string(raw)
}

func decodeMap(text string) map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(text) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(text), &out)
	if out == nil {
		out = map[string]string{}
	}
	return out
}

func decodeStrings(text string) []string {
	out := []string{}
	if strings.TrimSpace(text) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(text), &out)
	if out == nil {
		out = []string{}
	}
	return out
}

func decodeTools(text string) []domain.Tool {
	out := []domain.Tool{}
	if strings.TrimSpace(text) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(text), &out)
	if out == nil {
		out = []domain.Tool{}
	}
	return out
}

const serverColumns = `id, ref, name, transport, url, headers_json, secret_headers_enc, command_json, cwd,
	env_json, secret_env_enc, timeout_seconds, enabled, tools_json, tools_fetched_at, last_error, last_checked_at,
	created_at, updated_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanServer(row rowScanner) (domain.Server, error) {
	var server domain.Server
	var headersJSON, commandJSON, envJSON, toolsJSON string
	var enabled int
	var toolsFetchedAt, lastCheckedAt sql.NullString
	var createdAt, updatedAt string
	if err := row.Scan(&server.ID, &server.Ref, &server.Name, &server.Transport, &server.URL,
		&headersJSON, &server.SecretHeadersEnc, &commandJSON, &server.Cwd,
		&envJSON, &server.SecretEnvEnc, &server.TimeoutSeconds, &enabled,
		&toolsJSON, &toolsFetchedAt, &server.LastError, &lastCheckedAt, &createdAt, &updatedAt); err != nil {
		return domain.Server{}, err
	}
	server.Headers = decodeMap(headersJSON)
	server.Command = decodeStrings(commandJSON)
	server.Env = decodeMap(envJSON)
	server.Tools = decodeTools(toolsJSON)
	if server.Tools == nil {
		server.Tools = []domain.Tool{}
	}
	server.Enabled = enabled == 1
	server.ToolsFetchedAt = parseTimePtr(toolsFetchedAt)
	server.LastCheckedAt = parseTimePtr(lastCheckedAt)
	server.CreatedAt = parseTime(createdAt)
	server.UpdatedAt = parseTime(updatedAt)
	return server, nil
}

func (s *Store) ListServers() ([]domain.Server, error) {
	rows, err := s.db.Query(`SELECT ` + serverColumns + ` FROM mcp_servers ORDER BY ref ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Server, 0)
	for rows.Next() {
		server, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, server)
	}
	return out, rows.Err()
}

func (s *Store) GetServerByRef(ref string) (domain.Server, error) {
	row := s.db.QueryRow(`SELECT `+serverColumns+` FROM mcp_servers WHERE ref = ?`, strings.TrimSpace(ref))
	server, err := scanServer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Server{}, ErrNotFound
	}
	return server, err
}

func (s *Store) GetServerByID(id int64) (domain.Server, error) {
	row := s.db.QueryRow(`SELECT `+serverColumns+` FROM mcp_servers WHERE id = ?`, id)
	server, err := scanServer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Server{}, ErrNotFound
	}
	return server, err
}

func (s *Store) CreateServer(server domain.Server) (domain.Server, error) {
	now := nowText()
	res, err := s.db.Exec(`INSERT INTO mcp_servers
		(ref, name, transport, url, headers_json, secret_headers_enc, command_json, cwd, env_json, secret_env_enc,
		 timeout_seconds, enabled, tools_json, tools_fetched_at, last_error, last_checked_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		server.Ref, server.Name, server.Transport, server.URL,
		mustJSON(server.Headers, "{}"), server.SecretHeadersEnc,
		mustJSON(server.Command, "[]"), server.Cwd,
		mustJSON(server.Env, "{}"), server.SecretEnvEnc,
		server.TimeoutSeconds, boolInt(server.Enabled),
		mustJSON(server.Tools, "[]"), nullableTime(server.ToolsFetchedAt), server.LastError,
		nullableTime(server.LastCheckedAt), now, now)
	if err != nil {
		return domain.Server{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domain.Server{}, err
	}
	return s.GetServerByID(id)
}

func (s *Store) UpdateServer(server domain.Server) (domain.Server, error) {
	now := nowText()
	res, err := s.db.Exec(`UPDATE mcp_servers SET name = ?, transport = ?, url = ?, headers_json = ?,
		secret_headers_enc = ?, command_json = ?, cwd = ?, env_json = ?, secret_env_enc = ?, timeout_seconds = ?,
		enabled = ?, updated_at = ? WHERE ref = ?`,
		server.Name, server.Transport, server.URL, mustJSON(server.Headers, "{}"),
		server.SecretHeadersEnc, mustJSON(server.Command, "[]"), server.Cwd,
		mustJSON(server.Env, "{}"), server.SecretEnvEnc, server.TimeoutSeconds,
		boolInt(server.Enabled), now, server.Ref)
	if err != nil {
		return domain.Server{}, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return domain.Server{}, ErrNotFound
	}
	return s.GetServerByRef(server.Ref)
}

func (s *Store) SetServerTools(id int64, tools []domain.Tool, lastError string, checkedAt *time.Time) error {
	if tools == nil {
		tools = []domain.Tool{}
	}
	_, err := s.db.Exec(`UPDATE mcp_servers SET tools_json = ?, tools_fetched_at = ?, last_error = ?,
		last_checked_at = ?, updated_at = ? WHERE id = ?`,
		mustJSON(tools, "[]"), nullableTime(checkedAt), lastError, nullableTime(checkedAt), nowText(), id)
	return err
}

func (s *Store) RecordServerError(id int64, message string, checkedAt *time.Time) error {
	_, err := s.db.Exec(`UPDATE mcp_servers SET last_error = ?, last_checked_at = ?, updated_at = ? WHERE id = ?`,
		message, nullableTime(checkedAt), nowText(), id)
	return err
}

func (s *Store) DeleteServerByRef(ref string) error {
	res, err := s.db.Exec(`DELETE FROM mcp_servers WHERE ref = ?`, strings.TrimSpace(ref))
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// WorkspaceCredentials 是某个 Server 在指定工作区的凭据覆盖（密文），未设置时回退到 Server 级凭据。
type WorkspaceCredentials struct {
	SecretHeadersEnc string
	SecretEnvEnc     string
	Found            bool
}

func (s *Store) GetWorkspaceCredentials(serverID, workspaceID int64) (WorkspaceCredentials, error) {
	var creds WorkspaceCredentials
	err := s.db.QueryRow(`SELECT secret_headers_enc, secret_env_enc FROM mcp_server_workspace_credentials
		WHERE server_id = ? AND workspace_id = ?`, serverID, workspaceID).Scan(&creds.SecretHeadersEnc, &creds.SecretEnvEnc)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkspaceCredentials{}, nil
	}
	if err != nil {
		return WorkspaceCredentials{}, err
	}
	creds.Found = true
	return creds, nil
}

func (s *Store) UpsertWorkspaceCredentials(serverID, workspaceID int64, headersEnc, envEnc string) error {
	_, err := s.db.Exec(`INSERT INTO mcp_server_workspace_credentials
		(server_id, workspace_id, secret_headers_enc, secret_env_enc, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(server_id, workspace_id) DO UPDATE SET
			secret_headers_enc = excluded.secret_headers_enc,
			secret_env_enc = excluded.secret_env_enc,
			updated_at = excluded.updated_at`,
		serverID, workspaceID, headersEnc, envEnc, nowText())
	return err
}

func (s *Store) DeleteWorkspaceCredentials(serverID, workspaceID int64) error {
	_, err := s.db.Exec(`DELETE FROM mcp_server_workspace_credentials WHERE server_id = ? AND workspace_id = ?`,
		serverID, workspaceID)
	return err
}

func (s *Store) GetOAuth(serverID int64) (domain.OAuthConfig, string, bool, error) {
	var cfg domain.OAuthConfig
	var secretEnc string
	err := s.db.QueryRow(`SELECT flow, token_url, client_id, client_secret_enc, scope, audience, user_id_param
		FROM mcp_server_oauth WHERE server_id = ?`, serverID).Scan(
		&cfg.Flow, &cfg.TokenURL, &cfg.ClientID, &secretEnc, &cfg.Scope, &cfg.Audience, &cfg.UserIDParam)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OAuthConfig{}, "", false, nil
	}
	if err != nil {
		return domain.OAuthConfig{}, "", false, err
	}
	return cfg, secretEnc, true, nil
}

func (s *Store) UpsertOAuth(serverID int64, cfg domain.OAuthConfig, secretEnc string) error {
	_, err := s.db.Exec(`INSERT INTO mcp_server_oauth
		(server_id, flow, token_url, client_id, client_secret_enc, scope, audience, user_id_param, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(server_id) DO UPDATE SET
			flow = excluded.flow, token_url = excluded.token_url, client_id = excluded.client_id,
			client_secret_enc = excluded.client_secret_enc, scope = excluded.scope,
			audience = excluded.audience, user_id_param = excluded.user_id_param,
			updated_at = excluded.updated_at`,
		serverID, cfg.Flow, cfg.TokenURL, cfg.ClientID, secretEnc, cfg.Scope, cfg.Audience, cfg.UserIDParam, nowText())
	return err
}

func (s *Store) DeleteOAuth(serverID int64) error {
	_, err := s.db.Exec(`DELETE FROM mcp_server_oauth WHERE server_id = ?`, serverID)
	return err
}

func nullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// ---------- Call logs ----------

func (s *Store) InsertCallLog(entry domain.CallLog) error {
	artifacts := entry.Artifacts
	if artifacts == nil {
		artifacts = []string{}
	}
	_, err := s.db.Exec(`INSERT INTO mcp_call_logs
		(id, ts, workspace_id, run_id, session_id, tool_call_id, server_ref, server_name, tool_name, status,
		 duration_ms, error_message, request_summary, response_summary, artifacts_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.ID, entry.TS.UTC().Format(time.RFC3339Nano), entry.WorkspaceID, entry.RunID, entry.SessionID,
		entry.ToolCallID, entry.ServerRef, entry.ServerName, entry.ToolName, entry.Status,
		entry.DurationMs, entry.ErrorMessage, entry.RequestSummary, entry.ResponseSummary,
		mustJSON(artifacts, "[]"), nowText())
	return err
}

func (s *Store) ListCallLogs(limit, offset int, serverRef, status, runID, toolCallID string) ([]domain.CallLog, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	where := []string{"1=1"}
	args := []any{}
	if strings.TrimSpace(serverRef) != "" {
		where = append(where, "server_ref = ?")
		args = append(args, strings.TrimSpace(serverRef))
	}
	if strings.TrimSpace(status) != "" {
		where = append(where, "status = ?")
		args = append(args, strings.TrimSpace(status))
	}
	if strings.TrimSpace(runID) != "" {
		where = append(where, "run_id = ?")
		args = append(args, strings.TrimSpace(runID))
	}
	if strings.TrimSpace(toolCallID) != "" {
		where = append(where, "tool_call_id = ?")
		args = append(args, strings.TrimSpace(toolCallID))
	}
	clause := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM mcp_call_logs WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.Query(`SELECT id, ts, workspace_id, run_id, session_id, tool_call_id, server_ref, server_name,
		tool_name, status, duration_ms, error_message, request_summary, response_summary, artifacts_json
		FROM mcp_call_logs WHERE `+clause+` ORDER BY ts DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]domain.CallLog, 0)
	for rows.Next() {
		var entry domain.CallLog
		var ts, artifactsJSON string
		if err := rows.Scan(&entry.ID, &ts, &entry.WorkspaceID, &entry.RunID, &entry.SessionID, &entry.ToolCallID,
			&entry.ServerRef, &entry.ServerName, &entry.ToolName, &entry.Status, &entry.DurationMs,
			&entry.ErrorMessage, &entry.RequestSummary, &entry.ResponseSummary, &artifactsJSON); err != nil {
			return nil, 0, err
		}
		entry.TS = parseTime(ts)
		entry.Artifacts = decodeStrings(artifactsJSON)
		out = append(out, entry)
	}
	return out, total, rows.Err()
}

func (s *Store) GetCallLog(id string) (domain.CallLog, error) {
	var entry domain.CallLog
	var ts, artifactsJSON string
	err := s.db.QueryRow(`SELECT id, ts, workspace_id, run_id, session_id, tool_call_id, server_ref, server_name,
		tool_name, status, duration_ms, error_message, request_summary, response_summary, artifacts_json
		FROM mcp_call_logs WHERE id = ?`, id).Scan(&entry.ID, &ts, &entry.WorkspaceID, &entry.RunID,
		&entry.SessionID, &entry.ToolCallID, &entry.ServerRef, &entry.ServerName, &entry.ToolName,
		&entry.Status, &entry.DurationMs, &entry.ErrorMessage, &entry.RequestSummary, &entry.ResponseSummary,
		&artifactsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CallLog{}, ErrNotFound
	}
	if err != nil {
		return domain.CallLog{}, err
	}
	entry.TS = parseTime(ts)
	entry.Artifacts = decodeStrings(artifactsJSON)
	return entry, nil
}

func (s *Store) CountCallLogs() (int64, error) {
	var count int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM mcp_call_logs`).Scan(&count)
	return count, err
}
