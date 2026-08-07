package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRewritePreviewAssetsAbsoluteVitePaths(t *testing.T) {
	t.Parallel()

	html := `<!DOCTYPE html><html><head><link rel="stylesheet" href="/assets/index.css"></head>` +
		`<body><script type="module" src="/assets/index.js"></script></body></html>`

	got := rewritePreviewAssets(html, "sess-1", "react-router-demo", "dist")
	for _, want := range []string{
		"path=dist%2Fassets%2Findex.css",
		"path=dist%2Fassets%2Findex.js",
	} {
		if !contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRewritePreviewAssetsNextJSPaths(t *testing.T) {
	t.Parallel()

	html := `<!DOCTYPE html><html><head>` +
		`<link rel="stylesheet" href="/_next/static/css/app.css">` +
		`</head><body><script src="/_next/static/chunks/main.js"></script></body></html>`

	got := rewritePreviewAssets(html, "sess-1", "my-next-app", "out")
	for _, want := range []string{
		"path=out%2F_next%2Fstatic%2Fcss%2Fapp.css",
		"path=out%2F_next%2Fstatic%2Fchunks%2Fmain.js",
	} {
		if !contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRewriteCSSAssetURLsNextJSFonts(t *testing.T) {
	t.Parallel()

	css := `@font-face { font-family: "Inter"; src: url(/_next/static/media/inter.woff2) format("woff2"); }`
	got := rewriteCSSAssetURLs(css, "sess-1", "my-next-app", "out/_next/static/css/app.css")
	want := "path=out%2F_next%2Fstatic%2Fmedia%2Finter.woff2"
	if !contains(got, want) {
		t.Fatalf("missing %q in:\n%s", want, got)
	}
}

func TestRewritePreviewAssetsKeepsQueryAndFragment(t *testing.T) {
	t.Parallel()

	html := `<!DOCTYPE html><html><body><script src="/_next/static/chunks/main.js?v=123#frag"></script></body></html>`
	got := rewritePreviewAssets(html, "sess-1", "my-next-app", "out")
	want := "path=out%2F_next%2Fstatic%2Fchunks%2Fmain.js?v=123#frag"
	if !contains(got, want) {
		t.Fatalf("missing %q in:\n%s", want, got)
	}
}

func TestRewriteCSSAssetURLsKeepsQueryAndFragment(t *testing.T) {
	t.Parallel()

	css := `body { background-image: url(/assets/bg.png?v=2#x); }`
	got := rewriteCSSAssetURLs(css, "sess-1", "vite-app", "dist/assets/main.css")
	want := "path=dist%2Fassets%2Fbg.png?v=2#x"
	if !contains(got, want) {
		t.Fatalf("missing %q in:\n%s", want, got)
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestResolvePreviewEntryFallback(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", tmp)

	sessionID := "test-session"
	project := "test-project"

	// Create directories and files
	projectDir := filepath.Join(tmp, sessionID, project)
	if err := os.MkdirAll(filepath.Join(projectDir, "sub/folder"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projectDir, "views"), 0755); err != nil {
		t.Fatal(err)
	}

	// Write deep files first
	if err := os.WriteFile(filepath.Join(projectDir, "sub/folder/other.html"), []byte("other"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "views/login.html"), []byte("login"), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Without root-level HTML, should find shallowest nested HTML. "views/login.html" (depth 1) is preferred over "sub/folder/other.html" (depth 2)
	got, err := resolvePreviewEntry(sessionID, project, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "views/login.html" {
		t.Errorf("expected fallback to views/login.html, got %q", got)
	}

	// 2. Add a root-level HTML file. It should now prefer the root HTML because it has the shallowest path.
	if err := os.WriteFile(filepath.Join(projectDir, "dashboard.html"), []byte("dashboard"), 0644); err != nil {
		t.Fatal(err)
	}

	got, err = resolvePreviewEntry(sessionID, project, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "dashboard.html" {
		t.Errorf("expected fallback to dashboard.html, got %q", got)
	}

	// 3. Requesting a specific file explicitly should work.
	got, err = resolvePreviewEntry(sessionID, project, "sub/folder/other.html")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "sub/folder/other.html" {
		t.Errorf("expected sub/folder/other.html, got %q", got)
	}
}
