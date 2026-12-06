package server

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/paths"
)

// An app that runs its own server gets the Plan tab's look, an icon, what
// SpinUI runs, and a Start live preview button that asks the IDE to start
// it. The page used to say "Node server script detected — starting live
// preview" and point to a button in the Preview tab that wasn't on screen.
func TestLiveServerNoticeOffersStartLivePreview(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"package.json": `{"scripts":{"dev":"node server.js"}}`,
		"server.js":    `require("http").createServer((q, r) => r.end("hi")).listen(3000)`,
	})
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sessionDir, project, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/preview/"+sessionID+"/"+project+"/", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	(&Server{}).handlePreviewNamespace(rec, req)

	body := rec.Body.String()
	for _, want := range []string{
		"<h1>This app needs a live server</h1>",
		"It runs with <code>npm run dev</code>, so SpinUI starts that server to show it.",
		`<button class="button" id="start" type="button">Start live preview</button>`,
		`type: "start-live-preview"`,
		`<div class="empty-icon"><svg`,
		"--bg:#1b1b1f", // the plan page's dark background
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the page lacks %q:\n%s", want, body)
		}
	}
	for _, gone := range []string{"starting live preview", "in the Preview tab to run"} {
		if strings.Contains(body, gone) {
			t.Errorf("the page still says %q", gone)
		}
	}
}

// The other notices share the look and an icon of their own, with no button.
func TestPreviewNoticesHaveAnIconAndNoButton(t *testing.T) {
	sessionID, _ := newPreviewProject(t, map[string]string{"README.md": "# hi"})
	for _, tc := range []struct{ path, title, icon string }{
		{"/preview/" + sessionID + "/ghost-project/", "", ""},
		{"/preview/only-session", "Preview unavailable", previewIcons["unavailable"]},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Header.Set("Sec-Fetch-Dest", "document")
		(&Server{}).handlePreviewNamespace(rec, req)
		body := rec.Body.String()
		if !strings.Contains(body, `<div class="empty-icon"><svg`) || !strings.Contains(body, "--bg:#1b1b1f") {
			t.Errorf("%s: the page isn't a notice:\n%s", tc.path, body)
		}
		if tc.title != "" && !strings.Contains(body, "<h1>"+tc.title+"</h1>") {
			t.Errorf("%s: the title isn't %q:\n%s", tc.path, tc.title, body)
		}
		if tc.icon != "" && !strings.Contains(body, tc.icon) {
			t.Errorf("%s: the page lacks its icon", tc.path)
		}
		if strings.Contains(body, "Start live preview") {
			t.Errorf("%s: a page for an app SpinUI can't run offers Start live preview", tc.path)
		}
	}
}
