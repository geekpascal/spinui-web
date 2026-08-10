package server

import (
	"encoding/json"
	"net/http"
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

	// Uncommitted edits would be discarded by the reset without ever having been
	// recorded. Commit them first so this rollback is itself reversible.
	stash, err := gitSvc.EnsureBaseline(absPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	head, err := gitSvc.Rollback(absPath, commit)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	s.devServers.stop(sessionID, project)

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"head":   head,
		"stash":  stash,
		"commit": commit,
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
