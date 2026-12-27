package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrCodingRunActive    = errors.New("a coding run is already active for this project")
	ErrCodingRunNotActive = errors.New("coding run is not active")
)

type CodingRun struct {
	ID           int64      `json:"id"`
	ProjectID    int64      `json:"project_id"`
	ProjectName  string     `json:"project_name,omitempty"`
	ProjectSlug  string     `json:"project_slug,omitempty"`
	Goal         string     `json:"goal"`
	Instructions string     `json:"instructions"`
	Status       string     `json:"status"`
	MaxSteps     int        `json:"max_steps"`
	StepsUsed    int        `json:"steps_used"`
	Model        string     `json:"model"`
	ProfileName  string     `json:"profile_name"`
	TotalTokens  int        `json:"total_tokens"`
	FilesChanged int        `json:"files_changed"`
	Summary      string     `json:"summary"`
	Error        string     `json:"error"`
	RunID        *int64     `json:"run_id,omitempty"`
	ApprovalID   *int64     `json:"approval_id,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	StartedAt    *time.Time `json:"started_at,omitempty"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

type CodingStep struct {
	ID          int64          `json:"id"`
	CodingRunID int64          `json:"coding_run_id"`
	StepNo      int            `json:"step_no"`
	Kind        string         `json:"kind"`
	Model       string         `json:"model"`
	Reply       string         `json:"reply"`
	Actions     []CodingAction `json:"actions"`
	Files       []CodingChange `json:"files_changed"`
	Diff        string         `json:"diff"`
	Tokens      int            `json:"tokens"`
	Status      string         `json:"status"`
	Error       string         `json:"error"`
	CreatedAt   time.Time      `json:"created_at"`
	rawActions  []byte
	rawFiles    []byte
}

// CodingAction is the sanitized record of one requested operation. File
// contents are not duplicated here; they live in the workspace and diff.
type CodingAction struct {
	Op   string `json:"op"`
	Path string `json:"path"`
}

// CodingChange records the real before/after hashes and sizes of an applied
// workspace file operation.
type CodingChange struct {
	Path         string `json:"path"`
	Op           string `json:"op"`
	BytesBefore  int    `json:"bytes_before"`
	BytesAfter   int    `json:"bytes_after"`
	SHA256Before string `json:"sha256_before"`
	SHA256After  string `json:"sha256_after"`
}

const codingRunSelect = `SELECT cr.id,cr.project_id,COALESCE(p.name,''),COALESCE(p.slug,''),cr.goal,cr.instructions,cr.status,cr.max_steps,cr.steps_used,cr.model,cr.profile_name,cr.total_tokens,cr.files_changed,cr.summary,cr.error,cr.run_id,cr.approval_id,cr.created_at,cr.updated_at,cr.started_at,cr.finished_at
FROM coding_runs cr LEFT JOIN projects p ON p.id=cr.project_id`

func scanCodingRun(row pgx.Row) (CodingRun, error) {
	var r CodingRun
	err := row.Scan(&r.ID, &r.ProjectID, &r.ProjectName, &r.ProjectSlug, &r.Goal, &r.Instructions, &r.Status, &r.MaxSteps, &r.StepsUsed, &r.Model, &r.ProfileName, &r.TotalTokens, &r.FilesChanged, &r.Summary, &r.Error, &r.RunID, &r.ApprovalID, &r.CreatedAt, &r.UpdatedAt, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CodingRun{}, ErrNotFound
	}
	return r, err
}

func (d *DB) CreateCodingRun(ctx context.Context, projectID int64, goal, instructions string, maxSteps int, model, profileName string) (CodingRun, error) {
	var id int64
	err := d.Pool.QueryRow(ctx, `INSERT INTO coding_runs(project_id,goal,instructions,max_steps,model,profile_name)
		VALUES($1,$2,$3,$4,$5,$6) RETURNING id`,
		projectID, goal, instructions, maxSteps, model, profileName).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return CodingRun{}, ErrCodingRunActive
		}
		return CodingRun{}, err
	}
	return d.GetCodingRun(ctx, id)
}

func (d *DB) GetCodingRun(ctx context.Context, id int64) (CodingRun, error) {
	return scanCodingRun(d.Pool.QueryRow(ctx, codingRunSelect+` WHERE cr.id=$1`, id))
}

