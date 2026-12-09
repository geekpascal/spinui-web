package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// crashingDevServer stands in for a dev server that stops on start with a
// config error, printing what Vite printed for an old SvelteKit config:
// colours, the reason, then a stack frame.
const crashingDevServer = `const red = "\x1b[31m", reset = "\x1b[39m";
console.log("  > starting");
console.error(red + "error when starting dev server:");
console.error("  Plugin: vite-plugin-sveltekit-resolve-root");
console.error("  SvelteKit error: config_file_unsupported");
console.error("  ` + "`svelte.config.js`" + ` is no longer used. Please pass configuration via the ` + "`sveltekit(...)`" + ` plugin in your Vite config.");
console.error("      at BasicMinimalPluginContext.handler (file:///app/node_modules/@sveltejs/kit/src/exports/vite/index.js:280:9)" + reset);
process.exit(1);
`

// A dev server that stopped on start, as Vite does on a config error, sat
// at "starting" for 90 seconds and was then dropped with its output: the
// Preview and the agent never saw why. It's now failed as soon as it stops,
// with the error it printed and its log kept, and starting the preview again
// retries it.
func TestDevServerThatStopsOnStartSaysWhy(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("needs npm")
	}
	sessionID, project := newPreviewProject(t, map[string]string{
		"package.json":       `{"name": "crashes", "scripts": {"dev": "node crash.js"}}`,
		"crash.js":           crashingDevServer,
		"node_modules/.keep": "",
	})
	s := New("0")
	t.Cleanup(s.devServers.stopAll)
	q := "?session=" + sessionID + "&project=" + project
	call := func(method, path string, h func(http.ResponseWriter, *http.Request)) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(method, path+q, nil))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	if code, snap := call(http.MethodPost, "/api/project/dev", s.handleDevServerStart); code != http.StatusAccepted {
		t.Fatalf("starting the dev server: status %d %v", code, snap)
	}
	started := time.Now()
	var snap map[string]any
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		_, snap = call(http.MethodGet, "/api/project/dev", s.handleDevServerStatus)
		if snap["state"] != "starting" {
			break
		}
	}
	if snap["state"] != "failed" {
		t.Fatalf("%s after the dev server stopped, its state is %v, want failed: %v", time.Since(started).Round(time.Second), snap["state"], snap)
	}
	msg, _ := snap["error"].(string)
	for _, want := range []string{"stopped before it was ready", "error when starting dev server:", "`svelte.config.js` is no longer used"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the error doesn't say %q:\n%s", want, msg)
		}
	}
	for _, unwanted := range []string{"\x1b", "BasicMinimalPluginContext", "> starting"} {
		if strings.Contains(msg, unwanted) {
			t.Errorf("the error has %q in it:\n%s", unwanted, msg)
		}
	}

	// The whole output stays in its log, for the Output panel and the agent.
	_, logs := call(http.MethodGet, "/api/project/dev/logs", s.handleDevServerLogs)
	if raw, _ := json.Marshal(logs["lines"]); !strings.Contains(string(raw), "BasicMinimalPluginContext") {
		t.Errorf("the log doesn't keep the server's output: %s", raw)
	}

	// Start live preview tries it again, rather than giving back the failure.
	if code, again := call(http.MethodPost, "/api/project/dev", s.handleDevServerStart); code != http.StatusAccepted || again["state"] != "starting" {
		t.Errorf("starting it again: status %d %v, want it starting", code, again)
	}
}
