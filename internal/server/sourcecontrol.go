package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"spinui/internal/llm"
	"spinui/internal/summarize"
	"spinui/internal/tools"
)

// The Source Control panel's endpoints (js/source-control.js): what changed
// in a project, staging, discarding, committing with the user's message, a
// suggested message, and branches. Each works on a project of the asking
// session only, through projectGit, and the git itself is in
// tools/sourcecontrol.go.

type gitPanelRequest struct {
	SessionID string   `json:"sessionId"`
	Project   string   `json:"project"`
	Paths     []string `json:"paths"`
	Message   string   `json:"message"`
	// Action is "switch" or "create", for /api/git/branch.
	Action string `json:"action"`
	Name   string `json:"name"`
}

// maxPanelPaths caps the files one request may name.
const maxPanelPaths = 2000

func (s *Server) initSourceControlRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/git/changes", s.handleGitChanges)
	mux.HandleFunc("/api/git/init", s.handleGitInit)
	mux.HandleFunc("/api/git/stage", s.handleGitStage)
	mux.HandleFunc("/api/git/unstage", s.handleGitUnstage)
	mux.HandleFunc("/api/git/discard", s.handleGitDiscard)
	mux.HandleFunc("/api/git/commit", s.handleGitCommit)
	mux.HandleFunc("/api/git/commit-message", s.handleGitCommitMessage)
	mux.HandleFunc("/api/git/branches", s.handleGitBranches)
	mux.HandleFunc("/api/git/branch", s.handleGitBranch)
}

// handleGitChanges lists a project's staged, unstaged and conflicted files,
// and its branch.
func (s *Server) handleGitChanges(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	absPath, gitSvc, ok := s.panelProject(w, r.URL.Query().Get("session"), r.URL.Query().Get("project"))
	if !ok {
		return
	}
	s.writeChanges(w, absPath, gitSvc)
}

func (s *Server) writeChanges(w http.ResponseWriter, absPath string, gitSvc *tools.GitService) {
	changes, err := gitSvc.Changes(absPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"changes": changes, "count": changes.Count()})
}

// handleGitInit starts a repository in a project folder git doesn't track
// (EnsureInit leaves one inside a larger repository alone) and answers its
// changes.
func (s *Server) handleGitInit(w http.ResponseWriter, r *http.Request) {
	_, absPath, gitSvc, ok := s.panelRequest(w, r)
	if !ok {
		return
	}
	if err := gitSvc.EnsureInit(absPath); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.writeChanges(w, absPath, gitSvc)
}

// handleGitStage stages the files named, or every change when none are.
func (s *Server) handleGitStage(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.panelRequest(w, r)
	if !ok {
		return
	}
	if err := gitSvc.Stage(absPath, req.Paths); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.writeChanges(w, absPath, gitSvc)
}

// handleGitUnstage unstages the files named, or everything when none are.
func (s *Server) handleGitUnstage(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.panelRequest(w, r)
	if !ok {
		return
	}
	if err := gitSvc.Unstage(absPath, req.Paths); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.writeChanges(w, absPath, gitSvc)
}

// handleGitDiscard puts the files named back as they are in HEAD, after
// saving them under refs/spinui/safety/. It waits for the agent: a file it is
// writing isn't one to throw away under it.
func (s *Server) handleGitDiscard(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.panelRequest(w, r)
	if !ok || !s.agentIdle(w, req.SessionID, "discarding changes", absPath) {
		return
	}
	saved, err := gitSvc.Discard(absPath, req.Paths)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "saved": saved})
		return
	}
	changes, _ := gitSvc.Changes(absPath)
	writeJSON(w, http.StatusOK, map[string]any{"changes": changes, "count": changes.Count(), "saved": saved})
}

// handleGitCommit commits what's staged with the user's message.
func (s *Server) handleGitCommit(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.panelRequest(w, r)
	if !ok || !s.agentIdle(w, req.SessionID, "committing", absPath) {
		return
	}
	hash, err := gitSvc.CommitStagedWith(absPath, req.Message)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	changes, _ := gitSvc.Changes(absPath)
	writeJSON(w, http.StatusOK, map[string]any{"changes": changes, "count": changes.Count(), "hash": hash})
}

