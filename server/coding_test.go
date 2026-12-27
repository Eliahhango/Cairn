package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func fakeOpenAIChat(t *testing.T, handler func(prompt string) (content string, tokens int)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/models":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"zeta-model"},{"id":"alpha-model"},{"id":"alpha-model"}]}`))
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			var req struct {
				Model    string `json:"model"`
				Messages []struct {
					Content string `json:"content"`
				} `json:"messages"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode chat request: %v", err)
			}
			prompt := ""
			if len(req.Messages) > 0 {
				prompt = req.Messages[len(req.Messages)-1].Content
			}
			content, tokens := handler(prompt)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model":   req.Model,
				"choices": []map[string]any{{"message": map[string]any{"content": content}}},
				"usage":   map[string]any{"total_tokens": tokens},
			})
		default:
			http.NotFound(w, r)
		}
	}))
}

func (e *testEnv) createProfile(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	status, body := e.do(t, http.MethodPost, "/api/llm/profiles", e.token, payload)
	if status != http.StatusCreated {
		t.Fatalf("create profile: status=%d body=%s", status, body)
	}
	return decodeMap(t, body)
}

func (e *testEnv) waitCodingRun(t *testing.T, id int64, timeout time.Duration, want ...string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last map[string]any
	for time.Now().Before(deadline) {
		status, body := e.do(t, http.MethodGet, fmt.Sprintf("/api/coding/runs/%d", id), e.token, nil)
		if status != http.StatusOK {
			t.Fatalf("get coding run: %d %s", status, body)
		}
		last = decodeMap(t, body)
		run := last["run"].(map[string]any)
		got := fmt.Sprint(run["status"])
		for _, w := range want {
			if got == w {
				return last
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("coding run #%d did not reach %v; last=%v", id, want, last)
	return nil
}

func TestLLMProfileLifecycleAndHotReload(t *testing.T) {
	var mu sync.Mutex
	var openAIHits int
	var lastAuth string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/models":
			mu.Lock()
			lastAuth = r.Header.Get("Authorization")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"data":[{"id":"zeta-model"},{"id":"alpha-model"},{"id":"alpha-model"}]}`))
		case "/chat/completions":
			mu.Lock()
			openAIHits++
			lastAuth = r.Header.Get("Authorization")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"model":"model-a","choices":[{"message":{"content":"OK"}}],"usage":{"total_tokens":4}}`))
		case "/v1/messages":
			if r.Header.Get("x-api-key") != "anthropic-secret" || r.Header.Get("anthropic-version") == "" {
				t.Errorf("missing anthropic headers: %v", r.Header)
			}
			_, _ = w.Write([]byte(`{"model":"claude-x","content":[{"type":"text","text":"claude OK"}],"usage":{"input_tokens":2,"output_tokens":2}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	e := setupEnv(t)
	e.auth(t)

	// Validation: remote endpoint without key is rejected; unknown format rejected.
	status, body := e.do(t, http.MethodPost, "/api/llm/profiles", e.token, map[string]any{
		"name": "Remote", "format": "openai", "base_url": "https://api.openai.com/v1", "model": "gpt-x", "api_key": "", "max_tokens": 0,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing key, got %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, "/api/llm/profiles", e.token, map[string]any{
		"name": "Bad", "format": "grpc", "base_url": fake.URL, "model": "x", "api_key": "k", "max_tokens": 0,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 for bad format, got %d %s", status, body)
	}

	// First profile auto-activates, never returns the key.
	created := e.createProfile(t, map[string]any{
		"name": "Primary", "format": "openai", "base_url": fake.URL, "model": "model-a",
		"api_key": "sk-secret-1234", "max_tokens": 2048, "activate": false,
	})
	rawProfile, _ := json.Marshal(created)
	if strings.Contains(string(rawProfile), "sk-secret-1234") {
		t.Fatalf("API key leaked in response: %s", rawProfile)
	}
	p1 := created["profile"].(map[string]any)
	p1ID := idOf(t, p1["id"])
	if p1["is_active"] != true || p1["api_key_hint"] != "…1234" || p1["model"] != "model-a" {
		t.Fatalf("unexpected first profile: %s", rawProfile)
	}
	prov := created["provider"].(map[string]any)
	if prov["configured"] != true || prov["source"] != "profile" || prov["profile_name"] != "Primary" || prov["model"] != "model-a" {
		t.Fatalf("unexpected provider status: %v", prov)
	}

	status, body = e.do(t, http.MethodGet, "/api/llm/profiles", e.token, nil)
	if status != 200 || strings.Contains(string(body), "sk-secret-1234") {
		t.Fatalf("list profiles leaked key or failed: %d %s", status, body)
	}
	list := decodeMap(t, body)
	if idOf(t, list["active_id"]) != p1ID || len(list["profiles"].([]any)) != 1 {
		t.Fatalf("unexpected list: %s", body)
	}

	// Active test call uses stored key and records usage.
	status, body = e.do(t, http.MethodPost, "/api/llm/test", e.token, map[string]any{})
	if status != 200 {
		t.Fatalf("test active: %d %s", status, body)
	}
	if decodeMap(t, body)["result"].(map[string]any)["content"] != "OK" {
		t.Fatalf("unexpected test result: %s", body)
	}
	mu.Lock()
	auth := lastAuth
	hits := openAIHits
	mu.Unlock()
	if auth != "Bearer sk-secret-1234" || hits != 1 {
		t.Fatalf("stored key not used: auth=%q hits=%d", auth, hits)
	}

	// Model discovery uses stored profile credentials and dedupes/sorts.
	status, body = e.do(t, http.MethodPost, "/api/llm/models", e.token, map[string]any{"profile_id": p1ID})
	if status != 200 {
		t.Fatalf("models: %d %s", status, body)
	}
	models := decodeMap(t, body)["models"].([]any)
	if len(models) != 2 || models[0] != "alpha-model" || models[1] != "zeta-model" {
		t.Fatalf("unexpected models: %s", body)
	}

	// Second profile (Anthropic) activates immediately without restart.
	created2 := e.createProfile(t, map[string]any{
		"name": "Claude", "format": "anthropic", "base_url": fake.URL, "model": "claude-x",
		"api_key": "anthropic-secret", "max_tokens": 0, "activate": true,
	})
	p2 := created2["profile"].(map[string]any)
	p2ID := idOf(t, p2["id"])
	prov = created2["provider"].(map[string]any)
	if prov["format"] != "anthropic" || prov["model"] != "claude-x" || prov["profile_name"] != "Claude" || prov["source"] != "profile" {
		t.Fatalf("provider not hot-reloaded: %v", prov)
	}
	status, body = e.do(t, http.MethodPost, "/api/llm/test", e.token, map[string]any{})
	if status != 200 || !strings.Contains(string(body), "claude OK") {
		t.Fatalf("anthropic test: %d %s", status, body)
	}

	// Editing profile 1 and activating it preserves the stored key when blank.
	status, body = e.do(t, http.MethodPut, fmt.Sprintf("/api/llm/profiles/%d", p1ID), e.token, map[string]any{
		"name": "Primary edited", "format": "openai", "base_url": fake.URL, "model": "model-b",
		"api_key": "", "clear_api_key": false, "max_tokens": 1024, "activate": true,
	})
	if status != 200 {
		t.Fatalf("update: %d %s", status, body)
	}
	updated := decodeMap(t, body)["profile"].(map[string]any)
	if updated["api_key_hint"] != "…1234" || updated["model"] != "model-b" || updated["is_active"] != true {
		t.Fatalf("unexpected updated profile: %s", body)
	}
	status, body = e.do(t, http.MethodPost, "/api/llm/test", e.token, map[string]any{"profile_id": p1ID})
	if status != 200 {
		t.Fatalf("test profile after blank key update: %d %s", status, body)
	}
	mu.Lock()
	auth = lastAuth
	mu.Unlock()
	if auth != "Bearer sk-secret-1234" {
		t.Fatalf("stored key was not preserved: %q", auth)
	}

	// Deleting the active profile is refused; after activating another it works.
	if status, body := e.do(t, http.MethodDelete, fmt.Sprintf("/api/llm/profiles/%d", p1ID), e.token, nil); status != http.StatusConflict {
		t.Fatalf("expected 409 deleting active, got %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/llm/profiles/%d/activate", p2ID), e.token, map[string]any{})
	if status != 200 {
		t.Fatalf("activate: %d %s", status, body)
	}
	if prov := decodeMap(t, body)["provider"].(map[string]any); prov["profile_name"] != "Claude" || prov["model"] != "claude-x" {
		t.Fatalf("activate did not hot-reload: %s", body)
	}
	if status, body := e.do(t, http.MethodDelete, fmt.Sprintf("/api/llm/profiles/%d", p1ID), e.token, nil); status != 200 {
		t.Fatalf("delete: %d %s", status, body)
	}

	// Keyless local Ollama profile is accepted.
	createdLocal := e.createProfile(t, map[string]any{
		"name": "Local", "format": "ollama", "base_url": "http://127.0.0.1:11434", "model": "llama3", "max_tokens": 0,
	})
	if createdLocal["profile"].(map[string]any)["api_key_hint"] != "" {
		t.Fatalf("unexpected local key hint: %v", createdLocal)
	}

	// Audit trail exists for profile actions.
	status, body = e.do(t, http.MethodGet, "/api/audit-log?limit=50", e.token, nil)
	if status != 200 || !strings.Contains(string(body), "llm.profile.create") || !strings.Contains(string(body), "llm.profile.activate") {
		t.Fatalf("audit log missing llm actions: %d %s", status, body)
	}
}

func TestCodingRunAppliesWorkspaceChangesAndPublishesAfterApproval(t *testing.T) {
	fake := fakeOpenAIChat(t, func(prompt string) (string, int) {
		plan := map[string]any{
			"summary": "Added the coded landing page and a notes file",
			"done":    true,
			"actions": []map[string]any{
				{"op": "write", "path": "index.html", "content": "<!doctype html><html><body><h1>Cairn coded</h1></body></html>\n"},
				{"op": "write", "path": "notes/implemented.txt", "content": "real change from a real model reply\n"},
			},
		}
		raw, _ := json.Marshal(plan)
		return string(raw), 37
	})
	defer fake.Close()

	e := setupEnv(t)
	e.auth(t)
	e.createProfile(t, map[string]any{
		"name": "Coding", "format": "openai", "base_url": fake.URL, "model": "code-model",
		"api_key": "sk-coding", "max_tokens": 4096, "activate": true,
	})
	pid := e.createProject(t, "coding-proj", "landing")
	if status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/generate", pid), e.token, map[string]any{}); status != 200 {
		t.Fatalf("generate: %d %s", status, body)
	}

	status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/coding-runs", pid), e.token, map[string]any{
		"goal": "Replace the landing page with a coded result", "instructions": "Keep it single file", "max_steps": 3,
	})
	if status != http.StatusAccepted {
		t.Fatalf("start coding: %d %s", status, body)
	}
	runID := idOf(t, decodeMap(t, body)["run"].(map[string]any)["id"])

	detail := e.waitCodingRun(t, runID, 10*time.Second, "awaiting_approval")
	run := detail["run"].(map[string]any)
	steps := detail["steps"].([]any)
	if len(steps) != 1 || steps[0].(map[string]any)["status"] != "completed" {
		t.Fatalf("unexpected steps: %v", steps)
	}
	if run["steps_used"].(float64) != 1 || run["files_changed"].(float64) != 2 || run["total_tokens"].(float64) != 37 {
		t.Fatalf("unexpected run counters: %v", run)
	}
	if run["approval_id"] == nil || run["run_id"] == nil {
		t.Fatalf("missing approval/run ids on coding run: %v", run)
	}
	step := steps[0].(map[string]any)
	if step["diff"] == "" || !strings.Contains(step["diff"].(string), "+++ b/index.html") {
		t.Fatalf("missing diff in persisted step: %v", step)
	}
	changes := step["files_changed"].([]any)
	if len(changes) != 2 {
		t.Fatalf("expected 2 file changes: %v", changes)
	}
	onDisk, err := os.ReadFile(filepath.Join(e.root, "coding-proj", "index.html"))
	if err != nil || !strings.Contains(string(onDisk), "Cairn coded") {
		t.Fatalf("workspace file not updated: %q %v", onDisk, err)
	}
	if _, err := os.Stat(filepath.Join(e.root, "coding-proj", "notes", "implemented.txt")); err != nil {
		t.Fatalf("new nested file missing: %v", err)
	}

	// Nothing is published before human approval.
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/artifacts", pid), e.token, nil)
	if status != 200 || len(decodeMap(t, body)["artifacts"].([]any)) != 0 {
		t.Fatalf("artifact exists before approval: %d %s", status, body)
	}

	approvalID := idOf(t, run["approval_id"])
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", approvalID), e.token, map[string]any{
		"approve": true, "note": "reviewed coding diff",
	})
	if status != 200 {
		t.Fatalf("approve: %d %s", status, body)
	}
	detail = e.waitCodingRun(t, runID, 5*time.Second, "published")
	if detail["run"].(map[string]any)["status"] != "published" {
		t.Fatalf("coding run not published: %v", detail)
	}
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d", pid), e.token, nil)
	if status != 200 {
		t.Fatalf("project detail: %d %s", status, body)
	}
	arts := decodeMap(t, body)["artifacts"].([]any)
	if len(arts) != 1 || arts[0].(map[string]any)["verified"] != true {
		t.Fatalf("expected one verified artifact: %s", body)
	}
	deployDir := filepath.Join(e.root, filepath.FromSlash(arts[0].(map[string]any)["path"].(string)))
	deployed, err := os.ReadFile(filepath.Join(deployDir, "index.html"))
	if err != nil || !strings.Contains(string(deployed), "Cairn coded") {
		t.Fatalf("published artifact missing coded file: %q %v", deployed, err)
	}

	// Listing and filtering by project expose the persisted run.
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/coding/runs?project_id=%d", pid), e.token, nil)
	if status != 200 || len(decodeMap(t, body)["runs"].([]any)) != 1 {
		t.Fatalf("list coding runs: %d %s", status, body)
	}
}

