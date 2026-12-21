package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"
)

// slowListener prints its address, as Django does, and listens only 4
// seconds later, as Python's HTTPServer does after a slow look-up of the
// host's name.
const slowListener = `const port = process.env.PORT;
console.log("Starting development server at http://127.0.0.1:" + port + "/");
setTimeout(() => {
  require("http").createServer((req, res) => res.end("<h1>Up</h1>")).listen(port, "127.0.0.1");
}, 4000);
`

// A dev server whose log said it was up was shown after 2.5 seconds
// whether or not it answered, and a page framed before it listened stayed on
// an error. It's ready once it answers.
func TestDevServerIsReadyWhenItAnswersNotWhenItSaysSo(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("needs npm")
	}
	sessionID, project := newPreviewProject(t, map[string]string{
		"package.json":       `{"name": "slow", "scripts": {"dev": "node slow.js"}}`,
		"slow.js":            slowListener,
		"node_modules/.keep": "",
	})
	s := New("0")
	t.Cleanup(s.devServers.stopAll)
	q := "?session=" + sessionID + "&project=" + project
	call := func(method string, h func(http.ResponseWriter, *http.Request)) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(method, "/api/project/dev"+q, nil))
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	if code, snap := call(http.MethodPost, s.handleDevServerStart); code != http.StatusAccepted {
		t.Fatalf("starting the dev server: status %d %v", code, snap)
	}
	var snap map[string]any
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		_, snap = call(http.MethodGet, s.handleDevServerStatus)
		if snap["state"] != "starting" {
			break
		}
	}
	if snap["state"] != "ready" {
		t.Fatalf("its state is %v, want ready: %v", snap["state"], snap)
	}
	port, _ := snap["port"].(float64)
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", int(port)))
	if err != nil {
		t.Fatalf("it was ready before it answered: %v", err)
	}
	resp.Body.Close()
}
