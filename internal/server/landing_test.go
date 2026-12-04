package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"spinui/internal/tools"
)

// taskCall sends a request to the task, worktree and Source Control
// endpoints.
func taskCall(t *testing.T, s *Server, method, target string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	mux := http.NewServeMux()
	s.initSourceControlRoutes(mux)
	s.initWorktreeRoutes(mux)
	s.initTaskRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, target, bytes.NewReader(raw)))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// diffPaths lists an answer's diff as "status path".
func diffPaths(answer map[string]any) string {
	diff, _ := answer["diff"].(map[string]any)
	files, _ := diff["files"].([]any)
	var out []string
	for _, f := range files {
		file := f.(map[string]any)
		out = append(out, file["status"].(string)+" "+file["path"].(string))
	}
	return strings.Join(out, ", ")
}

func diffFileID(answer map[string]any, path string) string {
	diff, _ := answer["diff"].(map[string]any)
	files, _ := diff["files"].([]any)
	for _, f := range files {
		if file := f.(map[string]any); file["path"] == path {
			return file["id"].(string)
		}
	}
	return ""
}

func TestTaskAPIReviewsCommitsAndLands(t *testing.T) {
	s, dir := newPanelServer(t)
	_, out := taskCall(t, s, http.MethodPost, "/api/git/worktrees",
		map[string]any{"sessionId": "sess", "project": "site", "name": "Teal heading"})
	path := out["worktree"].(map[string]any)["path"].(string)
	const task = "site-teal-heading"

	// The main checkout isn't a task.
	if code, out := taskCall(t, s, http.MethodGet, "/api/git/task?session=sess&project=site", nil); code != http.StatusOK || out["task"] != nil {
		t.Errorf("the main checkout as a task: %d %v", code, out)
	}

	writeProjectFile(t, path, "style.css", "h1 { color: teal; }\n")
	writeProjectFile(t, path, "notes.txt", "scratch\n")
	code, out := taskCall(t, s, http.MethodGet, "/api/git/task?session=sess&project="+task+"&diff=1", nil)
	if code != http.StatusOK {
		t.Fatalf("the task's diff: %d %v", code, out)
	}
	info := out["task"].(map[string]any)
	if info["branch"] != "teal-heading" || info["base"] != "main" || info["uncommitted"] != true || out["baseProject"] != "site" {
		t.Errorf("the task: %v, base project %v", info, out["baseProject"])
	}
	if got := diffPaths(out); got != "added notes.txt, modified style.css" {
		t.Errorf("the diff lists %s", got)
	}

	// Changes wait for an agent at work in the task's folder.
	release := holdRun(t, s, "sess", "agent-task", task, path)
	for _, endpoint := range []string{"/api/git/task/undo", "/api/git/task/commit", "/api/git/task/land"} {
		code, out := taskCall(t, s, http.MethodPost, endpoint, map[string]any{"sessionId": "sess", "project": task, "path": "notes.txt"})
		if code != http.StatusConflict || !strings.Contains(out["error"].(string), "wait for the agent") {
			t.Errorf("%s while the agent works: %d %v", endpoint, code, out)
		}
	}
	release()
	// Landing moves main's folder on, so it waits for an agent there too.
	release = holdRun(t, s, "sess", "agent-main", "site", dir)
	if code, out := taskCall(t, s, http.MethodPost, "/api/git/task/land", map[string]any{"sessionId": "sess", "project": task}); code != http.StatusConflict ||
		!strings.Contains(out["error"].(string), "working in site ") {
		t.Errorf("landing while an agent works in main's folder: %d %v", code, out)
	}
	release()

	code, out = taskCall(t, s, http.MethodPost, "/api/git/task/undo",
		map[string]any{"sessionId": "sess", "project": task, "path": "notes.txt", "fileId": diffFileID(out, "notes.txt")})
	if code != http.StatusOK || out["saved"] == "" || diffPaths(out) != "modified style.css" {
		t.Fatalf("undoing notes.txt: %d %v", code, out)
	}
	message := out["task"].(map[string]any)["message"]
	code, out = taskCall(t, s, http.MethodPost, "/api/git/task/commit", map[string]any{"sessionId": "sess", "project": task, "message": message})
	if code != http.StatusOK || out["hash"] == "" {
		t.Fatalf("committing: %d %v", code, out)
	}
	info = out["task"].(map[string]any)
	if info["uncommitted"] != false || info["squash"].(map[string]any)["ok"] != true {
		t.Fatalf("after committing: %v", info)
	}

	code, out = taskCall(t, s, http.MethodPost, "/api/git/task/land", map[string]any{"sessionId": "sess", "project": task})
	if code != http.StatusOK {
		t.Fatalf("landing: %d %v", code, out)
	}
	landed := out["landed"].(map[string]any)
	if landed["base"] != "main" || !tools.SameFolder(landed["folder"].(string), dir) || out["task"].(map[string]any)["landed"] != true {
		t.Errorf("landed: %v", out)
	}
	if got := runGitIn(t, dir, "log", "-1", "--format=%s"); strings.TrimSpace(got) != "Teal heading" {
		t.Errorf("main's last commit is %q", got)
	}
	if got := runGitIn(t, dir, "show", "HEAD:style.css"); !strings.Contains(got, "teal") {
		t.Errorf("main's style.css is %q", got)
	}

	// Removed from the main checkout, with its branch: it's landed, so it goes.
	code, out = taskCall(t, s, http.MethodPost, "/api/git/worktrees/remove",
		map[string]any{"sessionId": "sess", "project": "site", "path": path, "deleteBranch": true})
	if code != http.StatusOK || out["branchDeleted"] != true || out["unmounted"] != task {
		t.Fatalf("removing the landed task: %d %v", code, out)
	}
	if got := runGitIn(t, dir, "branch", "--list", "teal-heading"); strings.TrimSpace(got) != "" {
		t.Errorf("the branch is still there: %q", got)
	}
}

