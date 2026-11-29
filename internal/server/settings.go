package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"spinui/internal/config"
	"spinui/internal/tools"
)

// handleWebSearchKey saves (POST {apiKey}) or removes (DELETE) the Tavily key
// in the private settings file. It takes effect at once — the web_search tool
// is offered whenever a key is present — and the key is never sent back.
func (s *Server) handleWebSearchKey(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			APIKey string `json:"apiKey"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		key := strings.TrimSpace(req.APIKey)
		if key == "" || strings.ContainsAny(key, " \t\r\n") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "paste a Tavily API key (it starts with tvly-)"})
			return
		}
		if _, err := config.SetValue("TAVILY_API_KEY", key); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	case http.MethodDelete:
		if _, err := config.SetValue("TAVILY_API_KEY", ""); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	default:
		methodNotAllowed(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"webSearch": tools.WebSearchConfigured()})
}
