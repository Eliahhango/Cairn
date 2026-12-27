package orchestrator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Eliahhango/Cairn/audit"
	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/scaffold"
	"github.com/Eliahhango/Cairn/security"
)

// Service implements the bounded generate -> audit -> approval -> publish
// workflow. Every persisted record is derived from real filesystem work.
type Service struct {
	db            *db.DB
	workspaceRoot string
	maxSteps      int
}

type AuditResult struct {
	Findings     []db.Finding `json:"findings"`
	FilesScanned int          `json:"files_scanned"`
}

func New(database *db.DB, workspaceRoot string, maxSteps int) *Service {
	if maxSteps <= 0 {
		maxSteps = 20
	}
	return &Service{db: database, workspaceRoot: workspaceRoot, maxSteps: maxSteps}
}

func (s *Service) WorkspaceRoot() string { return s.workspaceRoot }

func actorOr(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "system"
	}
	return actor
}

func supportedTemplate(t string) bool {
	for _, x := range scaffold.Templates {
		if x == t {
			return true
		}
	}
	return false
}

func (s *Service) resolveMaxSteps(ctx context.Context) int {
	if raw, ok, err := s.db.GetSetting(ctx, "pipeline.max_steps"); err == nil && ok {
		if n, perr := strconv.Atoi(strings.TrimSpace(raw)); perr == nil && n >= 1 && n <= 100 {
			return n
		}
	}
	return s.maxSteps
}

func (s *Service) projectDir(p db.Project) (string, error) {
	if err := security.ValidateSlug(p.Slug); err != nil {
		return "", err
	}
	return security.SafeJoin(s.workspaceRoot, p.Slug)
}

// ProjectDir returns the confined workspace directory for a project.
func (s *Service) ProjectDir(ctx context.Context, projectID int64) (string, error) {
	p, err := s.db.GetProject(ctx, projectID)
	if err != nil {
		return "", err
	}
	return s.projectDir(p)
}

func (s *Service) auditEvent(ctx context.Context, actor, action string, projectID int64, target string, detail any) {
	var pid *int64
	if projectID > 0 {
		pid = &projectID
	}
	_, _ = s.db.AppendAudit(ctx, actorOr(actor), action, pid, target, detail)
}

func (s *Service) CreateProject(ctx context.Context, actor, slug, name, description, template string) (db.Project, error) {
	if err := security.ValidateSlug(slug); err != nil {
		return db.Project{}, err
	}
	cleanName, err := security.CleanName(name, 120)
	if err != nil {
		return db.Project{}, err
	}
	description = strings.TrimSpace(description)
	if len([]rune(description)) > 1000 {
		return db.Project{}, errors.New("description exceeds 1000 characters")
	}
	if template == "" {
		template = "landing"
		if raw, ok, err := s.db.GetSetting(ctx, "default_project_template"); err == nil && ok && strings.TrimSpace(raw) != "" {
			template = strings.TrimSpace(raw)
		}
	}
	if !supportedTemplate(template) {
		return db.Project{}, fmt.Errorf("unknown template %q", template)
	}
	p, err := s.db.CreateProject(ctx, slug, cleanName, description, template)
	if err != nil {
		return db.Project{}, err
	}
	dir, err := s.projectDir(p)
	if err == nil {
		err = os.MkdirAll(dir, 0o750)
	}
	if err != nil {
		_ = s.db.DeleteProject(ctx, p.ID)
		return db.Project{}, fmt.Errorf("create project workspace: %w", err)
	}
	logbuf.Infof("project", "created project %s (%s template)", p.Slug, template)
	s.auditEvent(ctx, actor, "project.create", p.ID, p.Slug, map[string]any{"slug": slug, "template": template})
	return p, nil
}

func (s *Service) Generate(ctx context.Context, actor string, projectID int64) ([]string, error) {
	p, err := s.db.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	dir, err := s.projectDir(p)
	if err != nil {
		return nil, err
	}
	files, err := scaffold.Generate(dir, p.Name, p.Template)
	if err != nil {
		return nil, err
	}
	if err := s.db.UpdateProjectStatus(ctx, p.ID, "generated"); err != nil {
		return nil, err
	}
	logbuf.Infof("project", "generated %d files for %s", len(files), p.Slug)
	s.auditEvent(ctx, actor, "project.generate", p.ID, p.Slug, map[string]any{"template": p.Template, "files": files})
	return files, nil
}

