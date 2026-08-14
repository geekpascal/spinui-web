package server

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/paths"
)

// newPreviewProject creates a static project and returns its session/project.
func newPreviewProject(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID, project := "sess", "ch-fs-kanban"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)
	for rel, body := range files {
		writeProjectFile(t, root, rel, body)
	}
	return sessionID, project
}

const kanbanIndex = `<html><head><title>Team Board</title></head><body>
<form><input name="title"><button>Add card</button></form>
<a href="about.html">About</a>
</body></html>`

// A previewed app that submits a GET form must get its page back, never a JSON
// document. This is the "Pretty print" regression: the browser replaces the
// whole query string on submit, so any preview identity carried in the query
// is lost.
func TestPreviewFormSubmitServesDocument(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/preview/"+sessionID+"/"+project+"/?title=hello&description=world", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	s.handlePreviewNamespace(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type = %q, want text/html", ct)
	}
	if !strings.Contains(rec.Body.String(), "Team Board") {
		t.Fatalf("body did not contain the app: %s", rec.Body.String())
	}
}

// The preview must never answer a page load with JSON, whatever went wrong.
func TestPreviewErrorsAreHTMLNotJSON(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	cases := []struct {
		name string
		path string
	}{
		{"missing project", "/preview/" + sessionID + "/no-such-project/"},
		{"malformed link", "/preview/only-session"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("GET", tc.path, nil)
			req.Header.Set("Sec-Fetch-Dest", "document")
			s.handlePreviewNamespace(rec, req)

			if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "json") {
				t.Fatalf("content-type = %q, must not be JSON", ct)
			}
			if body := rec.Body.String(); strings.HasPrefix(strings.TrimSpace(body), "{") {
				t.Fatalf("body is raw JSON: %s", body)
			}
		})
	}
	_ = project
}

// Error pages must not leak absolute filesystem paths to the candidate.
func TestPreviewErrorDoesNotLeakFilesystemPaths(t *testing.T) {
	sessionID, _ := newPreviewProject(t, map[string]string{"README.md": "# hi"})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/preview/"+sessionID+"/ghost-project/", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	s.handlePreviewNamespace(rec, req)

	body := rec.Body.String()
	for _, leak := range []string{"AppData", "C:\\", "/tmp/", "GetFileAttributesEx"} {
		if strings.Contains(body, leak) {
			t.Fatalf("error page leaked %q: %s", leak, body)
		}
	}
}

// Client-side routers request paths that are not files. A real SPA host answers
// with the entry document; so must the preview.
func TestPreviewSPARouteFallsBackToIndex(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/preview/"+sessionID+"/"+project+"/board/3", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	s.handlePreviewNamespace(rec, req)

	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Team Board") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// A missing subresource stays a plain 404 so the app's own error handling and
// the network panel behave normally.
func TestPreviewMissingAssetIs404NotDocument(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/preview/"+sessionID+"/"+project+"/missing.css", nil)
	req.Header.Set("Sec-Fetch-Dest", "style")
	s.handlePreviewNamespace(rec, req)

	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<html") {
		t.Fatal("a missing stylesheet must not return an HTML page")
	}
}

// The injected <base> is what makes relative URLs resolve at any depth, and it
// must override a <base> the project shipped.
func TestPreviewInjectsBaseAndStripsExisting(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"index.html": `<html><head><base href="/"><link rel="stylesheet" href="styles/app.css"></head><body>hi</body></html>`,
	})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/preview/"+sessionID+"/"+project+"/", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	s.handlePreviewNamespace(rec, req)

	body := rec.Body.String()
	want := `<base href="/preview/` + sessionID + "/" + project + `/">`
	if !strings.Contains(body, want) {
		t.Fatalf("missing injected base %q in %s", want, body)
	}
	if strings.Contains(body, `<base href="/">`) {
		t.Fatalf("project's own base tag was not stripped: %s", body)
	}
	if strings.Count(body, "<base") != 1 {
		t.Fatalf("expected exactly one base tag: %s", body)
	}
}

