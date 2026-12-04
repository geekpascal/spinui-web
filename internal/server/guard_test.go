package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func guardedRecorder(t *testing.T, g *requestGuard, req *http.Request) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	reached := false
	h := g.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec, reached
}

func TestRequestGuard(t *testing.T) {
	t.Setenv("SPINUI_PUBLIC_URL", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("SPINUI_ALLOWED_HOSTS", "")
	t.Setenv("SPINUI_HOST", "")
	g := newRequestGuard("8080")

	cases := []struct {
		name    string
		method  string
		path    string
		host    string
		headers map[string]string
		want    bool
	}{
		{"own page POST", "POST", "/api/chat", "localhost:8080", map[string]string{"Origin": "http://localhost:8080"}, true},
		{"own page on 127.0.0.1", "POST", "/api/chat", "127.0.0.1:8080", map[string]string{"Origin": "http://127.0.0.1:8080"}, true},
		{"CLI (no browser headers)", "POST", "/api/launch", "127.0.0.1:8080", nil, true},
		{"typed URL", "GET", "/api/health", "localhost:8080", map[string]string{"Sec-Fetch-Site": "none"}, true},
		{"other website", "POST", "/api/terminal/close", "localhost:8080", map[string]string{"Origin": "https://evil.example"}, false},
		{"preview on another port", "POST", "/api/terminal/close", "localhost:8080", map[string]string{"Origin": "http://localhost:5173"}, false},
		{"other website's terminal socket", "GET", "/api/terminal/pty", "localhost:8080", map[string]string{"Origin": "https://evil.example", "Connection": "Upgrade", "Upgrade": "websocket"}, false},
		{"sandboxed document", "POST", "/api/chat", "localhost:8080", map[string]string{"Origin": "null"}, false},
		{"cross-site no-cors GET", "GET", "/api/project/file", "localhost:8080", map[string]string{"Sec-Fetch-Site": "cross-site"}, false},
		{"same-site no-cors GET", "GET", "/api/project/file", "localhost:8080", map[string]string{"Sec-Fetch-Site": "same-site"}, false},
		{"DNS rebinding", "GET", "/api/project/file", "evil.example:8080", nil, false},
		{"rebinding to index", "GET", "/", "evil.example", nil, false},
		{"static asset from other origin", "GET", "/app.js", "localhost:8080", map[string]string{"Origin": "https://evil.example"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
			req.Host = tc.host
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec, reached := guardedRecorder(t, g, req)
			if reached != tc.want {
				t.Fatalf("reached handler = %v, want %v (status %d)", reached, tc.want, rec.Code)
			}
			if !tc.want && rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
		})
	}
}

func TestRequestGuardCORSHeadersOnlyForOwnOrigin(t *testing.T) {
	g := newRequestGuard("8080")
	req := httptest.NewRequest("GET", "/app.js", nil)
	req.Host = "localhost:8080"
	req.Header.Set("Origin", "http://localhost:3000")
	rec, _ := guardedRecorder(t, g, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("foreign origin got ACAO %q", got)
	}
}

func TestRequestGuardConfiguredHostAndOrigin(t *testing.T) {
	t.Setenv("SPINUI_PUBLIC_URL", "https://spinui.example.com")
	g := newRequestGuard("8080")
	req := httptest.NewRequest("POST", "/api/chat", nil)
	req.Host = "spinui.example.com"
	req.Header.Set("Origin", "https://spinui.example.com")
	if _, reached := guardedRecorder(t, g, req); !reached {
		t.Fatal("configured public URL should be allowed")
	}
}

func TestListenHostDefaultsToLoopback(t *testing.T) {
	t.Setenv("SPINUI_HOST", "")
	if got := listenHost(); got != "127.0.0.1" {
		t.Fatalf("listenHost() = %q, want 127.0.0.1", got)
	}
}

func TestLaunchRegistryIsOneTime(t *testing.T) {
	l := newLaunchRegistry()
	id, err := l.add("/tmp/project")
	if err != nil {
		t.Fatal(err)
	}
	if path, ok := l.take(id); !ok || path != "/tmp/project" {
		t.Fatalf("take = %q, %v", path, ok)
	}
	if _, ok := l.take(id); ok {
		t.Fatal("a launch id must only work once")
	}
	if _, ok := l.take("not-an-id"); ok {
		t.Fatal("unknown id accepted")
	}
}

func TestSameOriginPreviewIsSandboxed(t *testing.T) {
	csp := previewDocumentCSP(false)
	if !strings.Contains(csp, "sandbox allow-scripts") {
		t.Fatalf("same-origin preview CSP lacks a sandbox: %s", csp)
	}
	if strings.Contains(csp, "allow-same-origin") {
		t.Fatal("sandbox must not grant allow-same-origin")
	}
	if strings.Contains(csp, "allow-popups-to-escape-sandbox") {
		t.Fatal("same-origin preview sandbox must not grant allow-popups-to-escape-sandbox")
	}
	if strings.Contains(previewDocumentCSP(true), "sandbox") {
		t.Fatal("previews on their own origin do not need the sandbox")
	}
}

func TestRawProjectFileIsSandboxedAndBlocksScripts(t *testing.T) {
	if !strings.Contains(rawProjectFileCSP, "sandbox") {
		t.Fatalf("rawProjectFileCSP lacks sandbox: %s", rawProjectFileCSP)
	}
	if strings.Contains(rawProjectFileCSP, "allow-scripts") || strings.Contains(rawProjectFileCSP, "allow-same-origin") {
		t.Fatalf("rawProjectFileCSP must not allow scripts or same-origin: %s", rawProjectFileCSP)
	}
}
