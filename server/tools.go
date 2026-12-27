package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
)

type builtinTool struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Method      string `json:"method"`
	Endpoint    string `json:"endpoint"`
	Route       string `json:"route"`
}

var builtinTools = []builtinTool{
	{Key: "project_generate", Name: "Generate project files", Category: "Generation", Description: "Write real template files into the confined project workspace.", Method: "POST", Endpoint: "/api/projects/{id}/generate", Route: "/projects"},
	{Key: "project_audit", Name: "Static audit scan", Category: "Auditing", Description: "Scan actual workspace file contents and record evidence-backed findings.", Method: "POST", Endpoint: "/api/projects/{id}/audit", Route: "/findings"},
	{Key: "project_pipeline", Name: "Run pipeline", Category: "Orchestration", Description: "Execute generate and audit, then create a pending publish approval gate.", Method: "POST", Endpoint: "/api/projects/{id}/run", Route: "/tasks"},
	{Key: "approval_decide", Name: "Decide approval", Category: "Governance", Description: "Approve or reject a pending publish/delete approval with a note.", Method: "POST", Endpoint: "/api/approvals/{id}/decide", Route: "/approvals"},
	{Key: "artifact_list", Name: "List verified artifacts", Category: "Publishing", Description: "Read published artifact records and SHA-256 verification metadata.", Method: "GET", Endpoint: "/api/projects/{id}/artifacts", Route: "/workspace"},
	{Key: "file_list", Name: "List workspace files", Category: "Workspace", Description: "List bounded relative paths from the real project workspace.", Method: "GET", Endpoint: "/api/projects/{id}/files", Route: "/workspace"},
	{Key: "agent_run", Name: "Run LLM agent", Category: "Agents", Description: "Invoke an enabled agent against real project files using the configured provider.", Method: "POST", Endpoint: "/api/agents/{key}/run", Route: "/agents"},
	{Key: "provider_test", Name: "Provider completion test", Category: "LLM", Description: "Perform one bounded OpenAI-compatible completion and record usage.", Method: "POST", Endpoint: "/api/provider/test", Route: "/llm"},
	{Key: "audit_trail", Name: "Hash-chained audit log", Category: "Governance", Description: "Read append-only, hash-chained backend audit entries.", Method: "GET", Endpoint: "/api/audit-log", Route: "/audit-log"},
}

func (s *Server) handleListTools(w http.ResponseWriter, r *http.Request) {
	custom, err := s.store.ListCustomTools(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list tools failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"builtin": builtinTools, "custom": custom})
}

