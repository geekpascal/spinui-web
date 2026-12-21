package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// nodeRepoWithWorktrees is a Node app's repository with packages installed in
// its main checkout, a worktree inside it (where Claude Code makes them) and
// one beside it.
func nodeRepoWithWorktrees(t *testing.T) (main, inside, beside string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	main = writePythonProject(t, map[string]string{
		"package.json": `{"name":"app","scripts":{"dev":"node server.js"},"dependencies":{"express":"^4"}}`,
		"server.js":    "require('express')\n",
		".gitignore":   "node_modules/\n.claude/\n",
	})
	gitIn(t, main, "init", "-q", "-b", "main")
	gitIn(t, main, "add", "-A")
	gitIn(t, main, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "-m", "First")
	inside = filepath.Join(main, ".claude", "worktrees", "review-queue")
	gitIn(t, main, "worktree", "add", "-q", "-b", "review-queue", inside)
	beside = filepath.Join(t.TempDir(), "app-review")
	gitIn(t, main, "worktree", "add", "-q", "-b", "review-beside", beside)
	if err := os.MkdirAll(filepath.Join(main, "node_modules", "express"), 0o755); err != nil {
		t.Fatal(err)
	}
	return main, inside, beside
}

// A worktree has no node_modules of its own, as the main checkout's is
// ignored. One inside the main checkout runs on its packages, which Node and
// npm find from it, so the Preview starts it with nothing to install. One
// elsewhere can't reach them: its preview offers to install them.
func TestWorktreeRunsOnTheMainCheckoutsNodeModules(t *testing.T) {
	t.Parallel()
	main, inside, beside := nodeRepoWithWorktrees(t)
	realMain, err := filepath.EvalSymlinks(main)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := sharedNodeModules(inside), filepath.Join(realMain, "node_modules"); got != want {
		t.Fatalf("a worktree inside the main checkout runs on %q, want %q", got, want)
	}
	if !nodeModulesReady(inside) {
		t.Fatal("a worktree inside the main checkout isn't ready to run on its packages")
	}
	if plan := detectPreviewModeAtRoot("default", "review-queue", inside); !plan.CanDevPreview || plan.NeedsInstall {
		t.Fatalf("its preview plan = %+v, want it to start with nothing to install", plan)
	}

	if got := sharedNodeModules(beside); got != "" {
		t.Fatalf("a worktree beside the main checkout runs on %q, which Node can't reach from it", got)
	}
	if nodeModulesReady(beside) {
		t.Fatal("a worktree beside the main checkout is ready to run, with no packages it can reach")
	}
	if got := sharedNodeModules(main); got != "" {
		t.Fatalf("the main checkout runs on another's packages, %q", got)
	}

	// The branch uses a package the main checkout hasn't got.
	failure := "Error: Cannot find module 'zod'\nRequire stack:\n- " + filepath.Join(inside, "server.js")
	module, missing := nodePackagesMissing(inside, failure)
	if !missing || module != "zod" {
		t.Fatalf("nodePackagesMissing = %q, %v; want zod, true", module, missing)
	}
	message, kind := missingPackages(inside, failure)
	if kind != "node" || !strings.Contains(message, "main checkout's packages") || !strings.Contains(message, "npm install") {
		t.Fatalf("missingPackages = %q, %q; want the node install, naming the main checkout's packages", message, kind)
	}
}

