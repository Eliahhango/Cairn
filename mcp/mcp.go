// Package mcp implements a bounded JSON-RPC client for listing tools from
// admin-configured MCP servers over HTTP (streamable HTTP / JSON) or stdio.
// Stdio commands are executed directly without a shell and always run with a
// short timeout. This package never fakes tool discovery.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

const (
	protocolVersion = "2025-06-18"
	maxResponse     = 2 << 20
)

type Config struct {
	Transport string
	Command   string
	Args      []string
	Env       map[string]string
	URL       string
}

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

type toolsResult struct {
	Tools []Tool `json:"tools"`
}

func initParams() map[string]any {
	return map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "cairn", "version": "0.1.0"},
	}
}

func parseToolsResponse(resp rpcResponse) ([]Tool, error) {
	if resp.Error != nil {
		return nil, fmt.Errorf("mcp error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	if len(resp.Result) == 0 {
		return nil, errors.New("mcp response has no result")
	}
	var tr toolsResult
	if err := json.Unmarshal(resp.Result, &tr); err != nil {
		return nil, fmt.Errorf("decode mcp tools result: %w", err)
	}
	if tr.Tools == nil {
		tr.Tools = []Tool{}
	}
	return tr.Tools, nil
}

// ListTools connects to the configured MCP server, performs the initialize
// handshake, and returns the server's advertised tools.
func ListTools(ctx context.Context, cfg Config) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	switch strings.ToLower(strings.TrimSpace(cfg.Transport)) {
	case "http":
		return listToolsHTTP(ctx, cfg)
	case "stdio":
		return listToolsStdio(ctx, cfg)
	default:
		return nil, fmt.Errorf("unsupported MCP transport %q (use http or stdio)", cfg.Transport)
	}
}

func listToolsHTTP(ctx context.Context, cfg Config) ([]Tool, error) {
	if !strings.HasPrefix(cfg.URL, "http://") && !strings.HasPrefix(cfg.URL, "https://") {
		return nil, errors.New("MCP HTTP url must start with http:// or https://")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	session := ""
	post := func(payload any, expectResponse bool) (rpcResponse, error) {
		body, err := json.Marshal(payload)
		if err != nil {
			return rpcResponse{}, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, bytes.NewReader(body))
		if err != nil {
			return rpcResponse{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if session != "" {
			req.Header.Set("Mcp-Session-Id", session)
		}
		resp, err := client.Do(req)
		if err != nil {
			return rpcResponse{}, fmt.Errorf("MCP HTTP request failed: %w", err)
		}
		defer resp.Body.Close()
		if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
			session = sid
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
		if err != nil {
			return rpcResponse{}, fmt.Errorf("read MCP response: %w", err)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return rpcResponse{}, fmt.Errorf("MCP server returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		if !expectResponse {
			return rpcResponse{}, nil
		}
		parsed, err := parseHTTPRPCResponse(raw)
		if err != nil {
			return rpcResponse{}, err
		}
		return parsed, nil
	}
	if _, err := post(rpcRequest{JSONRPC: "2.0", ID: 1, Method: "initialize", Params: initParams()}, true); err != nil {
		return nil, err
	}
	if _, err := post(rpcRequest{JSONRPC: "2.0", Method: "notifications/initialized"}, false); err != nil {
		return nil, err
	}
	resp, err := post(rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list", Params: map[string]any{}}, true)
	if err != nil {
		return nil, err
	}
	return parseToolsResponse(resp)
}

func parseHTTPRPCResponse(raw []byte) (rpcResponse, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return rpcResponse{}, errors.New("empty MCP response")
	}
	if trimmed[0] == '{' {
		var resp rpcResponse
		if err := json.Unmarshal(trimmed, &resp); err != nil {
			return rpcResponse{}, fmt.Errorf("decode MCP JSON response: %w", err)
		}
		return resp, nil
	}
	// SSE response: scan data: lines and return the first JSON-RPC response with a result/error.
	var last rpcResponse
	found := false
	for _, line := range strings.Split(string(trimmed), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var resp rpcResponse
		if err := json.Unmarshal([]byte(data), &resp); err != nil {
			continue
		}
		if len(resp.ID) > 0 && string(resp.ID) != "null" {
			last = resp
			found = true
			break
		}
	}
	if !found {
		return rpcResponse{}, errors.New("MCP SSE response contained no JSON-RPC response")
	}
	return last, nil
}

type cappedBuffer struct {
	limit int
	buf   bytes.Buffer
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if c.buf.Len() < c.limit {
		remain := c.limit - c.buf.Len()
		if len(p) > remain {
			_, _ = c.buf.Write(p[:remain])
		} else {
			_, _ = c.buf.Write(p)
		}
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string { return strings.TrimSpace(c.buf.String()) }

func listToolsStdio(ctx context.Context, cfg Config) ([]Tool, error) {
	if strings.TrimSpace(cfg.Command) == "" {
		return nil, errors.New("MCP stdio command is required")
	}
	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...)
	env := os.Environ()
	keys := make([]string, 0, len(cfg.Env))
	for k := range cfg.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env = append(env, k+"="+cfg.Env[k])
	}
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("open MCP stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open MCP stdout: %w", err)
	}
	stderr := &cappedBuffer{limit: 4096}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start MCP command: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), maxResponse)
	send := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		_, err = stdin.Write(append(b, '\n'))
		return err
	}
	waitForID := func(want string) (rpcResponse, error) {
		for scanner.Scan() {
			line := bytes.TrimSpace(scanner.Bytes())
			if len(line) == 0 {
				continue
			}
			var resp rpcResponse
			if err := json.Unmarshal(line, &resp); err != nil {
				continue
			}
			id := strings.TrimSpace(string(resp.ID))
			if id == want {
				return resp, nil
			}
		}
		if err := scanner.Err(); err != nil {
			return rpcResponse{}, fmt.Errorf("read MCP stdout: %w (stderr: %s)", err, stderr.String())
		}
		if stderr.String() != "" {
			return rpcResponse{}, fmt.Errorf("MCP server closed stdout (stderr: %s)", stderr.String())
		}
		return rpcResponse{}, errors.New("MCP server closed stdout before replying")
	}
	if err := send(rpcRequest{JSONRPC: "2.0", ID: 1, Method: "initialize", Params: initParams()}); err != nil {
		return nil, fmt.Errorf("write MCP initialize: %w", err)
	}
	if _, err := waitForID("1"); err != nil {
		return nil, err
	}
	if err := send(rpcRequest{JSONRPC: "2.0", Method: "notifications/initialized"}); err != nil {
		return nil, fmt.Errorf("write MCP initialized notification: %w", err)
	}
	if err := send(rpcRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list", Params: map[string]any{}}); err != nil {
		return nil, fmt.Errorf("write MCP tools/list: %w", err)
	}
	resp, err := waitForID("2")
	if err != nil {
		return nil, err
	}
	return parseToolsResponse(resp)
}
