package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"spinui/internal/config"
	"spinui/internal/llm"
	"spinui/internal/tools"
)

// handleProviderKey saves (POST {provider, apiKey}) or removes
// (DELETE ?provider=…) an LLM provider's API key in the private settings file
// (~/.config/spinui/.env, 0600). Keeping keys server-side prevents browser
// storage exposure and keeps the browser IDE and CLI/TUI in sync. The key is
// never sent back.
func (s *Server) handleProviderKey(w http.ResponseWriter, r *http.Request) {
	lookupProvider := func(id string) (llm.Provider, bool) {
		id = strings.ToLower(strings.TrimSpace(id))
		for _, p := range llm.Providers() {
			if p.ID == id {
				return p, true
			}
		}
		return llm.Provider{}, false
	}

	switch r.Method {
	case http.MethodPost:
		var req struct {
			Provider string `json:"provider"`
			APIKey   string `json:"apiKey"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		p, ok := lookupProvider(req.Provider)
		if !ok || !p.NeedsKey || p.EnvKey == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown provider or provider does not use an API key"})
			return
		}
		key := strings.TrimSpace(req.APIKey)
		if key == "" || strings.ContainsAny(key, " \t\r\n") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "paste a valid API key with no spaces"})
			return
		}
		if _, err := config.SetValue(p.EnvKey, key); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"provider":   p.ID,
			"configured": providerHasKey(p),
		})

	case http.MethodDelete:
		p, ok := lookupProvider(r.URL.Query().Get("provider"))
		if !ok || !p.NeedsKey || p.EnvKey == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown provider or provider does not use an API key"})
			return
		}
		if _, err := config.SetValue(p.EnvKey, ""); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"provider":   p.ID,
			"configured": providerHasKey(p),
		})

	default:
		methodNotAllowed(w)
	}
}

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
