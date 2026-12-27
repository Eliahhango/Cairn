package server

import (
	"net/http"
	"strings"

	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
)

func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	skills, err := s.store.ListSkills(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list skills failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": skills})
}

func (s *Server) handleCreateSkill(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key         string `json:"key"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Content     string `json:"content"`
		Enabled     *bool  `json:"enabled"`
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
	content, err := cleanRequired(req.Content, "content", 12000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if _, err := s.store.GetSkill(r.Context(), key); err == nil {
		writeErr(w, http.StatusConflict, "skill key already exists")
		return
	}
	skill, err := s.store.CreateSkill(r.Context(), db.Skill{Key: key, Name: name, Description: desc, Content: content, Enabled: enabled})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "create skill failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "skill.create", nil, "skill:"+skill.Key, map[string]any{"key": skill.Key})
	logbuf.Infof("skills", "created custom skill %s", skill.Key)
	writeJSON(w, http.StatusCreated, map[string]any{"skill": skill})
}

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	skill, err := s.store.GetSkill(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skill": skill})
}

func (s *Server) handleUpdateSkill(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	existing, err := s.store.GetSkill(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Content     string `json:"content"`
		Enabled     *bool  `json:"enabled"`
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
	content, err := cleanRequired(req.Content, "content", 12000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	updated, err := s.store.UpdateSkill(r.Context(), db.Skill{Key: key, Name: name, Description: desc, Content: content, Enabled: enabled})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "update skill failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "skill.update", nil, "skill:"+key, map[string]any{"key": key, "enabled": updated.Enabled})
	writeJSON(w, http.StatusOK, map[string]any{"skill": updated})
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.PathValue("key"))
	skill, err := s.store.GetSkill(r.Context(), key)
	if err != nil {
		mapError(w, err)
		return
	}
	if skill.Builtin {
		writeErr(w, http.StatusBadRequest, "built-in skills cannot be deleted")
		return
	}
	if err := s.store.DeleteSkill(r.Context(), key); err != nil {
		mapError(w, err)
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "skill.delete", nil, "skill:"+key, map[string]any{"key": key})
	logbuf.Infof("skills", "deleted custom skill %s", key)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
