package server

import (
	"encoding/json"
	"net/http"
	"path"
	"strconv"
	"strings"

	"spinui/internal/tools"
)

// handleGitLog returns recent commits for a project, newest first.
func (s *Server) handleGitLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	commits, err := gitSvc.Log(absPath, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	remote := gitSvc.RemoteStatus(absPath)
	if remote.HasRemote {
		unpushed := gitSvc.UnpushedHashes(absPath)
		for i := range commits {
			onRemote := !unpushed[commits[i].FullHash]
			commits[i].OnRemote = &onRemote
		}
	}

	head := ""
	if len(commits) > 0 {
		head = commits[0].FullHash
	}

	dirty := false
	if status, err := gitSvc.StatusMap(absPath); err == nil && len(status) > 0 {
		dirty = true
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project": project,
		"commits": commits,
		"head":    head,
		"dirty":   dirty,
		"remote":  remote,
	})
}

type gitRollbackRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	Commit    string `json:"commit"`
}

// handleGitRollback restores a project's files to a chosen commit.
//
// This is a files-only rewind, deliberately independent of the chat: the
// conversation is left intact so the user can see what was undone and ask for
// something different. Reverting a chat turn is the other direction — that one
// rewinds both.
func (s *Server) handleGitRollback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req gitRollbackRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	project := strings.TrimSpace(req.Project)
	commit := strings.TrimSpace(req.Commit)
	if project == "" || commit == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project and commit are required"})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Restore saves what the reset would discard (the branch tip and any
	// uncommitted edits) under refs/spinui/safety/ first. It never commits on
	// the user's branch, so a restore, even a failed one, leaves `git log` as
	// it was.
	head, saved, err := gitSvc.Restore(absPath, commit)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	s.devServers.stop(sessionID, project)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"head":   head,
		"saved":  saved,
		"commit": commit,
	})
}

// handleGitDiff returns the HEAD contents and git status of a single project
// file so the browser editor can render an inline or side-by-side diff.
func (s *Server) handleGitDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if project == "" || rawPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project and path are required"})
		return
	}

	relPath := path.Clean(strings.ReplaceAll(rawPath, "\\", "/"))
	relPath = strings.TrimPrefix(relPath, "./")
	if relPath == "" || relPath == "." || strings.HasPrefix(relPath, "/") || relPath == ".." || strings.HasPrefix(relPath, "../") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid file path"})
		return
	}

	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	status := ""
	if statusMap, err := gitSvc.StatusMap(absPath); err == nil {
		status = statusMap[relPath]
	}

	headContent, err := gitSvc.RestoreFile(absPath, "HEAD", relPath)
	hasHead := err == nil
	if !hasHead {
		headContent = ""
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"project":     project,
		"path":        relPath,
		"hasHead":     hasHead,
		"headContent": headContent,
		"status":      status,
	})
}

// projectGit resolves a project name to its absolute path and the git service.
func (s *Server) projectGit(sessionID, project string) (string, *tools.GitService, error) {
	reg, err := s.getRegistry(sessionID)
	if err != nil {
		return "", nil, err
	}
	_ = reg.ReloadMounts()
	absPath, err := reg.ProjectAbsPath(project)
	if err != nil {
		return "", nil, err
	}
	return absPath, reg.Git(), nil
}