func TestTaskAPIKeepsABranchThatIsntLanded(t *testing.T) {
	s, dir := newPanelServer(t)
	_, out := taskCall(t, s, http.MethodPost, "/api/git/worktrees",
		map[string]any{"sessionId": "sess", "project": "site", "name": "Half done"})
	path := out["worktree"].(map[string]any)["path"].(string)
	writeProjectFile(t, path, "style.css", "h1 { color: plum; }\n")
	if code, out := taskCall(t, s, http.MethodPost, "/api/git/task/commit",
		map[string]any{"sessionId": "sess", "project": "site-half-done", "message": "Plum"}); code != http.StatusOK {
		t.Fatalf("committing: %d %v", code, out)
	}
	// main changed style.css too: the review says why it can't squash.
	writeProjectFile(t, dir, "style.css", "h1 { color: navy; }\n")
	runGitIn(t, dir, "commit", "-q", "-am", "Navy")
	_, out = taskCall(t, s, http.MethodGet, "/api/git/task?session=sess&project=site-half-done", nil)
	squash := out["task"].(map[string]any)["squash"].(map[string]any)
	if squash["ok"] != false || !strings.Contains(squash["why"].(string), "style.css") {
		t.Errorf("squash check: %v", squash)
	}
	if code, out := taskCall(t, s, http.MethodPost, "/api/git/task/land",
		map[string]any{"sessionId": "sess", "project": "site-half-done"}); code != http.StatusBadRequest {
		t.Errorf("landing a conflict: %d %v", code, out)
	}

	code, out := taskCall(t, s, http.MethodPost, "/api/git/worktrees/remove",
		map[string]any{"sessionId": "sess", "project": "site", "path": path, "deleteBranch": true})
	if code != http.StatusOK || out["branchDeleted"] == true || !strings.Contains(out["branchKept"].(string), "half-done has work main doesn't") {
		t.Fatalf("removing the task: %d %v", code, out)
	}
	if got := runGitIn(t, dir, "branch", "--list", "half-done"); !strings.Contains(got, "half-done") {
		t.Error("the branch went with the worktree")
	}
}
