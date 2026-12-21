package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strings"

	"spinui/internal/tools"
)

// Task worktrees (js/worktrees.js): list a repository's folders, start a task
// in a worktree of its own, open one, show one in the file manager, and
// remove one SpinUI made. A worktree is opened as a project of its own, a
// mounted folder like any other, so the explorer, editor, Source Control and
// the agent all work in it as they do anywhere. The git is in
// tools/worktrees.go.

type worktreeRequest struct {
	SessionID string `json:"sessionId"`
	// Project is the project the request comes from: the main checkout or
	// any worktree of the same repository.
	Project string `json:"project"`
	Name    string `json:"name"`
	Base    string `json:"base"`
	Path    string `json:"path"`
	Force   bool   `json:"force"`
	// DeleteBranch also deletes the worktree's branch, once its base has
	// everything it has (a landed task).
	DeleteBranch bool `json:"deleteBranch"`
}

// worktreeInfo is a worktree as the panel lists it.
type worktreeInfo struct {
	tools.Worktree
	// Project is the name it's open under in this session, if it is.
	Project string `json:"project,omitempty"`
	// Current is the folder the request came from.
	Current bool `json:"current,omitempty"`
	// Inside is where it is in the folder the request came from, when it's
	// in there (a worktree under .claude/worktrees, say): the Preview runs
	// it when a file there is open.
	Inside string `json:"inside,omitempty"`
}

func (s *Server) initWorktreeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/git/worktrees", s.handleWorktrees)
	mux.HandleFunc("/api/git/worktrees/open", s.handleWorktreeOpen)
	mux.HandleFunc("/api/git/worktrees/remove", s.handleWorktreeRemove)
	mux.HandleFunc("/api/git/worktrees/reveal", s.handleWorktreeReveal)
}

// handleWorktrees lists the repository's worktrees on GET, and starts a task
// in a new one on POST.
func (s *Server) handleWorktrees(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
		absPath, gitSvc, ok := s.panelProject(w, sessionID, r.URL.Query().Get("project"))
		if !ok {
			return
		}
		s.writeWorktrees(w, sessionID, absPath, gitSvc)
	case http.MethodPost:
		s.handleWorktreeCreate(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (s *Server) writeWorktrees(w http.ResponseWriter, sessionID, absPath string, gitSvc *tools.GitService) {
	changes, err := gitSvc.Changes(absPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	out := map[string]any{"repo": changes.Repo, "worktrees": []worktreeInfo{}}
	if !changes.Repo {
		writeJSON(w, http.StatusOK, out)
		return
	}
	list, err := gitSvc.Worktrees(absPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	infos := make([]worktreeInfo, 0, len(list))
	for _, wt := range list {
		info := worktreeInfo{Worktree: wt, Current: tools.SameFolder(wt.Path, absPath)}
		info.Inside, _ = tools.FolderInside(wt.Path, absPath)
		if name, ok := ws.ProjectForFolder(wt.Path); ok {
			info.Project = name
		}
		infos = append(infos, info)
	}
	out["worktrees"] = infos
	// A task can start from a repository's top folder; one inside a larger
	// repository, or with no commit yet, says why not when asked.
	out["insideRepo"] = changes.InsideRepo
	if root, err := tools.WorktreesRoot(); err == nil {
		out["root"] = root
	}
	writeJSON(w, http.StatusOK, out)
}

// handleWorktreeCreate starts a task: a branch named after it, from base,
// checked out in a new worktree, opened as a project of its own.
func (s *Server) handleWorktreeCreate(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.worktreeRequest(w, r)
	if !ok {
		return
	}
	wt, err := gitSvc.AddWorktree(absPath, req.Name, req.Base)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	name, err := s.mountWorktree(req.SessionID, gitSvc, absPath, wt)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "the worktree is made, at " + wt.Path + ", but couldn't be opened: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"worktree": wt, "project": name})
}

// handleWorktreeOpen opens one of the repository's worktrees as a project,
// or answers the name it's open under already.
func (s *Server) handleWorktreeOpen(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.worktreeRequest(w, r)
	if !ok {
		return
	}
	wt, err := gitSvc.FindWorktree(absPath, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if wt.Missing {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "its folder is gone: " + wt.Path})
		return
	}
	name, err := s.mountWorktree(req.SessionID, gitSvc, absPath, wt)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"worktree": wt, "project": name})
}

// handleWorktreeRemove removes a worktree SpinUI made, keeping its branch.
// Changes not committed are refused (409, with how many) unless forced,
// which saves them under refs/spinui/safety/ first. It waits for the agent.
func (s *Server) handleWorktreeRemove(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.worktreeRequest(w, r)
	if !ok {
		return
	}
	wt, err := gitSvc.FindWorktree(absPath, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !s.agentIdle(w, req.SessionID, "removing a worktree", wt.Path) {
		return
	}
	// Found before it goes: a workspace loaded later skips a mounted folder
	// that's no longer on disk.
	ws, wsErr := tools.NewWorkspace(req.SessionID)
	project := ""
	if wsErr == nil {
		if name, ok := ws.ProjectForFolder(wt.Path); ok && ws.IsMounted(name) {
			project = name
		}
	}
	// The main checkout and the task's base, for the branch: the request
	// may come from the folder about to go.
	mainPath, base := absPath, ""
	if req.DeleteBranch && wt.Branch != "" {
		if list, err := gitSvc.Worktrees(absPath); err == nil && len(list) > 0 {
			mainPath = list[0].Path
		}
		base = gitSvc.TaskBase(mainPath, wt.Branch)
	}
	saved, err := gitSvc.RemoveWorktree(absPath, wt.Path, req.Force)
	if err != nil {
		var changes *tools.WorktreeChangesError
		if errors.As(err, &changes) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "files": changes.Files})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "saved": saved})
		return
	}
	// It's gone from disk: close it as a project, and stop its preview.
	unmounted := ""
	if project != "" {
		s.devServers.stop(req.SessionID, project)
		if ws.UnmountProject(project) == nil {
			unmounted = project
		}
	}
	if registry, err := s.getRegistry(req.SessionID); err == nil {
		_ = registry.ReloadMounts()
	}
	out := map[string]any{"removed": wt.Path, "branch": wt.Branch, "saved": saved, "unmounted": unmounted}
	if req.DeleteBranch && wt.Branch != "" {
		if base == "" {
			out["branchKept"] = "SpinUI doesn't know which branch " + wt.Branch + " started from, so it was kept"
		} else if err := gitSvc.DeleteLandedBranch(mainPath, wt.Branch, base); err != nil {
			out["branchKept"] = err.Error()
		} else {
			out["branchDeleted"] = true
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleWorktreeReveal shows a worktree's folder in the file manager.
func (s *Server) handleWorktreeReveal(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, ok := s.worktreeRequest(w, r)
	if !ok {
		return
	}
	wt, err := gitSvc.FindWorktree(absPath, req.Path)
	if err != nil || wt.Missing {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": firstNonEmpty(errString(err), "its folder is gone: "+req.Path)})
		return
	}
	reveal := s.revealFolder
	if reveal == nil {
		reveal = revealInFileManager
	}
	if err := reveal(wt.Path); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"revealed": wt.Path})
}

