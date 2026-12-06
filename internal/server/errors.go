package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const brandMarkHTML = `<img class="brand-mark-img" src="/images/spinui_logo.svg" alt="SpinUI Logo" width="25" height="28" decoding="async" />`

var errorPageTemplate = template.Must(template.New("error").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>{{.Code}} — SpinUI</title>
  <script>
    (function () {
      var stored = localStorage.getItem("spinui.theme") || localStorage.getItem("go-agent.theme");
      var theme = stored || (window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
      document.documentElement.setAttribute("data-theme", theme);
    })();
  </script>
  <link rel="stylesheet" href="/vendors/errors.css" />
</head>
<body>
  <div class="error-page">
    <header class="error-top-bar">
      <div class="error-brand-mark" aria-hidden="true">{{.BrandMark}}</div>
      <p class="error-brand-name">SpinUI</p>
    </header>
    <main class="error-main">
      <div class="error-content">
        <div class="error-icon {{.IconClass}}" aria-hidden="true">{{.IconSVG}}</div>
        <h1>{{.Title}}</h1>
        <p>{{.Message}}</p>
        <div class="error-actions">
          <a class="error-btn primary" href="/"><span class="error-btn-icon" aria-hidden="true"><svg viewBox="-0.5 0 34 34" xmlns="http://www.w3.org/2000/svg"><path fill="currentColor" d="M2.003 16.822C.897 16.822 0 15.967 0 14.913c0-.526.228-1.029.63-1.39L15.127.52a2.075 2.075 0 0 1 2.746 0L32.37 13.523c.805.723.844 1.93.086 2.698a2.05 2.05 0 0 1-1.459.6h-.479v13.362c0 2.108-1.793 3.817-4.005 3.817h-4.01a3 3 0 0 1-3-3v-6.543c0-1.013-.829-1.848-1.854-1.905l-.148-.004H15.5c-1.062 0-1.938.79-1.998 1.768l-.005.14V31a3 3 0 0 1-3 3h-4.01c-2.211 0-4.004-1.71-4.004-3.817V16.822zm21.104 15.27h3.406c1.106 0 2.003-.855 2.003-1.91V15.114c0-.11.09-.2.2-.2h1.759a.2.2 0 0 0 .133-.349L17.168 2.509a1 1 0 0 0-1.336 0L2.392 14.565a.2.2 0 0 0 .133.35h1.76a.2.2 0 0 1 .2.2v15.069c0 1.054.896 1.908 2.002 1.908h3.406a1.6 1.6 0 0 0 1.6-1.6V24.43l.007-.196c.123-2.013 1.874-3.594 3.999-3.594h2.031l.206.007c2.112.116 3.77 1.786 3.77 3.81v6.035a1.6 1.6 0 0 0 1.6 1.6"/></svg></span>Go to SpinUI</a>
          {{if .ShowRetry}}<button class="error-btn secondary" type="button" onclick="location.reload()">Try again</button>{{end}}
        </div>
      </div>
    </main>
  </div>
</body>
</html>`))

func serveErrorPage(w http.ResponseWriter, status int, code, title, message string, showRetry bool) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)

	iconClass := ""
	iconSVG := icon404()
	if status >= 500 {
		iconClass = "is-danger is-large-outline"
		iconSVG = iconErrorOutline()
	} else if code == "404" {
		iconClass = "is-404"
	}

	data := struct {
		Code      string
		Title     string
		Message   string
		ShowRetry bool
		IconClass string
		IconSVG   template.HTML
		BrandMark template.HTML
	}{
		Code:      code,
		Title:     title,
		Message:   message,
		ShowRetry: showRetry,
		IconClass: iconClass,
		IconSVG:   template.HTML(iconSVG),
		BrandMark: template.HTML(brandMarkHTML),
	}

	if err := errorPageTemplate.Execute(w, data); err != nil {
		log.Printf("error page render failed: %v", err)
		http.Error(w, title, status)
	}
}

func serveErrorsCSS(w http.ResponseWriter, r *http.Request) {
	data, err := webFS.ReadFile("web/vendors/errors.css")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

// Request body caps. Most endpoints take small JSON and use 1<<16 inline;
// these two carry base64 image data and need real headroom without being
// unbounded.
const (
	// maxImageUploadBytes leaves room for base64's ~4/3 expansion plus JSON
	// overhead around the 5 MB decoded limit handleImageUpload enforces.
	maxImageUploadBytes = 8 << 20 // 8 MiB

	// maxChatRequestBytes fits a prompt plus several pasted screenshots.
	maxChatRequestBytes = 32 << 20 // 32 MiB
)

// decodeErrorMessage tells "you sent too much" apart from "that wasn't JSON".
// Reporting an oversized upload as malformed JSON sends the user hunting for a
// syntax error that isn't there.
func decodeErrorMessage(err error, limit int64) string {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return fmt.Sprintf("request too large (limit %d MB)", limit>>20)
	}
	return "invalid JSON"
}

func withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				log.Printf("panic: %v %s %s", err, r.Method, r.URL.Path)
				if strings.HasPrefix(r.URL.Path, "/api/") {
					writeJSON(w, http.StatusInternalServerError, map[string]string{
						"error": "internal server error",
					})
					return
				}
				serveErrorPage(w, http.StatusInternalServerError, "500", "Something went wrong",
					"SpinUI hit an unexpected error. Try again, or return to the home page.", true)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func icon404() string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" fill="currentColor" xml:space="preserve"><path d="M170.667 320.007V320c0-11.782-9.551-21.333-21.333-21.333S128 308.218 128 320v-56.89c0-11.782-9.551-21.333-21.333-21.333s-21.333 9.551-21.333 21.333v78.229c-.001 11.783 9.551 21.334 21.333 21.334H128v42.66c0 11.782 9.551 21.333 21.333 21.333s21.333-9.551 21.333-21.333v-42.66c11.782 0 21.333-9.551 21.333-21.333.001-11.782-9.55-21.333-21.332-21.333m256 0V320c0-11.782-9.551-21.333-21.333-21.333S384 308.218 384 320v-56.89c0-11.782-9.551-21.333-21.333-21.333s-21.333 9.551-21.333 21.333v78.229c-.001 11.783 9.551 21.334 21.333 21.334H384v42.66c0 11.782 9.551 21.333 21.333 21.333s21.333-9.551 21.333-21.333v-42.66c11.782 0 21.333-9.551 21.333-21.333.001-11.782-9.55-21.333-21.332-21.333m-160-64.007c-29.446 0-53.333 23.887-53.333 53.333v64c-.001 29.446 23.887 53.334 53.333 53.334S320 402.78 320 373.334v-64C320 279.887 296.114 256 266.667 256m10.667 117.333c0 5.882-4.785 10.667-10.667 10.667S256 379.215 256 373.333v-64c0-5.882 4.785-10.667 10.667-10.667s10.667 4.785 10.667 10.667z"/><path d="M490.667 0H21.333C9.552 0 0 9.551 0 21.333v469.334C0 502.449 9.552 512 21.333 512h469.333c11.782 0 21.333-9.551 21.333-21.333V21.333C512 9.551 502.45 0 490.667 0m-21.333 469.333H42.667v-256h426.667zm0-298.666H42.667v-128h426.667z"/><path d="m435.505 106.666 6.248-6.248c8.331-8.331 8.331-21.838 0-30.17-8.331-8.331-21.839-8.331-30.17 0l-6.248 6.248-6.248-6.248c-8.331-8.331-21.839-8.331-30.17 0s-8.331 21.839 0 30.17l6.248 6.248-6.248 6.248c-8.331 8.331-8.331 21.839 0 30.17s21.839 8.331 30.17 0l6.248-6.248 6.248 6.248c8.331 8.331 21.839 8.331 30.17 0s8.331-21.839 0-30.17zM256 85.333H85.333C73.552 85.333 64 94.885 64 106.667S73.552 128 85.333 128H256c11.782 0 21.333-9.551 21.333-21.333S267.783 85.333 256 85.333"/></svg>`
}

func iconErrorOutline() string {
	return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round">
    <circle cx="12" cy="12" r="9"/><path d="M12 8v5"/><circle cx="12" cy="16" r=".75" fill="currentColor" stroke="none"/>
  </svg>`
}

// notFoundStaticFS serves embedded static files and branded 404 pages for missing assets.
type notFoundStaticFS struct {
	fs http.FileSystem
}

func (s *notFoundStaticFS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		serveIndex(w, r)
		return
	}
	// Browsers ask for /favicon.ico by themselves (for history and
	// bookmarks, or when a page's icon links fail), so it's SpinUI's icon
	// rather than a 404 page.
	if path == "favicon.ico" {
		path = "images/favicon/favicon.ico"
	}

	f, err := s.fs.Open(path)
	if err != nil {
		serveErrorPage(w, http.StatusNotFound, "404", "Page not found",
			fmt.Sprintf("There is no page at %s. Check the URL or head back to SpinUI.", r.URL.Path), false)
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		serveErrorPage(w, http.StatusNotFound, "404", "Page not found",
			fmt.Sprintf("There is no page at %s. Check the URL or head back to SpinUI.", r.URL.Path), false)
		return
	}

	setStaticCacheHeaders(w, path, f)
	http.ServeContent(w, r, path, stat.ModTime(), f)
}

func serveIndex(w http.ResponseWriter, r *http.Request) {
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		serveErrorPage(w, http.StatusNotFound, "404", "Page not found",
			"The SpinUI home page could not be loaded.", false)
		return
	}
	data = versionIconLinks(data, Version)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	content := bytes.NewReader(data)
	setStaticCacheHeaders(w, "index.html", content)
	http.ServeContent(w, r, "index.html", time.Time{}, content)
}

// iconLinkHref matches the IDE page's links to its tab icons and manifest.
var iconLinkHref = regexp.MustCompile(`href="(/images/favicon/[^"?]+)"`)

