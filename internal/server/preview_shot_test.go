package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"spinui/internal/browser"
)

func postElementShot(t *testing.T, s *Server, body map[string]any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	s.handlePreviewElementShot(rec, httptest.NewRequest(http.MethodPost, "/api/preview/element-shot", bytes.NewReader(raw)))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// startShotPreview opens a static preview of a two-page project.
func startShotPreview(t *testing.T) (*Server, string, string) {
	t.Helper()
	sessionID, project := newPreviewProject(t, map[string]string{
		"index.html": `<!doctype html><html><body style="margin:0;background:#fff">
<h1 id="title" style="width:300px;height:80px;margin:20px;background:rgb(22,163,74)">Leaf</h1></body></html>`,
		"about.html": `<!doctype html><html><body style="margin:0;background:#fff">
<p id="about" style="width:160px;height:40px;margin:20px;background:rgb(220,38,38)">About</p></body></html>`,
	})
	s := &Server{devServers: newDevServerBroker()}
	t.Cleanup(func() { s.devServers.stop(sessionID, project) })
	rec := httptest.NewRecorder()
	s.handleDevServerStart(rec, httptest.NewRequest(http.MethodPost, "/api/project/dev?session="+sessionID+"&project="+project, nil))
	if rec.Code != http.StatusAccepted && rec.Code != http.StatusOK {
		t.Fatalf("starting the preview: %d %s", rec.Code, rec.Body.String())
	}
	if s.devServers.get(sessionID, project).staticOriginBase() == "" {
		t.Fatal("the static preview isn't ready")
	}
	return s, sessionID, project
}

// What a shot may ask for is checked before any browser starts.
func TestPreviewElementShotRefusesBadRequests(t *testing.T) {
	s, sessionID, project := startShotPreview(t)
	ok := func() map[string]any {
		return map[string]any{"sessionId": sessionID, "project": project, "route": "/", "selector": "#title", "width": 800, "height": 600}
	}

	rec := httptest.NewRecorder()
	s.handlePreviewElementShot(rec, httptest.NewRequest(http.MethodGet, "/api/preview/element-shot", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET answered %d, want 405", rec.Code)
	}

	for name, c := range map[string]struct {
		change func(map[string]any)
		want   int
	}{
		"no project":          {func(b map[string]any) { b["project"] = "" }, http.StatusBadRequest},
		"no selector":         {func(b map[string]any) { b["selector"] = "  " }, http.StatusBadRequest},
		"a long selector":     {func(b map[string]any) { b["selector"] = strings.Repeat("a", maxShotSelector+1) }, http.StatusBadRequest},
		"a tiny frame":        {func(b map[string]any) { b["width"] = 10 }, http.StatusBadRequest},
		"a huge frame":        {func(b map[string]any) { b["height"] = maxShotHeight + 1 }, http.StatusBadRequest},
		"another host":        {func(b map[string]any) { b["route"] = "http://example.com/" }, http.StatusBadRequest},
		"a scheme-less host":  {func(b map[string]any) { b["route"] = "//example.com/x" }, http.StatusBadRequest},
		"a relative route":    {func(b map[string]any) { b["route"] = "about.html" }, http.StatusBadRequest},
		"another session":     {func(b map[string]any) { b["sessionId"] = "someone-else" }, http.StatusConflict},
		"a project not shown": {func(b map[string]any) { b["project"] = "other-project" }, http.StatusConflict},
		"another scheme":      {func(b map[string]any) { b["colorScheme"] = "sepia" }, http.StatusBadRequest},
		"too many items": {func(b map[string]any) {
			items := map[string]string{}
			for i := 0; i <= maxShotStorageItems; i++ {
				items[fmt.Sprint(i)] = "x"
			}
			b["localStorage"] = items
		}, http.StatusBadRequest},
		"too much stored": {func(b map[string]any) {
			b["sessionStorage"] = map[string]string{"big": strings.Repeat("x", maxShotStorageBytes)}
		}, http.StatusBadRequest},
		"a body too big": {func(b map[string]any) { b["selector"] = strings.Repeat("a", maxShotRequestBytes) }, http.StatusBadRequest},
	} {
		body := ok()
		c.change(body)
		if code, out := postElementShot(t, s, body); code != c.want {
			t.Errorf("%s: answered %d %v, want %d", name, code, out, c.want)
		}
	}
}

// A shot is the element on the route asked for, from the project's own
// preview, at twice the frame's scale.
func TestPreviewElementShot(t *testing.T) {
	if testing.Short() || browser.Find() == "" {
		t.Skip("needs Chrome or Chromium")
	}
	s, sessionID, project := startShotPreview(t)

	for _, c := range []struct {
		route, selector string
		w, h            int
	}{
		{"/", "#title", (300 + 16) * 2, (80 + 16) * 2},
		{"/about.html?from=nav", "#about", (160 + 16) * 2, (40 + 16) * 2},
	} {
		code, out := postElementShot(t, s, map[string]any{
			"sessionId": sessionID, "project": project, "route": c.route, "selector": c.selector, "width": 800, "height": 600,
		})
		if code != http.StatusOK {
			t.Fatalf("%s %s answered %d %v", c.route, c.selector, code, out)
		}
		dataURL, _ := out["dataUrl"].(string)
		if out["mimeType"] != "image/png" || !strings.HasPrefix(dataURL, "data:image/png;base64,") {
			t.Fatalf("%s %s: got %v, want a PNG data URL", c.route, c.selector, out["mimeType"])
		}
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, "data:image/png;base64,"))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if size := img.Bounds().Size(); size.X != c.w || size.Y != c.h {
			t.Errorf("%s %s is %dx%d, want %dx%d", c.route, c.selector, size.X, size.Y, c.w, c.h)
		}
	}

	// The most of the page's storage that may come with a pick is taken.
	full := func() map[string]string {
		items := map[string]string{}
		for i := 0; i < maxShotStorageItems; i++ {
			items[fmt.Sprintf("k%03d", i)] = strings.Repeat("v", maxShotStorageBytes/maxShotStorageItems-4)
		}
		return items
	}
	code, out := postElementShot(t, s, map[string]any{
		"sessionId": sessionID, "project": project, "route": "/", "selector": "#title", "width": 800, "height": 600,
		"colorScheme": "dark", "localStorage": full(), "sessionStorage": full(),
	})
	if code != http.StatusOK {
		t.Errorf("a pick with all the storage it may have answered %d %v, want 200", code, out)
	}

	// #about is on the other page, so it isn't on this one.
	code, out = postElementShot(t, s, map[string]any{
		"sessionId": sessionID, "project": project, "route": "/", "selector": "#about", "width": 800, "height": 600,
	})
	if code != http.StatusUnprocessableEntity || out["missing"] != true || !strings.Contains(out["error"].(string), "nothing on the page matches #about") {
		t.Errorf("a missing element answered %d %v, want 422 saying nothing matches", code, out)
	}
}
