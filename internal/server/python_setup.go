package server

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"spinui/internal/tools"
)

// A Python app's packages. A worktree gets its own, installed into a .venv
// of its own when its preview starts (worktree_setup.go), as other coding
// agents set a worktree up. A folder with no virtualenv, a fresh clone say,
// or one whose virtualenv hasn't got a package the app imports, stops on
// the import ("No module named flask"): the Preview says what's missing and
// offers to install the project's packages into its .venv, which
// pythonExecutable then prefers.

// pythonDependencyFile is the file a Python project's packages come from:
// requirements.txt, else pyproject.toml; "" when it has neither.
func pythonDependencyFile(root string) string {
	for _, name := range []string{"requirements.txt", "pyproject.toml"} {
		if info, err := os.Stat(filepath.Join(root, name)); err == nil && !info.IsDir() {
			return name
		}
	}
	return ""
}

var noModuleNamed = regexp.MustCompile(`No module named ['"]?([A-Za-z0-9_.]+)`)

// pythonPackagesMissing reports the module a Python app's server couldn't
// import, when that's why it stopped and its folder has packages to install.
func pythonPackagesMissing(root, failure string) (string, bool) {
	m := noModuleNamed.FindStringSubmatch(failure)
	if m == nil || pythonDependencyFile(root) == "" {
		return "", false
	}
	return m[1], true
}

// pythonMissingMessage is what the Preview says when they aren't installed.
func pythonMissingMessage(root, module string) string {
	file := pythonDependencyFile(root)
	if env := ownPythonEnv(root); env != "" {
		return fmt.Sprintf("The app's Python environment (%s) hasn't got a package it imports (No module named %s). "+
			"Install its packages from %s into it to run it.", filepath.Dir(filepath.Dir(env)), module, file)
	}
	return fmt.Sprintf("This folder has no Python environment, so the app's packages aren't installed (No module named %s). "+
		"Install them from %s into .venv here to run it.", module, file)
}

// uvProject reports whether root is a project uv manages: a pyproject.toml
// with the uv.lock that pins its packages.
func uvProject(root string) bool {
	for _, name := range []string{"pyproject.toml", "uv.lock"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			return false
		}
	}
	return true
}

// pythonInstaller is uv, when it's on PATH, which makes a worktree's .venv
// from its cache in a second, or "" for venv and pip. Tests set it.
var pythonInstaller = func() string {
	if uv, err := exec.LookPath("uv"); err == nil {
		return uv
	}
	return ""
}

// pythonSetupMessage says what setting up a worktree's Python app does, for
// the Preview to show while it does.
func pythonSetupMessage(root string) string {
	tool := "pip"
	if pythonInstaller() != "" {
		tool = "uv"
	}
	return fmt.Sprintf("Setting up this worktree: installing its packages from %s into a .venv of its own, with %s…",
		firstNonEmpty(pythonDependencyFile(root), "pyproject.toml"), tool)
}

// installPythonPackages makes .venv in root, unless it has a virtualenv, and
// installs the packages its dependency file names into it, with uv when it's
// on PATH, else venv and pip. It returns what the commands printed.
func installPythonPackages(ctx context.Context, root string) (string, error) {
	var out bytes.Buffer
	run := func(name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = root
		cmd.Env = append(tools.SanitizedEnv(), "PIP_DISABLE_PIP_VERSION_CHECK=1", "PIP_NO_INPUT=1", "UV_NO_PROGRESS=1")
		if runtime.GOOS == "windows" {
			cmd.Env = append(cmd.Env, "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
		}
		cmd.Stdout = &out
		cmd.Stderr = &out
		fmt.Fprintf(&out, "$ %s %s\n", strings.TrimSuffix(filepath.Base(name), ".exe"), strings.Join(args, " "))
		if err := cmd.Run(); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				return fmt.Errorf("it took longer than %s", packageInstallTimeout)
			}
			return err
		}
		return nil
	}
	// A worktree's .venv gets the Python its main checkout's has: its
	// branch is the same project's.
	base := mainPythonEnv(root)

	if uv := pythonInstaller(); uv != "" {
		if uvProject(root) {
			// uv's own project: uv sync installs what uv.lock pins into
			// .venv, and leaves the lockfile as it is.
			args := []string{"sync", "--frozen"}
			if base != "" && ownPythonEnv(root) == "" {
				args = append(args, "--python", base)
			}
			err := run(uv, args...)
			return out.String(), err
		}
		if ownPythonEnv(root) == "" {
			args := []string{"venv", ".venv"}
			if base != "" {
				args = append(args, "--python", base)
			}
			if err := run(uv, args...); err != nil {
				return out.String(), err
			}
		}
		python := ownPythonEnv(root)
		if python == "" {
			return out.String(), fmt.Errorf("no python in .venv after making it")
		}
		// uv reads the packages a pyproject.toml lists as it reads a
		// requirements file, without installing the project itself.
		err := run(uv, "pip", "install", "--python", python, "-r", firstNonEmpty(pythonDependencyFile(root), "pyproject.toml"))
		return out.String(), err
	}

	if ownPythonEnv(root) == "" {
		if err := run(firstNonEmpty(base, pythonExecutable(root)), "-m", "venv", ".venv"); err != nil {
			return out.String(), err
		}
	}
	python := ownPythonEnv(root)
	if python == "" {
		return out.String(), fmt.Errorf("no python in .venv after making it")
	}
	switch pythonDependencyFile(root) {
	case "requirements.txt":
		err := run(python, "-m", "pip", "install", "-r", "requirements.txt")
		return out.String(), err
	default:
		// An app's pyproject.toml names its packages; installing the project
		// itself would need it to be a package, which many apps aren't.
		listed := exec.CommandContext(ctx, python, "-c",
			"import tomllib;print('\\n'.join(tomllib.load(open('pyproject.toml','rb')).get('project',{}).get('dependencies',[])))")
		listed.Dir = root
		listed.Env = tools.SanitizedEnv()
		names, err := listed.Output()
		if err != nil {
			return out.String(), fmt.Errorf("couldn't read the packages pyproject.toml names (Python 3.11 or newer reads it)")
		}
		var packages []string
		for _, line := range strings.Split(string(names), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				packages = append(packages, line)
			}
		}
		if len(packages) == 0 {
			fmt.Fprintln(&out, "pyproject.toml names no packages.")
			return out.String(), nil
		}
		err = run(python, append([]string{"-m", "pip", "install"}, packages...)...)
		return out.String(), err
	}
}
