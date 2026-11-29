package server

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"spinui/internal/config"
	"spinui/internal/update"
)

// Version is this binary's version, set by the CLI before the server starts.
var Version = "dev"

var installedUpdate struct {
	sync.Mutex
	version string // a release installed by this server, waiting for a restart
}

// handleUpdate reports whether a newer SpinUI exists (GET) and installs it
// when the user clicks Update in the IDE (POST {"version": "v1.2.3"}). Only
// the latest release from SpinUI's own repository can be installed, and the
// request guard keeps other sites from calling this.
func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		st, _ := update.Check(ctx, Version, false) // the saved answer if it is under a day old
		writeJSON(w, http.StatusOK, updateResponse(st))
	case http.MethodPost:
		var req struct {
			Version string `json:"version"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil || req.Version == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "say which version to install"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		rel, err := update.Latest(ctx, Version)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		if rel.Tag != req.Version {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "the latest release is now " + rel.Tag + "; reload to see it"})
			return
		}
		target, err := update.Target()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		installed, err := update.Install(ctx, rel, target, Version)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		installedUpdate.Lock()
		installedUpdate.version = installed
		installedUpdate.Unlock()
		st, _ := update.Check(ctx, Version, false)
		writeJSON(w, http.StatusOK, updateResponse(st))
	default:
		methodNotAllowed(w)
	}
}

// handleUpdateSettings turns the daily check on or off (POST {"enabled": bool}).
func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	value := "1"
	if req.Enabled {
		value = ""
	}
	if _, err := config.SetValue("SPINUI_NO_UPDATE_CHECK", value); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	st, _ := update.Check(ctx, Version, false)
	writeJSON(w, http.StatusOK, updateResponse(st))
}

func updateResponse(st update.Status) map[string]any {
	installedUpdate.Lock()
	pending := installedUpdate.version
	installedUpdate.Unlock()
	return map[string]any{
		"current":       st.Current,
		"latest":        st.Latest,
		"url":           st.URL,
		"available":     st.Available && pending == "",
		"notify":        st.Notify && pending == "",
		"enabled":       st.Enabled,
		"sourceBuild":   !update.IsRelease(st.Current),
		"restartNeeded": pending,
	}
}
