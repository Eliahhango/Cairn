package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Eliahhango/Cairn/config"
	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/orchestrator"
	"github.com/Eliahhango/Cairn/provider"
	"github.com/Eliahhango/Cairn/webui"
)

type Server struct {
	cfg      config.Config
	store    *db.DB
	orch     *orchestrator.Service
	provider *provider.Manager
	jwtKey   []byte
	handler  http.Handler
}

func New(cfg config.Config, store *db.DB) (*Server, error) {
	key, err := loadOrCreateJWTKey(cfg.JWTKeyPath)
	if err != nil {
		return nil, err
	}
	mgr := provider.NewManager(provider.Config{
		Format:  provider.FormatOpenAI,
		BaseURL: cfg.LLMBaseURL,
		Model:   cfg.LLMModel,
		APIKey:  os.Getenv("CAIRN_LLM_API_KEY"),
	}, cfg.MaxCalls, cfg.MaxTokens, store)
	s := &Server{
		cfg:      cfg,
		store:    store,
		orch:     orchestrator.New(store, cfg.WorkspaceRoot, cfg.MaxSteps),
		provider: mgr,
		jwtKey:   key,
	}
	startupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if profile, err := store.ActiveLLMProfile(startupCtx); err == nil {
		mgr.UseProfile(profile.Name, llmProviderConfig(profile))
	} else if !errors.Is(err, db.ErrNotFound) {
		logbuf.Warnf("llm", "load active model connection failed: %v", err)
	}
	if n, err := store.RecoverInterruptedCodingRuns(startupCtx); err != nil {
		logbuf.Warnf("coding", "recover interrupted coding runs failed: %v", err)
	} else if n > 0 {
		logbuf.Warnf("coding", "marked %d interrupted coding run(s) as failed after restart", n)
	}
	s.handler = s.routes()
	return s, nil
}

