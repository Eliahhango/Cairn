package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/provider"
)

func (s *Server) handleListAgents(w http.ResponseWriter, r *http.Request) {
	agents, err := s.store.ListAgents(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list agents failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
}

func (s *Server) handleCreateAgent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key          string `json:"key"`
		Name         string `json:"name"`
		Description  string `json:"description"`
		SystemPrompt string `json:"system_prompt"`
		MaxTokens    int    `json:"max_tokens"`
		Enabled      *bool  `json:"enabled"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	key := strings.TrimSpace(req.Key)
	if !validAdminKey(key) {
		writeErr(w, http.StatusBadRequest, "key must be 2-48 chars: lowercase letters, digits, '_' or '-' starting with a letter")
		return
	}
	name, err := cleanRequired(req.Name, "name", 120)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	desc, err := cleanOptional(req.Description, "description", 500)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	prompt, err := cleanRequired(req.SystemPrompt, "system_prompt", 8000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MaxTokens == 0 {
		req.MaxTokens = 512
	}
	if req.MaxTokens < 32 || req.MaxTokens > 4096 {
		writeErr(w, http.StatusBadRequest, "max_tokens must be 32-4096")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if _, err := s.store.GetAgent(r.Context(), key); err == nil {
		writeErr(w, http.StatusConflict, "agent key already exists")
		return
	}
	agent, err := s.store.CreateAgent(r.Context(), db.Agent{
		Key: key, Name: name, Description: desc, SystemPrompt: prompt, Enabled: enabled, MaxTokens: req.MaxTokens,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "create agent failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "agent.create", nil, "agent:"+agent.Key, map[string]any{"key": agent.Key})
	logbuf.Infof("agents", "created custom agent %s", agent.Key)
	writeJSON(w, http.StatusCreated, map[string]any{"agent": agent})
}

func (s *Server) handleGetAgent(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	agent, err := s.store.GetAgent(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agent": agent})
}

func (s *Server) handleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	agent, err := s.store.GetAgent(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Name         string `json:"name"`
		Description  string `json:"description"`
		SystemPrompt string `json:"system_prompt"`
		MaxTokens    int    `json:"max_tokens"`
		Enabled      *bool  `json:"enabled"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name, err := cleanRequired(req.Name, "name", 120)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	desc, err := cleanOptional(req.Description, "description", 500)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	prompt, err := cleanRequired(req.SystemPrompt, "system_prompt", 8000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MaxTokens == 0 {
		req.MaxTokens = agent.MaxTokens
	}
	if req.MaxTokens < 32 || req.MaxTokens > 4096 {
		writeErr(w, http.StatusBadRequest, "max_tokens must be 32-4096")
		return
	}
	enabled := agent.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	updated, err := s.store.UpdateAgent(r.Context(), db.Agent{
		Key: key, Name: name, Description: desc, SystemPrompt: prompt, Enabled: enabled, MaxTokens: req.MaxTokens,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "update agent failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "agent.update", nil, "agent:"+key, map[string]any{"key": key, "enabled": updated.Enabled, "max_tokens": updated.MaxTokens})
	writeJSON(w, http.StatusOK, map[string]any{"agent": updated})
}

func (s *Server) handleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	agent, err := s.store.GetAgent(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	if agent.Builtin {
		writeErr(w, http.StatusBadRequest, "built-in agents cannot be deleted")
		return
	}
	if err := s.store.DeleteAgent(r.Context(), key); err != nil {
		mapError(w, err)
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "agent.delete", nil, "agent:"+key, map[string]any{"key": key})
	logbuf.Infof("agents", "deleted custom agent %s", key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRunAgent(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	agent, err := s.store.GetAgent(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	if !agent.Enabled {
		writeErr(w, http.StatusBadRequest, "agent is disabled")
		return
	}
	var req struct {
		ProjectID int64  `json:"project_id"`
		SkillKey  string `json:"skill_key"`
		Input     string `json:"input"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	input, err := cleanOptional(req.Input, "input", 2000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ProjectID <= 0 && input == "" {
		writeErr(w, http.StatusBadRequest, "provide project_id or input")
		return
	}
	var projectIDPtr *int64
	var projectCtx string
	if req.ProjectID > 0 {
		if _, err := s.store.GetProject(r.Context(), req.ProjectID); err != nil {
			mapError(w, err)
			return
		}
		pid := req.ProjectID
		projectIDPtr = &pid
		snap, err := s.orch.ProjectSnapshot(r.Context(), req.ProjectID, 30, 8192, 32768)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "load project context: "+err.Error())
			return
		}
		projectCtx = snap
	}
	skillKey := strings.TrimSpace(req.SkillKey)
	var skillBlock string
	if skillKey != "" {
		skill, err := s.store.GetSkill(r.Context(), skillKey)
		if err != nil {
			mapError(w, err)
			return
		}
		if !skill.Enabled {
			writeErr(w, http.StatusBadRequest, "skill is disabled")
			return
		}
		skillKey = skill.Key
		skillBlock = fmt.Sprintf("## Skill: %s\n%s\n\n", skill.Name, skill.Content)
	}
	prompt := agent.SystemPrompt
	if skillBlock != "" {
		prompt += "\n\n" + skillBlock
	}
	if projectCtx != "" {
		prompt += "\n\n## Real project context\n" + projectCtx
	}
	if input != "" {
		prompt += "\n\n## Operator input\n" + input
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	client, configured := s.provider.CloneForRun(1, max(s.cfg.MaxTokens, agent.MaxTokens*4))
	var res provider.Result
	var callErr error
	if !configured {
		callErr = provider.ErrNotConfigured
	} else {
		res, callErr = client.Complete(ctx, prompt, agent.MaxTokens)
	}
	run := db.AgentRun{
		AgentKey:  agent.Key,
		ProjectID: projectIDPtr,
		SkillKey:  skillKey,
		Input:     input,
		Model:     s.provider.Status().Model,
	}
	status := http.StatusOK
	run.Status = "completed"
	if callErr != nil {
		run.Status = "failed"
		run.Error = callErr.Error()
		switch {
		case errors.Is(callErr, provider.ErrNotConfigured):
			status = http.StatusServiceUnavailable
		case errors.Is(callErr, provider.ErrBudgetExceeded):
			status = http.StatusTooManyRequests
		default:
			status = http.StatusBadGateway
		}
	} else {
		run.Output = res.Content
		run.Model = res.Model
		run.TotalTokens = res.TotalTokens
	}
	stored, err := s.store.CreateAgentRun(r.Context(), run)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "record agent run failed")
		return
	}
	auditAction := "agent.run"
	if callErr != nil {
		auditAction = "agent.run_failed"
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, auditAction, projectIDPtr, "agent:"+agent.Key, map[string]any{
		"agent_key": agent.Key, "run_id": stored.ID, "skill_key": skillKey, "status": stored.Status,
		"tokens": stored.TotalTokens, "error": stored.Error,
	})
	if callErr != nil {
		logbuf.Warnf("agents", "agent %s run #%d failed: %v", agent.Key, stored.ID, callErr)
		writeErr(w, status, callErr.Error())
		return
	}
	logbuf.Infof("agents", "agent %s run #%d completed (%d tokens)", agent.Key, stored.ID, stored.TotalTokens)
	writeJSON(w, http.StatusOK, map[string]any{"run": stored})
}

func (s *Server) handleListAgentRuns(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	if _, err := s.store.GetAgent(r.Context(), key); err != nil {
		mapError(w, err)
		return
	}
	runs, err := s.store.ListAgentRuns(r.Context(), key, 50)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list agent runs failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleListAllAgentRuns(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		var n int
		if _, err := fmt.Sscanf(raw, "%d", &n); err != nil || n < 1 || n > 200 {
			writeErr(w, http.StatusBadRequest, "limit must be 1-200")
			return
		}
		limit = n
	}
	runs, err := s.store.ListAgentRuns(r.Context(), "", limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list agent runs failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}
