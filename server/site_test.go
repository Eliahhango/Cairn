package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestWebsiteBuilderLifecycleAndPreview(t *testing.T) {
	e := setupEnv(t)
	e.auth(t)

	status, body := e.do(t, http.MethodPost, "/api/projects", e.token, map[string]any{
		"slug": "site-demo", "name": "Site Demo", "description": "Website builder test", "template": "landing",
	})
	if status != http.StatusCreated {
		t.Fatalf("create project: %d %s", status, body)
	}
	projectID := idOf(t, decodeMap(t, body)["project"].(map[string]any)["id"])

	// Fresh project returns defaults and no saved brief.
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/site", projectID), e.token, nil)
	if status != http.StatusOK {
		t.Fatalf("get site: %d %s", status, body)
	}
	state := decodeMap(t, body)
	if state["saved"] != false || state["has_index"] != false || state["brief"].(map[string]any)["style"] != "clean" {
		t.Fatalf("unexpected initial site state: %s", body)
	}

	brief := map[string]any{
		"name":     "Harbor Coffee",
		"tagline":  "Small-batch coffee roasted weekly",
		"summary":  "Neighborhood roastery with beans and brew guides.",
		"about":    "We started in 2024 and roast in small batches.\n\nCome say hello.",
		"cta":      "Visit us",
		"email":    "hello@harbor.example",
		"location": "12 Dock Street",
		"accent":   "#b45309",
		"style":    "warm",
		"mode":     "auto",
		"font":     "serif",
		"footer":   "Harbor Coffee",
		"pages":    []string{"about", "services", "contact"},
		"services": []map[string]any{{"title": "Pour-over", "description": "Balanced single cups."}},
	}

	// Invalid brief is rejected with a real validation message.
	bad := map[string]any{"name": "", "tagline": "", "summary": "", "pages": []string{""}}
	status, body = e.do(t, http.MethodPut, fmt.Sprintf("/api/projects/%d/site", projectID), e.token, map[string]any{"brief": bad})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "site name is required") {
		t.Fatalf("expected validation error, got %d %s", status, body)
	}

	status, body = e.do(t, http.MethodPut, fmt.Sprintf("/api/projects/%d/site", projectID), e.token, map[string]any{"brief": brief})
	if status != http.StatusOK {
		t.Fatalf("save brief: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/site/generate", projectID), e.token, nil)
	if status != http.StatusOK {
		t.Fatalf("generate site: %d %s", status, body)
	}
	state = decodeMap(t, body)
	if state["saved"] != true || state["has_index"] != true {
		t.Fatalf("site not marked saved/generated: %s", body)
	}
	files := state["files"].([]any)
	if len(files) < 7 {
		t.Fatalf("expected generated files, got %v", files)
	}

	// Preview requires auth and returns the real HTML with strict CSP.
	resp, err := http.Get(e.ts.URL + fmt.Sprintf("/api/projects/%d/site/preview/index.html", projectID))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("preview should require auth, got %d", resp.StatusCode)
	}
	loginBody, _ := json.Marshal(map[string]any{"password": "correct-horse-battery"})
	loginResp, err := http.Post(e.ts.URL+"/api/auth/login", "application/json", strings.NewReader(string(loginBody)))
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	for _, c := range loginResp.Cookies() {
		if c.Name == "cairn_token" {
			cookie = c
		}
	}
	loginResp.Body.Close()
	if cookie == nil {
		t.Fatal("login did not set auth cookie")
	}
	req, _ := http.NewRequest(http.MethodGet, e.ts.URL+fmt.Sprintf("/api/projects/%d/site/preview/index.html", projectID), nil)
	req.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var previewBody strings.Builder
	buf := make([]byte, 4096)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			previewBody.Write(buf[:n])
		}
		if rerr != nil {
			break
		}
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("preview status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("unexpected content type %q", ct)
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("preview CSP missing: %q", resp.Header.Get("Content-Security-Policy"))
	}
	if !strings.Contains(previewBody.String(), "Harbor Coffee") {
		t.Fatal("preview did not return generated HTML")
	}
	// CSS is served relative to the preview path.
	req, _ = http.NewRequest(http.MethodGet, e.ts.URL+fmt.Sprintf("/api/projects/%d/site/preview/styles.css", projectID), nil)
	req.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") {
		t.Fatalf("preview CSS failed: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	// Non-site paths are never served by preview.
	for _, path := range []string{"server.go", "README.md", "..%2F..%2Fetc%2Fpasswd"} {
		req, _ = http.NewRequest(http.MethodGet, e.ts.URL+fmt.Sprintf("/api/projects/%d/site/preview/%s", projectID, path), nil)
		req.AddCookie(cookie)
		resp, err = http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("preview should reject %q, got %d", path, resp.StatusCode)
		}
	}

	// File editor reads and writes root-level site files only.
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/site/file?path=index.html", projectID), e.token, nil)
	if status != http.StatusOK || !strings.Contains(string(body), "Harbor Coffee") {
		t.Fatalf("read site file: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/site/file?path=../go.mod", projectID), e.token, nil)
	if status != http.StatusBadRequest {
		t.Fatalf("traversal read should fail: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodPut, fmt.Sprintf("/api/projects/%d/site/file", projectID), e.token, map[string]any{
		"path": "index.html", "content": "<!doctype html><html><body><h1>Edited live</h1></body></html>",
	})
	if status != http.StatusOK {
		t.Fatalf("write site file: %d %s", status, body)
	}
	req, _ = http.NewRequest(http.MethodGet, e.ts.URL+fmt.Sprintf("/api/projects/%d/site/preview/index.html", projectID), nil)
	req.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	previewBody.Reset()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			previewBody.Write(buf[:n])
		}
		if rerr != nil {
			break
		}
	}
	resp.Body.Close()
	if !strings.Contains(previewBody.String(), "Edited live") {
		t.Fatal("preview did not pick up edited file")
	}

	// Publish request creates a human approval; nothing publishes until approved.
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/site/publish-request", projectID), e.token, nil)
	if status != http.StatusOK {
		t.Fatalf("publish request: %d %s", status, body)
	}
	pr := decodeMap(t, body)
	approvalID := idOf(t, pr["approval"].(map[string]any)["id"])
	status, body = e.do(t, http.MethodPost, fmt.Sprintf("/api/approvals/%d/decide", approvalID), e.token, map[string]any{"approve": true, "note": "ship it"})
	if status != http.StatusOK {
		t.Fatalf("approve publish: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, fmt.Sprintf("/api/projects/%d", projectID), e.token, nil)
	if status != http.StatusOK || decodeMap(t, body)["project"].(map[string]any)["status"] != "published" {
		t.Fatalf("project not published after approval: %d %s", status, body)
	}
	artifacts := decodeMap(t, body)["artifacts"].([]any)
	if len(artifacts) != 1 || artifacts[0].(map[string]any)["verified"] != true {
		t.Fatalf("expected verified artifact: %s", body)
	}
}