func (s *Service) Audit(ctx context.Context, actor string, projectID int64) (AuditResult, error) {
	p, err := s.db.GetProject(ctx, projectID)
	if err != nil {
		return AuditResult{}, err
	}
	dir, err := s.projectDir(p)
	if err != nil {
		return AuditResult{}, err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return AuditResult{}, errors.New("project workspace does not exist; generate the project first")
	}
	found, filesScanned, err := audit.ScanDir(dir)
	if err != nil {
		return AuditResult{}, err
	}
	rows := make([]db.Finding, 0, len(found))
	bySeverity := map[string]int{}
	for _, f := range found {
		bySeverity[f.Severity]++
		rows = append(rows, db.Finding{
			ProjectID:      p.ID,
			RuleID:         f.RuleID,
			Severity:       f.Severity,
			Title:          f.Title,
			Path:           f.Path,
			Line:           f.Line,
			Excerpt:        f.Excerpt,
			Recommendation: f.Recommendation,
		})
	}
	if err := s.db.ReplaceFindings(ctx, p.ID, rows); err != nil {
		return AuditResult{}, err
	}
	if p.Status != "published" {
		_ = s.db.UpdateProjectStatus(ctx, p.ID, "audited")
	}
	logbuf.Infof("audit", "scanned %d files for %s: %d findings", filesScanned, p.Slug, len(rows))
	s.auditEvent(ctx, actor, "project.audit", p.ID, p.Slug, map[string]any{
		"files_scanned": filesScanned,
		"findings":      len(rows),
		"by_severity":   bySeverity,
	})
	stored, err := s.db.ListFindings(ctx, p.ID)
	if err != nil {
		return AuditResult{}, err
	}
	return AuditResult{Findings: stored, FilesScanned: filesScanned}, nil
}

// bstep guards the bounded step budget.
func (s *Service) consumeStep(run *db.Run) error {
	run.StepsUsed++
	if run.StepsUsed > run.MaxSteps {
		return fmt.Errorf("run exceeded max steps (%d)", run.MaxSteps)
	}
	return nil
}

func (s *Service) failRun(ctx context.Context, actor string, run db.Run, err error) (db.Run, error) {
	now := time.Now()
	run.Status = "failed"
	run.Error = err.Error()
	run.FinishedAt = &now
	_ = s.db.UpdateRun(ctx, run)
	s.auditEvent(ctx, actor, "run.failed", run.ProjectID, fmt.Sprintf("run#%d", run.ID), map[string]any{"run_id": run.ID, "error": err.Error()})
	return run, err
}

// RunPipeline runs generate and audit for real, then stops at a human approval
// gate before publishing. It never auto-approves publish.
func (s *Service) RunPipeline(ctx context.Context, actor string, projectID int64) (db.Run, *db.Approval, error) {
	if _, err := s.db.GetProject(ctx, projectID); err != nil {
		return db.Run{}, nil, err
	}
	run, err := s.db.CreateRun(ctx, projectID, s.resolveMaxSteps(ctx))
	if err != nil {
		return db.Run{}, nil, err
	}
	run.Status = "running"
	if err := s.consumeStep(&run); err != nil {
		r, e := s.failRun(ctx, actor, run, err)
		return r, nil, e
	}
	if _, err := s.Generate(ctx, actor, projectID); err != nil {
		r, e := s.failRun(ctx, actor, run, err)
		return r, nil, e
	}
	if err := s.consumeStep(&run); err != nil {
		r, e := s.failRun(ctx, actor, run, err)
		return r, nil, e
	}
	if _, err := s.Audit(ctx, actor, projectID); err != nil {
		r, e := s.failRun(ctx, actor, run, err)
		return r, nil, e
	}
	if err := s.consumeStep(&run); err != nil {
		r, e := s.failRun(ctx, actor, run, err)
		return r, nil, e
	}
	payload, _ := json.Marshal(map[string]any{"run_id": run.ID, "project_id": projectID})
	approval, err := s.db.CreateApproval(ctx, projectID, run.ID, "publish_project", string(payload))
	if err != nil {
		r, e := s.failRun(ctx, actor, run, err)
		return r, nil, e
	}
	run.Status = "awaiting_approval"
	run.ApprovalID = &approval.ID
	if err := s.db.UpdateRun(ctx, run); err != nil {
		r, e := s.failRun(ctx, actor, run, err)
		return r, nil, e
	}
	s.auditEvent(ctx, actor, "approval.request", projectID, fmt.Sprintf("approval#%d", approval.ID), map[string]any{
		"approval_id": approval.ID, "run_id": run.ID, "action": approval.Action,
	})
	return run, &approval, nil
}