// handleGitCommitMessage suggests a one-line message for what's staged: the
// model's, as for the agent's own commits, or a guess from the files when no
// model is set up.
func (s *Server) handleGitCommitMessage(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.panelRequest(w, r)
	if !ok {
		return
	}
	summary := gitSvc.StagedSummary(absPath)
	if strings.TrimSpace(summary) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": tools.ErrNothingStaged.Error()})
		return
	}
	message := summarize.ResolveCommitMessage(r.Context(), s.quickClient(), strings.TrimSpace(req.Project), summary, "")
	// "#HS:" marks SpinUI's own commits; this one will be the user's.
	message = strings.TrimSpace(strings.TrimPrefix(message, "#HS:"))
	writeJSON(w, http.StatusOK, map[string]string{"message": message})
}

// quickClient is the model client the panel's Suggest buttons ask, or nil
// when no model is set up (they then guess from the changes).
func (s *Server) quickClient() *llm.Client {
	newClient := s.commitMessageClient
	if newClient == nil {
		newClient = llm.NewClient
	}
	if c, err := newClient(); err == nil {
		return c
	}
	return nil
}

// handleGitBranches lists the local branches, the current one first.
func (s *Server) handleGitBranches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	absPath, gitSvc, ok := s.panelProject(w, r.URL.Query().Get("session"), r.URL.Query().Get("project"))
	if !ok {
		return
	}
	branches, err := gitSvc.Branches(absPath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	changes, _ := gitSvc.Changes(absPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"branches":   branches,
		"current":    changes.Branch,
		"detached":   changes.Detached,
		"insideRepo": changes.InsideRepo,
	})
}

// handleGitBranch switches to a branch, or makes one and switches to it.
func (s *Server) handleGitBranch(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.panelRequest(w, r)
	if !ok || !s.agentIdle(w, req.SessionID, "changing branches", absPath) {
		return
	}
	var err error
	switch req.Action {
	case "switch":
		err = gitSvc.SwitchBranch(absPath, req.Name)
	case "create":
		err = gitSvc.CreateBranch(absPath, req.Name)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `action must be "switch" or "create"`})
		return
	}
	if err != nil {
		if at, ok := tools.IsBranchInWorktree(err); ok {
			// The panel offers to open that folder instead.
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "worktree": at})
			return
		}
		status := http.StatusBadRequest
		var uncommitted *tools.UncommittedError
		if errors.As(err, &uncommitted) {
			status = http.StatusConflict
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	s.writeChanges(w, absPath, gitSvc)
}

// panelRequest reads a POST to one of the panel's endpoints and finds its
// project, answering the error itself when it can't.
func (s *Server) panelRequest(w http.ResponseWriter, r *http.Request) (gitPanelRequest, string, *tools.GitService, bool) {
	var req gitPanelRequest
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return req, "", nil, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return req, "", nil, false
	}
	if len(req.Paths) > maxPanelPaths {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too many files in one request"})
		return req, "", nil, false
	}
	req.SessionID = firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, ok := s.panelProject(w, req.SessionID, req.Project)
	return req, absPath, gitSvc, ok
}

// panelProject finds a project of the session's.
func (s *Server) panelProject(w http.ResponseWriter, sessionID, project string) (string, *tools.GitService, bool) {
	project = strings.TrimSpace(project)
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return "", nil, false
	}
	absPath, gitSvc, err := s.projectGit(firstNonEmpty(sessionID, "default"), project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return "", nil, false
	}
	return absPath, gitSvc, true
}

// agentIdle refuses what would change files under an agent at work: one
// whose project folder is one of folders, or inside one, or holds one, in
// any session (a run with no project open holds its whole session).
func (s *Server) agentIdle(w http.ResponseWriter, sessionID, doing string, folders ...string) bool {
	if run := s.folderBusy(firstNonEmpty(sessionID, "default"), folders...); run != nil {
		msg := "wait for the agent to finish before " + doing
		if run.project != "" {
			msg = "wait for the agent working in " + run.project + " to finish before " + doing
		}
		writeJSON(w, http.StatusConflict, map[string]string{"error": msg})
		return false
	}
	return true
}
