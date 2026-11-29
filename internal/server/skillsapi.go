package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"spinui/internal/skills"
)

// handleSkills manages skills for the Settings dialog.
//
//	GET    ?session=&project=  skills available there (global + that project's)
//	POST   {source}            install from a folder on this machine or a git URL
//	DELETE ?name=              remove an installed (global) skill
func (s *Server) handleSkills(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var req struct {
			Source string `json:"source"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		if _, err := skills.Install(req.Source); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	case http.MethodDelete:
		if err := skills.Remove(strings.TrimSpace(r.URL.Query().Get("name"))); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	default:
		methodNotAllowed(w)
		return
	}

	projectAbs := ""
	if session, project := r.URL.Query().Get("session"), strings.TrimSpace(r.URL.Query().Get("project")); project != "" {
		if root, err := projectRoot(firstNonEmpty(session, "default"), project); err == nil {
			projectAbs = root
		}
	}
	dir, _ := skills.GlobalDir()
	list := skills.Discover(projectAbs)
	if list == nil {
		list = []skills.Skill{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": list, "globalDir": dir})
}