func (d *DB) ListCodingRuns(ctx context.Context, projectID int64, limit int) ([]CodingRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var rows pgx.Rows
	var err error
	if projectID > 0 {
		rows, err = d.Pool.Query(ctx, codingRunSelect+` WHERE cr.project_id=$1 ORDER BY cr.id DESC LIMIT $2`, projectID, limit)
	} else {
		rows, err = d.Pool.Query(ctx, codingRunSelect+` ORDER BY cr.id DESC LIMIT $1`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CodingRun{}
	for rows.Next() {
		r, err := scanCodingRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (d *DB) UpdateCodingRun(ctx context.Context, r CodingRun) (CodingRun, error) {
	_, err := d.Pool.Exec(ctx, `UPDATE coding_runs SET status=$2,steps_used=$3,model=$4,profile_name=$5,total_tokens=$6,
		files_changed=$7,summary=$8,error=$9,run_id=$10,approval_id=$11,started_at=$12,finished_at=$13,updated_at=now()
		WHERE id=$1`,
		r.ID, r.Status, r.StepsUsed, r.Model, r.ProfileName, r.TotalTokens, r.FilesChanged, r.Summary, r.Error, r.RunID, r.ApprovalID, r.StartedAt, r.FinishedAt)
	if err != nil {
		return CodingRun{}, err
	}
	return d.GetCodingRun(ctx, r.ID)
}

func (d *DB) CancelCodingRun(ctx context.Context, id int64) (CodingRun, error) {
	ct, err := d.Pool.Exec(ctx, `UPDATE coding_runs SET status='cancelled',
		error=CASE WHEN error='' THEN 'cancelled by operator' ELSE error END,
		finished_at=now(), updated_at=now()
		WHERE id=$1 AND status IN ('queued','running')`, id)
	if err != nil {
		return CodingRun{}, err
	}
	if ct.RowsAffected() == 0 {
		if _, err := d.GetCodingRun(ctx, id); err != nil {
			return CodingRun{}, err
		}
		return CodingRun{}, ErrCodingRunNotActive
	}
	return d.GetCodingRun(ctx, id)
}

func (d *DB) RecoverInterruptedCodingRuns(ctx context.Context) (int64, error) {
	ct, err := d.Pool.Exec(ctx, `UPDATE coding_runs SET status='failed',
		error=CASE WHEN error='' THEN 'interrupted by server restart' ELSE error END,
		finished_at=now(), updated_at=now()
		WHERE status IN ('queued','running')`)
	if err != nil {
		return 0, err
	}
	return ct.RowsAffected(), nil
}

func (d *DB) UpdateCodingRunForApproval(ctx context.Context, approvalID int64, status, errMsg string) error {
	_, err := d.Pool.Exec(ctx, `UPDATE coding_runs SET status=$2,
		error=CASE WHEN $3<>'' THEN $3 ELSE error END,
		finished_at=COALESCE(finished_at, now()), updated_at=now()
		WHERE approval_id=$1`, approvalID, status, errMsg)
	return err
}

func scanCodingStep(row pgx.Row) (CodingStep, error) {
	var s CodingStep
	err := row.Scan(&s.ID, &s.CodingRunID, &s.StepNo, &s.Kind, &s.Model, &s.Reply, &s.rawActions, &s.rawFiles, &s.Diff, &s.Tokens, &s.Status, &s.Error, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return CodingStep{}, ErrNotFound
	}
	if err != nil {
		return CodingStep{}, err
	}
	s.Actions = []CodingAction{}
	s.Files = []CodingChange{}
	_ = json.Unmarshal(s.rawActions, &s.Actions)
	_ = json.Unmarshal(s.rawFiles, &s.Files)
	return s, nil
}

func (d *DB) CreateCodingStep(ctx context.Context, s CodingStep) (CodingStep, error) {
	actions := marshalJSONOr(s.Actions, "[]")
	files := marshalJSONOr(s.Files, "[]")
	err := d.Pool.QueryRow(ctx, `INSERT INTO coding_steps(coding_run_id,step_no,kind,model,reply,actions,files_changed,diff,tokens,status,error)
		VALUES($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8,$9,$10,$11) RETURNING id,created_at`,
		s.CodingRunID, s.StepNo, s.Kind, s.Model, s.Reply, actions, files, s.Diff, s.Tokens, s.Status, s.Error).Scan(&s.ID, &s.CreatedAt)
	if err != nil {
		return CodingStep{}, err
	}
	s.Actions = []CodingAction{}
	_ = json.Unmarshal([]byte(actions), &s.Actions)
	s.Files = []CodingChange{}
	_ = json.Unmarshal([]byte(files), &s.Files)
	return s, nil
}

func (d *DB) ListCodingSteps(ctx context.Context, codingRunID int64) ([]CodingStep, error) {
	rows, err := d.Pool.Query(ctx, `SELECT id,coding_run_id,step_no,kind,model,reply,actions,files_changed,diff,tokens,status,error,created_at
		FROM coding_steps WHERE coding_run_id=$1 ORDER BY step_no, id`, codingRunID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CodingStep{}
	for rows.Next() {
		s, err := scanCodingStep(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