// versionIconLinks gives the tab icon links an address that changes with
// each SpinUI version. Chrome keeps tab icons in a store of its own and can
// go on showing a missing or old icon for an address it has already seen;
// a new address makes it fetch the icon again.
func versionIconLinks(page []byte, version string) []byte {
	return iconLinkHref.ReplaceAll(page, []byte(`href="${1}?v=`+url.QueryEscape(version)+`"`))
}

// staticETags caches each embedded file's ETag. The files are compiled into
// the binary, so a file's content (and its tag) only changes with an update.
var staticETags sync.Map

// setStaticCacheHeaders lets the browser keep the IDE's files and check them
// with one cheap request: an unchanged file comes back as 304 Not Modified,
// and a file changed by an update is fetched again. Embedded files have no
// modification time, so without an ETag every load downloaded everything.
func setStaticCacheHeaders(w http.ResponseWriter, name string, content io.ReadSeeker) {
	tag, ok := staticETags.Load(name)
	if !ok {
		h := sha256.New()
		if _, err := io.Copy(h, content); err != nil {
			return
		}
		if _, err := content.Seek(0, io.SeekStart); err != nil {
			return
		}
		tag = `"` + hex.EncodeToString(h.Sum(nil))[:20] + `"`
		staticETags.Store(name, tag)
	}
	w.Header().Set("ETag", tag.(string))
	w.Header().Set("Cache-Control", "no-cache")
}
