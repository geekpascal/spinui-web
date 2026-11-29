package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"spinui/internal/tools"
)

// `spinui open <dir>` asks the running server to show a folder in the browser.
// The CLI registers the folder here and gets back a one-time id; the browser
// tab it opens redeems that id for the path and mounts it through the normal
// open-folder flow. Keeping the path out of the URL means a link on some other
// website cannot get SpinUI to mount a folder of the attacker's choosing.

const launchTTL = 2 * time.Minute

type launchIntent struct {
	path    string
	expires time.Time
}

type launchRegistry struct {
	mu      sync.Mutex
	intents map[string]launchIntent
}

func newLaunchRegistry() *launchRegistry {
	return &launchRegistry{intents: make(map[string]launchIntent)}
}

func (l *launchRegistry) add(path string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := hex.EncodeToString(buf)

	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, v := range l.intents {
		if now.After(v.expires) {
			delete(l.intents, k)
		}
	}
	l.intents[id] = launchIntent{path: path, expires: now.Add(launchTTL)}
	return id, nil
}

// take returns the path for id and forgets it, so each link works once.
func (l *launchRegistry) take(id string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	intent, ok := l.intents[id]
	delete(l.intents, id)
	if !ok || time.Now().After(intent.expires) {
		return "", false
	}
	return intent.path, true
}

// handleLaunch: POST {path} registers a folder and returns {id, url};
// GET ?id= redeems an id for its path.
func (s *Server) handleLaunch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		folder := strings.TrimSpace(req.Path)
		if folder == "" || !filepath.IsAbs(folder) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "an absolute folder path is required"})
			return
		}
		folder = filepath.Clean(folder)
		info, err := os.Stat(folder)
		if err != nil || !info.IsDir() {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not a folder: " + folder})
			return
		}
		if err := tools.CheckOpenableFolder(folder); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		id, err := s.launches.add(folder)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"id":  id,
			"url": s.URL() + "/?launch=" + id,
		})
	case http.MethodGet:
		path, ok := s.launches.take(strings.TrimSpace(r.URL.Query().Get("id")))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "That launch link has expired. Run spinui open again."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": path})
	default:
		methodNotAllowed(w)
	}
}

// RegisterLaunch registers folder for the browser and returns the URL that
// opens it. For `spinui open` when it starts the server itself.
func (s *Server) RegisterLaunch(folder string) (string, error) {
	id, err := s.launches.add(filepath.Clean(folder))
	if err != nil {
		return "", err
	}
	return s.URL() + "/?launch=" + id, nil
}