func TestCodingRunRejectedApprovalAndInvalidPlanAreHonest(t *testing.T) {
	var replyMu sync.Mutex
	reply := ""
	setReply := func(s string) {
		replyMu.Lock()
		reply = s
		replyMu.Unlock()
	}
	fake := fakeOpenAIChat(t, func(prompt string) (string, int) {
		replyMu.Lock()
		defer replyMu.Unlock()
		return reply, 9
	})
	defer fake.Close()

	e := setupEnv(t)
	e.auth(t)
	e.createProfile(t, map[string]any{
		"name": "Reject", "format": "openai", "base_url": fake.URL, "model": "m",
		"api_key": "k", "max_tokens": 0, "activate": true,
	})
	pid := e.createProject(t, "reject-proj", "landing")
	if status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/generate", pid), e.token, map[string]any{}); status != 200 {
		t.Fatalf("generate: %d %s", status, body)
	}

	setReply(`{"summary":"write one file","done":true,"actions":[{"op":"write","path":"extra.txt","content":"extra"}]}`)
	status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/coding-runs", pid), e.token, map[string]any{
		"goal": "Add extra", "max_steps": 2,
	})
	if status != http.StatusAccepted {
		t.Fatalf("start: %d %s", status, body)
	}
	runID := idOf(t, decodeMap(t, body)["run"].(map[string]any)["id"])
	detail := e.waitCodingRun(t, runID, 10*time.Second, "awaiting_approval")
	approvalID := idOf(t, detail["run"].(map[string]any)["approval_id"])
	if status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", approvalID), e.token, map[string]any{
		"approve": false, "note": "not this time",
	}); status != 200 {
		t.Fatalf("reject approval: %d %s", status, body)
	}
	detail = e.waitCodingRun(t, runID, 5*time.Second, "rejected")
	if detail["run"].(map[string]any)["error"] == "" {
		t.Fatalf("rejected run should carry reason: %v", detail)
	}
	if _, err := os.Stat(filepath.Join(e.root, "deployments")); !os.IsNotExist(err) {
		t.Fatalf("deployment directory appeared after rejection")
	}

	// Malformed model reply fails visibly and records a failed step.
	setReply("I could not produce JSON, sorry.")
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/coding-runs", pid), e.token, map[string]any{
		"goal": "Do something", "max_steps": 2,
	})
	if status != http.StatusAccepted {
		t.Fatalf("start invalid: %d %s", status, body)
	}
	badRunID := idOf(t, decodeMap(t, body)["run"].(map[string]any)["id"])
	detail = e.waitCodingRun(t, badRunID, 10*time.Second, "failed")
	badRun := detail["run"].(map[string]any)
	if !strings.Contains(fmt.Sprint(badRun["error"]), "valid action plan") {
		t.Fatalf("unexpected failure error: %v", badRun)
	}
	steps := detail["steps"].([]any)
	if len(steps) != 1 || steps[0].(map[string]any)["status"] != "failed" {
		t.Fatalf("expected one failed step: %v", steps)
	}
}