func TestNodePackagesMissing(t *testing.T) {
	t.Parallel()
	pkg := `{"name":"app","scripts":{"dev":"vite"},"dependencies":{"express":"^4"},"devDependencies":{"vite":"^5"}}`
	cases := []struct {
		name    string
		files   map[string]string
		failure string
		want    string
	}{
		{"require", map[string]string{"package.json": pkg}, "Error: Cannot find module 'express'", "express"},
		{"import", map[string]string{"package.json": pkg},
			"Error [ERR_MODULE_NOT_FOUND]: Cannot find package 'express' imported from /app/server.js", "express"},
		{"a scoped package", map[string]string{"package.json": pkg}, "Error: Cannot find module '@scope/thing'", "@scope/thing"},
		{"a package's command", map[string]string{"package.json": pkg}, "> vite\n\nsh: vite: command not found", "vite"},
		{"a package's command from dash", map[string]string{"package.json": pkg}, "sh: 1: vite: not found", "vite"},
		{"a package's command on Windows", map[string]string{"package.json": pkg},
			"'vite' is not recognized as an internal or external command,", "vite"},
		{"only a tool's cache", map[string]string{"package.json": pkg, "node_modules/.vite/deps/_metadata.json": "{}"},
			"Error: Cannot find module 'express'", "express"},
		{"a file of the app's own", map[string]string{"package.json": pkg}, "Error: Cannot find module './routes'", ""},
		{"a command that isn't a package", map[string]string{"package.json": pkg}, "sh: python: command not found", ""},
		{"packages of its own", map[string]string{"package.json": pkg, "node_modules/express/index.js": ""},
			"Error: Cannot find module 'zod'", ""},
		{"no package.json", map[string]string{"server.js": ""}, "Error: Cannot find module 'express'", ""},
		{"another failure", map[string]string{"package.json": pkg}, "Error: listen EADDRINUSE: address already in use", ""},
	}
	for _, c := range cases {
		root := writePythonProject(t, c.files)
		got, missing := nodePackagesMissing(root, c.failure)
		if missing != (c.want != "") || got != c.want {
			t.Errorf("%s: nodePackagesMissing = %q, %v; want %q", c.name, got, missing, c.want)
		}
	}
}

// Packages install with the package manager the project's lockfile is
// for, so the versions it pinned are the ones installed.
func TestNodePackageManager(t *testing.T) {
	t.Parallel()
	for lockfile, want := range map[string]string{
		"":                  "npm",
		"package-lock.json": "npm",
		"pnpm-lock.yaml":    "pnpm",
		"yarn.lock":         "yarn",
		"bun.lock":          "bun",
		"bun.lockb":         "bun",
	} {
		files := map[string]string{"package.json": "{}"}
		if lockfile != "" {
			files[lockfile] = ""
		}
		if got := nodePackageManager(writePythonProject(t, files)); got != want {
			t.Errorf("with %q: nodePackageManager = %q, want %q", lockfile, got, want)
		}
	}
}

// A server app that can't run without its packages isn't shown as its
// index.html: the preview reply offers to install them.
func TestNodeServerPreviewOffersInstallNotItsHTML(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"package.json": `{"name":"app","scripts":{"start":"node server.js"},"dependencies":{"express":"^4"}}`,
		"server.js":    "require('express')\n",
		"index.html":   "<!doctype html><h1>Not the app</h1>",
	})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/project/preview?session="+sessionID+"&project="+project+"&path=index.html", nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	s.handleProjectPreview(rec, req)

	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("preview reply %d isn't JSON: %s", rec.Code, rec.Body.String())
	}
	if rec.Code != 404 || payload["install"] != "node" || payload["canDevPreview"] != false {
		t.Fatalf("preview reply = %d %s; want 404 offering the node install", rec.Code, rec.Body.String())
	}
	if reason, _ := payload["reason"].(string); !strings.Contains(reason, "npm install") {
		t.Fatalf("its reason %q doesn't say how to install them", reason)
	}
}

// Installing a Node project's packages runs its package manager in its
// folder, offline here: its one package is a folder of its own.
func TestInstallNodePackages(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("no npm")
	}
	root := writePythonProject(t, map[string]string{
		"package.json":               `{"name":"app","private":true,"dependencies":{"greet":"file:./vendor/greet"}}`,
		"vendor/greet/package.json":  `{"name":"greet","version":"1.0.0","main":"index.js"}`,
		"vendor/greet/index.js":      "module.exports = 'hi'\n",
		"node_modules/.vite/cache":   "",
		"node_modules/.vite/cache.2": "",
	})
	output, err := installNodePackages(context.Background(), root)
	if err != nil {
		t.Fatalf("installNodePackages: %v\n%s", err, output)
	}
	if !strings.Contains(output, "$ npm install") {
		t.Fatalf("its output doesn't show the command:\n%s", output)
	}
	if _, err := os.Stat(filepath.Join(root, "node_modules", "greet", "index.js")); err != nil {
		t.Fatalf("the package isn't installed: %v\n%s", err, output)
	}
}
