package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A Python app that stopped on an import, in a folder with packages to
// install and no virtualenv, as a fresh worktree is: its packages aren't
// installed there. Anything else is the app's own failure.
func TestPythonPackagesMissing(t *testing.T) {
	t.Parallel()

	failure := "The dev server stopped before it was ready (exit status 1).\n" +
		"/opt/homebrew/opt/python@3.13/bin/python3.13: No module named flask"
	venvPython := filepath.Join(".venv", "bin", "python")
	if runtime.GOOS == "windows" {
		venvPython = filepath.Join(".venv", "Scripts", "python.exe")
	}
	for _, tc := range []struct {
		name    string
		files   map[string]string
		failure string
		module  string
	}{
		{"a worktree with no .venv", map[string]string{"run.py": "", "requirements.txt": "flask\n"}, failure, "flask"},
		{"a traceback's import", map[string]string{"app.py": "", "pyproject.toml": "[project]\n"},
			"ModuleNotFoundError: No module named 'flask_sqlalchemy'", "flask_sqlalchemy"},
		{"a .venv of its own", map[string]string{"run.py": "", "requirements.txt": "flask\n", venvPython: ""}, failure, ""},
		{"nothing to install from", map[string]string{"run.py": ""}, failure, ""},
		{"another failure", map[string]string{"run.py": "", "requirements.txt": "flask\n"}, "Address already in use", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writePythonProject(t, tc.files)
			module, missing := pythonPackagesMissing(root, tc.failure)
			if module != tc.module || missing != (tc.module != "") {
				t.Errorf("got (%q, %v), want %q", module, missing, tc.module)
			}
		})
	}
}

// gitIn runs git in dir for a test.
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// venvPythonPath is where a virtualenv's interpreter is, under folder.
func venvPythonPath(folder string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(folder, ".venv", "Scripts", "python.exe")
	}
	return filepath.Join(folder, ".venv", "bin", "python")
}

// repoWithWorktree makes a repository whose main checkout has a .venv (an
// interpreter file stands for it) and a worktree inside it, where Claude Code
// makes them, which has none: a fresh checkout. It returns both folders.
func repoWithWorktree(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	main := writePythonProject(t, map[string]string{
		"run.py":           "",
		"requirements.txt": "flask\n",
		".gitignore":       ".venv/\n.claude/\n",
	})
	gitIn(t, main, "init", "-q", "-b", "main")
	gitIn(t, main, "add", "-A")
	gitIn(t, main, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-q", "-m", "First")
	worktree := filepath.Join(main, ".claude", "worktrees", "review-queue")
	gitIn(t, main, "worktree", "add", "-q", "-b", "review-queue", worktree)
	python := venvPythonPath(main)
	if err := os.MkdirAll(filepath.Dir(python), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(python, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	return main, worktree
}

// A worktree has no .venv of its own, as the main checkout's is ignored, and
// installing one per worktree took a minute and hundreds of megabytes for
// packages already there: it runs on the main checkout's. A worktree that
// has one of its own runs on it.
func TestWorktreeRunsOnTheMainCheckoutsPython(t *testing.T) {
	t.Parallel()

	main, worktree := repoWithWorktree(t)
	same := func(a, b string) bool {
		ra, _ := filepath.EvalSymlinks(a)
		rb, _ := filepath.EvalSymlinks(b)
		return ra != "" && ra == rb
	}
	if got := pythonExecutable(worktree); !same(got, venvPythonPath(main)) {
		t.Errorf("the worktree runs on %q, want the main checkout's %q", got, venvPythonPath(main))
	}
	if got := pythonExecutable(main); !same(got, venvPythonPath(main)) {
		t.Errorf("the main checkout runs on %q, want its own", got)
	}
	if _, offered := pythonPackagesMissing(worktree, "No module named requests"); !offered {
		t.Error("a package the main checkout's .venv hasn't got isn't offered for install")
	}
	if got := pythonMissingMessage(worktree, "requests"); !strings.Contains(got, "runs on the main checkout's Python environment") ||
		!strings.Contains(got, "(No module named requests)") || !strings.Contains(got, "into a .venv of its own") {
		t.Errorf("the Preview says %q", got)
	}

	own := venvPythonPath(worktree)
	if err := os.MkdirAll(filepath.Dir(own), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := pythonExecutable(worktree); !same(got, own) {
		t.Errorf("with a .venv of its own, the worktree runs on %q, want %q", got, own)
	}
	if _, offered := pythonPackagesMissing(worktree, "No module named requests"); offered {
		t.Error("an install is offered over the worktree's own .venv")
	}
}

// The packages a pyproject.toml lists go into .venv. An app's pyproject
// isn't always a package, so they're installed by name, not the project.
func TestInstallPythonPackagesFromPyproject(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	if err := exec.Command("python3", "-c", "import tomllib, venv").Run(); err != nil {
		t.Skip("python3 is older than 3.11 or has no venv")
	}
	// pip comes with the virtualenv, so it's installed already: no download.
	root := writePythonProject(t, map[string]string{
		"app.py":         "",
		"pyproject.toml": "[project]\nname = \"shop\"\nversion = \"0.1.0\"\ndependencies = [\"pip >= 1\"]\n",
	})
	out, err := installPythonPackages(context.Background(), root)
	if err != nil {
		t.Fatalf("installing: %v\n%s", err, out)
	}
	if ownPythonEnv(root) == "" {
		t.Fatalf("no .venv after installing:\n%s", out)
	}
	if !strings.Contains(out, "install pip >= 1") || !strings.Contains(out, "Requirement already satisfied: pip") {
		t.Errorf("pip wasn't asked for the listed package:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, ".venv", "pyvenv.cfg")); err != nil {
		t.Error(err)
	}
}