// RequestPublishApproval creates a persisted run and a pending publish
// approval without generating template files. Used after autonomous coding has
// already changed the real workspace, so the same human publish gate applies.
func (s *Service) RequestPublishApproval(ctx context.Context, actor string, projectID int64, extra map[string]any) (db.Run, db.Approval, error) {
	if _, err := s.db.GetProject(ctx, projectID); err != nil {
		return db.Run{}, db.Approval{}, err
	}
	run, err := s.db.CreateRun(ctx, projectID, 1)
	if err != nil {
		return db.Run{}, db.Approval{}, err
	}
	run.Status = "awaiting_approval"
	payloadMap := map[string]any{"run_id": run.ID, "project_id": projectID}
	for k, v := range extra {
		payloadMap[k] = v
	}
	payload, _ := json.Marshal(payloadMap)
	approval, err := s.db.CreateApproval(ctx, projectID, run.ID, "publish_project", string(payload))
	if err != nil {
		_, _ = s.failRun(ctx, actor, run, err)
		return db.Run{}, db.Approval{}, err
	}
	run.ApprovalID = &approval.ID
	if err := s.db.UpdateRun(ctx, run); err != nil {
		_, _ = s.failRun(ctx, actor, run, err)
		return db.Run{}, db.Approval{}, err
	}
	s.auditEvent(ctx, actor, "approval.request", projectID, fmt.Sprintf("approval#%d", approval.ID), map[string]any{
		"approval_id": approval.ID, "run_id": run.ID, "action": approval.Action,
	})
	return run, approval, nil
}

// RequestDelete creates a pending approval gate for deleting a project.
func (s *Service) RequestDelete(ctx context.Context, actor string, projectID int64) (db.Approval, error) {
	if _, err := s.db.GetProject(ctx, projectID); err != nil {
		return db.Approval{}, err
	}
	run, err := s.db.CreateRun(ctx, projectID, 1)
	if err != nil {
		return db.Approval{}, err
	}
	run.Status = "awaiting_approval"
	payload, _ := json.Marshal(map[string]any{"run_id": run.ID, "project_id": projectID})
	approval, err := s.db.CreateApproval(ctx, projectID, run.ID, "delete_project", string(payload))
	if err != nil {
		_, _ = s.failRun(ctx, actor, run, err)
		return db.Approval{}, err
	}
	run.ApprovalID = &approval.ID
	if err := s.db.UpdateRun(ctx, run); err != nil {
		return db.Approval{}, err
	}
	s.auditEvent(ctx, actor, "approval.request", projectID, fmt.Sprintf("approval#%d", approval.ID), map[string]any{
		"approval_id": approval.ID, "run_id": run.ID, "action": approval.Action,
	})
	return approval, nil
}