func TestInjectPreviewBasePlacement(t *testing.T) {
	base := "/preview/s/p/"
	cases := []struct{ name, in string }{
		{"with head", `<html><head><title>x</title></head><body></body></html>`},
		{"no head", `<html><body>hi</body></html>`},
		{"fragment", `<div>hi</div>`},
		{"header not head", `<html><body><header>hi</header></body></html>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := injectPreviewBase(tc.in, base)
			if !strings.Contains(out, `<base href="`+base+`">`) {
				t.Fatalf("no base injected: %s", out)
			}
			if strings.Contains(tc.in, "<header>") && !strings.Contains(out, "<header>hi</header>") {
				t.Fatalf("header content mangled: %s", out)
			}
		})
	}
}

// Absolute-path URLs ignore <base>, and an app can build them at runtime. The
// Referer identifies the owning preview so they still resolve.
func TestPreviewRefererResolvesAbsoluteAsset(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{
		"index.html":     kanbanIndex,
		"styles/app.css": "body{color:red}",
	})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://localhost:8080/styles/app.css", nil)
	req.Header.Set("Referer", "http://localhost:8080/preview/"+sessionID+"/"+project+"/")
	req.Header.Set("Sec-Fetch-Dest", "style")

	if !s.servePreviewRefererAsset(rec, req) {
		t.Fatal("absolute asset was not routed back into the preview")
	}
	if rec.Body.String() != "body{color:red}" {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Fatalf("content-type = %q", ct)
	}
}

// Studio's own requests must not be captured by the referer fallback.
func TestPreviewRefererIgnoresStudioRequests(t *testing.T) {
	newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://localhost:8080/css/agent.css", nil)
	req.Header.Set("Referer", "http://localhost:8080/")
	if s.servePreviewRefererAsset(rec, req) {
		t.Fatal("Studio asset was hijacked by the preview referer fallback")
	}

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("GET", "http://localhost:8080/css/agent.css", nil)
	req2.Header.Set("Referer", "http://evil.example/preview/sess/proj/")
	if s.servePreviewRefererAsset(rec2, req2) {
		t.Fatal("cross-origin referer must not select a preview")
	}
}

// The path is the only source of project identity, so traversal must not escape.
func TestPreviewPathTraversalContained(t *testing.T) {
	_, _, rel, ok := parsePreviewPath("/preview/sess/proj/../../../secrets.txt")
	if !ok {
		t.Fatal("expected parse to succeed")
	}
	if strings.Contains(rel, "..") {
		t.Fatalf("rel escaped the project: %q", rel)
	}
}

func TestParsePreviewPath(t *testing.T) {
	cases := []struct {
		in                      string
		wantSess, wantProj, rel string
		ok                      bool
	}{
		{"/preview/s/p/", "s", "p", "", true},
		{"/preview/s/p", "s", "p", "", true},
		{"/preview/s/p/index.html", "s", "p", "index.html", true},
		{"/preview/s/p/a/b.css", "s", "p", "a/b.css", true},
		{"/preview/s/p/docs/", "s", "p", "docs/", true},
		{"/preview/s%20x/p/", "s x", "p", "", true},
		{"/preview/s", "", "", "", false},
		{"/api/project/preview", "", "", "", false},
	}
	for _, tc := range cases {
		sess, proj, rel, ok := parsePreviewPath(tc.in)
		if ok != tc.ok || sess != tc.wantSess || proj != tc.wantProj || rel != tc.rel {
			t.Errorf("parsePreviewPath(%q) = (%q,%q,%q,%v), want (%q,%q,%q,%v)",
				tc.in, sess, proj, rel, ok, tc.wantSess, tc.wantProj, tc.rel, tc.ok)
		}
	}
}

// The Preview tab still needs its JSON plan; only page loads changed.
func TestLegacyPreviewEndpointStillProbesJSON(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/project/preview?session="+sessionID+"&project="+project+"&path=index.html", nil)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	s.handleProjectPreview(rec, req)

	if rec.Code != 409 {
		t.Fatalf("probe status = %d, want 409 (static apps now use a live origin)", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"canDevPreview":true`) {
		t.Fatalf("probe body = %s", rec.Body.String())
	}
}

// Existing links and "open in new tab" land in the path-scoped origin.
func TestLegacyPreviewEndpointRedirectsDocuments(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/project/preview?session="+sessionID+"&project="+project+"&path=index.html", nil)
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	s.handleProjectPreview(rec, req)

	if rec.Code != 302 {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/preview/"+sessionID+"/"+project+"/" {
		t.Fatalf("Location = %q", loc)
	}
}

// A GET form submit against the legacy route loses every query parameter. It
// must still resolve, via the Referer, instead of returning JSON.
func TestLegacyPreviewFormSubmitRecoversViaReferer(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://localhost:8080/api/project/preview?title=hello", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Referer", "http://localhost:8080/preview/"+sessionID+"/"+project+"/")
	s.handleProjectPreview(rec, req)

	if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "json") {
		t.Fatalf("form submit answered with JSON (content-type %q)", ct)
	}
	if rec.Code != 302 {
		t.Fatalf("status = %d, want redirect into the preview origin", rec.Code)
	}
}