func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) routes() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/health", s.handleHealth)
	api.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	api.HandleFunc("POST /api/auth/init", s.handleAuthInit)
	api.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	api.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)

	api.HandleFunc("GET /api/projects", s.handleListProjects)
	api.HandleFunc("POST /api/projects", s.handleCreateProject)
	api.HandleFunc("GET /api/projects/{id}", s.handleGetProject)
	api.HandleFunc("POST /api/projects/{id}/generate", s.handleGenerate)
	api.HandleFunc("POST /api/projects/{id}/audit", s.handleAudit)
	api.HandleFunc("POST /api/projects/{id}/run", s.handleRun)
	api.HandleFunc("POST /api/projects/{id}/delete-request", s.handleDeleteRequest)
	api.HandleFunc("GET /api/projects/{id}/findings", s.handleFindings)
	api.HandleFunc("GET /api/projects/{id}/artifacts", s.handleArtifacts)
	api.HandleFunc("GET /api/projects/{id}/runs", s.handleRuns)
	api.HandleFunc("GET /api/projects/{id}/files", s.handleFiles)
	api.HandleFunc("GET /api/projects/{id}/site", s.handleGetSite)
	api.HandleFunc("PUT /api/projects/{id}/site", s.handleSaveSite)
	api.HandleFunc("POST /api/projects/{id}/site/generate", s.handleGenerateSite)
	api.HandleFunc("GET /api/projects/{id}/site/files", s.handleSiteFiles)
	api.HandleFunc("GET /api/projects/{id}/site/file", s.handleGetSiteFile)
	api.HandleFunc("PUT /api/projects/{id}/site/file", s.handlePutSiteFile)
	api.HandleFunc("POST /api/projects/{id}/site/publish-request", s.handleSitePublishRequest)
	api.HandleFunc("GET /api/projects/{id}/site/preview/{path...}", s.handleSitePreview)

	api.HandleFunc("GET /api/approvals", s.handleListApprovals)
	api.HandleFunc("POST /api/approvals/{id}/decide", s.handleDecideApproval)

	api.HandleFunc("GET /api/audit-log", s.handleAuditLog)

	api.HandleFunc("GET /api/tasks", s.handleListTasks)
	api.HandleFunc("POST /api/tasks", s.handleCreateTask)
	api.HandleFunc("GET /api/tasks/{id}", s.handleGetTask)
	api.HandleFunc("PATCH /api/tasks/{id}", s.handleUpdateTask)
	api.HandleFunc("POST /api/tasks/{id}/run", s.handleRunTask)
	api.HandleFunc("POST /api/tasks/{id}/cancel", s.handleCancelTask)
	api.HandleFunc("POST /api/tasks/{id}/archive", s.handleArchiveTask)
	api.HandleFunc("POST /api/tasks/{id}/restore", s.handleRestoreTask)
	api.HandleFunc("DELETE /api/tasks/{id}", s.handleDeleteTask)

	api.HandleFunc("GET /api/agents", s.handleListAgents)
	api.HandleFunc("POST /api/agents", s.handleCreateAgent)
	api.HandleFunc("GET /api/agents/{key}", s.handleGetAgent)
	api.HandleFunc("PUT /api/agents/{key}", s.handleUpdateAgent)
	api.HandleFunc("DELETE /api/agents/{key}", s.handleDeleteAgent)
	api.HandleFunc("POST /api/agents/{key}/run", s.handleRunAgent)
	api.HandleFunc("GET /api/agents/{key}/runs", s.handleListAgentRuns)
	api.HandleFunc("GET /api/agent-runs", s.handleListAllAgentRuns)

	api.HandleFunc("GET /api/skills", s.handleListSkills)
	api.HandleFunc("POST /api/skills", s.handleCreateSkill)
	api.HandleFunc("GET /api/skills/{key}", s.handleGetSkill)
	api.HandleFunc("PUT /api/skills/{key}", s.handleUpdateSkill)
	api.HandleFunc("DELETE /api/skills/{key}", s.handleDeleteSkill)

	api.HandleFunc("GET /api/mcp", s.handleListMCPServers)
	api.HandleFunc("POST /api/mcp", s.handleCreateMCPServer)
	api.HandleFunc("PUT /api/mcp/{id}", s.handleUpdateMCPServer)
	api.HandleFunc("DELETE /api/mcp/{id}", s.handleDeleteMCPServer)
	api.HandleFunc("POST /api/mcp/{id}/refresh", s.handleRefreshMCPServer)
	api.HandleFunc("GET /api/mcp/{id}/tools", s.handleMCPTools)

	api.HandleFunc("GET /api/tools", s.handleListTools)
	api.HandleFunc("POST /api/tools/custom", s.handleCreateCustomTool)
	api.HandleFunc("PUT /api/tools/custom/{key}", s.handleUpdateCustomTool)
	api.HandleFunc("DELETE /api/tools/custom/{key}", s.handleDeleteCustomTool)
	api.HandleFunc("POST /api/tools/custom/{key}/test", s.handleTestCustomTool)

	api.HandleFunc("GET /api/logs", s.handleListLogs)
	api.HandleFunc("GET /api/logs/history", s.handleLogsHistory)
	api.HandleFunc("GET /api/logs/stream", s.handleLogsStream)

	api.HandleFunc("GET /api/settings", s.handleGetSettings)
	api.HandleFunc("PUT /api/settings", s.handlePutSettings)
	api.HandleFunc("POST /api/settings/password", s.handleChangePassword)

	api.HandleFunc("GET /api/provider/status", s.handleProviderStatus)
	api.HandleFunc("GET /api/provider/usage", s.handleProviderUsage)
	api.HandleFunc("POST /api/provider/test", s.handleProviderTest)

	api.HandleFunc("GET /api/llm/profiles", s.handleListLLMProfiles)
	api.HandleFunc("POST /api/llm/profiles", s.handleCreateLLMProfile)
	api.HandleFunc("PUT /api/llm/profiles/{id}", s.handleUpdateLLMProfile)
	api.HandleFunc("DELETE /api/llm/profiles/{id}", s.handleDeleteLLMProfile)
	api.HandleFunc("POST /api/llm/profiles/{id}/activate", s.handleActivateLLMProfile)
	api.HandleFunc("POST /api/llm/test", s.handleLLMTest)
	api.HandleFunc("POST /api/llm/models", s.handleLLMModels)

	api.HandleFunc("GET /api/coding/runs", s.handleListCodingRuns)
	api.HandleFunc("POST /api/projects/{id}/coding-runs", s.handleStartCodingRun)
	api.HandleFunc("GET /api/coding/runs/{id}", s.handleGetCodingRun)
	api.HandleFunc("POST /api/coding/runs/{id}/cancel", s.handleCancelCodingRun)

	root := http.NewServeMux()
	root.Handle("/api/", s.requireAuth(api))
	root.Handle("/", webui.Handler())

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		defer func() {
			if rec := recover(); rec != nil {
				logbuf.Errorf("server", "panic handling %s %s: %v", r.Method, r.URL.Path, rec)
				writeErr(sw, http.StatusInternalServerError, "internal server error")
			}
		}()
		if strings.HasPrefix(r.URL.Path, "/api/") {
			sw.Header().Set("Cache-Control", "no-store")
		}
		root.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/logs") {
			level := "info"
			if sw.status >= 500 {
				level = "error"
			} else if sw.status >= 400 {
				level = "warn"
			}
			logbuf.Logf(level, "api", "%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status = code
		w.wrote = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.wrote = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = jsonEncode(w, v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "service": "cairn", "db": "error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": "cairn", "db": "ok"})
}

