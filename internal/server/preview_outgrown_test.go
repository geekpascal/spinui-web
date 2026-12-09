package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"spinui/internal/paths"
)

// A project the preview first served as a static site, then an app with a
// server of its own: the agent wrote package.json and index.html, so the
// preview opened the page as a plain site, and npm install then made it a
// Vite app. Start live preview has to start the app, and the page check
// mustn't take the old static preview for it. Both used to get the static
// preview, which only says "This app needs a live server", so the app never
// ran.
func TestStartLivePreviewReplacesAnOutgrownStaticPreview(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"package.json": `{"name": "testreact", "type": "module", "scripts": {"dev": "vite", "build": "vite build"}}`,
		"index.html":   `<!doctype html><title>testreact</title><div id="root"></div><script type="module" src="/src/main.tsx"></script>`,
		"src/main.tsx": `console.log("hi")`,
	})
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)

	s := New("0")
	t.Cleanup(s.devServers.stopAll)
	start := func() (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.handleDevServerStart(rec, httptest.NewRequest(http.MethodPost, "/api/project/dev?session="+sessionID+"&project="+project, nil))
		var snap map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &snap)
		return rec.Code, snap
	}

	// No dependencies yet: a plain site, served on a port of its own.
	if code, snap := start(); code != http.StatusOK && code != http.StatusAccepted {
		t.Fatalf("starting the static preview: status %d %v", code, snap)
	}
	static := s.devServers.get(sessionID, project)
	if static == nil || !servesFiles(static) {
		t.Fatal("the preview of a project with no dependencies wasn't a static site")
	}
	staticURL, _ := static.snapshot()["url"].(string)
	if staticURL == "" {
		t.Fatalf("the static preview has no address: %v", static.snapshot())
	}

	// npm install: Vite in devDependencies, and node_modules.
	writeProjectFile(t, root, "package.json", `{"name": "testreact", "type": "module", "scripts": {"dev": "vite", "build": "vite build"}, "devDependencies": {"vite": "^8.4.2"}}`)
	writeProjectFile(t, root, "node_modules/vite/package.json", `{"name": "vite"}`)

	reg, err := s.getRegistry(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range reg.AutoCheckTargets(project, nil, time.Now()) {
		if target.URL == staticURL {
			t.Errorf("the page check opens the old static preview %s, which only says the app needs a live server", staticURL)
		}
	}

	code, snap := start()
	if url, _ := snap["url"].(string); url == staticURL {
		t.Fatalf("Start live preview got the old static preview back (status %d): the app never starts", code)
	}
	if code != http.StatusAccepted || snap["state"] != "starting" {
		t.Fatalf("Start live preview: status %d %v, want the app's dev server starting", code, snap)
	}
	if entry := s.devServers.get(sessionID, project); entry != nil && servesFiles(entry) {
		t.Fatal("the project's preview is still a static site")
	}
	client := &http.Client{Timeout: 2 * time.Second}
	if res, err := client.Get(staticURL); err == nil {
		res.Body.Close()
		t.Errorf("the old static preview %s still answers", staticURL)
	}
}

// servesFiles reports whether e is SpinUI serving the project's files,
// rather than a server the project runs.
func servesFiles(e *devServerEntry) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.httpServer != nil
}
