package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"spinui/internal/mcp"
)

// handleMCP manages the user's MCP servers for the Settings dialog.
//
//	GET               list servers and their state (never env values or headers)
//	POST {json,name}  add servers from pasted JSON
//	PUT  {name, enabled?, trusted?}
//	DELETE ?name=     remove a server
func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	mgr := mcp.Default()
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var req struct {
			JSON string `json:"json"`
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		servers, err := mcp.ParseServers(req.JSON, strings.TrimSpace(req.Name))
		if err == nil {
			err = mgr.Upsert(servers)
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	case http.MethodPut:
		var req struct {
			Name    string `json:"name"`
			Enabled *bool  `json:"enabled"`
			Trusted *bool  `json:"trusted"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		if err := mgr.SetFlags(req.Name, req.Enabled, req.Trusted); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	case http.MethodDelete:
		if err := mgr.Remove(strings.TrimSpace(r.URL.Query().Get("name"))); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	default:
		methodNotAllowed(w)
		return
	}
	path, _ := mcp.ConfigPath()
	writeJSON(w, http.StatusOK, map[string]any{
		"servers":    mgr.Status(),
		"configPath": path,
		"error":      mgr.LoadError(),
	})
}
