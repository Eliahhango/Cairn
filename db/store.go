package db

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrSlugTaken          = errors.New("slug already exists")
	ErrApprovalNotPending = errors.New("approval is not pending")
)

type Project struct {
	ID          int64     `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Template    string    `json:"template"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Run struct {
	ID           int64      `json:"id"`
	ProjectID    int64      `json:"project_id"`
	Status       string     `json:"status"`
	StepsUsed    int        `json:"steps_used"`
	MaxSteps     int        `json:"max_steps"`
	Error        string     `json:"error"`
	ApprovalID   *int64     `json:"approval_id,omitempty"`
	ArtifactPath string     `json:"artifact_path"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

type Finding struct {
	ID             int64     `json:"id"`
	ProjectID      int64     `json:"project_id"`
	RuleID         string    `json:"rule_id"`
	Severity       string    `json:"severity"`
	Title          string    `json:"title"`
	Path           string    `json:"path"`
	Line           int       `json:"line"`
	Excerpt        string    `json:"excerpt"`
	Recommendation string    `json:"recommendation"`
	CreatedAt      time.Time `json:"created_at"`
}

type Approval struct {
	ID          int64      `json:"id"`
	ProjectID   int64      `json:"project_id"`
	RunID       int64      `json:"run_id"`
	Action      string     `json:"action"`
	Payload     string     `json:"payload"`
	Status      string     `json:"status"`
	Note        string     `json:"note"`
	RequestedAt time.Time  `json:"requested_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
}

type Artifact struct {
	ID        int64           `json:"id"`
	ProjectID int64           `json:"project_id"`
	RunID     int64           `json:"run_id"`
	Version   int             `json:"version"`
	Path      string          `json:"path"`
	SHA256    string          `json:"sha256"`
	SizeBytes int64           `json:"size_bytes"`
	FileCount int             `json:"file_count"`
	Verified  bool            `json:"verified"`
	Manifest  json.RawMessage `json:"manifest"`
	CreatedAt time.Time       `json:"created_at"`
}

type AuditEntry struct {
	ID        int64           `json:"id"`
	TS        time.Time       `json:"ts"`
	Actor     string          `json:"actor"`
	Action    string          `json:"action"`
	ProjectID *int64          `json:"project_id,omitempty"`
	Target    string          `json:"target"`
	Detail    json.RawMessage `json:"detail"`
	PrevHash  string          `json:"prev_hash"`
	Hash      string          `json:"hash"`
}

type ProviderUsage struct {
	ID          int64     `json:"id"`
	TS          time.Time `json:"ts"`
	Provider    string    `json:"provider"`
	Model       string    `json:"model"`
	TotalTokens int       `json:"total_tokens"`
	OK          bool      `json:"ok"`
	Error       string    `json:"error"`
}

type ProviderSummary struct {
	Calls       int64 `json:"calls"`
	TotalTokens int64 `json:"total_tokens"`
	FailedCalls int64 `json:"failed_calls"`
}

func (d *DB) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := d.Pool.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func (d *DB) SetSetting(ctx context.Context, key, value string) error {
	_, err := d.Pool.Exec(ctx, `INSERT INTO settings(key,value,updated_at) VALUES($1,$2,now())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, key, value)
	return err
}

func (d *DB) CreateProject(ctx context.Context, slug, name, description, template string) (Project, error) {
	var p Project
	err := d.Pool.QueryRow(ctx, `INSERT INTO projects(slug,name,description,template) VALUES($1,$2,$3,$4)
		RETURNING id,slug,name,description,template,status,created_at,updated_at`,
		slug, name, description, template).Scan(&p.ID, &p.Slug, &p.Name, &p.Description, &p.Template, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Project{}, ErrSlugTaken
	}
	return p, err
}

func (d *DB) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := d.Pool.Query(ctx, `SELECT id,slug,name,description,template,status,created_at,updated_at FROM projects ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Description, &p.Template, &p.Status, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (d *DB) GetProject(ctx context.Context, id int64) (Project, error) {
	var p Project
	err := d.Pool.QueryRow(ctx, `SELECT id,slug,name,description,template,status,created_at,updated_at FROM projects WHERE id=$1`, id).
		Scan(&p.ID, &p.Slug, &p.Name, &p.Description, &p.Template, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return p, err
}

func (d *DB) UpdateProjectStatus(ctx context.Context, id int64, status string) error {
	ct, err := d.Pool.Exec(ctx, `UPDATE projects SET status=$2, updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) DeleteProject(ctx context.Context, id int64) error {
	ct, err := d.Pool.Exec(ctx, `DELETE FROM projects WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (d *DB) CreateRun(ctx context.Context, projectID int64, maxSteps int) (Run, error) {
	var r Run
	err := d.Pool.QueryRow(ctx, `INSERT INTO runs(project_id,status,max_steps) VALUES($1,'running',$2)
		RETURNING id,project_id,status,steps_used,max_steps,error,approval_id,artifact_path,created_at,finished_at`,
		projectID, maxSteps).Scan(&r.ID, &r.ProjectID, &r.Status, &r.StepsUsed, &r.MaxSteps, &r.Error, &r.ApprovalID, &r.ArtifactPath, &r.CreatedAt, &r.FinishedAt)
	return r, err
}

func (d *DB) UpdateRun(ctx context.Context, r Run) error {
	_, err := d.Pool.Exec(ctx, `UPDATE runs SET status=$2, steps_used=$3, error=$4, approval_id=$5, artifact_path=$6,
		finished_at=CASE WHEN $7 THEN now() ELSE finished_at END WHERE id=$1`,
		r.ID, r.Status, r.StepsUsed, r.Error, r.ApprovalID, r.ArtifactPath, r.FinishedAt != nil)
	return err
}

func (d *DB) GetRun(ctx context.Context, id int64) (Run, error) {
	var r Run
	err := d.Pool.QueryRow(ctx, `SELECT id,project_id,status,steps_used,max_steps,error,approval_id,artifact_path,created_at,finished_at FROM runs WHERE id=$1`, id).
		Scan(&r.ID, &r.ProjectID, &r.Status, &r.StepsUsed, &r.MaxSteps, &r.Error, &r.ApprovalID, &r.ArtifactPath, &r.CreatedAt, &r.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	return r, err
}

func (d *DB) ListRuns(ctx context.Context, projectID int64) ([]Run, error) {
	rows, err := d.Pool.Query(ctx, `SELECT id,project_id,status,steps_used,max_steps,error,approval_id,artifact_path,created_at,finished_at
		FROM runs WHERE project_id=$1 ORDER BY id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		var r Run
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Status, &r.StepsUsed, &r.MaxSteps, &r.Error, &r.ApprovalID, &r.ArtifactPath, &r.CreatedAt, &r.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *DB) ReplaceFindings(ctx context.Context, projectID int64, findings []Finding) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM findings WHERE project_id=$1`, projectID); err != nil {
		return err
	}
	for _, f := range findings {
		if _, err := tx.Exec(ctx, `INSERT INTO findings(project_id,rule_id,severity,title,path,line,excerpt,recommendation)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (project_id,rule_id,path,line,excerpt) DO NOTHING`,
			projectID, f.RuleID, f.Severity, f.Title, f.Path, f.Line, f.Excerpt, f.Recommendation); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (d *DB) ListFindings(ctx context.Context, projectID int64) ([]Finding, error) {
	rows, err := d.Pool.Query(ctx, `SELECT id,project_id,rule_id,severity,title,path,line,excerpt,recommendation,created_at
		FROM findings WHERE project_id=$1 ORDER BY CASE severity WHEN 'high' THEN 0 WHEN 'medium' THEN 1 WHEN 'low' THEN 2 ELSE 3 END, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Finding{}
	for rows.Next() {
		var f Finding
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.RuleID, &f.Severity, &f.Title, &f.Path, &f.Line, &f.Excerpt, &f.Recommendation, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (d *DB) CreateApproval(ctx context.Context, projectID, runID int64, action, payload string) (Approval, error) {
	if payload == "" {
		payload = "{}"
	}
	var a Approval
	err := d.Pool.QueryRow(ctx, `INSERT INTO approvals(project_id,run_id,action,payload) VALUES($1,$2,$3,$4)
		RETURNING id,project_id,run_id,action,payload,status,note,requested_at,decided_at`,
		projectID, runID, action, payload).Scan(&a.ID, &a.ProjectID, &a.RunID, &a.Action, &a.Payload, &a.Status, &a.Note, &a.RequestedAt, &a.DecidedAt)
	return a, err
}

func scanApproval(row pgx.Row) (Approval, error) {
	var a Approval
	err := row.Scan(&a.ID, &a.ProjectID, &a.RunID, &a.Action, &a.Payload, &a.Status, &a.Note, &a.RequestedAt, &a.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Approval{}, ErrNotFound
	}
	return a, err
}

func (d *DB) GetApproval(ctx context.Context, id int64) (Approval, error) {
	return scanApproval(d.Pool.QueryRow(ctx, `SELECT id,project_id,run_id,action,payload,status,note,requested_at,decided_at FROM approvals WHERE id=$1`, id))
}

func (d *DB) ListApprovals(ctx context.Context, status string) ([]Approval, error) {
	var rows pgx.Rows
	var err error
	if status != "" {
		rows, err = d.Pool.Query(ctx, `SELECT id,project_id,run_id,action,payload,status,note,requested_at,decided_at FROM approvals WHERE status=$1 ORDER BY id DESC`, status)
	} else {
		rows, err = d.Pool.Query(ctx, `SELECT id,project_id,run_id,action,payload,status,note,requested_at,decided_at FROM approvals ORDER BY id DESC LIMIT 200`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Approval{}
	for rows.Next() {
		a, err := scanApproval(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (d *DB) DecideApproval(ctx context.Context, id int64, status, note string) (Approval, error) {
	if status != "approved" && status != "rejected" {
		return Approval{}, fmt.Errorf("invalid decision status %q", status)
	}
	a, err := scanApproval(d.Pool.QueryRow(ctx, `UPDATE approvals SET status=$2, note=$3, decided_at=now()
		WHERE id=$1 AND status='pending'
		RETURNING id,project_id,run_id,action,payload,status,note,requested_at,decided_at`, id, status, note))
	if errors.Is(err, ErrNotFound) {
		if _, getErr := d.GetApproval(ctx, id); getErr == nil {
			return Approval{}, ErrApprovalNotPending
		}
	}
	return a, err
}

func (d *DB) NextArtifactVersion(ctx context.Context, projectID int64) (int, error) {
	var v int
	err := d.Pool.QueryRow(ctx, `SELECT COALESCE(MAX(version),0)+1 FROM artifacts WHERE project_id=$1`, projectID).Scan(&v)
	return v, err
}

func (d *DB) CreateArtifact(ctx context.Context, a Artifact) (Artifact, error) {
	if len(a.Manifest) == 0 {
		a.Manifest = json.RawMessage(`{}`)
	}
	err := d.Pool.QueryRow(ctx, `INSERT INTO artifacts(project_id,run_id,version,path,sha256,size_bytes,file_count,verified,manifest)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb)
		RETURNING id,created_at`, a.ProjectID, a.RunID, a.Version, a.Path, a.SHA256, a.SizeBytes, a.FileCount, a.Verified, string(a.Manifest)).
		Scan(&a.ID, &a.CreatedAt)
	return a, err
}

func (d *DB) ListArtifacts(ctx context.Context, projectID int64) ([]Artifact, error) {
	rows, err := d.Pool.Query(ctx, `SELECT id,project_id,run_id,version,path,sha256,size_bytes,file_count,verified,manifest,created_at
		FROM artifacts WHERE project_id=$1 ORDER BY id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Artifact{}
	for rows.Next() {
		var a Artifact
		var manifest []byte
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.RunID, &a.Version, &a.Path, &a.SHA256, &a.SizeBytes, &a.FileCount, &a.Verified, &manifest, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Manifest = json.RawMessage(manifest)
		out = append(out, a)
	}
	return out, rows.Err()
}

// AppendAudit writes a hash-chained audit entry. An advisory transaction lock
// serializes appends so the chain cannot fork under concurrent requests.
func (d *DB) AppendAudit(ctx context.Context, actor, action string, projectID *int64, target string, detail any) (AuditEntry, error) {
	detailBytes, err := canonicalDetail(detail)
	if err != nil {
		return AuditEntry{}, err
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return AuditEntry{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(94201427)`); err != nil {
		return AuditEntry{}, err
	}
	var prev string
	err = tx.QueryRow(ctx, `SELECT hash FROM audit_log ORDER BY id DESC LIMIT 1`).Scan(&prev)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return AuditEntry{}, err
	}
	sum := sha256.New()
	sum.Write([]byte(prev))
	sum.Write([]byte("\n" + actor + "\n" + action + "\n" + target + "\n"))
	sum.Write(detailBytes)
	hash := hex.EncodeToString(sum.Sum(nil))
	var e AuditEntry
	var detailStr string
	err = tx.QueryRow(ctx, `INSERT INTO audit_log(actor,action,project_id,target,detail,prev_hash,hash)
		VALUES($1,$2,$3,$4,$5,$6,$7)
		RETURNING id,ts,actor,action,project_id,target,detail,prev_hash,hash`,
		actor, action, projectID, target, string(detailBytes), prev, hash).
		Scan(&e.ID, &e.TS, &e.Actor, &e.Action, &e.ProjectID, &e.Target, &detailStr, &e.PrevHash, &e.Hash)
	e.Detail = json.RawMessage(detailStr)
	if err != nil {
		return AuditEntry{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AuditEntry{}, err
	}
	return e, nil
}

func canonicalDetail(detail any) ([]byte, error) {
	if detail == nil {
		return []byte(`{}`), nil
	}
	switch v := detail.(type) {
	case string:
		if v == "" {
			return []byte(`{}`), nil
		}
		if !json.Valid([]byte(v)) {
			return json.Marshal(map[string]string{"text": v})
		}
		var parsed any
		_ = json.Unmarshal([]byte(v), &parsed)
		return json.Marshal(parsed)
	case []byte:
		if len(v) == 0 {
			return []byte(`{}`), nil
		}
		var parsed any
		if err := json.Unmarshal(v, &parsed); err != nil {
			return nil, err
		}
		return json.Marshal(parsed)
	default:
		return json.Marshal(v)
	}
}

func (d *DB) ListAudit(ctx context.Context, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := d.Pool.Query(ctx, `SELECT id,ts,actor,action,project_id,target,detail,prev_hash,hash
		FROM audit_log ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var detailStr string
		if err := rows.Scan(&e.ID, &e.TS, &e.Actor, &e.Action, &e.ProjectID, &e.Target, &detailStr, &e.PrevHash, &e.Hash); err != nil {
			return nil, err
		}
		e.Detail = json.RawMessage(detailStr)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (d *DB) RecordProviderUsage(ctx context.Context, provider, model string, tokens int, ok bool, errMsg string) error {
	_, err := d.Pool.Exec(ctx, `INSERT INTO provider_usage(provider,model,total_tokens,ok,error) VALUES($1,$2,$3,$4,$5)`,
		provider, model, tokens, ok, errMsg)
	return err
}

func (d *DB) ProviderUsageSummary(ctx context.Context) (ProviderSummary, error) {
	var s ProviderSummary
	err := d.Pool.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(total_tokens),0), COUNT(*) FILTER (WHERE NOT ok) FROM provider_usage`).
		Scan(&s.Calls, &s.TotalTokens, &s.FailedCalls)
	return s, err
}
