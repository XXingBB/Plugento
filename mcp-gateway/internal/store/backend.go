package store

import (
	"errors"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
)

var ErrConflict = errors.New("conflict")

// Backend 是网关的配置与日志存储抽象：默认单实例用本地 SQLite（*Store），配置 Redis 后切换到 *RedisStore 供多实例共享。
type Backend interface {
	ListServers() ([]domain.Server, error)
	GetServerByRef(ref string) (domain.Server, error)
	GetServerByID(id int64) (domain.Server, error)
	CreateServer(server domain.Server) (domain.Server, error)
	UpdateServer(server domain.Server) (domain.Server, error)
	SetServerTools(id int64, tools []domain.Tool, lastError string, checkedAt *time.Time) error
	RecordServerError(id int64, message string, checkedAt *time.Time) error
	DeleteServerByRef(ref string) error

	GetWorkspaceCredentials(serverID, workspaceID int64) (WorkspaceCredentials, error)
	UpsertWorkspaceCredentials(serverID, workspaceID int64, headersEnc, envEnc string) error
	DeleteWorkspaceCredentials(serverID, workspaceID int64) error

	GetOAuth(serverID int64) (domain.OAuthConfig, string, bool, error)
	UpsertOAuth(serverID int64, cfg domain.OAuthConfig, secretEnc string) error
	DeleteOAuth(serverID int64) error

	InsertCallLog(entry domain.CallLog) error
	ListCallLogs(limit, offset int, serverRef, status, runID, toolCallID string) ([]domain.CallLog, int64, error)
	GetCallLog(id string) (domain.CallLog, error)
	CountCallLogs() (int64, error)
}