func parseID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeErr(w, http.StatusNotFound, "not found")
	case errors.Is(err, db.ErrSlugTaken):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, db.ErrApprovalNotPending):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeErr(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjects(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list projects failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Template    string `json:"template"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	p, err := s.orch.CreateProject(r.Context(), authSubject, req.Slug, req.Name, req.Description, req.Template)
	if err != nil {
		if errors.Is(err, db.ErrSlugTaken) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"project": p})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	ctx := r.Context()
	p, err := s.store.GetProject(ctx, id)
	if err != nil {
		mapError(w, err)
		return
	}
	findings, err := s.store.ListFindings(ctx, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load findings failed")
		return
	}
	artifacts, err := s.store.ListArtifacts(ctx, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load artifacts failed")
		return
	}
	runs, err := s.store.ListRuns(ctx, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load runs failed")
		return
	}
	files, err := s.orch.ListFiles(ctx, id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project": p, "findings": findings, "artifacts": artifacts, "runs": runs, "files": files,
	})
}

func (s *Server) handleGenerate(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	files, err := s.orch.Generate(r.Context(), authSubject, id)
	if err != nil {
		mapError(w, err)
		return
	}
	p, _ := s.store.GetProject(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"files": files, "project": p})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.orch.Audit(r.Context(), authSubject, id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"findings": res.Findings, "files_scanned": res.FilesScanned})
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	run, approval, err := s.orch.RunPipeline(r.Context(), authSubject, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not found")
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "run": run})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "approval": approval})
}

func (s *Server) handleDeleteRequest(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.orch.RequestDelete(r.Context(), authSubject, id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approval": a})
}

func (s *Server) handleFindings(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.GetProject(r.Context(), id); err != nil {
		mapError(w, err)
		return
	}
	findings, err := s.store.ListFindings(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load findings failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"findings": findings})
}

func (s *Server) handleArtifacts(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.GetProject(r.Context(), id); err != nil {
		mapError(w, err)
		return
	}
	artifacts, err := s.store.ListArtifacts(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load artifacts failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"artifacts": artifacts})
}

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.store.GetProject(r.Context(), id); err != nil {
		mapError(w, err)
		return
	}
	runs, err := s.store.ListRuns(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load runs failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	files, err := s.orch.ListFiles(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (s *Server) handleListApprovals(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && status != "pending" && status != "approved" && status != "rejected" {
		writeErr(w, http.StatusBadRequest, "invalid status filter")
		return
	}
	list, err := s.store.ListApprovals(r.Context(), status)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list approvals failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approvals": list})
}

func (s *Server) handleDecideApproval(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var req struct {
		Approve bool   `json:"approve"`
		Note    string `json:"note"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	a, err := s.orch.DecideApproval(r.Context(), authSubject, id, req.Approve, req.Note)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "approval not found")
			return
		}
		if errors.Is(err, db.ErrApprovalNotPending) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "approval": a})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"approval": a})
}

func (s *Server) handleAuditLog(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 500 {
			writeErr(w, http.StatusBadRequest, "limit must be 1-500")
			return
		}
		limit = n
	}
	entries, err := s.store.ListAudit(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load audit log failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (s *Server) handleProviderStatus(w http.ResponseWriter, r *http.Request) {
	usage, err := s.store.ProviderUsageSummary(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load provider usage failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": s.provider.Status(), "usage": usage})
}

func (s *Server) handleProviderTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Prompt string `json:"prompt"`
	}
	if r.Body != nil && r.Header.Get("Content-Length") != "0" {
		if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil && !errors.Is(err, io.EOF) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		prompt = "Reply with the single word OK."
	}
	if len([]rune(prompt)) > 500 {
		writeErr(w, http.StatusBadRequest, "prompt exceeds 500 characters")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	client, ok := s.provider.CloneForRun(1, max(s.cfg.MaxTokens, 4096))
	var res provider.Result
	var err error
	if !ok {
		err = provider.ErrNotConfigured
	} else {
		res, err = client.Complete(ctx, prompt, 64)
	}
	if err != nil {
		switch {
		case errors.Is(err, provider.ErrNotConfigured):
			writeErr(w, http.StatusServiceUnavailable, err.Error())
		case errors.Is(err, provider.ErrBudgetExceeded):
			writeErr(w, http.StatusTooManyRequests, err.Error())
		default:
			writeErr(w, http.StatusBadGateway, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}
