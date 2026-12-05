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
// research, design, assets, arch, practices, deliverables, notes) and project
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
	projectSkillsCount := 0
	for _, sk := range allSkills {
		if sk.Scope == "project" {
			projectSkillsCount++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project":            project,
		"docs":               docs,
		"skills":             allSkills,
		"projectSkillsCount": projectSkillsCount,
		"filledCount":        filled,
		"totalCount":         len(docs),
	})
}

// handleBrainSkills manages project-local skills stored in <project>/.spinui/skills/.
//
//	GET    /api/brain/skills?session=…&project=…[&name=…]   list skills (with instructions when name is set)
//	PUT    {name, description, triggers?, body}              create or update a project skill
//	POST   {source}                                          install from a folder or git URL into .spinui/skills/
//	DELETE {name} or ?name=…                                 remove a project skill
func (s *Server) handleBrainSkills(w http.ResponseWriter, r *http.Request) {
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
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name != "" {
			sk, ok := skills.Find(abs, name)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "skill not found: " + name})
				return
			}
			body, err := skills.Instructions(sk)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"skill": sk, "body": body})
			return
		}
		list := skills.Discover(abs)
		if list == nil {
			list = []skills.Skill{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"project": project, "skills": list})

	case http.MethodPut:
		var req struct {
			Name        string   `json:"name"`
			Description string   `json:"description"`
			Triggers    []string `json:"triggers"`
			Body        string   `json:"body"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if tools.LooksSecret(req.Body) || tools.LooksSecret(req.Description) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that looks like it contains a credential; project skills are loaded into prompts, so keep secrets out of them"})
			return
		}
		sk, err := skills.SaveProject(abs, req.Name, req.Description, req.Triggers, req.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"skill": sk})

	case http.MethodPost:
		var req struct {
			Source string `json:"source"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		installed, err := skills.InstallProject(abs, req.Source)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"installed": installed})

	case http.MethodDelete:
		var req struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req)
		name := firstNonEmpty(strings.TrimSpace(req.Name), strings.TrimSpace(r.URL.Query().Get("name")))
		if name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
			return
		}
		if err := skills.RemoveProject(abs, name); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "name": name})

	default:
		methodNotAllowed(w)
	}
}
