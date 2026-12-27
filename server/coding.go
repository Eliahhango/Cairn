package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Eliahhango/Cairn/coding"
	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/provider"
)

func truncateText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := s[:max]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "\n… truncated"
}

func codingDBContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func (s *Server) handleListCodingRuns(w http.ResponseWriter, r *http.Request) {
	var projectID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("project_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			writeErr(w, http.StatusBadRequest, "invalid project_id")
			return
		}
		projectID = n
	}
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 200 {
			writeErr(w, http.StatusBadRequest, "limit must be 1-200")
			return
		}
		limit = n
	}
	runs, err := s.store.ListCodingRuns(r.Context(), projectID, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list coding runs failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (s *Server) handleGetCodingRun(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	run, err := s.store.GetCodingRun(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	steps, err := s.store.ListCodingSteps(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load coding steps failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "steps": steps})
}

func (s *Server) handleStartCodingRun(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	if _, err := s.store.GetProject(r.Context(), projectID); err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Goal         string `json:"goal"`
		Instructions string `json:"instructions"`
		MaxSteps     int    `json:"max_steps"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	goal, err := cleanRequired(req.Goal, "goal", 2000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	instructions, err := cleanOptional(req.Instructions, "instructions", 4000)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MaxSteps == 0 {
		req.MaxSteps = 4
	}
	if req.MaxSteps < 1 || req.MaxSteps > 8 {
		writeErr(w, http.StatusBadRequest, "max_steps must be 1-8")
		return
	}
	if !s.provider.Configured() {
		writeErr(w, http.StatusServiceUnavailable, provider.ErrNotConfigured.Error())
		return
	}
	status := s.provider.Status()
	run, err := s.store.CreateCodingRun(r.Context(), projectID, goal, instructions, req.MaxSteps, status.Model, status.ProfileName)
	if err != nil {
		if errors.Is(err, db.ErrCodingRunActive) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, "create coding run failed")
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "coding.start", &projectID, fmt.Sprintf("coding_run#%d", run.ID), map[string]any{
		"coding_run_id": run.ID, "goal": goal, "max_steps": req.MaxSteps, "model": status.Model, "source": status.Source, "profile_name": status.ProfileName,
	})
	logbuf.Infof("coding", "started coding run #%d for project #%d (%s, %d steps)", run.ID, projectID, status.Model, req.MaxSteps)
	go s.executeCodingRun(run.ID)
	writeJSON(w, http.StatusAccepted, map[string]any{"run": run})
}

func (s *Server) handleCancelCodingRun(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	run, err := s.store.CancelCodingRun(r.Context(), id)
	if err != nil {
		if errors.Is(err, db.ErrCodingRunNotActive) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		mapError(w, err)
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "coding.cancel", &run.ProjectID, fmt.Sprintf("coding_run#%d", run.ID), map[string]any{"coding_run_id": run.ID})
	logbuf.Warnf("coding", "coding run #%d cancelled by operator", run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (s *Server) failCodingRun(run *db.CodingRun, message string) {
	ctx, cancel := codingDBContext()
	defer cancel()
	now := time.Now()
	run.Status = "failed"
	run.Error = message
	run.FinishedAt = &now
	if _, err := s.store.UpdateCodingRun(ctx, *run); err != nil {
		logbuf.Warnf("coding", "failed to persist failure for coding run #%d: %v", run.ID, err)
	}
	projectID := run.ProjectID
	_, _ = s.store.AppendAudit(ctx, authSubject, "coding.failed", &projectID, fmt.Sprintf("coding_run#%d", run.ID), map[string]any{
		"coding_run_id": run.ID, "error": message, "steps_used": run.StepsUsed, "tokens": run.TotalTokens, "files_changed": run.FilesChanged,
	})
	logbuf.Warnf("coding", "coding run #%d failed: %s", run.ID, message)
}

func (s *Server) executeCodingRun(runID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	defer func() {
		if rec := recover(); rec != nil {
			logbuf.Errorf("coding", "panic in coding run #%d: %v", runID, rec)
			dbctx, dbcancel := codingDBContext()
			defer dbcancel()
			if run, err := s.store.GetCodingRun(dbctx, runID); err == nil && (run.Status == "running" || run.Status == "queued") {
				s.failCodingRun(&run, "coding run crashed unexpectedly")
			}
		}
	}()

	run, err := s.store.GetCodingRun(ctx, runID)
	if err != nil {
		logbuf.Warnf("coding", "load coding run #%d: %v", runID, err)
		return
	}
	if run.Status != "queued" {
		return
	}
	maxSteps := run.MaxSteps
	if maxSteps < 1 || maxSteps > 8 {
		maxSteps = 4
	}
	tokenBudget := maxSteps * 4096
	client, ok := s.provider.CloneForRun(maxSteps, tokenBudget)
	if !ok {
		s.failCodingRun(&run, provider.ErrNotConfigured.Error())
		return
	}
	status := s.provider.Status()
	now := time.Now()
	run.Status = "running"
	run.StartedAt = &now
	run.Model = status.Model
	run.ProfileName = status.ProfileName
	dbctx, dbcancel := codingDBContext()
	run, err = s.store.UpdateCodingRun(dbctx, run)
	dbcancel()
	if err != nil {
		logbuf.Warnf("coding", "start coding run #%d: %v", runID, err)
		return
	}
	dir, err := s.orch.ProjectDir(ctx, run.ProjectID)
	if err != nil {
		s.failCodingRun(&run, "resolve project workspace: "+err.Error())
		return
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		s.failCodingRun(&run, "prepare project workspace: "+err.Error())
		return
	}
	defer func() {
		_ = os.MkdirAll(dir, 0o750)
	}()
	logbuf.Infof("coding", "coding run #%d model=%s source=%s", run.ID, status.Model, status.Source)

	touched := map[string]struct{}{}
	var history strings.Builder
	finalSummary := ""
	totalTokens := 0
	stepsUsed := 0
	modelName := status.Model

	failWithStep := func(stepNo int, reply string, actions []db.CodingAction, changes []db.CodingChange, diff string, tokens int, stepErr string, runErr string) {
		if actions == nil {
			actions = []db.CodingAction{}
		}
		if changes == nil {
			changes = []db.CodingChange{}
		}
		for _, ch := range changes {
			touched[ch.Path] = struct{}{}
		}
		stepsUsed = stepNo
		totalTokens += tokens
		run.StepsUsed = stepsUsed
		run.TotalTokens = totalTokens
		run.FilesChanged = len(touched)
		run.Model = modelName
		stepCtx, c := codingDBContext()
		_, serr := s.store.CreateCodingStep(stepCtx, db.CodingStep{
			CodingRunID: run.ID, StepNo: stepNo, Kind: "implement", Model: modelName,
			Reply: truncateText(reply, 4000), Actions: actions, Files: changes, Diff: diff,
			Tokens: tokens, Status: "failed", Error: truncateText(stepErr, 2000),
		})
		c()
		if serr != nil {
			logbuf.Warnf("coding", "record failed step for coding run #%d: %v", run.ID, serr)
		}
		s.failCodingRun(&run, runErr)
	}

	for step := 1; step <= maxSteps; step++ {
		if err := ctx.Err(); err != nil {
			s.failCodingRun(&run, "coding run timed out or was cancelled by the server: "+err.Error())
			return
		}
		checkCtx, checkCancel := codingDBContext()
		latest, checkErr := s.store.GetCodingRun(checkCtx, run.ID)
		checkCancel()
		if checkErr != nil {
			s.failCodingRun(&run, "load coding run state: "+checkErr.Error())
			return
		}
		if latest.Status != "running" {
			logbuf.Infof("coding", "coding run #%d stopped because status is %s", run.ID, latest.Status)
			return
		}

		snapshot, snapErr := s.orch.ProjectSnapshot(ctx, run.ProjectID, 24, 6000, 28000)
		if snapErr != nil {
			failWithStep(step, "", nil, nil, "", 0, snapErr.Error(), "read project workspace: "+snapErr.Error())
			return
		}
		prompt := coding.BuildPrompt(coding.PromptInput{
			ProjectName:  run.ProjectName,
			ProjectSlug:  run.ProjectSlug,
			Goal:         run.Goal,
			Instructions: run.Instructions,
			Step:         step,
			MaxSteps:     maxSteps,
			Snapshot:     snapshot,
			History:      history.String(),
		})
		res, callErr := client.Complete(ctx, prompt, 2048)
		if callErr != nil {
			errMsg := callErr.Error()
			if errors.Is(callErr, provider.ErrBudgetExceeded) {
				errMsg = "coding run token/call budget exceeded: " + errMsg
			}
			failWithStep(step, "", nil, nil, "", 0, errMsg, "model call failed: "+errMsg)
			return
		}
		modelName = res.Model
		if modelName == "" {
			modelName = status.Model
		}
		checkCtx, checkCancel = codingDBContext()
		latest, checkErr = s.store.GetCodingRun(checkCtx, run.ID)
		checkCancel()
		if checkErr != nil || latest.Status != "running" {
			logbuf.Infof("coding", "coding run #%d cancelled before applying step %d", run.ID, step)
			return
		}
		plan, parseErr := coding.ParsePlan(res.Content)
		if parseErr != nil {
			failWithStep(step, res.Content, nil, nil, "", res.TotalTokens, parseErr.Error(), "model did not return a valid action plan: "+parseErr.Error())
			return
		}
		applied, changes, diff, applyErr := coding.ApplyPlan(dir, plan.Actions)
		if applyErr != nil {
			failWithStep(step, plan.Summary, applied, changes, diff, res.TotalTokens, "rejected action plan: "+applyErr.Error(), "workspace action rejected: "+applyErr.Error())
			return
		}
		for _, ch := range changes {
			touched[ch.Path] = struct{}{}
		}
		stepsUsed = step
		totalTokens += res.TotalTokens
		stepSummary := truncateText(plan.Summary, 2000)
		stepCtx, stepCancel := codingDBContext()
		_, stepStoreErr := s.store.CreateCodingStep(stepCtx, db.CodingStep{
			CodingRunID: run.ID, StepNo: step, Kind: "implement", Model: modelName,
			Reply: stepSummary, Actions: applied, Files: changes, Diff: diff,
			Tokens: res.TotalTokens, Status: "completed",
		})
		stepCancel()
		if stepStoreErr != nil {
			s.failCodingRun(&run, "record coding step failed: "+stepStoreErr.Error())
			return
		}
		run.StepsUsed = stepsUsed
		run.TotalTokens = totalTokens
		run.FilesChanged = len(touched)
		run.Model = modelName
		run.Summary = stepSummary
		updateCtx, updateCancel := codingDBContext()
		updated, updateErr := s.store.UpdateCodingRun(updateCtx, run)
		updateCancel()
		if updateErr != nil {
			s.failCodingRun(&run, "update coding run progress failed: "+updateErr.Error())
			return
		}
		run = updated
		if stepSummary != "" {
			fmt.Fprintf(&history, "Step %d: %s\n", step, stepSummary)
		} else {
			fmt.Fprintf(&history, "Step %d: (no summary)\n", step)
		}
		if len(applied) > 0 {
			paths := make([]string, 0, len(applied))
			for _, a := range applied {
				paths = append(paths, a.Op+" "+a.Path)
			}
			fmt.Fprintf(&history, "Changed: %s\n", strings.Join(paths, ", "))
		} else {
			fmt.Fprintf(&history, "Changed: none\n")
		}
		if stepSummary != "" {
			finalSummary = stepSummary
		}
		logbuf.Infof("coding", "run #%d step %d/%d: %d action(s), %d token(s)", run.ID, step, maxSteps, len(applied), res.TotalTokens)
		if plan.Done {
			break
		}
	}

	if err := ctx.Err(); err != nil {
		s.failCodingRun(&run, "coding run timed out before finishing: "+err.Error())
		return
	}
	checkCtx, checkCancel := codingDBContext()
	latest, checkErr := s.store.GetCodingRun(checkCtx, run.ID)
	checkCancel()
	if checkErr == nil && latest.Status != "running" {
		return
	}
	if finalSummary == "" {
		if len(touched) > 0 {
			finalSummary = fmt.Sprintf("Completed %d coding step(s) across %d file(s).", stepsUsed, len(touched))
		} else {
			finalSummary = fmt.Sprintf("Completed %d coding step(s); no file changes were requested.", stepsUsed)
		}
	}
	auditCtx, auditCancel := context.WithTimeout(context.Background(), 30*time.Second)
	auditRes, auditErr := s.orch.Audit(auditCtx, authSubject, run.ProjectID)
	auditCancel()
	if auditErr != nil {
		run.StepsUsed = stepsUsed
		run.TotalTokens = totalTokens
		run.FilesChanged = len(touched)
		run.Model = modelName
		run.Summary = finalSummary
		s.failCodingRun(&run, "static audit after coding failed: "+auditErr.Error())
		return
	}
	finished := time.Now()
	run.StepsUsed = stepsUsed
	run.TotalTokens = totalTokens
	run.FilesChanged = len(touched)
	run.Model = modelName
	run.Summary = finalSummary
	run.Error = ""

	if len(touched) == 0 {
		run.Status = "completed"
		run.FinishedAt = &finished
		dbctx, dbcancel := codingDBContext()
		updated, err := s.store.UpdateCodingRun(dbctx, run)
		if err == nil {
			run = updated
		}
		projectID := run.ProjectID
		_, _ = s.store.AppendAudit(dbctx, authSubject, "coding.complete", &projectID, fmt.Sprintf("coding_run#%d", run.ID), map[string]any{
			"coding_run_id": run.ID, "files_changed": 0, "findings": len(auditRes.Findings), "steps": stepsUsed, "tokens": totalTokens,
		})
		dbcancel()
		logbuf.Infof("coding", "run #%d completed with no workspace changes (audit findings=%d)", run.ID, len(auditRes.Findings))
		return
	}

	approvalCtx, approvalCancel := context.WithTimeout(context.Background(), 15*time.Second)
	runRecord, approval, approvalErr := s.orch.RequestPublishApproval(approvalCtx, authSubject, run.ProjectID, map[string]any{
		"coding_run_id": run.ID, "goal": run.Goal, "files_changed": len(touched),
	})
	approvalCancel()
	if approvalErr != nil {
		s.failCodingRun(&run, "request publish approval failed: "+approvalErr.Error())
		return
	}
	run.Status = "awaiting_approval"
	run.RunID = &runRecord.ID
	run.ApprovalID = &approval.ID
	run.FinishedAt = &finished
	finishCtx, finishCancel := codingDBContext()
	updated, updateErr := s.store.UpdateCodingRun(finishCtx, run)
	databaseProjectID := run.ProjectID
	_, _ = s.store.AppendAudit(finishCtx, authSubject, "coding.complete", &databaseProjectID, fmt.Sprintf("coding_run#%d", run.ID), map[string]any{
		"coding_run_id": run.ID, "files_changed": len(touched), "findings": len(auditRes.Findings),
		"run_id": runRecord.ID, "approval_id": approval.ID, "steps": stepsUsed, "tokens": totalTokens,
	})
	finishCancel()
	if updateErr != nil {
		logbuf.Warnf("coding", "update coding run #%d completion failed: %v", run.ID, updateErr)
	}
	logbuf.Infof("coding", "run #%d finished at publish approval #%d (%d files, %d audit findings)", run.ID, approval.ID, len(touched), len(auditRes.Findings))
	_ = updated
}
