package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Eliahhango/Cairn/config"
	"github.com/Eliahhango/Cairn/db"
)

type testEnv struct {
	ts      *httptest.Server
	store   *db.DB
	cfg     config.Config
	token   string
	root    string
	cleanup func()
}

func setupEnv(t *testing.T) *testEnv {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("CAIRN_TEST_DSN"))
	if dsn == "" {
		t.Skip("CAIRN_TEST_DSN not set; skipping PostgreSQL-backed API tests")
	}
	ctx := context.Background()
	store, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if err := store.Migrate(ctx); err != nil {
		store.Close()
		t.Fatalf("migrate: %v", err)
	}
	if _, err := store.Pool.Exec(ctx, `TRUNCATE settings, projects, runs, findings, approvals, artifacts, audit_log, provider_usage, tasks, agent_runs, agents, skills, mcp_servers, custom_tools, llm_profiles, coding_steps, coding_runs, project_sites RESTART IDENTITY CASCADE`); err != nil {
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
		MaxCalls:      1,
		MaxTokens:     100,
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

func (e *testEnv) auth(t *testing.T) {
	t.Helper()
	status, _ := e.do(t, http.MethodPost, "/api/auth/init", "", map[string]any{"password": "correct-horse-battery"})
	if status != http.StatusOK {
		t.Fatalf("init status %d", status)
	}
	status, body := e.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{"password": "correct-horse-battery"})
	if status != http.StatusOK {
		t.Fatalf("login status %d body=%s", status, body)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		t.Fatalf("login token missing: %v %s", err, body)
	}
	e.token = out.Token
}

func (e *testEnv) do(t *testing.T, method, path, token string, body any) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, e.ts.URL+path, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(resp.Body)
	return resp.StatusCode, out.Bytes()
}

func decodeMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
	return m
}

func idOf(t *testing.T, v any) int64 {
	t.Helper()
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("not a number: %#v", v)
	}
	return int64(f)
}

func (e *testEnv) createProject(t *testing.T, slug, template string) int64 {
	t.Helper()
	status, body := e.do(t, http.MethodPost, "/api/projects", e.token, map[string]any{
		"slug": slug, "name": "Test " + slug, "description": "desc", "template": template,
	})
	if status != http.StatusCreated {
		t.Fatalf("create project %s: status=%d body=%s", slug, status, body)
	}
	return idOf(t, decodeMap(t, body)["project"].(map[string]any)["id"])
}