// worktreeRequest reads a POST to one of the worktree endpoints and finds
// the project it came from.
func (s *Server) worktreeRequest(w http.ResponseWriter, r *http.Request) (worktreeRequest, string, *tools.GitService, bool) {
	var req worktreeRequest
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
	return req, absPath, gitSvc, ok
}

// mountWorktree opens a worktree as a project of the session: under the name
// it has already, or the main checkout's project name and the branch's
// ("shop-teal"), whichever folder of the repository the request came from.
func (s *Server) mountWorktree(sessionID string, gitSvc *tools.GitService, from string, wt tools.Worktree) (string, error) {
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		return "", err
	}
	name, ok := ws.ProjectForFolder(wt.Path)
	if !ok {
		mainName := tools.DeriveMountName(wt.Path)
		if list, err := gitSvc.Worktrees(from); err == nil && len(list) > 0 {
			if open, ok := ws.ProjectForFolder(list[0].Path); ok {
				mainName = open
			} else {
				mainName = tools.DeriveMountName(list[0].Path)
			}
		}
		base := mainName
		if !wt.Main {
			base = mainName + "-" + strings.ReplaceAll(firstNonEmpty(wt.Branch, wt.Head), "/", "-")
		}
		name = ws.UniqueProjectName(base)
		if err := ws.MountProject(name, wt.Path); err != nil {
			return "", err
		}
	}
	if registry, err := s.getRegistry(sessionID); err == nil {
		_ = registry.ReloadMounts()
	}
	return name, nil
}

// revealInFileManager opens folder in Finder, Explorer or the desktop's file
// manager.
func revealInFileManager(folder string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", folder)
	case "windows":
		cmd = exec.Command("explorer", folder)
	default:
		opener, err := exec.LookPath("xdg-open")
		if err != nil {
			return fmt.Errorf("no file manager to open %s with (xdg-open isn't installed)", folder)
		}
		cmd = exec.Command(opener, folder)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("couldn't open %s: %w", folder, err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
