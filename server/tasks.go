package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
)

var validTaskActions = map[string]bool{
	"generate":       true,
	"audit":          true,
	"pipeline":       true,
	"delete_request": true,
}

var validTaskStatuses = map[string]bool{
	"pending": true, "running": true, "completed": true, "failed": true, "cancelled": true, "archived": true,
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" && !validTaskStatuses[status] {
		writeErr(w, http.StatusBadRequest, "invalid status filter")
		return
	}
	var projectID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("project_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeErr(w, http.StatusBadRequest, "invalid project_id")
			return
		}
		projectID = id
	}
	limit := 200
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 500 {
			writeErr(w, http.StatusBadRequest, "limit must be 1-500")
			return
		}
		limit = n
	}
	tasks, err := s.store.ListTasks(r.Context(), status, projectID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list tasks failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		ProjectID   int64  `json:"project_id"`
		Action      string `json:"action"`
		Priority    int    `json:"priority"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	title, err := cleanRequired(req.Title, "title", 160)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	desc, err := cleanOptional(req.Description, "description", 1000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ProjectID <= 0 {
		writeErr(w, http.StatusBadRequest, "project_id is required")
		return
	}
	action := strings.TrimSpace(req.Action)
	if action == "" {
		action = "pipeline"
	}
	if !validTaskActions[action] {
		writeErr(w, http.StatusBadRequest, "action must be generate, audit, pipeline, or delete_request")
		return
	}
	if req.Priority == 0 {
		req.Priority = 3
	}
	if req.Priority < 1 || req.Priority > 5 {
		writeErr(w, http.StatusBadRequest, "priority must be 1-5")
		return
	}
	if _, err := s.store.GetProject(r.Context(), req.ProjectID); err != nil {
		mapError(w, err)
		return
	}
	task, err := s.store.CreateTask(r.Context(), req.ProjectID, title, desc, action, req.Priority)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "create task failed")
		return
	}
	pid := task.ProjectID
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.create", &pid, fmt.Sprintf("task#%d", task.ID), map[string]any{
		"task_id": task.ID, "action": task.Action, "priority": task.Priority,
	})
	logbuf.Infof("tasks", "created task #%d (%s) for project #%d", task.ID, task.Action, task.ProjectID)
	writeJSON(w, http.StatusCreated, map[string]any{"task": task})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
		Priority    *int    `json:"priority"`
		Pinned      *bool   `json:"pinned"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	changed := false
	if req.Title != nil {
		v, err := cleanRequired(*req.Title, "title", 160)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		task.Title = v
		changed = true
	}
	if req.Description != nil {
		v, err := cleanOptional(*req.Description, "description", 1000)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		task.Description = v
		changed = true
	}
	if req.Priority != nil {
		if *req.Priority < 1 || *req.Priority > 5 {
			writeErr(w, http.StatusBadRequest, "priority must be 1-5")
			return
		}
		task.Priority = *req.Priority
		changed = true
	}
	if req.Pinned != nil {
		task.Pinned = *req.Pinned
		changed = true
	}
	if !changed {
		writeErr(w, http.StatusBadRequest, "no fields to update")
		return
	}
	updated, err := s.store.UpdateTask(r.Context(), task)
	if err != nil {
		mapError(w, err)
		return
	}
	pid := updated.ProjectID
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.update", &pid, fmt.Sprintf("task#%d", updated.ID), map[string]any{"task_id": updated.ID})
	writeJSON(w, http.StatusOK, map[string]any{"task": updated})
}

