package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"spinui/internal/paths"
)

// ignoredFilesRepo is a repository whose main checkout has ignored files a
// worktree hasn't got: .env files, a database in an ignored folder, a key in
// one, packages, and another worktree with a .env of its own. It returns the
// main checkout and a worktree inside it, where Claude Code makes them.
func ignoredFilesRepo(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	main := writePythonProject(t, map[string]string{
		"app.py":       "",
		".env.example": "KEY=\n",
		".gitignore":   ".env\n.env.*\n!.env.example\ninstance/\nconfig/\nnode_modules/\n.claude/\n",
	})
	gitIn(t, main, "init", "-q", "-b", "main")
	gitIn(t, main, "add", "-A")
	gitIn(t, main, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "-m", "First")
	worktree := filepath.Join(main, ".claude", "worktrees", "review-queue")
	gitIn(t, main, "worktree", "add", "-q", "-b", "review-queue", worktree)
	other := filepath.Join(main, ".claude", "worktrees", "other")
	gitIn(t, main, "worktree", "add", "-q", "-b", "other", other)
	for rel, body := range map[string]string{
		".env":                    "KEY=main\n",
		".env.local":              "LOCAL=1\n",
		"instance/app.db":         "db",
		"instance/uploads/a.png":  "png",
		"config/secrets.json":     "{}",
		"config/other.json":       "{}",
		"node_modules/x/index.js": "",
		"api/.env":                "API=1\n",
	} {
		writeProjectFile(t, main, rel, body)
	}
	writeProjectFile(t, other, ".env", "KEY=other\n")
	return main, worktree
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The ignored files .worktreeinclude lists come into a worktree from its main
// checkout, as Claude Code, Codex and Conductor copy them: whole folders, a
// file in an ignored folder, only files git ignores, never another
// worktree's, and never over a file the worktree has.
func TestCopyWorktreeIncludes(t *testing.T) {
	t.Parallel()
	main, worktree := ignoredFilesRepo(t)
	writeProjectFile(t, main, worktreeIncludeName, "# keys\n.env\n.env.*\n!.env.local\ninstance/\nconfig/secrets.json\n.env.example\n")
	writeProjectFile(t, worktree, ".env.example", "KEY=the branch's\n")

	copied, err := copyWorktreeIncludes(worktree)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(copied)
	if want := []string{".env", "api/.env", "config/secrets.json", "instance/"}; !reflect.DeepEqual(copied, want) {
		t.Fatalf("copied %q, want %q", copied, want)
	}
	for rel, want := range map[string]string{
		".env":                   "KEY=main\n",
		"api/.env":               "API=1\n",
		"instance/app.db":        "db",
		"instance/uploads/a.png": "png",
		"config/secrets.json":    "{}",
		".env.example":           "KEY=the branch's\n",
	} {
		if got := readFile(t, filepath.Join(worktree, rel)); got != want {
			t.Errorf("the worktree's %s says %q, want %q", rel, got, want)
		}
	}
	for _, rel := range []string{".env.local", "config/other.json", "node_modules", ".claude/worktrees/other/.env"} {
		if _, err := os.Lstat(filepath.Join(worktree, rel)); err == nil {
			t.Errorf("the worktree got %s, which .worktreeinclude doesn't list", rel)
		}
	}

	// A file the worktree has stays its own, and a second setup copies nothing.
	writeProjectFile(t, worktree, ".env", "KEY=the worktree's\n")
	copied, err = copyWorktreeIncludes(worktree)
	if err != nil || len(copied) != 0 {
		t.Fatalf("setting it up again copied %q (%v)", copied, err)
	}
	if got := readFile(t, filepath.Join(worktree, ".env")); got != "KEY=the worktree's\n" {
		t.Errorf("the worktree's own .env became %q", got)
	}

	// The main checkout isn't a worktree: there's nothing to copy into it.
	if copied, err := copyWorktreeIncludes(main); err != nil || copied != nil {
		t.Errorf("the main checkout got %q (%v)", copied, err)
	}
}

// With no .worktreeinclude, the Preview offers a worktree the main
// checkout's .env files, rather than copying keys unasked. Taking it lists
// them in a new .worktreeinclude, so the next worktree gets them, and copies
// them in; a file that isn't one of them is refused.
func TestWorktreeEnvOffer(t *testing.T) {
	t.Parallel()
	main, worktree := ignoredFilesRepo(t)

	_, offered := worktreeEnvOffer(worktree)
	sort.Strings(offered)
	if want := []string{".env", ".env.local", "api/.env"}; !reflect.DeepEqual(offered, want) {
		t.Fatalf("offered %q, want %q", offered, want)
	}
	if _, offered := worktreeEnvOffer(main); offered != nil {
		t.Errorf("the main checkout is offered %q", offered)
	}
	if _, err := includeAndCopy(worktree, []string{"../secrets"}); err == nil {
		t.Error("a file that isn't one offered was copied")
	}
	if _, err := includeAndCopy(worktree, []string{"config/secrets.json"}); err == nil {
		t.Error("an ignored file that isn't a .env file was copied")
	}

	copied, err := includeAndCopy(worktree, []string{".env", "api/.env"})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(copied)
	if want := []string{".env", "api/.env"}; !reflect.DeepEqual(copied, want) {
		t.Fatalf("copied %q, want %q", copied, want)
	}
	if got := readFile(t, filepath.Join(worktree, ".env")); got != "KEY=main\n" {
		t.Errorf("the worktree's .env says %q", got)
	}
	include := readFile(t, filepath.Join(main, worktreeIncludeName))
	if !strings.HasPrefix(include, "# ") || !strings.HasSuffix(include, "\n.env\napi/.env\n") {
		t.Errorf(".worktreeinclude says %q", include)
	}
	if _, err := os.Lstat(filepath.Join(worktree, ".env.local")); err == nil {
		t.Error(".env.local, not taken, was copied")
	}
	// The worktree has a .worktreeinclude to go by now: nothing more is offered.
	if _, offered := worktreeEnvOffer(worktree); offered != nil {
		t.Errorf("after taking the offer, %q is offered", offered)
	}
}

// sessionWorktree makes a repository with files in a folder of its own, and a
// worktree of it on another branch that's a session's project, as Open
// worktree opens one. It returns the session, project, main checkout and
// worktree.
func sessionWorktree(t *testing.T, files map[string]string) (string, string, string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID, project := "sess", "review-queue"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	main := writePythonProject(t, files)
	gitIn(t, main, "init", "-q", "-b", "main")
	gitIn(t, main, "add", "-A")
	gitIn(t, main, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "-m", "First")
	worktree := filepath.Join(sessionDir, project)
	if err := os.MkdirAll(sessionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, main, "worktree", "add", "-q", "-b", project, worktree)
	return sessionID, project, main, worktree
}

// A worktree's preview doesn't start its app on packages it hasn't got: the
// reply says to set it up, and how, which the Preview does at once. The
// files .worktreeinclude lists are copied as it starts.
func TestWorktreePreviewSetsItUpFirst(t *testing.T) {
	sessionID, project, main, worktree := sessionWorktree(t, map[string]string{
		"app.py":           "from flask import Flask\napp = Flask(__name__)\n",
		"requirements.txt": "flask\n",
		".gitignore":       ".env\n.venv/\n",
		".worktreeinclude": ".env\n",
	})
	writeProjectFile(t, main, ".env", "KEY=main\n")
	s := &Server{devServers: newDevServerBroker()}
	t.Cleanup(func() { s.devServers.stop(sessionID, project) })

	status, reply := s.startPreview(sessionID, project, "", false)
	body, _ := json.Marshal(reply)
	var got map[string]string
	_ = json.Unmarshal(body, &got)
	if status != http.StatusBadRequest || got["install"] != "python" ||
		!strings.HasPrefix(got["setup"], "Setting up this worktree: installing its packages from requirements.txt into a .venv of its own") {
		t.Fatalf("starting the worktree's preview = %d %s; want the Python setup", status, body)
	}
	if got := readFile(t, filepath.Join(worktree, ".env")); got != "KEY=main\n" {
		t.Errorf("the worktree's .env says %q, want the main checkout's", got)
	}
}

// The same for a Node app: its node_modules first.
func TestWorktreeNodePreviewSetsItUpFirst(t *testing.T) {
	sessionID, project, _, _ := sessionWorktree(t, map[string]string{
		"package.json":      `{"name":"app","scripts":{"dev":"node server.js"},"dependencies":{"express":"^4"}}`,
		"package-lock.json": "{}",
		"server.js":         "require('express')\n",
		".gitignore":        "node_modules/\n",
	})
	s := &Server{devServers: newDevServerBroker()}
	t.Cleanup(func() { s.devServers.stop(sessionID, project) })

	status, reply := s.startPreview(sessionID, project, "", false)
	body, _ := json.Marshal(reply)
	var got map[string]string
	_ = json.Unmarshal(body, &got)
	if status != http.StatusBadRequest || got["install"] != "node" ||
		got["setup"] != "Setting up this worktree: installing its packages with npm ci…" {
		t.Fatalf("starting the worktree's preview = %d %s; want the Node setup", status, body)
	}

	// And the preview probe, which a Node app's Preview asks first.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/project/preview?session="+sessionID+"&project="+project+"&path=index.html", nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	s.handleProjectPreview(rec, req)
	var probe map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &probe)
	if probe["setup"] != "Setting up this worktree: installing its packages with npm ci…" || probe["install"] != "node" {
		t.Errorf("the preview probe = %d %s; want the Node setup", rec.Code, rec.Body.String())
	}
}

