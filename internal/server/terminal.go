package server

import (
	"encoding/json"
	"net/http"
	"strings"
)

type terminalRunRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	Command   string `json:"command"`
	Cwd       string `json:"cwd"`
}

type terminalRunResponse struct {
	Output   string `json:"output"`
	Error    string `json:"error"`
	ExitCode int    `json:"exitCode"`
}

// terminalCwd converts the terminal's project-relative working directory into
// the workspace-relative path the shell runner expects.
//
// The terminal pane tracks `cd` within the open project — "cd doc" in project
// "ecommerce" leaves it holding "doc". The runner resolves paths from the
// workspace root, so that has to become "ecommerce/doc"; sending "doc" made it
// look for a sibling of the project instead. An empty cwd is left alone: the
// runner already falls back to the active project.
func terminalCwd(project, cwd string) string {
	cwd = strings.Trim(strings.ReplaceAll(strings.TrimSpace(cwd), "\\", "/"), "/")
	if project == "" || cwd == "" {
		return cwd
	}
	// Tolerate a client that already sent the project prefix.
	if cwd == project || strings.HasPrefix(cwd, project+"/") {
		return cwd
	}
	return project + "/" + cwd
}

func (s *Server) handleTerminalRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req terminalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	if req.SessionID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sessionId is required"})
		return
	}

	reg, err := s.getRegistry(req.SessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	project := strings.TrimSpace(req.Project)
	if project != "" {
		reg.SetActiveProject(project)
	}

	res := reg.RunShellCommand(req.Command, terminalCwd(project, req.Cwd))

	writeJSON(w, http.StatusOK, terminalRunResponse{
		Output:   res.Output,
		Error:    res.Error,
		ExitCode: res.ExitCode,
	})
}
