package server

import (
	"encoding/json"
	"net/http"
)

type terminalRunRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	Command   string `json:"command"`
	Cwd       string `json:"cwd"`
}

type terminalRunResponse struct {
	Output string `json:"output"`
	Error  string `json:"error"`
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

	if req.Project != "" {
		reg.SetActiveProject(req.Project)
	}

	res := reg.RunShellCommand(req.Command, req.Cwd)

	writeJSON(w, http.StatusOK, terminalRunResponse{
		Output: res.Output,
		Error:  res.Error,
	})
}
