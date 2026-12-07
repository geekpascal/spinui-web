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

// autoUpdateEvery is how often a running IDE looks for a release to install
// by itself. A look asks GitHub when the saved answer is about an hour old,
// so an IDE and a terminal session running side by side don't both ask.
const autoUpdateEvery = time.Hour

// startAutoUpdate installs newer releases in the background, on start and
// every hour after, unless auto-update is off or this is a source build. It
// never restarts the IDE: the page offers Restart now, and the user picks
// the moment, as no agent run should be cut off.
func (s *Server) startAutoUpdate() {
	if !update.IsRelease(Version) || !update.AutoEnabled() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.stopAutoUpdate = cancel
	go func() {
		for {
			s.autoUpdateOnce(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(autoUpdateEvery):
			}
		}
	}()
}

func (s *Server) autoUpdateOnce(ctx context.Context) {
	installedUpdate.Lock()
	done := installedUpdate.version != ""
	installedUpdate.Unlock()
	if done || !update.AutoEnabled() { // the Settings switch may have turned it off
		return
	}
	target, err := update.Target()
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	// A failed install leaves the Update button, which explains the failure.
	if v, err := update.AutoInstall(ctx, Version, target); err == nil && v != "" {
		installedUpdate.Lock()
		installedUpdate.version = v
		installedUpdate.Unlock()
	}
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
		st, _ := update.Check(ctx, Version, false) // the saved answer if it is under an hour old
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

// handleUpdateSettings turns the hourly check on or off (POST {"enabled": bool}).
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
	// An update from the terminal (`spinui update`) or a reinstall replaced
	// the program while this server kept running the old one.
	if pending == "" {
		if v, ok := update.InstalledUpdate(); ok && v != st.Current {
			pending = v
		}
	}
	return map[string]any{
		"current":       st.Current,
		"latest":        st.Latest,
		"url":           st.URL,
		"available":     st.Available && pending == "",
		"notify":        st.Notify && pending == "",
		"enabled":       st.Enabled,
		"auto":          st.Auto,
		"sourceBuild":   !update.IsRelease(st.Current),
		"restartNeeded": pending,
	}
}

// OnRestartRequest sets what restarting means: the CLI stops this server
// cleanly and starts the spinui now on disk in its place. Without it,
// /api/restart refuses.
func (s *Server) OnRestartRequest(fn func()) {
	s.onRestart = fn
}

// agentRunning reports whether any session has an agent run in progress.
func (s *Server) agentRunning() bool {
	return s.anyRunLive()
}

// handleRestart switches the running IDE to the spinui now on disk, after an
// update. It refuses while an agent is working, so no run is cut off; the page
// waits for the new server and reloads itself.
func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	if s.onRestart == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]string{"error": "this SpinUI can't restart itself; stop it and start it again"})
		return
	}
	if s.agentRunning() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "an agent is still working; restart when it has finished"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"restarting": true, "from": Version})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go func() {
		time.Sleep(300 * time.Millisecond) // let the response reach the browser
		s.onRestart()
	}()
}
