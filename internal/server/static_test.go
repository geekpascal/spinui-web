package server

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func staticHandler(t *testing.T) http.Handler {
	t.Helper()
	static, err := fs.Sub(webFS, "web")
	if err != nil {
		t.Fatal(err)
	}
	return &notFoundStaticFS{fs: http.FS(static)}
}

// The IDE's files carry an ETag, so a reload gets 304 Not Modified instead
// of downloading every script and stylesheet again.
func TestStaticFilesRevalidateWithETag(t *testing.T) {
	h := staticHandler(t)
	for _, path := range []string{"/app.js", "/vendors/marked/marked.min.js", "/css/base.css"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		tag := rec.Header().Get("ETag")
		if rec.Code != http.StatusOK || tag == "" || rec.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s: code %d, ETag %q, Cache-Control %q", path, rec.Code, tag, rec.Header().Get("Cache-Control"))
		}

		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("If-None-Match", tag)
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
			t.Fatalf("%s with a matching ETag: code %d, %d bytes", path, rec.Code, rec.Body.Len())
		}
	}

	rec := httptest.NewRecorder()
	serveIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	tag := rec.Header().Get("ETag")
	if rec.Code != http.StatusOK || tag == "" || !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("index: code %d, ETag %q", rec.Code, tag)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", tag)
	rec = httptest.NewRecorder()
	serveIndex(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("index with a matching ETag: code %d", rec.Code)
	}
}

// The tab icon is there however Chrome asks for it. Its links change address
// with each version, so Chrome fetches the icon again after an update instead
// of keeping a missing or old one, and /favicon.ico (which browsers ask for
// by themselves) is the icon too, not a 404 page.
func TestIDETabIconIsFreshAndAtTheRoot(t *testing.T) {
	old := Version
	Version = "v9.9.9"
	t.Cleanup(func() { Version = old })

	rec := httptest.NewRecorder()
	serveIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	links := regexp.MustCompile(`href="(/images/favicon/[^"]*)"`).FindAllStringSubmatch(rec.Body.String(), -1)
	if len(links) < 6 {
		t.Fatalf("the IDE page has %d icon links, want the 6 in index.html", len(links))
	}
	h := staticHandler(t)
	for _, m := range links {
		if !strings.HasSuffix(m[1], "?v=v9.9.9") {
			t.Errorf("icon link %s doesn't carry the version", m[1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, m[1], nil))
		if rec.Code != http.StatusOK || strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s: code %d, %s", m[1], rec.Code, rec.Header().Get("Content-Type"))
		}
	}

	want, err := fs.ReadFile(webFS, "web/images/favicon/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), want) {
		t.Fatalf("/favicon.ico: code %d, %d bytes, want SpinUI's %d-byte icon", rec.Code, rec.Body.Len(), len(want))
	}
}

// The IDE works offline: nothing it loads by itself comes from another host.
func TestIDELoadsNothingFromOtherHosts(t *testing.T) {
	// src="https://…", href="https://…" on <link>/<script>, url(https://…),
	// @import, and absolute URLs assigned to script.src or a stylesheet.
	external := regexp.MustCompile(`(?i)(<script[^>]*\ssrc=|<link[^>]*\shref=|url\(\s*|@import\s+|\.src\s*=\s*)["'` + "`" + `]?https?://`)
	err := fs.WalkDir(webFS, "web", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path, "web/vendors/") {
			return err
		}
		switch filepath.Ext(path) {
		case ".html", ".js", ".css":
		default:
			return nil
		}
		data, err := fs.ReadFile(webFS, path)
		if err != nil {
			return err
		}
		if m := external.Find(data); m != nil {
			t.Errorf("%s loads from another host: %s", path, m)
		}
		for _, host := range []string{"cdnjs.cloudflare.com", "fonts.googleapis.com", "fonts.gstatic.com", "cdn.jsdelivr.net", "unpkg.com"} {
			if strings.Contains(string(data), host) {
				t.Errorf("%s still mentions %s", path, host)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Every grammar the IDE may ask for is in the binary, and nothing else is.
func TestVendoredGrammarsMatchTheList(t *testing.T) {
	js, err := os.ReadFile("web/js/markdown.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	start := strings.Index(src, "HLJS_VENDORED_LANGS = new Set([")
	end := strings.Index(src[start:], "]);")
	if start < 0 || end < 0 {
		t.Fatal("HLJS_VENDORED_LANGS not found in js/markdown.js")
	}
	listed := map[string]bool{}
	for _, m := range regexp.MustCompile(`"([a-z0-9-]+)"`).FindAllStringSubmatch(src[start:start+end], -1) {
		listed[m[1]] = true
	}
	files, err := fs.ReadDir(webFS, "web/vendors/highlight/languages")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(listed) {
		t.Errorf("%d grammar files, %d listed", len(files), len(listed))
	}
	for _, f := range files {
		if name := strings.TrimSuffix(f.Name(), ".min.js"); !listed[name] {
			t.Errorf("%s is bundled but not in HLJS_VENDORED_LANGS", f.Name())
		}
	}
}
