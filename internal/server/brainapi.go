package server

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"

	"spinui/internal/brain"
	"spinui/internal/skills"
	"spinui/internal/tools"
)

// handleBrain exposes a project's .spinui/ Project Brain documents (context,
// research, design, icons, arch, practices, deliverables, notes) and project
// skills so the user can inspect, draft, edit, or clear them in the IDE.
//
//	GET    /api/brain?session=…&project=…   all brain docs + project skills
//	PUT    {doc, content}                    save/update one brain doc
//	POST   {doc, action:"template"}          seed one doc from its template
//	DELETE {doc}                             remove one brain doc
func (s *Server) handleBrain(w http.ResponseWriter, r *http.Request) {
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	reg, err := s.getRegistry(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := reg.ReloadMounts(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	abs, err := reg.ProjectAbsPath(project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "project not found: " + project})
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeBrainSnapshot(w, project, abs)

	case http.MethodPut:
		var req struct {
			Doc     string `json:"doc"`
			Content string `json:"content"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if tools.LooksSecret(req.Content) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that looks like it contains a credential; .spinui/ docs are injected into prompts, so keep secrets out of them"})
			return
		}
		doc, err := brain.Write(abs, req.Doc, req.Content)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"doc": doc})

	case http.MethodPost:
		var req struct {
			Doc    string `json:"doc"`
			Action string `json:"action"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if strings.ToLower(strings.TrimSpace(req.Action)) != "template" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "action must be \"template\""})
			return
		}
		tmpl, err := brain.Template(req.Doc)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		doc, err := brain.Write(abs, req.Doc, strings.ReplaceAll(tmpl, "[Project Name]", project))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"doc": doc})

	case http.MethodDelete:
		var req struct {
			Doc string `json:"doc"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)
		docKey := firstNonEmpty(strings.TrimSpace(req.Doc), strings.TrimSpace(r.URL.Query().Get("doc")))
		if docKey == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "doc is required"})
			return
		}
		if err := brain.Delete(abs, docKey); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "doc": docKey})

	default:
		methodNotAllowed(w)
	}
}

func writeBrainSnapshot(w http.ResponseWriter, project, abs string) {
	docs := brain.LoadAll(abs)
	filled := 0
	for _, d := range docs {
		if d.Exists {
			filled++
		}
	}
	allSkills := skills.Discover(abs)
	if allSkills == nil {
		allSkills = []skills.Skill{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project":     project,
		"docs":        docs,
		"skills":      allSkills,
		"filledCount": filled,
		"totalCount":  len(docs),
	})
}
