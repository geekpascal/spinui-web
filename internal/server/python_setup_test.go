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
	if !hasPythonEnv(root) {
		t.Fatalf("no .venv after installing:\n%s", out)
	}
	if !strings.Contains(out, "install pip >= 1") || !strings.Contains(out, "Requirement already satisfied: pip") {
		t.Errorf("pip wasn't asked for the listed package:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, ".venv", "pyvenv.cfg")); err != nil {
		t.Error(err)
	}
}