// The Preview asks which .env files to offer, and takes the offer, over
// /api/project/worktree-files.
func TestWorktreeFilesRoute(t *testing.T) {
	sessionID, project, main, worktree := sessionWorktree(t, map[string]string{
		"app.py":     "",
		".gitignore": ".env\n",
	})
	writeProjectFile(t, main, ".env", "KEY=main\n")
	s := &Server{devServers: newDevServerBroker()}
	query := "/api/project/worktree-files?session=" + sessionID + "&project=" + project

	rec := httptest.NewRecorder()
	s.handleWorktreeFiles(rec, httptest.NewRequest("GET", query, nil))
	var offer struct {
		Main  string   `json:"main"`
		Offer []string `json:"offer"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &offer); err != nil || rec.Code != 200 || !reflect.DeepEqual(offer.Offer, []string{".env"}) {
		t.Fatalf("GET = %d %s; want .env offered", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	s.handleWorktreeFiles(rec, httptest.NewRequest("POST", query+"&file=.env", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"copied":[".env"]`) {
		t.Fatalf("POST = %d %s; want .env copied", rec.Code, rec.Body.String())
	}
	if got := readFile(t, filepath.Join(worktree, ".env")); got != "KEY=main\n" {
		t.Errorf("the worktree's .env says %q", got)
	}

	rec = httptest.NewRecorder()
	s.handleWorktreeFiles(rec, httptest.NewRequest("GET", query, nil))
	if !strings.Contains(rec.Body.String(), `"offer":[]`) {
		t.Errorf("after copying, GET = %s; want nothing offered", rec.Body.String())
	}
}
