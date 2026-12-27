package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/security"
	"github.com/Eliahhango/Cairn/website"
)

// SiteFile is one real root-level website file shown in the builder.
type SiteFile struct {
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Editable bool   `json:"editable"`
}

// SiteState is the complete persisted state of a project's website draft.
type SiteState struct {
	Brief       website.Brief `json:"brief"`
	Saved       bool          `json:"saved"`
	Files       []SiteFile    `json:"files"`
	GeneratedAt *time.Time    `json:"generated_at,omitempty"`
	HasIndex    bool          `json:"has_index"`
}

func (s *Service) siteDir(ctx context.Context, projectID int64) (db.Project, string, error) {
	p, err := s.db.GetProject(ctx, projectID)
	if err != nil {
		return db.Project{}, "", err
	}
	dir, err := s.projectDir(p)
	if err != nil {
		return db.Project{}, "", err
	}
	return p, dir, nil
}

func (s *Service) listSiteFiles(dir string) []SiteFile {
	out := []SiteFile{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out
		}
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if !website.IsPreviewFile(name) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, SiteFile{Path: name, Size: info.Size(), Editable: website.IsEditableFile(name)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// SiteState loads the saved brief (or defaults) and the real workspace files.
func (s *Service) SiteState(ctx context.Context, projectID int64) (SiteState, error) {
	_, dir, err := s.siteDir(ctx, projectID)
	if err != nil {
		return SiteState{}, err
	}
	state := SiteState{Brief: website.DefaultBrief(), Files: s.listSiteFiles(dir)}
	if _, err := os.Stat(dir); err != nil && !os.IsNotExist(err) {
		return SiteState{}, err
	}
	if info, err := os.Stat(dir + string(os.PathSeparator) + "index.html"); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		state.HasIndex = true
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return SiteState{}, fmt.Errorf("prepare project workspace: %w", err)
	}
	site, saved, err := s.db.GetProjectSite(ctx, projectID)
	if err != nil {
		return SiteState{}, err
	}
	if saved {
		state.Saved = true
		state.GeneratedAt = site.GeneratedAt
		var brief website.Brief
		if len(site.Brief) > 0 && string(site.Brief) != "{}" {
			if err := json.Unmarshal(site.Brief, &brief); err != nil {
				return SiteState{}, fmt.Errorf("stored website brief is invalid: %w", err)
			}
			if normalized, nerr := website.NormalizeAndValidate(brief); nerr == nil {
				state.Brief = normalized
			}
		}
	}
	return state, nil
}

// SaveSiteBrief validates and persists the structured website brief.
func (s *Service) SaveSiteBrief(ctx context.Context, actor string, projectID int64, brief website.Brief) (website.Brief, error) {
	p, _, err := s.siteDir(ctx, projectID)
	if err != nil {
		return website.Brief{}, err
	}
	normalized, err := website.NormalizeAndValidate(brief)
	if err != nil {
		return website.Brief{}, err
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return website.Brief{}, err
	}
	if err := s.db.SaveProjectSiteBrief(ctx, projectID, raw); err != nil {
		return website.Brief{}, err
	}
	s.auditEvent(ctx, actor, "project.site.save", p.ID, p.Slug, map[string]any{
		"name": normalized.Name, "style": normalized.Style, "mode": normalized.Mode, "pages": normalized.Pages,
	})
	return normalized, nil
}

// GenerateSite writes the complete static website from the saved brief (or the
// provided brief, which is saved first), then records the real manifest.
func (s *Service) GenerateSite(ctx context.Context, actor string, projectID int64, brief *website.Brief) (website.Brief, []string, error) {
	p, dir, err := s.siteDir(ctx, projectID)
	if err != nil {
		return website.Brief{}, nil, err
	}
	var normalized website.Brief
	if brief != nil {
		normalized, err = s.SaveSiteBrief(ctx, actor, projectID, *brief)
		if err != nil {
			return website.Brief{}, nil, err
		}
	} else {
		site, saved, err := s.db.GetProjectSite(ctx, projectID)
		if err != nil {
			return website.Brief{}, nil, err
		}
		if !saved || len(site.Brief) == 0 || string(site.Brief) == "{}" {
			return website.Brief{}, nil, errors.New("save a website brief before generating")
		}
		if err := json.Unmarshal(site.Brief, &normalized); err != nil {
			return website.Brief{}, nil, fmt.Errorf("stored website brief is invalid: %w", err)
		}
		normalized, err = website.NormalizeAndValidate(normalized)
		if err != nil {
			return website.Brief{}, nil, err
		}
	}
	previous := []string{}
	if site, ok, err := s.db.GetProjectSite(ctx, projectID); err == nil && ok {
		previous = site.GeneratedFiles
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return website.Brief{}, nil, fmt.Errorf("prepare project workspace: %w", err)
	}
	files, err := website.Generate(dir, normalized, previous)
	if err != nil {
		return website.Brief{}, nil, err
	}
	if err := s.db.SaveProjectSiteGenerated(ctx, projectID, files); err != nil {
		return website.Brief{}, nil, err
	}
	if err := s.db.UpdateProjectStatus(ctx, projectID, "generated"); err != nil {
		return website.Brief{}, nil, err
	}
	logbuf.Infof("website", "generated %d site files for %s (%s style, %d pages)", len(files), p.Slug, normalized.Style, len(normalized.Pages)+1)
	s.auditEvent(ctx, actor, "project.site.generate", p.ID, p.Slug, map[string]any{
		"files": files, "style": normalized.Style, "mode": normalized.Mode, "pages": append([]string{"home"}, normalized.Pages...),
	})
	return normalized, files, nil
}

// ReadSiteFile returns one editable root-level website source file.
func (s *Service) ReadSiteFile(ctx context.Context, projectID int64, rel string) ([]byte, error) {
	if !website.IsEditableFile(rel) {
		return nil, errors.New("not an editable website file")
	}
	_, dir, err := s.siteDir(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return website.ReadFile(dir, rel)
}

// WriteSiteFile validates and writes an edited website source file.
func (s *Service) WriteSiteFile(ctx context.Context, actor string, projectID int64, rel string, data []byte) error {
	p, dir, err := s.siteDir(ctx, projectID)
	if err != nil {
		return err
	}
	if err := website.WriteFile(dir, rel, data); err != nil {
		return err
	}
	s.auditEvent(ctx, actor, "project.site.file_save", p.ID, rel, map[string]any{"path": rel, "bytes": len(data)})
	return nil
}

// RequestSitePublish opens the same human publish gate used by the pipeline
// after verifying the real site entrypoint exists.
func (s *Service) RequestSitePublish(ctx context.Context, actor string, projectID int64) (db.Run, db.Approval, error) {
	p, dir, err := s.siteDir(ctx, projectID)
	if err != nil {
		return db.Run{}, db.Approval{}, err
	}
	data, err := security.ReadFileWithin(dir, "index.html", website.MaxSiteFileBytes)
	if err != nil || strings.TrimSpace(string(data)) == "" {
		return db.Run{}, db.Approval{}, errors.New("generate the website before requesting publish approval")
	}
	run, approval, err := s.RequestPublishApproval(ctx, actor, projectID, map[string]any{
		"source": "website_builder", "project_slug": p.Slug,
	})
	if err != nil {
		return db.Run{}, db.Approval{}, err
	}
	s.auditEvent(ctx, actor, "project.site.publish_request", p.ID, p.Slug, map[string]any{
		"run_id": run.ID, "approval_id": approval.ID,
	})
	return run, approval, nil
}
