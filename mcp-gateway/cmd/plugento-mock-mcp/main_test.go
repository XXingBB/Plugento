package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func rpcCall(t *testing.T, ts *httptest.Server, body map[string]any, headers map[string]string) (*http.Response, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal rpc: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	if len(strings.TrimSpace(string(payload))) > 0 {
		_ = json.Unmarshal(payload, &out)
	}
	return resp, out
}

func TestMockMCPToolsAndHeaders(t *testing.T) {
	ts := httptest.NewServer(newHandler())
	defer ts.Close()

	resp, out := rpcCall(t, ts, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-06-18"},
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("initialize status = %d", resp.StatusCode)
	}
	result, _ := out["result"].(map[string]any)
	if result == nil || result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("unexpected initialize result: %+v", out)
	}
	// 通知返回 202
	resp, _ = rpcCall(t, ts, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}, nil)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("notification expected 202, got %d", resp.StatusCode)
	}

	resp, out = rpcCall(t, ts, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"}, nil)
	result, _ = out["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	if len(tools) < 8 {
		t.Fatalf("expected at least 8 mock tools, got %d", len(tools))
	}
	names := map[string]bool{}
	for _, item := range tools {
		tool, _ := item.(map[string]any)
		name, _ := tool["name"].(string)
		names[name] = true
	}
	for _, want := range []string{"echo", "get_time", "whoami", "add", "slow", "fail", "error", "make_artifact"} {
		if !names[want] {
			t.Fatalf("mock tools missing %s", want)
		}
	}

	_, out = rpcCall(t, ts, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "echo", "arguments": map[string]any{"text": "hi"}},
	}, nil)
	result, _ = out["result"].(map[string]any)
	structured, _ := result["structuredContent"].(map[string]any)
	if structured["echo"] != "hi" {
		t.Fatalf("unexpected echo result: %+v", out)
	}

	_, out = rpcCall(t, ts, map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{"name": "whoami", "arguments": map[string]any{}},
	}, map[string]string{"Authorization": "Bearer mock-cc-42"})
	result, _ = out["result"].(map[string]any)
	structured, _ = result["structuredContent"].(map[string]any)
	if structured["authorization"] != "Bearer mock-cc-42" {
		t.Fatalf("whoami should report Authorization header: %+v", out)
	}

	_, out = rpcCall(t, ts, map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{"name": "error", "arguments": map[string]any{}},
	}, nil)
	rpcErr, _ := out["error"].(map[string]any)
	if rpcErr == nil {
		t.Fatalf("error tool should return JSON-RPC error: %+v", out)
	}
}

func TestMockOAuthTokenEndpoint(t *testing.T) {
	ts := httptest.NewServer(newHandler())
	defer ts.Close()
	postForm := func(form url.Values) (int, map[string]any) {
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/oauth/token", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do request: %v", err)
		}
		defer resp.Body.Close()
		out := map[string]any{}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	status, out := postForm(url.Values{
		"grant_type": {"client_credentials"}, "client_id": {"cid"}, "client_secret": {"csec"},
		"requested_subject": {"42"},
	})
	if status != http.StatusOK || out["access_token"] != "mock-cc-42" {
		t.Fatalf("client_credentials with subject unexpected: %d %+v", status, out)
	}

	status, out = postForm(url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "client_id": {"cid"},
		"subject_token": {"user-token-abc"},
	})
	token, _ := out["access_token"].(string)
	if status != http.StatusOK || !strings.HasPrefix(token, "mock-ex-") {
		t.Fatalf("token exchange unexpected: %d %+v", status, out)
	}

	status, out = postForm(url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:token-exchange"}, "client_id": {"cid"},
	})
	if status != http.StatusBadRequest || out["error"] != "invalid_request" {
		t.Fatalf("token exchange without subject_token expected 400: %d %+v", status, out)
	}
}
