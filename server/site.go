package server

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Eliahhango/Cairn/security"
	"github.com/Eliahhango/Cairn/website"
)

// handleGetSite returns the persisted website brief and real workspace files.
func (s *Server) handleGetSite(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	state, err := s.orch.SiteState(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

// handleSaveSite validates and persists the structured brief (no files written).
func (s *Server) handleSaveSite(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Brief website.Brief `json:"brief"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	brief, err := s.orch.SaveSiteBrief(r.Context(), authSubject, id, req.Brief)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"brief": brief})
}

// handleGenerateSite saves an optional posted brief and renders every real file.
func (s *Server) handleGenerateSite(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Brief *website.Brief `json:"brief"`
	}
	if r.Body != nil {
		if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil && !errors.Is(err, io.EOF) {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	brief, _, err := s.orch.GenerateSite(r.Context(), authSubject, id, req.Brief)
	if err != nil {
		mapError(w, err)
		return
	}
	state, err := s.orch.SiteState(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	state.Brief = brief
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleSiteFiles(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	state, err := s.orch.SiteState(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": state.Files})
}

func (s *Server) handleGetSiteFile(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	rel := strings.TrimSpace(r.URL.Query().Get("path"))
	if !website.IsEditableFile(rel) {
		writeErr(w, http.StatusBadRequest, "path must be a root-level .html, .css or .js website file")
		return
	}
	data, err := s.orch.ReadSiteFile(r.Context(), id, rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "file not found")
			return
		}
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "content": string(data), "size": len(data)})
}

func (s *Server) handlePutSiteFile(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	rel := strings.TrimSpace(req.Path)
	if !website.IsEditableFile(rel) {
		writeErr(w, http.StatusBadRequest, "path must be a root-level .html, .css or .js website file")
		return
	}
	if err := s.orch.WriteSiteFile(r.Context(), authSubject, id, rel, []byte(req.Content)); err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": rel, "size": len(req.Content)})
}

// handleSitePublishRequest verifies the real entrypoint and opens the existing
// human publish approval gate without publishing anything immediately.
func (s *Server) handleSitePublishRequest(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	run, approval, err := s.orch.RequestSitePublish(r.Context(), authSubject, id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "approval": approval})
}

var previewContentTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".ico":  "image/x-icon",
	".txt":  "text/plain; charset=utf-8",
	".json": "application/json; charset=utf-8",
}

const previewCSP = "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

// handleSitePreview serves generated website files for the authenticated
// in-app preview iframe. Only safe root-level site files can be read.
func (s *Server) handleSitePreview(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		mapError(w, err)
		return
	}
	rel := strings.TrimSpace(r.PathValue("path"))
	if rel == "" || rel == "." || rel == "/" {
		rel = "index.html"
	}
	if !website.IsPreviewFile(rel) {
		writeErr(w, http.StatusNotFound, "file not found")
		return
	}
	dir, err := s.orch.ProjectDir(r.Context(), id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "file not found")
			return
		}
		mapError(w, err)
		return
	}
	data, err := security.ReadFileWithin(dir, rel, website.MaxSiteFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "file not found")
			return
		}
		writeErr(w, http.StatusNotFound, "file not found")
		return
	}
	contentType := previewContentTypes[strings.ToLower(filepath.Ext(rel))]
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Security-Policy", previewCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
