package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Installing an app's packages from the Preview, for the kinds of app it
// runs that have them: Python (python_setup.go) and Node (node_setup.go).
// A Go app needs nothing installed per folder: go run fetches its modules
// into the module cache every checkout shares. A static site has none.

// packageInstallTimeout bounds one install: a slow network, a package that
// compiles.
const packageInstallTimeout = 10 * time.Minute

// missingPackages says why an app's server stopped, when it was for want of
// a package that installing would add, and which kind of install that is:
// "python" or "node". It's ("", "") for any other failure.
func missingPackages(root, failure string) (message, kind string) {
	if module, missing := pythonPackagesMissing(root, failure); missing {
		return pythonMissingMessage(root, module), "python"
	}
	if module, missing := nodePackagesMissing(root, failure); missing {
		return nodeMissingMessage(root, module), "node"
	}
	return "", ""
}

// installing marks the folders whose packages are being installed, so a
// second request waits for nothing and says so.
var installing sync.Map

// handleProjectInstall installs a project's packages in its folder:
// POST /api/project/install?session=…&project=…&kind=python|node. Python's
// go into a .venv of its own, Node's into node_modules with the project's
// package manager.
func (s *Server) handleProjectInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	kind := firstNonEmpty(strings.TrimSpace(r.URL.Query().Get("kind")), "python")
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	root, err := projectRoot(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var install func(context.Context, string) (string, error)
	switch kind {
	case "python":
		if pythonDependencyFile(root) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This project has no requirements.txt or pyproject.toml to install packages from."})
			return
		}
		install = installPythonPackages
	case "node":
		if _, err := os.Stat(filepath.Join(root, "package.json")); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This project has no package.json to install packages from."})
			return
		}
		install = installNodePackages
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "kind is python or node"})
		return
	}
	if _, busy := installing.LoadOrStore(root, true); busy {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Its packages are being installed already."})
		return
	}
	defer installing.Delete(root)

	// The server that stopped for want of them starts again afterwards.
	s.devServers.stop(sessionID, project)
	ctx, cancel := context.WithTimeout(r.Context(), packageInstallTimeout)
	defer cancel()
	output, err := install(ctx, root)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{
			"error":  "Installing the packages failed: " + err.Error() + ".",
			"output": lastLines(output, 12),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"installed": kind})
}

// lastLines is the end of a command's output, for an error to show.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