func TestCodingRunUnconfiguredCancelAndConflict(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	pid := e.createProject(t, "plain-proj", "landing")

	status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/coding-runs", pid), e.token, map[string]any{
		"goal": "Anything", "max_steps": 2,
	})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 unconfigured, got %d %s", status, body)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	handlerDone := make(chan struct{})
	var once sync.Once
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			once.Do(func() { close(started) })
			<-release
			content, _ := json.Marshal(map[string]any{
				"summary": "should not apply",
				"done":    true,
				"actions": []map[string]any{{"op": "write", "path": "cancelled.txt", "content": "nope"}},
			})
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "slow", "choices": []map[string]any{{"message": map[string]any{"content": string(content)}}},
				"usage": map[string]any{"total_tokens": 3},
			})
			close(handlerDone)
			return
		}
		http.NotFound(w, r)
	}))
	defer fake.Close()
	e.createProfile(t, map[string]any{
		"name": "Slow", "format": "openai", "base_url": fake.URL, "model": "slow",
		"api_key": "k", "max_tokens": 0, "activate": true,
	})

	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/coding-runs", pid), e.token, map[string]any{
		"goal": "Slow change", "max_steps": 2,
	})
	if status != http.StatusAccepted {
		t.Fatalf("start slow: %d %s", status, body)
	}
	runID := idOf(t, decodeMap(t, body)["run"].(map[string]any)["id"])

	// A second active run for the same project is refused.
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/coding-runs", pid), e.token, map[string]any{
		"goal": "Duplicate", "max_steps": 2,
	})
	if status != http.StatusConflict {
		t.Fatalf("expected 409 duplicate active run, got %d %s", status, body)
	}

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("coding run never reached the model")
	}
	e.waitCodingRun(t, runID, 5*time.Second, "running")
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/coding/runs/%d/cancel", runID), e.token, map[string]any{})
	if status != 200 || decodeMap(t, body)["run"].(map[string]any)["status"] != "cancelled" {
		t.Fatalf("cancel: %d %s", status, body)
	}
	close(release)
	select {
	case <-handlerDone:
	case <-time.After(5 * time.Second):
		t.Fatal("model handler did not finish")
	}
	time.Sleep(100 * time.Millisecond)

	detail := e.waitCodingRun(t, runID, 3*time.Second, "cancelled")
	if len(detail["steps"].([]any)) != 0 {
		t.Fatalf("cancelled run recorded steps: %v", detail)
	}
	if _, err := os.Stat(filepath.Join(e.root, "plain-proj", "cancelled.txt")); !os.IsNotExist(err) {
		t.Fatalf("cancelled run applied workspace change")
	}
	if status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/coding/runs/%d/cancel", runID), e.token, map[string]any{}); status != http.StatusConflict {
		t.Fatalf("expected 409 cancelling finished run, got %d %s", status, body)
	}
}