func TestAuthAndProjectLifecycle(t *testing.T) {
	e := setupEnv(t)
	status, body := e.do(t, http.MethodGet, "/api/health", "", nil)
	if status != 200 || decodeMap(t, body)["ok"] != true {
		t.Fatalf("health: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, "/api/auth/status", "", nil)
	if status != 200 || decodeMap(t, body)["initialized"] != false {
		t.Fatalf("auth status: %d %s", status, body)
	}
	if status, _ := e.do(t, http.MethodGet, "/api/projects", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", status)
	}
	e.auth(t)
	if status, _ := e.do(t, http.MethodPost, "/api/auth/init", "", map[string]any{"password": "another-password"}); status != http.StatusForbidden {
		t.Fatalf("expected 403 re-init, got %d", status)
	}
	if status, _ := e.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{"password": "wrong-password"}); status != http.StatusUnauthorized {
		t.Fatalf("expected 401 wrong password, got %d", status)
	}
	if status, _ := e.do(t, http.MethodPost, "/api/projects", e.token, map[string]any{"slug": "../evil", "name": "Evil", "template": "landing"}); status != http.StatusBadRequest {
		t.Fatalf("expected 400 traversal slug, got %d", status)
	}
	id := e.createProject(t, "demo-site", "landing")
	if status, _ := e.do(t, http.MethodPost, "/api/projects", e.token, map[string]any{"slug": "demo-site", "name": "Dup", "template": "landing"}); status != http.StatusConflict {
		t.Fatalf("expected 409 duplicate slug, got %d", status)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/generate", id), e.token, map[string]any{})
	if status != 200 {
		t.Fatalf("generate: %d %s", status, body)
	}
	generated := decodeMap(t, body)
	files := generated["files"].([]any)
	foundIndex := false
	for _, f := range files {
		if f == "index.html" {
			foundIndex = true
		}
	}
	if !foundIndex {
		t.Fatalf("index.html not in generated files: %v", files)
	}
	if _, err := os.Stat(filepath.Join(e.root, "demo-site", "index.html")); err != nil {
		t.Fatalf("generated file missing on disk: %v", err)
	}

	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/run", id), e.token, map[string]any{})
	if status != 200 {
		t.Fatalf("run: %d %s", status, body)
	}
	runOut := decodeMap(t, body)
	run := runOut["run"].(map[string]any)
	approval := runOut["approval"].(map[string]any)
	if run["status"] != "awaiting_approval" {
		t.Fatalf("expected awaiting_approval, got %v", run["status"])
	}
	if approval["action"] != "publish_project" || approval["status"] != "pending" {
		t.Fatalf("unexpected approval %+v", approval)
	}
	// Before approval, nothing may be published.
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/artifacts", id), e.token, nil)
	if status != 200 {
		t.Fatalf("artifacts: %d %s", status, body)
	}
	if arts := decodeMap(t, body)["artifacts"].([]any); len(arts) != 0 {
		t.Fatalf("artifact published before approval: %v", arts)
	}
	if _, err := os.Stat(filepath.Join(e.root, "deployments")); !os.IsNotExist(err) {
		t.Fatalf("deployment directory exists before approval")
	}

	approvalID := idOf(t, approval["id"])
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", approvalID), e.token, map[string]any{"approve": true, "note": "verified"})
	if status != 200 {
		t.Fatalf("decide: %d %s", status, body)
	}
	if decodeMap(t, body)["approval"].(map[string]any)["status"] != "approved" {
		t.Fatalf("approval not approved: %s", body)
	}
	status, _ = e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", approvalID), e.token, map[string]any{"approve": true})
	if status != http.StatusConflict {
		t.Fatalf("expected 409 double decision, got %d", status)
	}
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d", id), e.token, nil)
	if status != 200 {
		t.Fatalf("get project: %d %s", status, body)
	}
	detail := decodeMap(t, body)
	if detail["project"].(map[string]any)["status"] != "published" {
		t.Fatalf("project not published: %v", detail["project"])
	}
	arts := detail["artifacts"].([]any)
	if len(arts) != 1 {
		t.Fatalf("expected 1 artifact, got %v", arts)
	}
	art := arts[0].(map[string]any)
	if art["verified"] != true {
		t.Fatalf("artifact not verified: %v", art)
	}
	if len(art["sha256"].(string)) != 64 {
		t.Fatalf("unexpected sha256: %v", art["sha256"])
	}
	deployDir := filepath.Join(e.root, filepath.FromSlash(art["path"].(string)))
	if _, err := os.Stat(filepath.Join(deployDir, "index.html")); err != nil {
		t.Fatalf("deployment index missing: %v", err)
	}
}

func TestAuditUsesRealFileContent(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	id := e.createProject(t, "vuln-app", "landing")
	if status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/generate", id), e.token, map[string]any{}); status != 200 {
		t.Fatalf("generate: %d %s", status, body)
	}
	// Clean generated scaffold produces zero findings.
	status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/audit", id), e.token, map[string]any{})
	if status != 200 {
		t.Fatalf("audit clean: %d %s", status, body)
	}
	if got := len(decodeMap(t, body)["findings"].([]any)); got != 0 {
		t.Fatalf("expected 0 findings on clean scaffold, got %d: %s", got, body)
	}
	projectDir := filepath.Join(e.root, "vuln-app")
	vuln := "const api_key = \"supersecret_value_12345\";\nconst result = eval(\"1+1\");\n"
	if err := os.WriteFile(filepath.Join(projectDir, "app.js"), []byte(vuln), 0o640); err != nil {
		t.Fatal(err)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/audit", id), e.token, map[string]any{})
	if status != 200 {
		t.Fatalf("audit vuln: %d %s", status, body)
	}
	out := decodeMap(t, body)
	findings := out["findings"].([]any)
	if len(findings) != 2 {
		t.Fatalf("expected 2 findings, got %d: %s", len(findings), body)
	}
	rules := map[string]bool{}
	for _, raw := range findings {
		f := raw.(map[string]any)
		rules[f["rule_id"].(string)] = true
		if f["path"] != "app.js" {
			t.Fatalf("unexpected path: %v", f["path"])
		}
		if !strings.Contains(f["excerpt"].(string), "app.js") && !strings.Contains(f["excerpt"].(string), "eval") && !strings.Contains(f["excerpt"].(string), "api_key") {
			t.Fatalf("missing real excerpt: %v", f["excerpt"])
		}
	}
	if !rules["secret-literal"] || !rules["eval-usage"] {
		t.Fatalf("missing expected rules: %v", rules)
	}
	// Removing the vulnerable file and re-auditing clears stale findings.
	if err := os.Remove(filepath.Join(projectDir, "app.js")); err != nil {
		t.Fatal(err)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/audit", id), e.token, map[string]any{})
	if status != 200 || len(decodeMap(t, body)["findings"].([]any)) != 0 {
		t.Fatalf("stale findings after file removal: %d %s", status, body)
	}
}

func TestRejectPublishAndDeleteApproval(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	id := e.createProject(t, "reject-app", "webapp")
	_, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/run", id), e.token, map[string]any{})
	out := decodeMap(t, body)
	approvalID := idOf(t, out["approval"].(map[string]any)["id"])
	status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", approvalID), e.token, map[string]any{"approve": false, "note": "not ready"})
	if status != 200 || decodeMap(t, body)["approval"].(map[string]any)["status"] != "rejected" {
		t.Fatalf("reject failed: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/artifacts", id), e.token, nil)
	if status != 200 || len(decodeMap(t, body)["artifacts"].([]any)) != 0 {
		t.Fatalf("rejected run produced artifact: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/delete-request", id), e.token, map[string]any{})
	if status != 200 {
		t.Fatalf("delete request: %d %s", status, body)
	}
	delApproval := decodeMap(t, body)["approval"].(map[string]any)
	if delApproval["action"] != "delete_project" {
		t.Fatalf("unexpected action: %v", delApproval["action"])
	}
	delID := idOf(t, delApproval["id"])
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", delID), e.token, map[string]any{"approve": true, "note": "confirmed"})
	if status != 200 {
		t.Fatalf("delete decide: %d %s", status, body)
	}
	if status, _ := e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d", id), e.token, nil); status != http.StatusNotFound {
		t.Fatalf("project should be gone, got %d", status)
	}
	if _, err := os.Stat(filepath.Join(e.root, "reject-app")); !os.IsNotExist(err) {
		t.Fatalf("workspace should be removed after approved delete")
	}
}

func TestPublishVerificationFailureIsNotFaked(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	id := e.createProject(t, "broken-app", "landing")
	_, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/run", id), e.token, map[string]any{})
	approvalID := idOf(t, decodeMap(t, body)["approval"].(map[string]any)["id"])
	if err := os.Remove(filepath.Join(e.root, "broken-app", "index.html")); err != nil {
		t.Fatal(err)
	}
	status, body := e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", approvalID), e.token, map[string]any{"approve": true})
	if status == 200 {
		t.Fatalf("expected publish verification failure, got 200: %s", body)
	}
	if !strings.Contains(string(body), "index.html") {
		t.Fatalf("expected honest index.html verification error, got %s", body)
	}
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/artifacts", id), e.token, nil)
	if status != 200 || len(decodeMap(t, body)["artifacts"].([]any)) != 0 {
		t.Fatalf("failed publish created artifact: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/runs", id), e.token, nil)
	if status != 200 {
		t.Fatalf("runs: %d", status)
	}
	runs := decodeMap(t, body)["runs"].([]any)
	if len(runs) == 0 || runs[0].(map[string]any)["status"] != "failed" {
		t.Fatalf("expected failed run: %s", body)
	}
}

func TestAuditLogHashChain(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	id := e.createProject(t, "chain-app", "landing")
	e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/run", id), e.token, map[string]any{})
	status, body := e.do(t, http.MethodGet, "/api/audit-log?limit=100", e.token, nil)
	if status != 200 {
		t.Fatalf("audit log: %d %s", status, body)
	}
	var resp struct {
		Entries []struct {
			Actor    string          `json:"actor"`
			Action   string          `json:"action"`
			Target   string          `json:"target"`
			Detail   json.RawMessage `json:"detail"`
			PrevHash string          `json:"prev_hash"`
			Hash     string          `json:"hash"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Entries) < 3 {
		t.Fatalf("expected audit entries, got %d", len(resp.Entries))
	}
	var prev string
	for i := len(resp.Entries) - 1; i >= 0; i-- {
		en := resp.Entries[i]
		if en.PrevHash != prev {
			t.Fatalf("chain link broken at entry %d: prev=%q want=%q", i, en.PrevHash, prev)
		}
		sum := sha256.New()
		sum.Write([]byte(prev))
		sum.Write([]byte("\n" + en.Actor + "\n" + en.Action + "\n" + en.Target + "\n"))
		sum.Write(en.Detail)
		if got := hex.EncodeToString(sum.Sum(nil)); got != en.Hash {
			t.Fatalf("hash mismatch for action %s: got %s want %s detail=%s", en.Action, en.Hash, got, en.Detail)
		}
		prev = en.Hash
	}
}

func TestProviderUnconfiguredIsExplicit(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	status, body := e.do(t, http.MethodGet, "/api/provider/status", e.token, nil)
	if status != 200 {
		t.Fatalf("status: %d %s", status, body)
	}
	p := decodeMap(t, body)["provider"].(map[string]any)
	if p["configured"] != false {
		t.Fatalf("expected unconfigured provider: %v", p)
	}
	status, body = e.do(t, http.MethodPost, "/api/provider/test", e.token, map[string]any{})
	if status != http.StatusServiceUnavailable || !strings.Contains(strings.ToLower(string(body)), "not configured") {
		t.Fatalf("expected explicit 503 not configured, got %d %s", status, body)
	}
}

func TestAuthMissingBodyAndUnknownFieldRejected(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)
	status, _ := e.do(t, http.MethodPost, "/api/projects", e.token, map[string]any{"slug": "x-app", "name": "X", "template": "landing", "extra": true})
	if status != http.StatusBadRequest {
		t.Fatalf("expected 400 unknown field, got %d", status)
	}
}
