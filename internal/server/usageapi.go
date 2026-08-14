package server

import (
	"net/http"

	"spinui/internal/llm"
)

// handleUsage reports the process-wide token/cost ledger and the configured
// spend budget.
//
//	GET /api/usage
//
// The meter in internal/llm has always recorded this, and the agent streams a
// per-request "usage" event, but neither was ever read back — so a session's
// spend was invisible. The UI polls this for its usage panel.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, llm.MeterSnapshot())
}
