package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type ProjectSite struct {
	ProjectID      int64           `json:"project_id"`
	Brief          json.RawMessage `json:"brief"`
	GeneratedFiles []string        `json:"generated_files"`
	GeneratedAt    *time.Time      `json:"generated_at,omitempty"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// GetProjectSite returns the persisted website draft and generated manifest.
func (d *DB) GetProjectSite(ctx context.Context, projectID int64) (ProjectSite, bool, error) {
	var s ProjectSite
	var briefRaw, filesRaw []byte
	err := d.Pool.QueryRow(ctx, `SELECT project_id, brief, generated_files, generated_at, updated_at
		FROM project_sites WHERE project_id=$1`, projectID).
		Scan(&s.ProjectID, &briefRaw, &filesRaw, &s.GeneratedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProjectSite{}, false, nil
	}
	if err != nil {
		return ProjectSite{}, false, err
	}
	s.Brief = json.RawMessage(briefRaw)
	if len(filesRaw) > 0 {
		_ = json.Unmarshal(filesRaw, &s.GeneratedFiles)
	}
	if s.GeneratedFiles == nil {
		s.GeneratedFiles = []string{}
	}
	return s, true, nil
}

// SaveProjectSiteBrief stores the normalized website brief without touching the
// generated-file manifest.
func (d *DB) SaveProjectSiteBrief(ctx context.Context, projectID int64, brief []byte) error {
	_, err := d.Pool.Exec(ctx, `INSERT INTO project_sites(project_id, brief)
		VALUES($1, $2::jsonb)
		ON CONFLICT (project_id) DO UPDATE SET brief=EXCLUDED.brief, updated_at=now()`,
		projectID, string(brief))
	return err
}

// SaveProjectSiteGenerated records the real files written by the generator.
func (d *DB) SaveProjectSiteGenerated(ctx context.Context, projectID int64, files []string) error {
	if files == nil {
		files = []string{}
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return err
	}
	_, err = d.Pool.Exec(ctx, `INSERT INTO project_sites(project_id, generated_files, generated_at)
		VALUES($1, $2::jsonb, now())
		ON CONFLICT (project_id) DO UPDATE SET generated_files=EXCLUDED.generated_files,
		generated_at=now(), updated_at=now()`, projectID, string(raw))
	return err
}
