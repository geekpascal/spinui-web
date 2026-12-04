package server

import (
	"encoding/json"
	"errors"
	"net/http"

	"spinui/internal/tools"
)

// Reviewing and landing a task (js/task-review.js): the task's whole diff
// against the branch it started from, undo for a file or a hunk, a commit,
// and the task squashed into its base. The git is in tools/landing.go.

type taskRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	Path      string `json:"path"`
	FileID    string `json:"fileId"`
	Hunk      string `json:"hunk"`
	Message   string `json:"message"`
}

func (s *Server) initTaskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/git/task", s.handleTask)
	mux.HandleFunc("/api/git/task/undo", s.handleTaskUndo)
	mux.HandleFunc("/api/git/task/commit", s.handleTaskCommit)
	mux.HandleFunc("/api/git/task/land", s.handleTaskLand)
}

// handleTask describes the task open as a project, with its diff when
// asked (diff=1). A folder that isn't a task answers {task: null}.
func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	absPath, gitSvc, ok := s.panelProject(w, sessionID, r.URL.Query().Get("project"))
	if !ok {
		return
	}
	if r.URL.Query().Get("diff") == "" {
		task, err := gitSvc.Task(absPath)
		s.writeTask(w, sessionID, gitSvc, absPath, task, nil, err, nil)
		return
	}
	task, diff, err := gitSvc.TaskDiff(absPath)
	s.writeTask(w, sessionID, gitSvc, absPath, task, &diff, err, nil)
}

// writeTask answers with the task, its diff if there is one, and extra.
func (s *Server) writeTask(w http.ResponseWriter, sessionID string, gitSvc *tools.GitService, absPath string,
	task tools.Task, diff *tools.TaskDiff, err error, extra map[string]any) {
	out := map[string]any{"task": nil}
	for k, v := range extra {
		out[k] = v
	}
	if errors.Is(err, tools.ErrNotATask) {
		writeJSON(w, http.StatusOK, out)
		return
	}
	if err != nil {
		out["error"] = err.Error()
		writeJSON(w, http.StatusBadRequest, out)
		return
	}
	out["task"] = task
	if diff != nil {
		out["diff"] = diff
	}
	// The base's folder, and the name it's open under, for "open main".
	if task.BaseFolder != "" {
		if ws, err := tools.NewWorkspace(sessionID); err == nil {
			if name, ok := ws.ProjectForFolder(task.BaseFolder); ok {
				out["baseProject"] = name
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleTaskUndo puts a file, or one hunk, back as it was when the task
// started; the files are saved first.
func (s *Server) handleTaskUndo(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.taskRequest(w, r, "undoing a change")
	if !ok {
		return
	}
	saved, err := gitSvc.UndoTaskChange(absPath, req.Path, req.FileID, req.Hunk)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "saved": saved})
		return
	}
	task, diff, err := gitSvc.TaskDiff(absPath)
	s.writeTask(w, req.SessionID, gitSvc, absPath, task, &diff, err, map[string]any{"saved": saved})
}

// handleTaskCommit commits what Stage all takes in the task's folder.
func (s *Server) handleTaskCommit(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.taskRequest(w, r, "committing")
	if !ok {
		return
	}
	hash, err := gitSvc.CommitTask(absPath, req.Message)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	task, diff, err := gitSvc.TaskDiff(absPath)
	s.writeTask(w, req.SessionID, gitSvc, absPath, task, &diff, err, map[string]any{"hash": hash})
}

// handleTaskLand squashes the task into one commit on its base.
func (s *Server) handleTaskLand(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.taskRequest(w, r, "landing the task")
	if !ok {
		return
	}
	// Landing moves the base's folder on too: it waits for an agent there.
	if task, err := gitSvc.Task(absPath); err == nil && task.BaseFolder != "" &&
		!s.agentIdle(w, req.SessionID, "landing the task", task.BaseFolder) {
		return
	}
	res, err := gitSvc.LandTask(absPath, req.Message)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	task, err := gitSvc.Task(absPath)
	s.writeTask(w, req.SessionID, gitSvc, absPath, task, nil, err, map[string]any{"landed": res})
}

// taskRequest reads a POST to one of the task endpoints; changes wait for
// the agent.
func (s *Server) taskRequest(w http.ResponseWriter, r *http.Request, doing string) (taskRequest, string, *tools.GitService, bool) {
	var req taskRequest
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return req, "", nil, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return req, "", nil, false
	}
	req.SessionID = firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, ok := s.panelProject(w, req.SessionID, req.Project)
	if !ok || !s.agentIdle(w, req.SessionID, doing, absPath) {
		return req, "", nil, false
	}
	return req, absPath, gitSvc, true
}
