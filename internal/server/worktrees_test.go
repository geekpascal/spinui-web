package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/tools"
)

// wtCall sends a request to the worktree and Source Control endpoints.
func wtCall(t *testing.T, s *Server, method, target string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	mux := http.NewServeMux()
	s.initSourceControlRoutes(mux)
	s.initWorktreeRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, target, bytes.NewReader(raw)))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// listedWorktrees is a list answer as "project branch [main] [current] [spinui]".
func listedWorktrees(answer map[string]any) []string {
	list, _ := answer["worktrees"].([]any)
	out := []string{}
	for _, item := range list {
		w := item.(map[string]any)
		s, _ := w["project"].(string)
		branch, _ := w["branch"].(string)
		s += " " + branch
		for _, flag := range []string{"main", "current", "spinui"} {
			if on, _ := w[flag].(bool); on {
				s += " " + flag
			}
		}
		out = append(out, s)
	}
	return out
}

func TestWorktreeAPIStartsAndRemovesATask(t *testing.T) {
	s, dir := newPanelServer(t)

	code, out := wtCall(t, s, http.MethodPost, "/api/git/worktrees",
		map[string]any{"sessionId": "sess", "project": "site", "name": "Teal heading"})
	if code != http.StatusOK || out["project"] != "site-teal-heading" {
		t.Fatalf("starting a task: %d %v", code, out)
	}
	wt := out["worktree"].(map[string]any)
	path := wt["path"].(string)
	if wt["branch"] != "teal-heading" {
		t.Errorf("the task's branch is %v", wt["branch"])
	}

	// It's a project of the session now, in its own folder.
	ws, err := tools.NewWorkspace("sess")
	if err != nil {
		t.Fatal(err)
	}
	if at, err := ws.Resolve("site-teal-heading"); err != nil || !tools.SameFolder(at, path) {
		t.Fatalf("site-teal-heading resolves to %q (%v), want %s", at, err, path)
	}
	reg, _ := s.getRegistry("sess")
	if at, err := reg.ProjectAbsPath("site-teal-heading"); err != nil || !tools.SameFolder(at, path) {
		t.Errorf("the agent's tools see site-teal-heading at %q (%v)", at, err)
	}
	if b := strings.TrimSpace(runGitIn(t, dir, "branch", "--show-current")); b != "main" {
		t.Errorf("the main checkout moved to %s", b)
	}

	// Listed from either folder, with the names they're open under.
	_, out = wtCall(t, s, http.MethodGet, "/api/git/worktrees?session=sess&project=site", nil)
	if got := strings.Join(listedWorktrees(out), ", "); got != "site main main current, site-teal-heading teal-heading spinui" {
		t.Errorf("from site, listed %s", got)
	}
	_, out = wtCall(t, s, http.MethodGet, "/api/git/worktrees?session=sess&project=site-teal-heading", nil)
	if got := strings.Join(listedWorktrees(out), ", "); got != "site main main, site-teal-heading teal-heading current spinui" {
		t.Errorf("from the task, listed %s", got)
	}

	// The branch menu names the folder that has the branch, and won't switch.
	_, out = wtCall(t, s, http.MethodGet, "/api/git/branches?session=sess&project=site", nil)
	for _, item := range out["branches"].([]any) {
		b := item.(map[string]any)
		if b["name"] == "teal-heading" && !tools.SameFolder(b["worktree"].(string), path) {
			t.Errorf("teal-heading's worktree is %v", b["worktree"])
		}
	}
	code, out = wtCall(t, s, http.MethodPost, "/api/git/branch",
		map[string]any{"sessionId": "sess", "project": "site", "action": "switch", "name": "teal-heading"})
	if code != http.StatusConflict || !tools.SameFolder(out["worktree"].(string), path) {
		t.Errorf("switching to the task's branch: %d %v", code, out)
	}

	// Removing it with a change: refused, then forced, which saves it first.
	writeProjectFile(t, path, "style.css", "h1 { color: teal; }\n")
	code, out = wtCall(t, s, http.MethodPost, "/api/git/worktrees/remove",
		map[string]any{"sessionId": "sess", "project": "site", "path": path})
	if code != http.StatusConflict || out["files"] != float64(1) {
		t.Fatalf("removing with a change: %d %v", code, out)
	}
	code, out = wtCall(t, s, http.MethodPost, "/api/git/worktrees/remove",
		map[string]any{"sessionId": "sess", "project": "site-teal-heading", "path": path, "force": true})
	if code != http.StatusOK || out["unmounted"] != "site-teal-heading" || out["saved"] == "" {
		t.Fatalf("forcing it: %d %v", code, out)
	}
	if got := runGitIn(t, dir, "show", out["saved"].(string)+":style.css"); !strings.Contains(got, "teal") {
		t.Errorf("the saved snapshot has style.css as %q", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
	ws, _ = tools.NewWorkspace("sess")
	if ws.IsMounted("site-teal-heading") {
		t.Error("the task is still a project")
	}
}

func TestWorktreeAPIOpensAndReveals(t *testing.T) {
	s, dir := newPanelServer(t)
	var revealed string
	s.revealFolder = func(folder string) error {
		revealed = folder
		return nil
	}
	theirs := filepath.Join(t.TempDir(), "theirs")
	runGitIn(t, dir, "worktree", "add", "-q", "-b", "theirs", theirs)

	code, out := wtCall(t, s, http.MethodPost, "/api/git/worktrees/open",
		map[string]any{"sessionId": "sess", "project": "site", "path": theirs})
	if code != http.StatusOK || out["project"] != "site-theirs" {
		t.Fatalf("opening the user's worktree: %d %v", code, out)
	}
	// Opened again, it's the same project.
	if _, again := wtCall(t, s, http.MethodPost, "/api/git/worktrees/open",
		map[string]any{"sessionId": "sess", "project": "site-theirs", "path": theirs}); again["project"] != "site-theirs" {
		t.Errorf("opening it again gave %v", again)
	}
	// The main checkout, from the worktree, is the project it already is.
	if _, main := wtCall(t, s, http.MethodPost, "/api/git/worktrees/open",
		map[string]any{"sessionId": "sess", "project": "site-theirs", "path": dir}); main["project"] != "site" {
		t.Errorf("opening the main checkout gave %v", main)
	}

	if code, _ := wtCall(t, s, http.MethodPost, "/api/git/worktrees/reveal",
		map[string]any{"sessionId": "sess", "project": "site", "path": theirs}); code != http.StatusOK || !tools.SameFolder(revealed, theirs) {
		t.Errorf("revealing: %d, revealed %q", code, revealed)
	}

	// Only the repository's own folders: not any folder on the machine.
	other := t.TempDir()
	for _, endpoint := range []string{"/api/git/worktrees/open", "/api/git/worktrees/reveal", "/api/git/worktrees/remove"} {
		code, out := wtCall(t, s, http.MethodPost, endpoint, map[string]any{"sessionId": "sess", "project": "site", "path": other})
		if code != http.StatusBadRequest || !strings.Contains(out["error"].(string), "isn't a worktree") {
			t.Errorf("%s with a folder that isn't a worktree: %d %v", endpoint, code, out)
		}
	}
	// And the user's own worktree isn't SpinUI's to remove.
	if code, out := wtCall(t, s, http.MethodPost, "/api/git/worktrees/remove",
		map[string]any{"sessionId": "sess", "project": "site", "path": theirs, "force": true}); code != http.StatusBadRequest || !strings.Contains(out["error"].(string), "only removes") {
		t.Errorf("removing the user's worktree: %d %v", code, out)
	}
	// Another session's project is out of reach.
	if code, _ := wtCall(t, s, http.MethodPost, "/api/git/worktrees",
		map[string]any{"sessionId": "other", "project": "site", "name": "x"}); code != http.StatusBadRequest {
		t.Errorf("starting a task in another session's project: %d", code)
	}
}

// A worktree inside the project's folder, as Claude Code makes them under
// .claude/worktrees, says where it is in there: the Preview offers it when a
// file in it is open. One elsewhere, or the folder itself, doesn't.
func TestWorktreeAPISaysWhichWorktreesAreInside(t *testing.T) {
	s, dir := newPanelServer(t)
	runGitIn(t, dir, "worktree", "add", "-q", "-b", "review-queue", filepath.Join(dir, ".claude", "worktrees", "review-queue"))
	runGitIn(t, dir, "worktree", "add", "-q", "-b", "theirs", filepath.Join(t.TempDir(), "theirs"))

	_, out := wtCall(t, s, http.MethodGet, "/api/git/worktrees?session=sess&project=site", nil)
	inside := map[string]string{}
	for _, item := range out["worktrees"].([]any) {
		w := item.(map[string]any)
		at, _ := w["inside"].(string)
		inside[w["branch"].(string)] = at
	}
	want := map[string]string{"main": "", "review-queue": ".claude/worktrees/review-queue", "theirs": ""}
	for branch, at := range want {
		if got, ok := inside[branch]; !ok || got != at {
			t.Errorf("%s is inside at %q (listed %v), want %q", branch, got, ok, at)
		}
	}
}

func TestWorktreeAPIWaitsForTheAgent(t *testing.T) {
	s, dir := newPanelServer(t)
	code, out := wtCall(t, s, http.MethodPost, "/api/git/worktrees",
		map[string]any{"sessionId": "sess", "project": "site", "name": "Busy"})
	if code != http.StatusOK {
		t.Fatalf("starting a task: %d %v", code, out)
	}
	path := out["worktree"].(map[string]any)["path"].(string)
	release := holdRun(t, s, "sess", "agent-task", "site-busy", path)
	code, out = wtCall(t, s, http.MethodPost, "/api/git/worktrees/remove",
		map[string]any{"sessionId": "sess", "project": "site", "path": path})
	if code != http.StatusConflict || !strings.Contains(out["error"].(string), "wait for the agent") {
		t.Errorf("removing while the agent works: %d %v", code, out)
	}
	release()

	// An agent in the main checkout's folder isn't in the way.
	release = holdRun(t, s, "sess", "agent-main", "site", dir)
	defer release()
	code, out = wtCall(t, s, http.MethodPost, "/api/git/worktrees/remove",
		map[string]any{"sessionId": "sess", "project": "site", "path": path})
	if code != http.StatusOK {
		t.Errorf("removing the task while an agent works in main: %d %v", code, out)
	}
}