func TestAgentAndProviderTestUsePerRunBudgets(t *testing.T) {
	var requests int
	var mu sync.Mutex
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"test-model","choices":[{"message":{"content":"Run complete"}}],"usage":{"total_tokens":2}}`))
	}))
	defer fake.Close()
	// setupLLMEnv configures MaxCalls=4 for the shared manager. Per-run clones
	// must allow more runs than that without exhausting a process-wide budget.
	e := setupLLMEnv(t, fake.URL)
	e.auth(t)
	for i := 0; i < 6; i++ {
		status, body := e.do(t, http.MethodPost, "/api/agents/code_reviewer/run", e.token, map[string]any{"input": "hello"})
		if status != http.StatusOK {
			t.Fatalf("agent run %d failed: %d %s", i+1, status, body)
		}
	}
	status, body := e.do(t, http.MethodPost, "/api/provider/test", e.token, map[string]any{"prompt": "ping"})
	if status != http.StatusOK {
		t.Fatalf("provider test after many runs failed: %d %s", status, body)
	}
	mu.Lock()
	got := requests
	mu.Unlock()
	if got != 7 {
		t.Fatalf("expected 7 real requests, got %d", got)
	}
	status, body = e.do(t, http.MethodGet, "/api/provider/usage?limit=100", e.token, nil)
	if status != 200 || len(decodeMap(t, body)["usage"].([]any)) != 7 {
		t.Fatalf("expected 7 persisted usage rows: %d %s", status, body)
	}
}
