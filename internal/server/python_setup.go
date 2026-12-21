package server

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"spinui/internal/tools"
)

// A Python app's packages, when they're missing. A worktree runs on its main
// checkout's virtualenv (sharedPythonEnv), so it needs nothing installed
// unless its branch uses a package that one hasn't got. Then, or for a
// folder with no virtualenv at all, its app stops on an import ("No module
// named flask"): the Preview says what's missing and offers to install the
// project's packages into a .venv of its own, which pythonExecutable then
// prefers. That's the setup step Conductor runs for a new workspace, and
// Claude Code's docs ask for in a new worktree.

// pythonInstallTimeout bounds one install: pip on a slow network, a package
// that compiles.
const pythonInstallTimeout = 10 * time.Minute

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
// import, when that's why it stopped and its folder has packages to install
// but no virtualenv of its own: none at all, or its main checkout's, which
// hasn't got it.
func pythonPackagesMissing(root, failure string) (string, bool) {
	m := noModuleNamed.FindStringSubmatch(failure)
	if m == nil || ownPythonEnv(root) != "" || pythonDependencyFile(root) == "" {
		return "", false
	}
	return m[1], true
}

// pythonMissingMessage is what the Preview says when they aren't.
func pythonMissingMessage(root, module string) string {
	file := pythonDependencyFile(root)
	if shared := sharedPythonEnv(root); shared != "" {
		env := filepath.Dir(filepath.Dir(shared))
		return fmt.Sprintf("This worktree runs on the main checkout's Python environment (%s), which hasn't got a package this branch uses "+
			"(No module named %s). Install the branch's packages from %s into a .venv of its own to run it.", env, module, file)
	}
	return fmt.Sprintf("This folder has no Python environment, so the app's packages aren't installed (No module named %s). "+
		"Install them from %s into .venv here to run it.", module, file)
}

// installing marks the folders whose packages are being installed, so a
// second request waits for nothing and says so.
var installing sync.Map

// handleProjectInstall installs a Python project's packages into .venv in
// its folder: POST /api/project/install?session=…&project=…
func (s *Server) handleProjectInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	root, err := projectRoot(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if pythonDependencyFile(root) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This project has no requirements.txt or pyproject.toml to install packages from."})
		return
	}
	if _, busy := installing.LoadOrStore(root, true); busy {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Its packages are being installed already."})
		return
	}
	defer installing.Delete(root)

	// The server that stopped for want of them starts again afterwards.
	s.devServers.stop(sessionID, project)
	ctx, cancel := context.WithTimeout(r.Context(), pythonInstallTimeout)
	defer cancel()
	output, err := installPythonPackages(ctx, root)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "Installing the packages failed: " + err.Error() + ".",
			"output": lastLines(output, 12),
		})
		return
	}
	rel, _ := filepath.Rel(root, pythonExecutable(root))
	writeJSON(w, http.StatusOK, map[string]string{"python": filepath.ToSlash(rel)})
}

// installPythonPackages makes .venv in root, unless it has a virtualenv, and
// installs the packages its dependency file names into it. It returns what
// the commands printed.
func installPythonPackages(ctx context.Context, root string) (string, error) {
	var out bytes.Buffer
	run := func(name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Dir = root
		cmd.Env = append(tools.SanitizedEnv(), "PIP_DISABLE_PIP_VERSION_CHECK=1", "PIP_NO_INPUT=1")
		if runtime.GOOS == "windows" {
			cmd.Env = append(cmd.Env, "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
		}
		cmd.Stdout = &out
		cmd.Stderr = &out
		fmt.Fprintf(&out, "$ %s %s\n", name, strings.Join(args, " "))
		if err := cmd.Run(); err != nil {
			if ctx.Err() == context.DeadlineExceeded {
				return fmt.Errorf("it took longer than %s", pythonInstallTimeout)
			}
			return err
		}
		return nil
	}
	if ownPythonEnv(root) == "" {
		// Made with the interpreter the app ran on, the main checkout's when
		// there is one, so it gets the same Python version.
		if err := run(pythonExecutable(root), "-m", "venv", ".venv"); err != nil {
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

// lastLines is the end of a command's output, for an error to show.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
