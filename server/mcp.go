package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Eliahhango/Cairn/db"
	"github.com/Eliahhango/Cairn/logbuf"
	"github.com/Eliahhango/Cairn/mcp"
)

type mcpPayload struct {
	Name      string            `json:"name"`
	Transport string            `json:"transport"`
	Command   string            `json:"command"`
	Args      []string          `json:"args"`
	Env       map[string]string `json:"env"`
	URL       string            `json:"url"`
	Enabled   *bool             `json:"enabled"`
}

func validateMCPPayload(req mcpPayload) (mcpPayload, error) {
	req.Name = strings.TrimSpace(req.Name)
	if !validAdminKey(req.Name) {
		return req, errString("name must be 2-48 chars: lowercase letters, digits, '_' or '-' starting with a letter")
	}
	req.Transport = strings.ToLower(strings.TrimSpace(req.Transport))
	switch req.Transport {
	case "stdio":
		req.Command = strings.TrimSpace(req.Command)
		if req.Command == "" {
			return req, errString("command is required for stdio transport")
		}
		if len(req.Command) > 512 || strings.ContainsRune(req.Command, 0) {
			return req, errString("command is invalid or too long")
		}
		if len(req.Args) > 32 {
			return req, errString("args may contain at most 32 items")
		}
		for _, a := range req.Args {
			if len(a) > 512 || strings.ContainsRune(a, 0) {
				return req, errString("each arg must be <= 512 chars and contain no NUL")
			}
		}
		if len(req.Env) > 32 {
			return req, errString("env may contain at most 32 entries")
		}
		for k, v := range req.Env {
			if !envKeyPattern.MatchString(k) || len(v) > 1024 || strings.ContainsRune(v, 0) {
				return req, errString("invalid environment entry " + k)
			}
		}
		req.URL = ""
	case "http":
		u, err := validateHTTPURL(req.URL)
		if err != nil {
			return req, err
		}
		req.URL = u
		req.Command = ""
		req.Args = []string{}
		req.Env = map[string]string{}
	default:
		return req, errString("transport must be http or stdio")
	}
	if req.Args == nil {
		req.Args = []string{}
	}
	if req.Env == nil {
		req.Env = map[string]string{}
	}
	return req, nil
}

type simpleError string

func (e simpleError) Error() string { return string(e) }
func errString(s string) error      { return simpleError(s) }

func (s *Server) mcpNameTaken(r *http.Request, name string, exceptID int64) bool {
	list, err := s.store.ListMCPServers(r.Context())
	if err != nil {
		return false
	}
	for _, x := range list {
		if x.Name == name && x.ID != exceptID {
			return true
		}
	}
	return false
}

func (s *Server) handleListMCPServers(w http.ResponseWriter, r *http.Request) {
	servers, err := s.store.ListMCPServers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "list MCP servers failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": servers})
}

func (s *Server) handleCreateMCPServer(w http.ResponseWriter, r *http.Request) {
	var req mcpPayload
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req, err := validateMCPPayload(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.mcpNameTaken(r, req.Name, 0) {
		writeErr(w, http.StatusConflict, "MCP server name already exists")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	server, err := s.store.CreateMCPServer(r.Context(), db.MCPServer{
		Name: req.Name, Transport: req.Transport, Command: req.Command, Args: req.Args, Env: req.Env,
		URL: req.URL, Enabled: enabled, Tools: json.RawMessage(`[]`),
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "create MCP server failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "mcp.create", nil, "mcp:"+server.Name, map[string]any{"id": server.ID, "transport": server.Transport})
	logbuf.Infof("mcp", "created MCP server %s (%s)", server.Name, server.Transport)
	writeJSON(w, http.StatusCreated, map[string]any{"server": server})
}

func (s *Server) handleUpdateMCPServer(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := s.store.GetMCPServer(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	var req mcpPayload
	if err := decodeJSON(w, r, s.cfg.MaxBodyBytes, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	req, err = validateMCPPayload(req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.mcpNameTaken(r, req.Name, id) {
		writeErr(w, http.StatusConflict, "MCP server name already exists")
		return
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	updated, err := s.store.UpdateMCPServer(r.Context(), db.MCPServer{
		ID: id, Name: req.Name, Transport: req.Transport, Command: req.Command, Args: req.Args, Env: req.Env,
		URL: req.URL, Enabled: enabled, Tools: json.RawMessage(`[]`),
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, "update MCP server failed: "+err.Error())
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "mcp.update", nil, "mcp:"+updated.Name, map[string]any{"id": updated.ID, "enabled": updated.Enabled})
	writeJSON(w, http.StatusOK, map[string]any{"server": updated})
}

func (s *Server) handleDeleteMCPServer(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	server, err := s.store.GetMCPServer(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	if err := s.store.DeleteMCPServer(r.Context(), id); err != nil {
		mapError(w, err)
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "mcp.delete", nil, "mcp:"+server.Name, map[string]any{"id": id})
	logbuf.Infof("mcp", "deleted MCP server %s", server.Name)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRefreshMCPServer(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	server, err := s.store.GetMCPServer(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	tools, callErr := mcp.ListTools(r.Context(), mcp.Config{
		Transport: server.Transport, Command: server.Command, Args: server.Args, Env: server.Env, URL: server.URL,
	})
	lastErr := ""
	payload := []byte(`[]`)
	if callErr != nil {
		lastErr = callErr.Error()
		logbuf.Warnf("mcp", "refresh %s failed: %v", server.Name, callErr)
	} else {
		payload, err = json.Marshal(tools)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "encode tools failed")
			return
		}
		logbuf.Infof("mcp", "refreshed %s: %d tools", server.Name, len(tools))
	}
	updated, err := s.store.SetMCPServerRefresh(r.Context(), id, payload, lastErr)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "save MCP refresh failed")
		return
	}
	_, _ = s.store.AppendAudit(r.Context(), authSubject, "mcp.refresh", nil, "mcp:"+server.Name, map[string]any{
		"id": id, "ok": lastErr == "", "tool_count": len(tools), "error": lastErr,
	})
	if lastErr != "" {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": lastErr, "server": updated})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"server": updated, "tools": tools})
}

func (s *Server) handleMCPTools(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	server, err := s.store.GetMCPServer(r.Context(), id)
	if err != nil {
		mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tools": server.Tools, "last_error": server.LastError, "last_refreshed_at": server.LastRefreshedAt,
	})
}
