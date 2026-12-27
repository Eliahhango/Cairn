package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestListToolsHTTPJSONAndSSE(t *testing.T) {
	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode rpc: %v", err)
			return
		}
		w.Header().Set("Mcp-Session-Id", "sess-1")
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		if req.Method == "initialize" {
			result = map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{}}
		} else {
			result = map[string]any{"tools": []map[string]any{{"name": "lookup", "description": "Lookup a record"}}}
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}
		b, _ := json.Marshal(resp)
		if mode == "sse" {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: message\ndata: " + string(b) + "\n\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	for _, m := range []string{"json", "sse"} {
		mode = m
		tools, err := ListTools(context.Background(), Config{Transport: "http", URL: srv.URL})
		if err != nil {
			t.Fatalf("mode %s: %v", m, err)
		}
		if len(tools) != 1 || tools[0].Name != "lookup" {
			t.Fatalf("mode %s unexpected tools %+v", m, tools)
		}
	}
}

func TestListToolsStdio(t *testing.T) {
	if os.Getenv("MCP_HELPER") == "1" {
		runHelperServer()
		return
	}
	// Re-exec the test binary as a small newline-delimited JSON-RPC MCP server.
	tools, err := ListTools(context.Background(), Config{
		Transport: "stdio",
		Command:   os.Args[0],
		Args:      []string{"-test.run=TestListToolsStdio"},
		Env:       map[string]string{"MCP_HELPER": "1"},
	})
	if err != nil {
		t.Fatalf("stdio list tools: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "echo_tool" {
		t.Fatalf("unexpected tools: %+v", tools)
	}
}

func runHelperServer() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), maxResponse)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(sc.Bytes(), &req) != nil {
			continue
		}
		if req.Method == "notifications/initialized" {
			continue
		}
		switch req.Method {
		case "initialize":
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{}}})
		case "tools/list":
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"tools": []map[string]any{{"name": "echo_tool", "description": "Echo"}}}})
		}
	}
}
