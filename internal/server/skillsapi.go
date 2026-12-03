package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"spinui/internal/skills"
)

// handleSkills manages skills for the Settings dialog.
//
//	GET    ?session=&project=              skills available there (global + that project's)
//	POST   {source, scope?}                install globally (default) or into .spinui/skills/ (scope="project")
//	DELETE ?name=&scope=(global|project)   remove an installed global or project skill
func (s *Server) handleSkills(w http.ResponseWriter, r *http.Request) {
	projectAbs := ""
	if session, project := r.URL.Query().Get("session"), strings.TrimSpace(r.URL.Query().Get("project")); project != "" {
		if root, err := projectRoot(firstNonEmpty(session, "default"), project); err == nil {
			projectAbs = root
		}
	}

	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		var req struct {
			Source string `json:"source"`
			Scope  string `json:"scope"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		var err error
		if strings.EqualFold(strings.TrimSpace(req.Scope), "project") {
			_, err = skills.InstallProject(projectAbs, req.Source)
		} else {
			_, err = skills.Install(req.Source)
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	case http.MethodDelete:
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		var err error
		if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("scope")), "project") {
			err = skills.RemoveProject(projectAbs, name)
		} else {
			err = skills.Remove(name)
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	default:
		methodNotAllowed(w)
		return
	}

	dir, _ := skills.GlobalDir()
	list := skills.Discover(projectAbs)
	if list == nil {
		list = []skills.Skill{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": list, "globalDir": dir})
}
