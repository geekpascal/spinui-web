package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const bridgeMarker = "data-spinui-preview-bridge"

// A page the preview frame loads gets the bridge, addressed to SpinUI's
// origin, as the first thing in its <head>. A page loaded any other way, a
// stylesheet, and a frame with no SpinUI origin to report to don't.
func TestStaticOriginAddsBridgeOnlyForSpinUIFrame(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"index.html":     "<!doctype html>\n" + kanbanIndex,
		"styles/app.css": "body{color:red}",
	})
	s := &Server{}
	get := func(path, dest, studio string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "http://127.0.0.1:9"+path, nil)
		req.Header.Set("Sec-Fetch-Dest", dest)
		s.serveStaticOrigin(rec, previewBridgeRequest(req, studio), sessionID, project, "")
		if rec.Code != 200 {
			t.Fatalf("GET %s: status %d", path, rec.Code)
		}
		return rec.Body.String()
	}

	body := get("/", "iframe", "http://localhost:8080")
	if !strings.HasPrefix(body, "<!doctype html>\n<html><head><script "+bridgeMarker+">") {
		t.Fatalf("the bridge isn't the first thing in <head>:\n%.200s", body)
	}
	if !strings.Contains(body, `const studio = "http://localhost:8080";`) {
		t.Fatalf("the bridge doesn't post to SpinUI's origin:\n%s", body)
	}
	if !strings.Contains(body, "Team Board") {
		t.Fatalf("the page itself is missing:\n%s", body)
	}
	// The SPA fallback serves the entry page for an unknown route.
	if got := get("/board", "iframe", "http://localhost:8080"); !strings.Contains(got, bridgeMarker) {
		t.Fatalf("a route served by the SPA fallback has no bridge:\n%.200s", got)
	}

	for _, c := range []struct{ name, path, dest, studio string }{
		{"a page opened in a tab", "/", "document", "http://localhost:8080"},
		{"a frame with no SpinUI origin", "/", "iframe", ""},
		{"a stylesheet", "/styles/app.css", "iframe", "http://localhost:8080"},
	} {
		if got := get(c.path, c.dest, c.studio); strings.Contains(got, bridgeMarker) {
			t.Errorf("%s got the bridge:\n%.200s", c.name, got)
		}
	}
}

func TestInjectPreviewBridgePlacement(t *testing.T) {
	for _, c := range []struct{ name, doc, before string }{
		{"head", "<!DOCTYPE html><html lang=en><head><title>x</title></head><body><header>h</header></body></html>", `<head><script `},
		{"html without head", "<!DOCTYPE html><html><body>x</body></html>", `<html><script `},
		{"doctype only", "<!DOCTYPE html><p>x</p>", `<!DOCTYPE html><script `},
		{"fragment", "<p>x</p>", `<script `},
		{"a header but no head", "<header>h</header><p>x</p>", `<script `},
	} {
		got := injectPreviewBridge(c.doc, "http://localhost:8080")
		if !strings.Contains(got, c.before+bridgeMarker) {
			t.Errorf("%s: the bridge isn't after %q:\n%.120s", c.name, c.before, got)
		}
		if strings.Count(got, bridgeMarker) != 1 {
			t.Errorf("%s: %d bridges", c.name, strings.Count(got, bridgeMarker))
		}
	}
	// The origin is written as a JS string that can't end the script.
	got := injectPreviewBridge("<p>x</p>", `http://x"</script><script>alert(1)//`)
	if strings.Count(got, "</script>") != 1 {
		t.Errorf("the origin ended the bridge's script early:\n%s", got)
	}
}

// Started from SpinUI, a static preview origin's pages report to the SpinUI
// origin that started it, and to the one that last reused it.
func TestStaticOriginBridgeReportsToTheSpinUIThatStartedIt(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{devServers: newDevServerBroker()}
	t.Cleanup(func() { s.devServers.stop(sessionID, project) })

	start := func(origin string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/project/dev?session="+sessionID+"&project="+project, nil)
		req.Header.Set("Origin", origin)
		s.handleDevServerStart(rec, req)
		var snap struct{ URL string }
		_ = json.Unmarshal(rec.Body.Bytes(), &snap)
		if snap.URL == "" {
			t.Fatalf("no preview URL: status %d body %s", rec.Code, rec.Body.String())
		}
		return snap.URL
	}
	frame := func(url string) string {
		t.Helper()
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("Sec-Fetch-Dest", "iframe")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return string(body)
	}

	url := start("http://localhost:8080")
	if body := frame(url); !strings.Contains(body, `const studio = "http://localhost:8080";`) {
		t.Fatalf("the page doesn't report to the SpinUI that started the preview:\n%.300s", body)
	}
	if again := start("http://127.0.0.1:8080"); again != url {
		t.Fatalf("the preview wasn't reused: %s, then %s", url, again)
	}
	if body := frame(url); !strings.Contains(body, `const studio = "http://127.0.0.1:8080";`) {
		t.Fatalf("the page doesn't report to the SpinUI that reused the preview:\n%.300s", body)
	}
}