// DecideApproval records a human decision and executes the approved action.
func (s *Service) DecideApproval(ctx context.Context, actor string, approvalID int64, approve bool, note string) (db.Approval, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 500 {
		return db.Approval{}, errors.New("note exceeds 500 characters")
	}
	a, err := s.db.GetApproval(ctx, approvalID)
	if err != nil {
		return db.Approval{}, err
	}
	status := "rejected"
	if approve {
		status = "approved"
	}
	a, err = s.db.DecideApproval(ctx, approvalID, status, note)
	if err != nil {
		return db.Approval{}, err
	}
	s.auditEvent(ctx, actor, "approval.decide", a.ProjectID, fmt.Sprintf("approval#%d", a.ID), map[string]any{
		"approval_id": a.ID, "action": a.Action, "status": a.Status, "note": note,
	})
	if !approve {
		if a.Action == "publish_project" {
			if run, rerr := s.db.GetRun(ctx, a.RunID); rerr == nil {
				now := time.Now()
				run.Status = "rejected"
				run.Error = "publish rejected by reviewer"
				run.FinishedAt = &now
				_ = s.db.UpdateRun(ctx, run)
			}
			_ = s.db.UpdateCodingRunForApproval(ctx, a.ID, "rejected", "publish rejected by reviewer")
		}
		return a, nil
	}
	switch a.Action {
	case "publish_project":
		project, err := s.db.GetProject(ctx, a.ProjectID)
		if err != nil {
			return a, err
		}
		run, err := s.db.GetRun(ctx, a.RunID)
		if err != nil {
			return a, err
		}
		if _, err := s.publishProject(ctx, actor, project, run); err != nil {
			_, _ = s.failRun(ctx, actor, run, err)
			_ = s.db.UpdateCodingRunForApproval(ctx, a.ID, "failed", "publish failed: "+err.Error())
			return a, err
		}
		_ = s.db.UpdateCodingRunForApproval(ctx, a.ID, "published", "")
		return a, nil
	case "delete_project":
		project, err := s.db.GetProject(ctx, a.ProjectID)
		if err != nil {
			return a, err
		}
		dir, err := s.projectDir(project)
		if err != nil {
			return a, err
		}
		if err := os.RemoveAll(dir); err != nil {
			return a, fmt.Errorf("remove workspace: %w", err)
		}
		if err := s.db.DeleteProject(ctx, project.ID); err != nil {
			return a, err
		}
		s.auditEvent(ctx, actor, "project.delete", project.ID, project.Slug, map[string]any{"slug": project.Slug})
		return a, nil
	default:
		return a, fmt.Errorf("unsupported approval action %q", a.Action)
	}
}

type manifestEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

func (s *Service) publishProject(ctx context.Context, actor string, p db.Project, run db.Run) (db.Artifact, error) {
	srcDir, err := s.projectDir(p)
	if err != nil {
		return db.Artifact{}, err
	}
	if info, err := os.Stat(srcDir); err != nil || !info.IsDir() {
		return db.Artifact{}, errors.New("project workspace missing; cannot publish")
	}
	version, err := s.db.NextArtifactVersion(ctx, p.ID)
	if err != nil {
		return db.Artifact{}, err
	}
	relDep := filepath.ToSlash(filepath.Join("deployments", fmt.Sprintf("%s-v%d", p.Slug, version)))
	destDir, err := security.SafeJoin(s.workspaceRoot, relDep)
	if err != nil {
		return db.Artifact{}, err
	}
	if err := os.RemoveAll(destDir); err != nil {
		return db.Artifact{}, err
	}
	if err := os.MkdirAll(destDir, 0o750); err != nil {
		return db.Artifact{}, err
	}
	cleanup := func() { _ = os.RemoveAll(destDir) }

	var entries []manifestEntry
	var totalSize int64
	walkErr := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		srcFile, err := os.Open(path)
		if err != nil {
			return err
		}
		defer srcFile.Close()
		destAbs, err := security.SafeJoin(destDir, rel)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(destAbs), 0o750); err != nil {
			return err
		}
		destFile, err := os.OpenFile(destAbs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(destFile, h), io.LimitReader(srcFile, 512<<20))
		closeErr := destFile.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		totalSize += n
		entries = append(entries, manifestEntry{Path: rel, SHA256: hex.EncodeToString(h.Sum(nil)), Size: n})
		return nil
	})
	if walkErr != nil {
		cleanup()
		return db.Artifact{}, fmt.Errorf("copy project: %w", walkErr)
	}
	if len(entries) == 0 {
		cleanup()
		return db.Artifact{}, errors.New("nothing to publish: workspace is empty")
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })

	// Real verification pass: required entrypoint plus destination hash match.
	verified := false
	for _, e := range entries {
		destAbs, err := security.SafeJoin(destDir, e.Path)
		if err != nil {
			cleanup()
			return db.Artifact{}, err
		}
		data, err := os.ReadFile(destAbs)
		if err != nil {
			cleanup()
			return db.Artifact{}, err
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != e.SHA256 || int64(len(data)) != e.Size {
			cleanup()
			return db.Artifact{}, fmt.Errorf("verification failed for %s", e.Path)
		}
		if e.Path == "index.html" && e.Size > 0 {
			verified = true
		}
	}
	if !verified {
		cleanup()
		return db.Artifact{}, errors.New("verification failed: index.html is missing or empty")
	}

	agg := sha256.New()
	for _, e := range entries {
		agg.Write([]byte(e.Path + ":" + e.SHA256 + "\n"))
	}
	aggHash := hex.EncodeToString(agg.Sum(nil))
	manifest, err := json.Marshal(map[string]any{
		"files": entries, "verified_checks": []string{"index_present_nonempty", "destination_sha256_match"},
	})
	if err != nil {
		cleanup()
		return db.Artifact{}, err
	}
	artifact, err := s.db.CreateArtifact(ctx, db.Artifact{
		ProjectID: p.ID,
		RunID:     run.ID,
		Version:   version,
		Path:      relDep,
		SHA256:    aggHash,
		SizeBytes: totalSize,
		FileCount: len(entries),
		Verified:  verified,
		Manifest:  manifest,
	})
	if err != nil {
		cleanup()
		return db.Artifact{}, err
	}
	now := time.Now()
	run.Status = "completed"
	run.Error = ""
	run.ArtifactPath = relDep
	run.FinishedAt = &now
	if err := s.db.UpdateRun(ctx, run); err != nil {
		return artifact, err
	}
	if err := s.db.UpdateProjectStatus(ctx, p.ID, "published"); err != nil {
		return artifact, err
	}
	logbuf.Infof("publish", "verified artifact %s (%d files, %d bytes)", relDep, len(entries), totalSize)
	s.auditEvent(ctx, actor, "artifact.publish", p.ID, relDep, map[string]any{
		"artifact_id": artifact.ID, "run_id": run.ID, "version": version,
		"sha256": aggHash, "file_count": len(entries), "size_bytes": totalSize, "verified": verified,
	})
	return artifact, nil
}

