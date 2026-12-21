package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
)

// HTTPClient 通过 Streamable HTTP（JSON 或 SSE 响应）连接远程 MCP Server。
type HTTPClient struct {
	url            string
	headers        map[string]string
	client         *http.Client
	headerProvider func(ctx context.Context) (map[string]string, error)

	mu              sync.Mutex
	sessionID       string
	protocolVersion string
	initialized     bool
	closed          atomic.Bool
	nextID          atomic.Int64
	lastErr         atomic.Value
}

func NewHTTPClient(url string, headers map[string]string, client *http.Client) *HTTPClient {
	return NewHTTPClientWithProvider(url, headers, client, nil)
}

// NewHTTPClientWithProvider 支持按请求上下文动态注入请求头（如 OAuth/OBO Bearer Token），动态头覆盖静态头。
func NewHTTPClientWithProvider(url string, headers map[string]string, client *http.Client,
	provider func(ctx context.Context) (map[string]string, error)) *HTTPClient {
	if client == nil {
		client = http.DefaultClient
	}
	copied := make(map[string]string, len(headers))
	for key, value := range headers {
		copied[key] = value
	}
	return &HTTPClient{url: url, headers: copied, client: client, headerProvider: provider}
}

func (c *HTTPClient) Closed() bool { return c.closed.Load() }

func (c *HTTPClient) LastError() string {
	if value, ok := c.lastErr.Load().(string); ok {
		return value
	}
	return ""
}

func (c *HTTPClient) setLastError(err error) {
	if err != nil {
		c.lastErr.Store(err.Error())
	}
}

func (c *HTTPClient) Close() error {
	c.closed.Store(true)
	return nil
}

func (c *HTTPClient) ListTools(ctx context.Context) ([]domain.Tool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureInitializedLocked(ctx); err != nil {
		c.setLastError(err)
		return nil, err
	}
	out := make([]domain.Tool, 0)
	cursor := ""
	for page := 0; page < maxToolsPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := c.requestLocked(ctx, "tools/list", params)
		if err != nil {
			c.setLastError(err)
			return nil, err
		}
		tools, next, err := parseTools(raw)
		if err != nil {
			c.setLastError(err)
			return nil, err
		}
		out = append(out, tools...)
		if next == "" {
			break
		}
		cursor = next
	}
	return out, nil
}

func (c *HTTPClient) CallTool(ctx context.Context, name string, arguments json.RawMessage) (CallResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureInitializedLocked(ctx); err != nil {
		c.setLastError(err)
		return CallResult{}, err
	}
	raw, err := c.requestLocked(ctx, "tools/call", toolsCallParams(name, arguments))
	if err != nil {
		c.setLastError(err)
		return CallResult{}, err
	}
	result, err := parseCallResult(raw)
	if err != nil {
		c.setLastError(err)
		return CallResult{}, err
	}
	return result, nil
}

func (c *HTTPClient) ensureInitializedLocked(ctx context.Context) error {
	if c.closed.Load() {
		return fmt.Errorf("MCP HTTP 客户端已关闭")
	}
	if c.initialized {
		return nil
	}
	raw, respHeader, err := c.doRequest(ctx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": clientName, "version": clientVersion},
	}, true)
	if err != nil {
		return err
	}
	_ = raw
	if respHeader != nil {
		if session := respHeader.Get("Mcp-Session-Id"); session != "" {
			c.sessionID = session
		}
	}
	c.protocolVersion = protocolVersion
	if err := c.notify(ctx, "notifications/initialized"); err != nil {
		return err
	}
	c.initialized = true
	return nil
}

func (c *HTTPClient) requestLocked(ctx context.Context, method string, params any) (json.RawMessage, error) {
	raw, _, err := c.doRequest(ctx, method, params, false)
	return raw, err
}

func (c *HTTPClient) notify(ctx context.Context, method string) error {
	payload := rpcNotification{JSONRPC: "2.0", Method: method}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := c.post(ctx, body, true)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("MCP 通知失败（HTTP %d）：%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func (c *HTTPClient) doRequest(ctx context.Context, method string, params any, expectHeader bool) (json.RawMessage, http.Header, error) {
	id := c.nextID.Add(1)
	payload := rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	resp, err := c.post(ctx, body, false)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, nil, fmt.Errorf("MCP 请求失败（HTTP %d）：%s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "text/event-stream") {
		raw, err := readSSEResponse(resp.Body, id)
		if err != nil {
			return nil, nil, err
		}
		return raw, resp.Header, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil, fmt.Errorf("MCP 响应为空（HTTP %d）", resp.StatusCode)
	}
	var response rpcResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, nil, fmt.Errorf("解析 MCP 响应失败：%w", err)
	}
	if err := response.err(); err != nil {
		return nil, nil, err
	}
	if len(response.Result) == 0 {
		response.Result = json.RawMessage(`{}`)
	}
	return response.Result, resp.Header, nil
}

func readSSEResponse(body io.Reader, targetID int64) (json.RawMessage, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var dataLines []string
	handleEvent := func() (json.RawMessage, bool, error) {
		if len(dataLines) == 0 {
			return nil, false, nil
		}
		data := strings.Join(dataLines, "\n")
		dataLines = dataLines[:0]
		var response rpcResponse
		if err := json.Unmarshal([]byte(data), &response); err != nil {
			return nil, false, nil
		}
		if response.Method != "" && len(response.ID) == 0 {
			return nil, false, nil
		}
		var id int64
		if len(response.ID) > 0 {
			if err := json.Unmarshal(response.ID, &id); err != nil {
				return nil, false, nil
			}
		}
		if id != targetID {
			return nil, false, nil
		}
		if err := response.err(); err != nil {
			return nil, true, err
		}
		if len(response.Result) == 0 {
			response.Result = json.RawMessage(`{}`)
		}
		return response.Result, true, nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if raw, done, err := handleEvent(); err != nil {
				return nil, err
			} else if done {
				return raw, nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if raw, done, err := handleEvent(); err != nil {
		return nil, err
	} else if done {
		return raw, nil
	}
	return nil, fmt.Errorf("SSE 流结束但未收到 MCP 响应")
}

func (c *HTTPClient) post(ctx context.Context, body []byte, notification bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	if c.protocolVersion != "" {
		req.Header.Set("MCP-Protocol-Version", c.protocolVersion)
	}
	for key, value := range c.headers {
		req.Header.Set(key, value)
	}
	if c.headerProvider != nil {
		dynamic, err := c.headerProvider(ctx)
		if err != nil {
			return nil, err
		}
		for key, value := range dynamic {
			req.Header.Set(key, value)
		}
	}
	_ = notification
	return c.client.Do(req)
}
