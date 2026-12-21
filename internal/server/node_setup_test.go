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

// v0.4.31 ran a worktree inside its main checkout on the main checkout's
// node_modules, which Node finds by climbing the folders. Those are the main
// checkout's branch's packages, and no other coding agent runs a worktree on
// them: a worktree, inside the main checkout or beside it, gets its own,
// installed as it's set up, and until then its preview says they aren't
// installed.
func TestWorktreeGetsItsOwnNodeModules(t *testing.T) {
	t.Parallel()
	_, inside, beside := nodeRepoWithWorktrees(t)

	for name, root := range map[string]string{"inside": inside, "beside": beside} {
		if plan := detectPreviewModeAtRoot("default", "review-queue", root); !plan.NeedsInstall {
			t.Errorf("the worktree %s the main checkout: its preview plan = %+v, want its packages installed first", name, plan)
		}
		if got := nodeSetupMessage(root); got != "Setting up this worktree: installing its packages with npm install…" {
			t.Errorf("setting up the worktree %s the main checkout says %q", name, got)
		}
	}

	failure := "Error: Cannot find module 'zod'\nRequire stack:\n- " + filepath.Join(inside, "server.js")
	module, missing := nodePackagesMissing(inside, failure)
	if !missing || module != "zod" {
		t.Fatalf("nodePackagesMissing = %q, %v; want zod, true", module, missing)
	}
	message, kind := missingPackages(inside, failure)
	if kind != "node" || !strings.Contains(message, "no node_modules") || !strings.Contains(message, "npm install") {
		t.Fatalf("missingPackages = %q, %q; want the node install", message, kind)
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

// A setup step installs what the lockfile pins and leaves the lockfile as it
// is, so a worktree's branch doesn't get a changed one to commit: npm ci, or
// the lockfile frozen.
func TestNodeInstallCommand(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		lockfile, want string
	}{
		{"", "npm install"},
		{"package-lock.json", "npm ci"},
		{"npm-shrinkwrap.json", "npm ci"},
		{"pnpm-lock.yaml", "pnpm install --frozen-lockfile"},
		{"bun.lock", "bun install --frozen-lockfile"},
		{"yarn.lock", "yarn install --frozen-lockfile"},
	} {
		files := map[string]string{"package.json": `{"name":"app"}`}
		if tc.lockfile != "" {
			files[tc.lockfile] = ""
		}
		if got := nodeInstallCommand(writePythonProject(t, files)); got != tc.want {
			t.Errorf("with %q, the install is %q, want %q", tc.lockfile, got, tc.want)
		}
	}
}

// Yarn 1 freezes its lockfile with --frozen-lockfile, Yarn 2 and later with
// --immutable. Which Yarn a project is on shows in package.json's
// packageManager, in a .yarnrc.yml, or in how its yarn.lock opens.
func TestYarnInstallCommandFreezesTheLockfile(t *testing.T) {
	t.Parallel()
	const (
		classicLock = "# THIS IS AN AUTOGENERATED FILE. DO NOT EDIT THIS FILE DIRECTLY.\n# yarn lockfile v1\n\n\ngreet@1.0.0:\n  version \"1.0.0\"\n"
		modernLock  = "# This file is generated by running \"yarn install\" inside your project.\n# Manual changes might be lost - proceed with caution!\n\n__metadata:\n  version: 8\n  cacheKey: 10c0\n"
	)
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a Yarn 1 lockfile", map[string]string{"yarn.lock": classicLock}, "yarn install --frozen-lockfile"},
		{"an empty lockfile", map[string]string{"yarn.lock": ""}, "yarn install --frozen-lockfile"},
		{"a Yarn 2+ lockfile", map[string]string{"yarn.lock": modernLock}, "yarn install --immutable"},
		{"a lockfile that opens with __metadata", map[string]string{"yarn.lock": "__metadata:\n  version: 8\n"}, "yarn install --immutable"},
		{"a .yarnrc.yml", map[string]string{"yarn.lock": "", ".yarnrc.yml": "nodeLinker: node-modules\n"}, "yarn install --immutable"},
		{"packageManager yarn@4", map[string]string{"yarn.lock": "", "package.json": `{"name":"app","packageManager":"yarn@4.5.0+sha512.837566d"}`}, "yarn install --immutable"},
		{"packageManager yarn@1, over a .yarnrc.yml", map[string]string{"yarn.lock": "", ".yarnrc.yml": "", "package.json": `{"name":"app","packageManager":"yarn@1.22.22"}`}, "yarn install --frozen-lockfile"},
	} {
		files := map[string]string{"package.json": `{"name":"app"}`}
		for name, body := range tc.files {
			files[name] = body
		}
		if got := nodeInstallCommand(writePythonProject(t, files)); got != tc.want {
			t.Errorf("with %s, the install is %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A worktree's install with Yarn 1 leaves yarn.lock as it is: one that's out
// of date with package.json fails the install, rather than being rewritten
// for the branch to commit. Offline here: the packages are folders of their
// own.
func TestYarnInstallKeepsTheLockfile(t *testing.T) {
	yarn, err := exec.LookPath("yarn")
	if err != nil {
		t.Skip("no yarn")
	}
	version, err := exec.Command(yarn, "--version").Output()
	if err != nil || !strings.HasPrefix(string(version), "1.") {
		t.Skipf("yarn here is %q, not Yarn 1", strings.TrimSpace(string(version)))
	}
	t.Setenv("YARN_CACHE_FOLDER", t.TempDir())
	root := writePythonProject(t, map[string]string{
		"package.json":              `{"name":"app","private":true,"dependencies":{"greet":"file:./vendor/greet"}}`,
		"vendor/greet/package.json": `{"name":"greet","version":"1.0.0","main":"index.js"}`,
		"vendor/greet/index.js":     "module.exports = 'hi'\n",
		"vendor/wave/package.json":  `{"name":"wave","version":"1.0.0","main":"index.js"}`,
		"vendor/wave/index.js":      "module.exports = 'hello'\n",
	})
	// The lockfile as the main checkout made it.
	made := exec.Command(yarn, "install", "--no-progress", "--non-interactive")
	made.Dir = root
	if out, err := made.CombinedOutput(); err != nil {
		t.Fatalf("yarn install: %v\n%s", err, out)
	}
	lockfile := filepath.Join(root, "yarn.lock")
	lock, err := os.ReadFile(lockfile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}

	// Installed again, as a new worktree is: its packages, the lockfile kept.
	output, err := installNodePackages(context.Background(), root)
	if err != nil {
		t.Fatalf("installNodePackages: %v\n%s", err, output)
	}
	if !strings.Contains(output, "$ yarn install --frozen-lockfile") {
		t.Fatalf("its output doesn't show the command:\n%s", output)
	}
	if _, err := os.Stat(filepath.Join(root, "node_modules", "greet", "index.js")); err != nil {
		t.Fatalf("the package isn't installed: %v\n%s", err, output)
	}
	if got, _ := os.ReadFile(lockfile); string(got) != string(lock) {
		t.Fatalf("the install changed yarn.lock:\n%s", got)
	}

	// package.json gains a package the lockfile doesn't have.
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"name":"app","private":true,"dependencies":{"greet":"file:./vendor/greet","wave":"file:./vendor/wave"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	if output, err := installNodePackages(context.Background(), root); err == nil {
		t.Errorf("an install with yarn.lock out of date passed:\n%s", output)
	}
	if got, _ := os.ReadFile(lockfile); string(got) != string(lock) {
		t.Errorf("the install rewrote a yarn.lock that was out of date, for the branch to commit:\n%s", got)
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