func (s *Server) handleRunTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	if task.Status != "pending" && task.Status != "failed" && task.Status != "cancelled" {
		writeErr(w, http.StatusConflict, "task is not runnable in status "+task.Status)
		return
	}
	project, err := s.store.GetProject(r.Context(), task.ProjectID)
	if err != nil {
		mapError(w, err)
		return
	}
	now := time.Now()
	task.Status = "running"
	task.Error = ""
	task.Result = ""
	task.RunID = nil
	task.ApprovalID = nil
	task.StartedAt = &now
	task.FinishedAt = nil
	task, err = s.store.UpdateTask(r.Context(), task)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "update task failed")
		return
	}
	pid := task.ProjectID
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.run", &pid, fmt.Sprintf("task#%d", task.ID), map[string]any{"task_id": task.ID, "action": task.Action})
	logbuf.Infof("tasks", "running task #%d action=%s project=%s", task.ID, task.Action, project.Slug)

	var runErr error
	switch task.Action {
	case "generate":
		files, err := s.orch.Generate(r.Context(), authSubject, task.ProjectID)
		if err != nil {
			runErr = err
		} else {
			task.Result = fmt.Sprintf("Generated %d files with the %s template.", len(files), project.Template)
		}
	case "audit":
		res, err := s.orch.Audit(r.Context(), authSubject, task.ProjectID)
		if err != nil {
			runErr = err
		} else {
			task.Result = fmt.Sprintf("Scanned %d files; %d findings recorded.", res.FilesScanned, len(res.Findings))
		}
	case "pipeline":
		run, approval, err := s.orch.RunPipeline(r.Context(), authSubject, task.ProjectID)
		if run.ID > 0 {
			runID := run.ID
			task.RunID = &runID
		}
		if approval != nil {
			aid := approval.ID
			task.ApprovalID = &aid
		}
		if err != nil {
			runErr = err
		} else if approval != nil {
			task.Result = fmt.Sprintf("Pipeline run #%d completed generate+audit and requested approval #%d for publish.", run.ID, approval.ID)
		} else {
			task.Result = fmt.Sprintf("Pipeline run #%d completed.", run.ID)
		}
	case "delete_request":
		approval, err := s.orch.RequestDelete(r.Context(), authSubject, task.ProjectID)
		if err != nil {
			runErr = err
		} else {
			aid := approval.ID
			rid := approval.RunID
			task.ApprovalID = &aid
			task.RunID = &rid
			task.Result = fmt.Sprintf("Delete approval #%d requested; human decision required before removal.", approval.ID)
		}
	default:
		runErr = errors.New("unsupported task action")
	}
	finished := time.Now()
	task.FinishedAt = &finished
	if runErr != nil {
		task.Status = "failed"
		task.Error = runErr.Error()
		_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.failed", &pid, fmt.Sprintf("task#%d", task.ID), map[string]any{"task_id": task.ID, "error": runErr.Error()})
		logbuf.Warnf("tasks", "task #%d failed: %v", task.ID, runErr)
	} else {
		task.Status = "completed"
		_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.completed", &pid, fmt.Sprintf("task#%d", task.ID), map[string]any{"task_id": task.ID, "run_id": task.RunID, "approval_id": task.ApprovalID})
		logbuf.Infof("tasks", "task #%d completed: %s", task.ID, task.Result)
	}
	updated, err := s.store.UpdateTask(r.Context(), task)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "update task failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": updated})
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	if task.Status != "pending" {
		writeErr(w, http.StatusConflict, "only pending tasks can be cancelled")
		return
	}
	now := time.Now()
	task.Status = "cancelled"
	task.FinishedAt = &now
	updated, err := s.store.UpdateTask(r.Context(), task)
	if err != nil {
		mapError(w, err)
		return
	}
	pid := updated.ProjectID
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.cancel", &pid, fmt.Sprintf("task#%d", updated.ID), map[string]any{"task_id": updated.ID})
	writeJSON(w, http.StatusOK, map[string]any{"task": updated})
}

func (s *Server) handleArchiveTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	if task.Status == "archived" {
		writeErr(w, http.StatusConflict, "task is already archived")
		return
	}
	if task.Status == "running" {
		writeErr(w, http.StatusConflict, "cannot archive a running task")
		return
	}
	task.PreviousStatus = task.Status
	task.Status = "archived"
	updated, err := s.store.UpdateTask(r.Context(), task)
	if err != nil {
		mapError(w, err)
		return
	}
	pid := updated.ProjectID
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.archive", &pid, fmt.Sprintf("task#%d", updated.ID), map[string]any{"task_id": updated.ID})
	writeJSON(w, http.StatusOK, map[string]any{"task": updated})
}

func (s *Server) handleRestoreTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	if task.Status != "archived" {
		writeErr(w, http.StatusConflict, "only archived tasks can be restored")
		return
	}
	prev := task.PreviousStatus
	if !validTaskStatuses[prev] || prev == "archived" || prev == "running" {
		prev = "pending"
	}
	task.Status = prev
	task.PreviousStatus = ""
	updated, err := s.store.UpdateTask(r.Context(), task)
	if err != nil {
		mapError(w, err)
		return
	}
	pid := updated.ProjectID
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.restore", &pid, fmt.Sprintf("task#%d", updated.ID), map[string]any{"task_id": updated.ID, "status": updated.Status})
	writeJSON(w, http.StatusOK, map[string]any{"task": updated})
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	task, err := s.store.GetTask(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	if task.Status == "running" {
		writeErr(w, http.StatusConflict, "cannot delete a running task")
		return
	}
	if err := s.store.DeleteTask(r.Context(), id); err != nil {
		mapError(w, err)
		return
	}
	pid := task.ProjectID
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "task.delete", &pid, fmt.Sprintf("task#%d", task.ID), map[string]any{"task_id": task.ID, "title": task.Title})
	logbuf.Infof("tasks", "deleted task #%d", task.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Keep db imported for ErrNotFound references in helper paths.
var _ = db.ErrNotFound
