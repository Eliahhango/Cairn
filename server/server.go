package server

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Eliahhango/Cairn/config"
	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/orchestrator"
	"github.com/Eliahhango/Cairn/provider"
	"github.com/Eliahhango/Cairn/webui"
)

type Server struct {
	cfg      config.Config
	store    *db.DB
	orch     *orchestrator.Service
	provider *provider.Client
	jwtKey   []byte
	handler  http.Handler
}

func New(cfg config.Config, store *db.DB) (*Server, error) {
	key, err := loadOrCreateJWTKey(cfg.JWTKeyPath)
	if err != nil {
		return nil, err
	}
	s := &Server{
		cfg:      cfg,
		store:    store,
		orch:     orchestrator.New(store, cfg.WorkspaceRoot, cfg.MaxSteps),
		provider: provider.New(cfg.LLMBaseURL, cfg.LLMModel, os.Getenv("CAIRN_LLM_API_KEY"), cfg.MaxCalls, cfg.MaxTokens, store),
		jwtKey:   key,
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

	api.HandleFunc("GET /api/approvals", s.handleListApprovals)
	api.HandleFunc("POST /api/approvals/{id}/decide", s.handleDecideApproval)

	api.HandleFunc("GET /api/audit-log", s.handleAuditLog)
	api.HandleFunc("GET /api/provider/status", s.handleProviderStatus)
	api.HandleFunc("POST /api/provider/test", s.handleProviderTest)

	root := http.NewServeMux()
	root.Handle("/api/", s.requireAuth(api))
	root.Handle("/", webui.Handler())

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic handling %s %s: %v", r.Method, r.URL.Path, rec)
				writeErr(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		root.ServeHTTP(w, r)
	})
}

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
	p, err := s.orch.CreateProject(r.Context(), "admin", req.Slug, req.Name, req.Description, req.Template)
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
	files, err := s.orch.Generate(r.Context(), "admin", id)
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
	res, err := s.orch.Audit(r.Context(), "admin", id)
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
	run, approval, err := s.orch.RunPipeline(r.Context(), "admin", id)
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
	a, err := s.orch.RequestDelete(r.Context(), "admin", id)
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
	a, err := s.orch.DecideApproval(r.Context(), "admin", id, req.Approve, req.Note)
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
	res, err := s.provider.Complete(ctx, prompt, 64)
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