type customToolPayload struct {
	Key          string            `json:"key"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Method       string            `json:"method"`
	URL          string            `json:"url"`
	Headers      map[string]string `json:"headers"`
	BodyTemplate string            `json:"body_template"`
	Enabled      *bool             `json:"enabled"`
}

func validateCustomToolPayload(req customToolPayload, requireKey bool) (customToolPayload, error) {
	if requireKey {
		req.Key = strings.TrimSpace(req.Key)
		if !validAdminKey(req.Key) {
			return req, errString("key must be 2-48 chars: lowercase letters, digits, '_' or '-' starting with a letter")
		}
	}
	name, err := cleanRequired(req.Name, "name", 120)
	if err != nil {
		return req, err
	}
	req.Name = name
	req.Description, err = cleanOptional(req.Description, "description", 500)
	if err != nil {
		return req, err
	}
	req.Method = strings.ToUpper(strings.TrimSpace(req.Method))
	if req.Method == "" {
		req.Method = "GET"
	}
	switch req.Method {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		return req, errString("method must be GET, POST, PUT, PATCH, or DELETE")
	}
	u, err := validateHTTPURL(req.URL)
	if err != nil {
		return req, err
	}
	req.URL = u
	if req.Headers == nil {
		req.Headers = map[string]string{}
	}
	if len(req.Headers) > 32 {
		return req, errString("headers may contain at most 32 entries")
	}
	for k, v := range req.Headers {
		if strings.TrimSpace(k) == "" || len(k) > 128 || len(v) > 2048 || strings.ContainsAny(k+v, "\r\n") {
			return req, errString("invalid header " + k)
		}
	}
	if len(req.BodyTemplate) > 4000 {
		return req, errString("body_template exceeds 4000 characters")
	}
	return req, nil
}

func (s *Server) handleCreateCustomTool(w http.ResponseWriter, r *http.Request) {
	var req customToolPayload
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req, err := validateCustomToolPayload(req, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.GetCustomTool(r.Context(), req.Key); err == nil {
		writeErr(w, http.StatusConflict, "tool key already exists")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	tool, err := s.store.CreateCustomTool(r.Context(), db.CustomTool{
		Key: req.Key, Name: req.Name, Description: req.Description, Method: req.Method, URL: req.URL,
		Headers: req.Headers, BodyTemplate: req.BodyTemplate, Enabled: enabled,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "create tool failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "tool.create", nil, "tool:"+tool.Key, map[string]any{"key": tool.Key, "method": tool.Method, "url": tool.URL})
	logbuf.Infof("tools", "created custom HTTP tool %s (%s)", tool.Key, tool.Method)
	writeJSON(w, http.StatusCreated, map[string]any{"tool": tool})
}

func (s *Server) handleUpdateCustomTool(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	existing, err := s.store.GetCustomTool(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	var req customToolPayload
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req, err = validateCustomToolPayload(req, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	updated, err := s.store.UpdateCustomTool(r.Context(), db.CustomTool{
		Key: key, Name: req.Name, Description: req.Description, Method: req.Method, URL: req.URL,
		Headers: req.Headers, BodyTemplate: req.BodyTemplate, Enabled: enabled,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "update tool failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "tool.update", nil, "tool:"+key, map[string]any{"key": key, "enabled": updated.Enabled})
	writeJSON(w, http.StatusOK, map[string]any{"tool": updated})
}

func (s *Server) handleDeleteCustomTool(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	if _, err := s.store.GetCustomTool(r.Context(), key); err != nil {
		mapError(w, err)
		return
	}
	if err := s.store.DeleteCustomTool(r.Context(), key); err != nil {
		mapError(w, err)
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "tool.delete", nil, "tool:"+key, map[string]any{"key": key})
	logbuf.Infof("tools", "deleted custom tool %s", key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type toolTestResult struct {
	Status      int    `json:"status"`
	ContentType string `json:"content_type"`
	DurationMS  int64  `json:"duration_ms"`
	Body        string `json:"body"`
	Truncated   bool   `json:"truncated"`
}

func renderTemplate(tmpl string, params map[string]any) (string, error) {
	out := tmpl
	for k, v := range params {
		if len(k) > 100 {
			return "", fmt.Errorf("param key too long")
		}
		var s string
		switch x := v.(type) {
		case string:
			s = x
		case float64:
			if x == float64(int64(x)) {
				s = fmt.Sprintf("%d", int64(x))
			} else {
				s = fmt.Sprintf("%v", x)
			}
		case bool:
			s = fmt.Sprintf("%t", x)
		case nil:
			s = ""
		default:
			return "", fmt.Errorf("param %q must be a string, number, boolean, or null", k)
		}
		out = strings.ReplaceAll(out, "{{"+k+"}}", s)
	}
	return out, nil
}

func (s *Server) handleTestCustomTool(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	tool, err := s.store.GetCustomTool(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Params map[string]any `json:"params"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil && !isEOF(err) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if len(req.Params) > 50 {
		writeErr(w, http.StatusBadRequest, "params may contain at most 50 entries")
		return
	}
	finalURL, err := renderTemplate(tool.URL, req.Params)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	finalURL, err = validateHTTPURL(finalURL)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "rendered url: "+err.Error())
		return
	}
	bodyText, err := renderTemplate(tool.BodyTemplate, req.Params)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var bodyReader io.Reader
	if bodyText != "" && tool.Method != "GET" {
		bodyReader = bytes.NewReader([]byte(bodyText))
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, tool.Method, finalURL, bodyReader)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "build request: "+err.Error())
		return
	}
	hasContentType := false
	for k, v := range tool.Headers {
		rendered, rerr := renderTemplate(v, req.Params)
		if rerr != nil {
			writeErr(w, http.StatusBadRequest, rerr.Error())
			return
		}
		if strings.EqualFold(k, "Content-Type") {
			hasContentType = true
		}
		httpReq.Header.Set(k, rendered)
	}
	if bodyText != "" && tool.Method != "GET" && !hasContentType {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	start := time.Now()
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(httpReq)
	duration := time.Since(start)
	if err != nil {
		_, _ = s.store.AppendAudit(r.Context(), authSubject, "tool.test", nil, "tool:"+tool.Key, map[string]any{"key": tool.Key, "ok": false, "error": err.Error()})
		logbuf.Warnf("tools", "test tool %s failed: %v", tool.Key, err)
		writeErr(w, http.StatusBadGateway, "tool request failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 256*1024+1))
	if readErr != nil {
		writeErr(w, http.StatusBadGateway, "read tool response: "+readErr.Error())
		return
	}
	truncated := len(raw) > 256*1024
	if truncated {
		raw = raw[:256*1024]
	}
	body := string(raw)
	if len(body) > 64*1024 {
		body = body[:64*1024]
		truncated = true
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "tool.test", nil, "tool:"+tool.Key, map[string]any{
		"key": tool.Key, "method": tool.Method, "url": finalURL, "status": resp.StatusCode, "ok": true,
	})
	logbuf.Infof("tools", "test tool %s -> HTTP %d", tool.Key, resp.StatusCode)
	writeJSON(w, http.StatusOK, map[string]any{"result": toolTestResult{
		Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), DurationMS: duration.Milliseconds(),
		Body: body, Truncated: truncated,
	}})
}
