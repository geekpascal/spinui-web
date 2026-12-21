package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// A Python app that stopped on an import, in a folder with packages to
// install: its packages aren't installed there, or its virtualenv hasn't
// got one the branch uses now. Anything else is the app's own failure.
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
		{"a .venv without it", map[string]string{"run.py": "", "requirements.txt": "flask\n", venvPython: ""}, failure, "flask"},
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

// v0.4.31 ran a worktree on its main checkout's .venv while their
// requirements.txt files said the same. No other coding agent does: the
// main checkout's packages are its branch's, and hyperhat's main checkout,
// on an older branch, made a worktree it could run look as if it couldn't.
// A worktree runs on a .venv of its own, made with its main checkout's
// Python; until it has one, it runs on none.
func TestWorktreeRunsOnItsOwnPython(t *testing.T) {
	t.Parallel()

	main, worktree := repoWithWorktree(t)
	same := func(a, b string) bool {
		ra, _ := filepath.EvalSymlinks(a)
		rb, _ := filepath.EvalSymlinks(b)
		return ra != "" && ra == rb
	}
	if got := pythonExecutable(worktree); same(got, venvPythonPath(main)) {
		t.Errorf("the worktree runs on the main checkout's .venv, %q", got)
	}
	if got := mainPythonEnv(worktree); !same(got, venvPythonPath(main)) {
		t.Errorf("its .venv would be made from %q, want the main checkout's Python, %q", got, venvPythonPath(main))
	}
	if got := pythonExecutable(main); !same(got, venvPythonPath(main)) {
		t.Errorf("the main checkout runs on %q, want its own", got)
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
	if got := pythonMissingMessage(worktree, "requests"); !strings.Contains(got, "(No module named requests)") ||
		!strings.Contains(got, "Install its packages from requirements.txt into it") {
		t.Errorf("the Preview says %q", got)
	}
}

// With uv, a worktree's .venv is made from uv's cache in a second, with
// its main checkout's Python, and its packages installed into it: offline
// here, a requirements file uv needs nothing for.
func TestInstallPythonPackagesWithUV(t *testing.T) {
	if _, err := exec.LookPath("uv"); err != nil {
		t.Skip("no uv")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	main, worktree := repoWithWorktree(t)
	if err := os.RemoveAll(filepath.Join(main, ".venv")); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("python3", "-m", "venv", filepath.Join(main, ".venv")).CombinedOutput(); err != nil {
		t.Skipf("python3 can't make a virtualenv: %v\n%s", err, out)
	}
	for name, body := range map[string]string{"requirements.txt": "-c constraints.txt\n", "constraints.txt": ""} {
		if err := os.WriteFile(filepath.Join(worktree, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("UV_OFFLINE", "1")
	out, err := installPythonPackages(context.Background(), worktree)
	if err != nil {
		t.Fatalf("installing: %v\n%s", err, out)
	}
	realMain, err := filepath.EvalSymlinks(main)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "$ uv venv .venv --python "+venvPythonPath(realMain)) || !strings.Contains(out, "$ uv pip install --python ") {
		t.Errorf("uv didn't make the .venv from the main checkout's Python and install into it:\n%s", out)
	}
	if ownPythonEnv(worktree) == "" {
		t.Fatalf("no .venv in the worktree after installing:\n%s", out)
	}
	ours, _ := os.ReadFile(filepath.Join(worktree, ".venv", "pyvenv.cfg"))
	theirs, _ := os.ReadFile(filepath.Join(main, ".venv", "pyvenv.cfg"))
	version := regexp.MustCompile(`(?m)^version(?:_info)?\s*=\s*(\d+\.\d+)`)
	if a, b := version.FindSubmatch(ours), version.FindSubmatch(theirs); a == nil || b == nil || string(a[1]) != string(b[1]) {
		t.Errorf("the worktree's .venv isn't the main checkout's Python:\n%s\n---\n%s", ours, theirs)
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
	// Without uv: venv and pip. pip comes with the virtualenv, so it's
	// installed already: no download.
	defer func(lookUp func() string) { pythonInstaller = lookUp }(pythonInstaller)
	pythonInstaller = func() string { return "" }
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