// ListFiles returns relative paths in the project workspace for UI display.
func (s *Service) ListFiles(ctx context.Context, projectID int64) ([]string, error) {
	p, err := s.db.GetProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	dir, err := s.projectDir(p)
	if err != nil {
		return nil, err
	}
	out := []string{}
	if _, err := os.Stat(dir); err != nil {
		return out, nil
	}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel, err := filepath.Rel(dir, path); err == nil {
			out = append(out, filepath.ToSlash(rel))
		}
		if len(out) >= 500 {
			return fs.SkipAll
		}
		return nil
	})
	sort.Strings(out)
	return out, nil
}

// ProjectSnapshot reads bounded real file contents from a project workspace for
// optional LLM agent context. Symlinks and binary files are skipped.
func (s *Service) ProjectSnapshot(ctx context.Context, projectID int64, maxFiles, maxFileBytes, maxTotalBytes int) (string, error) {
	p, err := s.db.GetProject(ctx, projectID)
	if err != nil {
		return "", err
	}
	dir, err := s.projectDir(p)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", errors.New("project workspace does not exist; generate the project first")
	}
	if maxFiles <= 0 {
		maxFiles = 30
	}
	if maxFileBytes <= 0 {
		maxFileBytes = 8192
	}
	if maxTotalBytes <= 0 {
		maxTotalBytes = 32768
	}
	files := []string{}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "dist", ".next":
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if rel, rerr := filepath.Rel(dir, path); rerr == nil {
			files = append(files, filepath.ToSlash(rel))
		}
		if len(files) >= maxFiles*4 {
			return fs.SkipAll
		}
		return nil
	})
	sort.Strings(files)
	var b strings.Builder
	fmt.Fprintf(&b, "Project: %s (slug: %s, template: %s, status: %s)\n", p.Name, p.Slug, p.Template, p.Status)
	b.WriteString("Files are real workspace contents, bounded for prompt size.\n\n")
	used := 0
	included := 0
	for _, rel := range files {
		if included >= maxFiles || used >= maxTotalBytes {
			break
		}
		data, err := security.ReadFileWithin(dir, rel, int64(maxFileBytes))
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		snippet := string(data)
		remaining := maxTotalBytes - used
		if len(snippet) > remaining {
			snippet = snippet[:remaining]
		}
		fmt.Fprintf(&b, "### %s\n%s\n\n", rel, snippet)
		used += len(snippet)
		included++
	}
	if included == 0 {
		b.WriteString("(No readable files were found in the project workspace.)\n")
	}
	return b.String(), nil
}
