package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Eliahhango/Cairn/config"
	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
)

func setupLLMEnv(t *testing.T, baseURL string) *testEnv {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("CAIRN_TEST_DSN"))
	if dsn == "" {
		t.Skip("CAIRN_TEST_DSN not set; skipping PostgreSQL-backed API tests")
	}
	t.Setenv("CAIRN_LLM_API_KEY", "test-key")
	ctx := context.Background()
	store, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := store.Migrate(ctx); err != nil {
		store.Close()
		t.Fatalf("migrate: %v", err)
	}
	if _, err := store.Pool.Exec(ctx, `TRUNCATE settings, projects, runs, findings, approvals, artifacts, audit_log, provider_usage, tasks, agent_runs, agents, skills, mcp_servers, custom_tools, llm_profiles, coding_steps, coding_runs RESTART IDENTITY CASCADE`); err != nil {
		store.Close()
		t.Fatalf("truncate: %v", err)
	}
	if err := store.SeedBuiltins(ctx); err != nil {
		store.Close()
		t.Fatalf("seed builtins: %v", err)
	}
	dir := t.TempDir()
	cfg := config.Config{
		BaseDir:       dir,
		WorkspaceRoot: filepath.Join(dir, "workspaces"),
		JWTKeyPath:    filepath.Join(dir, "jwt.key"),
		MaxSteps:      20,
		MaxBodyBytes:  1 << 20,
		MaxCalls:      4,
		MaxTokens:     4000,
		LLMBaseURL:    baseURL,
		LLMModel:      "test-model",
	}
	if err := os.MkdirAll(cfg.WorkspaceRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	srv, err := New(cfg, store)
	if err != nil {
		store.Close()
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	env := &testEnv{ts: ts, store: store, cfg: cfg, root: cfg.WorkspaceRoot}
	env.cleanup = func() {
		ts.Close()
		store.Close()
	}
	t.Cleanup(env.cleanup)
	return env
}

func TestTaskLifecycleExecutesRealPipeline(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	pid := e.createProject(t, "task-proj", "landing")

	status, body := e.do(t, http.MethodPost, "/api/tasks", e.token, map[string]any{
		"title": "Run real pipeline", "description": "desc", "project_id": pid, "action": "pipeline", "priority": 2,
	})
	if status != http.StatusCreated {
		t.Fatalf("create task: %d %s", status, body)
	}
	task := decodeMap(t, body)["task"].(map[string]any)
	tid := int64(task["id"].(float64))
	if task["status"] != "pending" {
		t.Fatalf("expected pending task, got %v", task["status"])
	}

	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/tasks/%d/run", tid), e.token, map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("run task: %d %s", status, body)
	}
	task = decodeMap(t, body)["task"].(map[string]any)
	if task["status"] != "completed" || task["result"] == "" || task["approval_id"] == nil {
		t.Fatalf("unexpected completed task: %s", body)
	}

	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/tasks/%d/archive", tid), e.token, map[string]any{})
	if status != http.StatusOK || decodeMap(t, body)["task"].(map[string]any)["status"] != "archived" {
		t.Fatalf("archive: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/tasks/%d/restore", tid), e.token, map[string]any{})
	if status != http.StatusOK || decodeMap(t, body)["task"].(map[string]any)["status"] != "completed" {
		t.Fatalf("restore: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/tasks/%d/run", tid), e.token, map[string]any{})
	if status != http.StatusConflict {
		t.Fatalf("expected conflict running completed task: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodDelete, fmt.Sprintf("/api/tasks/%d", tid), e.token, nil)
	if status != http.StatusOK {
		t.Fatalf("delete: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, "/api/tasks", e.token, nil)
	if status != http.StatusOK {
		t.Fatalf("list: %d %s", status, body)
	}
	if len(decodeMap(t, body)["tasks"].([]any)) != 0 {
		t.Fatalf("expected no tasks after delete: %s", body)
	}
}

func TestAgentRunUsesSkillAndProjectContext(t *testing.T) {
	var mu sync.Mutex
	var lastPrompt string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		lastPrompt = req.Messages[len(req.Messages)-1].Content
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"test-model","choices":[{"message":{"content":"Run complete"}}],"usage":{"total_tokens":11}}`))
	}))
	defer fake.Close()

	e := setupLLMEnv(t, fake.URL)
	e.auth(t)
	pid := e.createProject(t, "agent-proj", "landing")
	status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/generate", pid), e.token, map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("generate: %d %s", status, body)
	}
	// Give the project real bytes to snapshot.
	status, body = e.do(t, http.MethodPost, "/api/skills", e.token, map[string]any{
		"key": "test-skill", "name": "Test skill", "description": "d", "content": "SKILL-MARKER-XYZ", "enabled": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("create skill: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, "/api/agents/code_reviewer/run", e.token, map[string]any{
		"project_id": pid, "skill_key": "test-skill", "input": "Check everything",
	})
	if status != http.StatusOK {
		t.Fatalf("run agent: %d %s", status, body)
	}
	run := decodeMap(t, body)["run"].(map[string]any)
	if run["status"] != "completed" || run["output"] != "Run complete" || run["total_tokens"].(float64) != 11 {
		t.Fatalf("unexpected run: %s", body)
	}
	mu.Lock()
	prompt := lastPrompt
	mu.Unlock()
	for _, want := range []string{"SKILL-MARKER-XYZ", "Real project context", "Check everything"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("agent prompt missing %q: %s", want, prompt)
		}
	}
	status, body = e.do(t, http.MethodGet, "/api/agents/code_reviewer/runs", e.token, nil)
	if status != http.StatusOK || len(decodeMap(t, body)["runs"].([]any)) != 1 {
		t.Fatalf("runs: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, "/api/provider/usage", e.token, nil)
	if status != http.StatusOK || len(decodeMap(t, body)["usage"].([]any)) != 1 {
		t.Fatalf("usage: %d %s", status, body)
	}
	status, _ = e.do(t, http.MethodDelete, "/api/agents/code_reviewer", e.token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("built-in agent delete should be rejected, got %d", status)
	}
}

func TestAgentUnconfiguredReturns503AndPersistsFailure(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	status, body := e.do(t, http.MethodPost, "/api/agents/code_reviewer/run", e.token, map[string]any{"input": "hello"})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, "/api/agents/code_reviewer/runs", e.token, nil)
	if status != http.StatusOK {
		t.Fatalf("runs: %d %s", status, body)
	}
	runs := decodeMap(t, body)["runs"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["status"] != "failed" {
		t.Fatalf("expected persisted failed run: %s", body)
	}
}

func TestMCPRefreshAndCustomToolTest(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	mcpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		result := map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}}
		if req.Method == "tools/list" {
			result = map[string]any{"tools": []map[string]any{{"name": "echo", "description": "Echo tool"}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer mcpSrv.Close()

	status, body := e.do(t, http.MethodPost, "/api/mcp", e.token, map[string]any{
		"name": "test-mcp", "transport": "http", "url": mcpSrv.URL, "enabled": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("create mcp: %d %s", status, body)
	}
	id := int64(decodeMap(t, body)["server"].(map[string]any)["id"].(float64))
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/mcp/%d/refresh", id), e.token, map[string]any{})
	if status != http.StatusOK {
		t.Fatalf("refresh mcp: %d %s", status, body)
	}
	if len(decodeMap(t, body)["tools"].([]any)) != 1 {
		t.Fatalf("expected 1 tool: %s", body)
	}

	toolSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"echo":"` + r.URL.Query().Get("q") + `"}`))
	}))
	defer toolSrv.Close()
	status, body = e.do(t, http.MethodPost, "/api/tools/custom", e.token, map[string]any{
		"key": "echo-tool", "name": "Echo", "description": "d", "method": "GET",
		"url": toolSrv.URL + "/echo?q={{q}}", "headers": map[string]string{"Accept": "application/json"},
		"body_template": "", "enabled": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("create tool: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, "/api/tools/custom/echo-tool/test", e.token, map[string]any{
		"params": map[string]any{"q": "real"},
	})
	if status != http.StatusOK {
		t.Fatalf("test tool: %d %s", status, body)
	}
	res := decodeMap(t, body)["result"].(map[string]any)
	if res["status"].(float64) != 200 || !strings.Contains(res["body"].(string), `"real"`) {
		t.Fatalf("unexpected tool result: %s", body)
	}
	status, body = e.do(t, http.MethodGet, "/api/tools", e.token, nil)
	if status != http.StatusOK || len(decodeMap(t, body)["custom"].([]any)) != 1 {
		t.Fatalf("list tools: %d %s", status, body)
	}
}

