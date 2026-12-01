package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/paths"
)

func TestHandleImageServeSandboxesSVGAgainstSameOriginXSS(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID := "sess-img"
	uploadsDir, err := paths.UploadsDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`
	if err := os.WriteFile(filepath.Join(uploadsDir, "evil.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}

	s := New("0")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/image/serve?session="+sessionID+"&filename=evil.svg", nil)
	s.handleImageServe(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "sandbox") {
		t.Fatalf("expected strict sandboxed CSP on served images, got %q", csp)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options: nosniff, got %q", rec.Header().Get("X-Content-Type-Options"))
	}
}