// Logout from a static preview is a same-origin fetch against Studio. Without
// a matching file, the /api/ catch-all used to return JSON 404 and the app
// stayed signed in. Acknowledge the call so client-side sign-out can finish.
func TestPreviewRefererLogoutAcknowledged(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}
	referer := "http://localhost:8080/preview/" + sessionID + "/" + project + "/"

	cases := []struct {
		method, path string
	}{
		{"POST", "/api/logout"},
		{"POST", "/api/auth/signout"},
		{"DELETE", "/logout"},
		{"GET", "/api/auth/sign-out"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, "http://localhost:8080"+tc.path, nil)
			req.Header.Set("Referer", referer)
			req.Header.Set("Sec-Fetch-Dest", "empty")
			req.Header.Set("Accept", "application/json")
			if !s.servePreviewRefererAsset(rec, req) {
				t.Fatal("preview logout was not captured")
			}
			if rec.Code != 200 {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), `"ok":true`) {
				t.Fatalf("body = %q", rec.Body.String())
			}
		})
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "http://localhost:8080/api/logout", nil)
	req.Header.Set("Sec-Fetch-Dest", "empty")
	if s.servePreviewRefererAsset(rec, req) {
		t.Fatal("logout without a preview Referer must not be captured")
	}
}

// A full-page GET to /logout is a document navigation, not a fetch. Serve the
// app so the iframe shows the login route instead of a JSON stub.
func TestPreviewLogoutDocumentStaysHTML(t *testing.T) {
	sessionID, project := newPreviewProject(t, map[string]string{"index.html": kanbanIndex})
	s := &Server{}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://localhost:8080/logout", nil)
	req.Header.Set("Referer", "http://localhost:8080/preview/"+sessionID+"/"+project+"/")
	req.Header.Set("Sec-Fetch-Dest", "document")

	if !s.servePreviewRefererAsset(rec, req) {
		t.Fatal("document /logout was not routed into the preview")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type = %q, want text/html", ct)
	}
	if !strings.Contains(rec.Body.String(), "Team Board") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestPreviewContentTypeNeverForcesDownload(t *testing.T) {
	for _, rel := range []string{"app.mjs", "site.webmanifest", "app.js.map", "data.json", "notes.txt", "font.woff2", "sw.js"} {
		if got := previewContentType(rel); got == "application/octet-stream" {
			t.Errorf("previewContentType(%q) = octet-stream, would trigger a download", rel)
		}
	}
}
