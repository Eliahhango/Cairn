package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/scaffold"
	"golang.org/x/crypto/bcrypt"
)

const (
	settingPipelineMaxSteps       = "pipeline.max_steps"
	settingDefaultProjectTemplate = "default_project_template"
)

type settingsResponse struct {
	PipelineMaxSteps       int      `json:"pipeline_max_steps"`
	DefaultProjectTemplate string   `json:"default_project_template"`
	Templates              []string `json:"templates"`
	WorkspaceRoot          string   `json:"workspace_root"`
	ListenAddr             string   `json:"listen_addr"`
	MaxBodyBytes           int64    `json:"max_body_bytes"`
	LLMConfigured          bool     `json:"llm_configured"`
	LLMModel               string   `json:"llm_model"`
	AuthInitialized        bool     `json:"auth_initialized"`
}

func (s *Server) buildSettings(r *http.Request) (settingsResponse, error) {
	resp := settingsResponse{
		PipelineMaxSteps:       s.cfg.MaxSteps,
		DefaultProjectTemplate: "landing",
		Templates:              scaffold.Templates,
		WorkspaceRoot:          s.cfg.WorkspaceRoot,
		ListenAddr:             s.cfg.ListenAddr,
		MaxBodyBytes:           s.cfg.MaxBodyBytes,
	}
	pStatus := s.provider.Status()
	resp.LLMConfigured = pStatus.Configured
	resp.LLMModel = pStatus.Model
	if raw, ok, err := s.store.GetSetting(r.Context(), settingPipelineMaxSteps); err == nil && ok {
		if n, perr := strconv.Atoi(strings.TrimSpace(raw)); perr == nil && n >= 1 && n <= 100 {
			resp.PipelineMaxSteps = n
		}
	} else if err != nil {
		return resp, err
	}
	if raw, ok, err := s.store.GetSetting(r.Context(), settingDefaultProjectTemplate); err == nil && ok {
		v := strings.TrimSpace(raw)
		for _, t := range scaffold.Templates {
			if t == v {
				resp.DefaultProjectTemplate = v
				break
			}
		}
	} else if err != nil {
		return resp, err
	}
	if hash, ok, err := s.store.GetSetting(r.Context(), authPassKey); err == nil && ok && hash != "" {
		resp.AuthInitialized = true
	} else if err != nil {
		return resp, err
	}
	return resp, nil
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	resp, err := s.buildSettings(r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load settings failed")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PipelineMaxSteps       *int    `json:"pipeline_max_steps"`
		DefaultProjectTemplate *string `json:"default_project_template"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.PipelineMaxSteps == nil && req.DefaultProjectTemplate == nil {
		writeErr(w, http.StatusBadRequest, "no fields to update")
		return
	}
	changes := map[string]any{}
	if req.PipelineMaxSteps != nil {
		if *req.PipelineMaxSteps < 1 || *req.PipelineMaxSteps > 100 {
			writeErr(w, http.StatusBadRequest, "pipeline_max_steps must be 1-100")
			return
		}
		if err := s.store.SetSetting(r.Context(), settingPipelineMaxSteps, strconv.Itoa(*req.PipelineMaxSteps)); err != nil {
			writeErr(w, http.StatusInternalServerError, "save settings failed")
			return
		}
		changes["pipeline_max_steps"] = *req.PipelineMaxSteps
	}
	if req.DefaultProjectTemplate != nil {
		t := strings.TrimSpace(*req.DefaultProjectTemplate)
		valid := false
		for _, x := range scaffold.Templates {
			if x == t {
				valid = true
				break
			}
		}
		if !valid {
			writeErr(w, http.StatusBadRequest, "default_project_template must be one of "+strings.Join(scaffold.Templates, ", "))
			return
		}
		if err := s.store.SetSetting(r.Context(), settingDefaultProjectTemplate, t); err != nil {
			writeErr(w, http.StatusInternalServerError, "save settings failed")
			return
		}
		changes["default_project_template"] = t
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "settings.update", nil, "settings", changes)
	logbuf.Infof("settings", "updated settings: %v", changes)
	resp, err := s.buildSettings(r)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load settings failed")
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, ok, err := s.store.GetSetting(r.Context(), authPassKey)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "data source unavailable")
		return
	}
	if !ok || hash == "" {
		writeErr(w, http.StatusBadRequest, "password is not initialized")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.CurrentPassword)) != nil {
		writeErr(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if err := validatePassword(req.NewPassword); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.NewPassword == req.CurrentPassword {
		writeErr(w, http.StatusBadRequest, "new password must differ from current password")
		return
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "password hashing failed")
		return
	}
	if err := s.store.SetSetting(r.Context(), authPassKey, string(hashed)); err != nil {
		writeErr(w, http.StatusInternalServerError, "store password failed")
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "auth.password_change", nil, authSubject, map[string]any{})
	logbuf.Infof("auth", "admin password changed")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleProviderUsage(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 500 {
			writeErr(w, http.StatusBadRequest, "limit must be 1-500")
			return
		}
		limit = n
	}
	usage, err := s.store.ListProviderUsage(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load provider usage failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"usage": usage})
}
