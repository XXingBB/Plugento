package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/xiaou61/plugento/mcp-gateway/internal/domain"
)

// StdioClient 拉起并托管一个 stdio MCP 子进程，stdout 专用于 JSON-RPC 帧，stderr 写入环形日志。
type StdioClient struct {
	command []string
	cwd     string
	env     []string

	mu        sync.Mutex
	writeMu   sync.Mutex
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	stderr    io.ReadCloser
	pending   map[int64]chan rpcResponse
	pendingMu sync.Mutex
	nextID    atomic.Int64
	closed    atomic.Bool
	lastErr   atomic.Value
	logs      *ringBuffer
	done      chan struct{}
}

func NewStdioClient(command []string, cwd string, env []string) *StdioClient {
	return &StdioClient{
		command: command,
		cwd:     cwd,
		env:     env,
		pending: make(map[int64]chan rpcResponse),
		logs:    newRingBuffer(500),
	}
}

func (c *StdioClient) Closed() bool { return c.closed.Load() }

func (c *StdioClient) LastError() string {
	if value, ok := c.lastErr.Load().(string); ok {
		return value
	}
	lines := c.logs.Tail(1)
	if len(lines) > 0 {
		return lines[len(lines)-1]
	}
	return ""
}

func (c *StdioClient) setLastError(err error) {
	if err != nil {
		c.lastErr.Store(err.Error())
	}
}

func (c *StdioClient) Logs(limit int) []string {
	return c.logs.Tail(limit)
}

func (c *StdioClient) ListTools(ctx context.Context) ([]domain.Tool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureStartedLocked(ctx); err != nil {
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

func (c *StdioClient) CallTool(ctx context.Context, name string, arguments json.RawMessage) (CallResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.ensureStartedLocked(ctx); err != nil {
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

func (c *StdioClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.killLocked()
	c.closed.Store(true)
	return nil
}

func (c *StdioClient) ensureStartedLocked(ctx context.Context) error {
	if c.closed.Load() {
		return fmt.Errorf("MCP stdio 进程已关闭")
	}
	if c.cmd != nil {
		return nil
	}
	if len(c.command) == 0 {
		return fmt.Errorf("未配置 stdio 启动命令")
	}
	cmd := exec.Command(c.command[0], c.command[1:]...)
	if c.cwd != "" {
		cmd.Dir = c.cwd
	}
	if len(c.env) > 0 {
		cmd.Env = c.env
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动 stdio MCP 进程失败：%w", err)
	}
	c.cmd = cmd
	c.stdin = stdin
	c.stdout = stdout
	c.stderr = stderr
	c.done = make(chan struct{})
	go c.readStdout(stdout)
	go c.readStderr(stderr)
	go c.waitProcess(cmd, c.done)

	raw, err := c.requestLocked(ctx, "initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": clientName, "version": clientVersion},
	})
	if err != nil {
		c.killLocked()
		c.closed.Store(true)
		return err
	}
	_ = raw
	if err := c.writeLocked(rpcNotification{JSONRPC: "2.0", Method: "notifications/initialized"}); err != nil {
		c.killLocked()
		c.closed.Store(true)
		return err
	}
	return nil
}

func (c *StdioClient) requestLocked(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	ch := make(chan rpcResponse, 1)
	c.pendingMu.Lock()
	c.pending[id] = ch
	c.pendingMu.Unlock()
	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
	}()
	if err := c.writeLocked(rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}); err != nil {
		c.killLocked()
		return nil, err
	}
	select {
	case response := <-ch:
		if err := response.err(); err != nil {
			return nil, err
		}
		if len(response.Result) == 0 {
			return json.RawMessage(`{}`), nil
		}
		return response.Result, nil
	case <-ctx.Done():
		c.killLocked()
		c.closed.Store(true)
		return nil, fmt.Errorf("MCP stdio 请求超时或取消（%s）", method)
	case <-c.done:
		last := c.LastError()
		if last != "" {
			return nil, fmt.Errorf("MCP stdio 进程已退出：%s", last)
		}
		return nil, fmt.Errorf("MCP stdio 进程已退出")
	}
}

func (c *StdioClient) writeLocked(payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.stdin == nil {
		return fmt.Errorf("MCP stdio 进程未启动")
	}
	_, err = c.stdin.Write(raw)
	return err
}

func (c *StdioClient) readStdout(stdout io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var response rpcResponse
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			continue
		}
		if len(response.ID) == 0 {
			continue // 通知或服务端请求，P0 忽略
		}
		var id int64
		if err := json.Unmarshal(response.ID, &id); err != nil {
			continue
		}
		c.pendingMu.Lock()
		ch, ok := c.pending[id]
		if ok {
			delete(c.pending, id)
		}
		c.pendingMu.Unlock()
		if ok {
			select {
			case ch <- response:
			default:
			}
		}
	}
}

func (c *StdioClient) readStderr(stderr io.Reader) {
	scanner := bufio.NewScanner(stderr)
	scanner.Buffer(make([]byte, 16*1024), 1024*1024)
	for scanner.Scan() {
		c.logs.Add(scanner.Text())
	}
}

func (c *StdioClient) waitProcess(cmd *exec.Cmd, done chan struct{}) {
	err := cmd.Wait()
	if err != nil {
		c.setLastError(fmt.Errorf("进程退出：%w", err))
	}
	close(done)
	c.closed.Store(true)
}

func (c *StdioClient) killLocked() {
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	c.cmd = nil
	c.stdin = nil
	c.stdout = nil
	c.stderr = nil
}

type ringBuffer struct {
	mu    sync.Mutex
	lines []string
	max   int
}

func newRingBuffer(max int) *ringBuffer {
	return &ringBuffer{max: max}
}

func (r *ringBuffer) Add(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, line)
	if len(r.lines) > r.max {
		r.lines = r.lines[len(r.lines)-r.max:]
	}
}

func (r *ringBuffer) Tail(limit int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > len(r.lines) {
		limit = len(r.lines)
	}
	if limit == 0 {
		return nil
	}
	out := make([]string, limit)
	copy(out, r.lines[len(r.lines)-limit:])
	return out
}
