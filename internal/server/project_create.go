package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"spinui/internal/config"
	"spinui/internal/llm"
	"spinui/internal/summarize"
	"spinui/internal/tools"
)

type createProjectRequest struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	// Task is a free-form build request. When Name is empty the project is
	// named from it, so "build me a tip calculator" becomes "tip-calculator"
	// rather than the first few words of the sentence.
	Task string `json:"task"`
}

type openFolderRequest struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
	Name      string `json:"name"`
}

// handleProjectCreate creates an empty project folder in the session workspace.
func (s *Server) handleProjectCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req createProjectRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	name := tools.SanitizeProjectName(req.Name)
	namedFromTask := false
	if name == "" && strings.TrimSpace(req.Task) != "" {
		name = tools.SanitizeProjectName(deriveProjectNameFromTask(r.Context(), req.Task))
		namedFromTask = true
	}
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project name is required"})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if ws.ProjectExists(name) {
		// A name the user typed is theirs to resolve; one we invented should
		// just step aside for the existing project.
		if !namedFromTask {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "a project named " + name + " already exists"})
			return
		}
		name = nextAvailableProjectName(ws, name)
	}

	target, err := ws.Resolve(name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if reg, err := s.getRegistry(sessionID); err == nil {
		_ = reg.Git().EnsureInit(target)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"name":    name,
		"project": projectInfo{Name: name, FileCount: 0},
	})
}

// deriveProjectNameFromTask names a project from a build request, preferring the
// model and falling back to a heuristic when no provider is configured.
func deriveProjectNameFromTask(ctx context.Context, task string) string {
	config.Refresh()
	client, err := llm.NewClient()
	if err != nil {
		return summarize.HeuristicProjectName(task)
	}
	return summarize.ProjectName(ctx, client, task)
}

// nextAvailableProjectName appends -2, -3, … until the name is free.
func nextAvailableProjectName(ws *tools.Workspace, base string) string {
	for n := 2; n < 1000; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if !ws.ProjectExists(candidate) {
			return candidate
		}
	}
	return base
}

// handleProjectOpen mounts a folder from the host machine as a project, so the
// agent and explorer can work on code that lives outside the workspace.
func (s *Server) handleProjectOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req openFolderRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	folder := strings.TrimSpace(req.Path)
	if folder == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	// Require an absolute path: a relative one would silently resolve against
	// the server's working directory, which is rarely what the user meant.
	if !filepath.IsAbs(folder) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "please give the full path to the folder"})
		return
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	info, err := os.Stat(abs)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "folder not found: " + abs})
		return
	}
	if !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that path is a file, not a folder"})
		return
	}

	name := tools.SanitizeProjectName(req.Name)
	if name == "" {
		name = tools.DeriveMountName(abs)
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Reuse the existing mount when the same folder is already open.
	if existing, ok := ws.FindMountByPath(abs); ok {
		name = existing
	} else if err := ws.MountProject(name, abs); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// The session's cached registry holds its own mount table; refresh it so the
	// agent can reach the newly opened folder without a restart.
	// Opening only links the folder: nothing in it changes and nothing is
	// committed. Each agent turn snapshots the user's uncommitted work under a
	// hidden ref instead (tools.GitService.BeginTurn), so undo can restore it.
	if registry, err := s.getRegistry(sessionID); err == nil {
		_ = registry.ReloadMounts()
	}

	count, _ := projectStats(abs)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"name": name,
		"project": projectInfo{
			Name:      name,
			FileCount: count,
			External:  true,
			LocalPath: abs,
		},
	})
}
