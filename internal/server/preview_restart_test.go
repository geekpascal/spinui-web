package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinui/internal/paths"
)

// appServer is a tiny app whose answer is in its own code, as a Flask app's
// is in app.py: a running server keeps the answer it started with.
func appServer(answer string) string {
	return `require("http").createServer((req, res) => res.end(` + "`" + answer + "`" + `)).listen(process.env.PORT, "127.0.0.1");` + "\n"
}

// The agent restarts the preview server itself (restart_preview) after a
// change the running server doesn't pick up, instead of asking the user to:
// the server answers with the new code. When the new code doesn't start,
// the tool says why, with the end of the server's log.
func TestAgentRestartsThePreviewServer(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("needs npm")
	}
	sessionID, project := newPreviewProject(t, map[string]string{
		"package.json":       `{"name": "restarts", "scripts": {"dev": "node server.js"}}`,
		"server.js":          appServer("the first answer"),
		"node_modules/.keep": "",
	})
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)
	s := New("0")
	t.Cleanup(s.devServers.stopAll)

	// The Preview starts the app.
	rec := httptest.NewRecorder()
	s.handleDevServerStart(rec, httptest.NewRequest(http.MethodPost, "/api/project/dev?session="+sessionID+"&project="+project, nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("starting the preview: status %d %s", rec.Code, rec.Body)
	}
	url := waitForPreviewURL(t, s, sessionID, project)
	if got := fetchBody(t, url); got != "the first answer" {
		t.Fatalf("the app answered %q, want the first answer", got)
	}

	// The agent changes the server's code: the running server doesn't see it.
	writeProjectFile(t, root, "server.js", appServer("the second answer"))
	if got := fetchBody(t, url); got != "the first answer" {
		t.Fatalf("before the restart the app answered %q; this test needs a server that keeps its code", got)
	}

	// The agent's tool restarts it.
	r, err := s.getRegistry(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	r.SetActiveProject(project)
	offered := false
	for _, def := range r.Definitions() {
		if fn, _ := def["function"].(map[string]any); fn["name"] == "restart_preview" {
			offered = true
		}
	}
	if !offered {
		t.Fatal("the IDE's agent isn't offered restart_preview")
	}
	tool, ok := r.Get("restart_preview")
	if !ok {
		t.Fatal("no restart_preview tool")
	}
	res := tool.Execute(map[string]any{})
	if res.Error != "" || !strings.Contains(res.Output, "Restarted the preview server for "+project) {
		t.Fatalf("restart_preview: output %q, error %q", res.Output, res.Error)
	}
	url = waitForPreviewURL(t, s, sessionID, project)
	if got := fetchBody(t, url); got != "the second answer" {
		t.Fatalf("after the restart the app answered %q, want the second answer", got)
	}
	if !strings.Contains(res.Output, url) {
		t.Errorf("restart_preview said %q; want the new address %s in it", res.Output, url)
	}

	// New code that doesn't start: the tool says so, with the server's
	// last lines.
	writeProjectFile(t, root, "server.js", "console.error('cannot start: PORT is taken'); process.exit(1);\n")
	res = tool.Execute(map[string]any{})
	if res.Error == "" || !strings.Contains(res.Error, "didn't start again") || !strings.Contains(res.Error, "cannot start: PORT is taken") {
		t.Fatalf("restart_preview on code that exits: output %q, error %q; want why, with the log", res.Output, res.Error)
	}
}

// A static site has no server to restart: SpinUI serves its files as they
// are, so restart_preview says so and leaves the preview as it is.
func TestRestartPreviewOnAStaticSite(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": "<h1>Static</h1>"})
	s := New("0")
	t.Cleanup(s.devServers.stopAll)
	r, err := s.getRegistry(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	r.SetActiveProject(project)
	tool, _ := r.Get("restart_preview")
	res := tool.Execute(map[string]any{})
	if res.Error != "" || !strings.Contains(res.Output, "static site") {
		t.Fatalf("restart_preview on a static site: output %q, error %q", res.Output, res.Error)
	}
}

// waitForPreviewURL waits until the project's preview server is ready and
// returns its address.
func waitForPreviewURL(t *testing.T, s *Server, sessionID, project string) string {
	t.Helper()
	var snap map[string]any
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		entry := s.devServers.get(sessionID, project)
		if entry == nil {
			continue
		}
		snap = entry.snapshot()
		if snap["state"] == "ready" {
			if url, _ := snap["url"].(string); url != "" {
				return url
			}
		}
		if snap["state"] == "failed" {
			t.Fatalf("the preview server failed: %v", snap)
		}
	}
	t.Fatalf("the preview server wasn't ready in 30s: %v", snap)
	return ""
}

func fetchBody(t *testing.T, url string) string {
	t.Helper()
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return string(body)
}