func TestSettingsLogsAndPassword(t *testing.T) {
	log.SetOutput(logbuf.NewWriter(os.Stderr, logbuf.Default))
	e := setupEnv(t)
	e.auth(t)

	status, body := e.do(t, http.MethodPut, "/api/settings", e.token, map[string]any{
		"pipeline_max_steps": 7, "default_project_template": "webapp",
	})
	if status != http.StatusOK {
		t.Fatalf("put settings: %d %s", status, body)
	}
	settings := decodeMap(t, body)
	if settings["pipeline_max_steps"].(float64) != 7 || settings["default_project_template"] != "webapp" {
		t.Fatalf("unexpected settings: %s", body)
	}
	if strings.Contains(string(body), "password_hash") || strings.Contains(string(body), "bcrypt") {
		t.Fatalf("settings leaked secrets: %s", body)
	}
	// Empty template should use persisted default.
	status, body = e.do(t, http.MethodPost, "/api/projects", e.token, map[string]any{
		"slug": "defaulted", "name": "Defaulted", "description": "", "template": "",
	})
	if status != http.StatusCreated {
		t.Fatalf("create defaulted project: %d %s", status, body)
	}
	if decodeMap(t, body)["project"].(map[string]any)["template"] != "webapp" {
		t.Fatalf("default template not applied: %s", body)
	}

	status, body = e.do(t, http.MethodGet, "/api/logs?limit=100", e.token, nil)
	if status != http.StatusOK {
		t.Fatalf("logs: %d %s", status, body)
	}
	if len(decodeMap(t, body)["lines"].([]any)) == 0 {
		t.Fatalf("expected real server log lines: %s", body)
	}

	status, body = e.do(t, http.MethodPost, "/api/settings/password", e.token, map[string]any{
		"current_password": "wrong", "new_password": "new-correct-horse-battery",
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong current password should 401: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, "/api/settings/password", e.token, map[string]any{
		"current_password": "correct-horse-battery", "new_password": "new-correct-horse-battery",
	})
	if status != http.StatusOK {
		t.Fatalf("change password: %d %s", status, body)
	}
	status, _ = e.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{"password": "correct-horse-battery"})
	if status != http.StatusUnauthorized {
		t.Fatalf("old password should be rejected, got %d", status)
	}
	status, body = e.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{"password": "new-correct-horse-battery"})
	if status != http.StatusOK {
		t.Fatalf("new password login: %d %s", status, body)
	}
}

// silence unused import if future edits drop db usage.
var _ = db.ErrNotFound
