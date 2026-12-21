package gateway

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
	"github.com/xiaou61/plugento/mcp-gateway/internal/store"
)

func (g *Gateway) handleAdmin(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/api/"), "/")
	parts := []string{}
	if rest != "" {
		parts = strings.Split(rest, "/")
	}
	switch {
	case rest == "overview":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		g.adminOverview(w, r)
	case rest == "servers":
		switch r.Method {
		case http.MethodGet:
			g.adminListServers(w, r)
		case http.MethodPost:
			g.adminCreateServer(w, r)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case len(parts) == 2 && parts[0] == "servers":
		ref := parts[1]
		switch r.Method {
		case http.MethodGet:
			g.adminGetServer(w, r, ref)
		case http.MethodPatch:
			g.adminUpdateServer(w, r, ref)
		case http.MethodDelete:
			g.adminDeleteServer(w, r, ref)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "refresh" && r.Method == http.MethodPost:
		g.adminRefreshServer(w, r, parts[1])
	case len(parts) == 3 && parts[0] == "servers" && parts[2] == "tools" && r.Method == http.MethodGet:
		g.adminServerTools(w, r, parts[1])
	case rest == "calls" && r.Method == http.MethodGet:
		g.adminListCalls(w, r)
	case len(parts) == 2 && parts[0] == "calls" && r.Method == http.MethodGet:
		g.adminGetCall(w, r, parts[1])
	default:
		writeError(w, http.StatusNotFound, "未知管理接口")
	}
}

func (g *Gateway) adminOverview(w http.ResponseWriter, r *http.Request) {
	servers, err := g.store.ListServers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	enabled := 0
	for _, server := range servers {
		if server.Enabled {
			enabled++
		}
	}
	calls, _ := g.store.CountCallLogs()
	recent, _, _ := g.store.ListCallLogs(10, 0, "", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"servers":        len(servers),
		"serversEnabled": enabled,
		"calls":          calls,
		"recentCalls":    recent,
	})
}

func (g *Gateway) adminListServers(w http.ResponseWriter, r *http.Request) {
	servers, err := g.store.ListServers()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make([]ServerView, 0, len(servers))
	for _, server := range servers {
		items = append(items, g.viewOf(server))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (g *Gateway) adminCreateServer(w http.ResponseWriter, r *http.Request) {
	var input domain.ServerInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	server, err := g.createServer(input)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			status = http.StatusConflict
			err = errors.New("serverRef 已存在：" + strings.TrimSpace(input.Ref))
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(server))
}

func (g *Gateway) adminGetServer(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(server))
}

func (g *Gateway) adminUpdateServer(w http.ResponseWriter, r *http.Request, ref string) {
	var input domain.ServerInput
	if err := decodeBody(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return
	}
	updated, err := g.updateServer(ref, input)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(updated))
}

func (g *Gateway) adminDeleteServer(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	g.dropClient(server.ID)
	if err := g.store.DeleteServerByRef(ref); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *Gateway) adminRefreshServer(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := g.fetchTools(r.Context(), server); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	updated, err := g.store.GetServerByRef(ref)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, g.viewOf(updated))
}

func (g *Gateway) adminServerTools(w http.ResponseWriter, r *http.Request, ref string) {
	server, err := g.store.GetServerByRef(ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "MCP Server 不存在："+ref)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ref":            server.Ref,
		"tools":          server.Tools,
		"toolsFetchedAt": server.ToolsFetchedAt,
		"lastError":      server.LastError,
		"lastCheckedAt":  server.LastCheckedAt,
	})
}

func (g *Gateway) adminListCalls(w http.ResponseWriter, r *http.Request) {
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	size := parsePositiveInt(r.URL.Query().Get("size"), 20)
	if size > 100 {
		size = 100
	}
	items, total, err := g.store.ListCallLogs(size, (page-1)*size, r.URL.Query().Get("serverRef"), r.URL.Query().Get("status"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "size": size})
}

func (g *Gateway) adminGetCall(w http.ResponseWriter, r *http.Request, id string) {
	entry, err := g.store.GetCallLog(id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "调用记录不存在："+id)
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func parsePositiveInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value < 1 {
		return fallback
	}
	return value
}

func (g *Gateway) fetchTools(ctx context.Context, server domain.Server) ([]domain.Tool, error) {
	mc, err := g.clientFor(server)
	if err != nil {
		now := time.Now()
		_ = g.store.SetServerTools(server.ID, server.Tools, err.Error(), &now)
		return nil, err
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, g.requestTimeout(server))
	defer cancel()
	mc.mu.Lock()
	tools, err := mc.client.ListTools(timeoutCtx)
	mc.mu.Unlock()
	now := time.Now()
	if err != nil {
		_ = g.store.RecordServerError(server.ID, err.Error(), &now)
		return nil, err
	}
	if err := g.store.SetServerTools(server.ID, tools, "", &now); err != nil {
		return nil, err
	}
	return tools, nil
}

func truncateText(text string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max]) + "…"
}
