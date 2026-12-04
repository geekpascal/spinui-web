package server

import (
	"fmt"
	"html"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
)

// previewPathPrefix is the path-scoped origin used to serve static previews.
//
// Previews used to be served from /api/project/preview?session=…&project=…,
// which put the preview's identity in the query string of an API route. Any
// navigation the previewed app performed itself — a GET form submit, a
// client-side router, location.href = "/board", a runtime-built asset URL —
// either dropped those query parameters or left the route entirely, and the
// API answered with JSON. The browser then rendered that JSON as the frame's
// document (Chrome's "Pretty print" viewer).
//
// Serving from /preview/{session}/{project}/… puts the identity in the path
// instead, so the previewed app gets the same URL semantics as a real static
// host: relative links resolve, query strings are free for the app to use, and
// unknown routes fall back to the entry document.
const previewPathPrefix = "/preview/"

// previewBasePath is the document base for a project preview. It always ends
// in "/" so relative URLs resolve against the project root.
func previewBasePath(sessionID, project string) string {
	return previewPathPrefix + url.PathEscape(sessionID) + "/" + url.PathEscape(project) + "/"
}

// parsePreviewPath splits /preview/{session}/{project}/{rest…}. rel is cleaned
// and always project-relative, so "../" cannot escape the project.
func parsePreviewPath(urlPath string) (sessionID, project, rel string, ok bool) {
	trimmed := strings.TrimPrefix(urlPath, previewPathPrefix)
	if trimmed == urlPath {
		return "", "", "", false
	}
	parts := strings.SplitN(trimmed, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	sessionID, err := url.PathUnescape(parts[0])
	if err != nil || sessionID == "" {
		return "", "", "", false
	}
	project, err = url.PathUnescape(parts[1])
	if err != nil || project == "" {
		return "", "", "", false
	}
	if len(parts) == 3 {
		rel = parts[2]
		if decoded, err := url.PathUnescape(rel); err == nil {
			rel = decoded
		}
	}
	trailingSlash := strings.HasSuffix(rel, "/")
	rel = strings.TrimPrefix(path.Clean("/"+rel), "/")
	if trailingSlash && rel != "" {
		rel += "/"
	}
	return sessionID, project, rel, true
}

// isPreviewDocumentRequest reports whether the browser is loading this URL as a
// page (rather than as a subresource). Document requests get HTML responses —
// an error page or the SPA entry — never JSON or a download prompt.
func isPreviewDocumentRequest(r *http.Request, rel string) bool {
	// An explicit JSON request is the Preview tab probing for a plan, never a
	// page load.
	if strings.Contains(r.Header.Get("Accept"), "application/json") {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "document", "iframe", "frame", "embed", "object":
		return true
	case "":
		// No hint (older browsers, curl, tests): fall back to the shape of the
		// path — extensionless paths are routes, not assets.
	default:
		return false
	}
	ext := strings.ToLower(path.Ext(rel))
	return ext == "" || ext == ".html" || ext == ".htm"
}

// isPreviewAuthAction reports a logout/sign-out call from a previewed app.
// Those requests are same-origin with Studio in the static preview, so they
// would otherwise hit SpinUI's API 404 and the session would never clear.
func isPreviewAuthAction(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost, http.MethodDelete, http.MethodPut, http.MethodPatch, http.MethodGet:
	default:
		return false
	}
	p := strings.ToLower(r.URL.Path)
	for _, needle := range []string{
		"logout", "log-out", "log_out",
		"signout", "sign-out", "sign_out",
		"signoff", "sign-off",
	} {
		if strings.Contains(p, needle) {
			return true
		}
	}
	return false
}

// previewContentType resolves a content type for arbitrary project files.
// contentTypeForPath covers the common web types but falls back to
// application/octet-stream, which makes a browser download the file instead of
// rendering it — wrong for a preview.
func previewContentType(rel string) string {
	if ct := contentTypeForPath(rel); ct != "application/octet-stream" {
		return ct
	}
	ext := strings.ToLower(path.Ext(rel))
	switch ext {
	case ".webmanifest":
		return "application/manifest+json"
	case ".map":
		return "application/json; charset=utf-8"
	case ".txt", ".csv", ".log", ".text":
		return "text/plain; charset=utf-8"
	case ".xml":
		return "application/xml; charset=utf-8"
	case ".wasm":
		return "application/wasm"
	case ".otf":
		return "font/otf"
	case ".eot":
		return "application/vnd.ms-fontobject"
	}
	if byExt := mime.TypeByExtension(ext); byExt != "" {
		return byExt
	}
	return "text/plain; charset=utf-8"
}

// injectPreviewBase rewrites the document so relative URLs resolve against the
// preview root. This replaces per-attribute URL rewriting: a <base> tag is
// applied by the browser to every URL the document produces, including ones
// built at runtime by scripts, which no server-side rewrite can see.
func injectPreviewBase(doc, base string) string {
	doc = stripExistingBaseTags(doc)
	tag := fmt.Sprintf(`<base href="%s">`, html.EscapeString(base))

	if idx := indexOfTag(doc, "<head"); idx >= 0 {
		if close := strings.Index(doc[idx:], ">"); close >= 0 {
			at := idx + close + 1
			return doc[:at] + tag + doc[at:]
		}
	}
	if idx := indexOfTag(doc, "<html"); idx >= 0 {
		if close := strings.Index(doc[idx:], ">"); close >= 0 {
			at := idx + close + 1
			return doc[:at] + "<head>" + tag + "</head>" + doc[at:]
		}
	}
	return tag + doc
}

// stripExistingBaseTags removes any <base> the project shipped. A hand-written
// <base href="/"> would otherwise point the app at the Studio root.
func stripExistingBaseTags(doc string) string {
	out := doc
	for {
		idx := indexOfTag(out, "<base")
		if idx < 0 {
			return out
		}
		end := strings.Index(out[idx:], ">")
		if end < 0 {
			return out
		}
		out = out[:idx] + out[idx+end+1:]
	}
}

// indexOfTag finds a tag opening case-insensitively, requiring the next
// character to be a delimiter so "<header" does not match "<head".
func indexOfTag(doc, tag string) int {
	lower := strings.ToLower(doc)
	from := 0
	for {
		idx := strings.Index(lower[from:], tag)
		if idx < 0 {
			return -1
		}
		idx += from
		next := idx + len(tag)
		if next >= len(lower) {
			return -1
		}
		switch lower[next] {
		case ' ', '\t', '\r', '\n', '>', '/':
			return idx
		}
		from = next
	}
}

// handlePreviewNamespace serves /preview/{session}/{project}/…
func (s *Server) handlePreviewNamespace(w http.ResponseWriter, r *http.Request) {
	sessionID, project, rel, ok := parsePreviewPath(r.URL.Path)
	if !ok {
		writePreviewErrorPage(w, http.StatusNotFound, "Preview unavailable",
			"This preview link is missing its session or project.", false)
		return
	}

	// /preview/s/p -> /preview/s/p/ so relative URLs resolve against the
	// project root instead of the session.
	if rel == "" && !strings.HasSuffix(r.URL.Path, "/") {
		target := previewBasePath(sessionID, project)
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	s.servePreviewPath(w, r, sessionID, project, rel, false)
}

func (s *Server) servePreviewPath(w http.ResponseWriter, r *http.Request, sessionID, project, rel string, atOrigin bool) {
	// A previewed app may POST a form it has no backend for. Re-serving the
	// document keeps the app usable instead of dropping a JSON 405 into the
	// frame; there is nothing to mutate in a static preview anyway.
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodPost {
		if isPreviewAuthAction(r) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		}
		writePreviewErrorPage(w, http.StatusMethodNotAllowed, "Not supported",
			"The preview only serves project files.", false)
		return
	}

	entryRequested := rel == "" || strings.HasSuffix(rel, "/")

	// Directory request: prefer its index.html.
	if strings.HasSuffix(rel, "/") {
		if candidate := rel + "index.html"; projectFileExists(sessionID, project, candidate) {
			rel = candidate
			entryRequested = false
		}
	}

	if entryRequested {
		entry, err := resolvePreviewEntry(sessionID, project, "")
		if err != nil {
			s.writePreviewPlanError(w, sessionID, project, err)
			return
		}
		rel = entry
	}

	abs, err := projectFilePath(sessionID, project, rel)
	if err != nil {
		writePreviewErrorPage(w, http.StatusBadRequest, "Preview blocked",
			"That path is outside the project.", false)
		return
	}

	info, statErr := os.Stat(abs)
	if statErr == nil && info.IsDir() {
		if atOrigin {
			if !strings.HasSuffix(r.URL.Path, "/") {
				target := r.URL.Path + "/"
				if r.URL.RawQuery != "" {
					target += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, target, http.StatusFound)
			} else {
				s.servePreviewMiss(w, r, sessionID, project, rel, atOrigin)
			}
			return
		}
		// Redirect so the browser resolves relative URLs from inside the dir.
		target := previewBasePath(sessionID, project) + strings.TrimSuffix(rel, "/") + "/"
		http.Redirect(w, r, target, http.StatusFound)
		return
	}

	if statErr != nil {
		s.servePreviewMiss(w, r, sessionID, project, rel, atOrigin)
		return
	}

	s.writePreviewFile(w, r, sessionID, project, rel, abs, atOrigin)
}

// servePreviewMiss handles a request for a path that is not a file on disk.
// Client-side routers ("/board", "/tasks/3") depend on the server answering
// with the entry document rather than a 404, exactly as a real SPA host does.
func (s *Server) servePreviewMiss(w http.ResponseWriter, r *http.Request, sessionID, project, rel string, atOrigin bool) {
	if isPreviewDocumentRequest(r, rel) {
		if entry, err := resolvePreviewEntry(sessionID, project, ""); err == nil {
			if abs, err := projectFilePath(sessionID, project, entry); err == nil {
				if _, err := os.Stat(abs); err == nil {
					s.writePreviewFile(w, r, sessionID, project, entry, abs, atOrigin)
					return
				}
			}
		}
		writePreviewErrorPage(w, http.StatusNotFound, "Page not found",
			fmt.Sprintf("This project has no file at %q.", rel), false)
		return
	}
	if isPreviewAuthAction(r) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	// Subresource: a plain 404 is correct and keeps the app's own error
	// handling intact.
	http.Error(w, "not found", http.StatusNotFound)
}

func (s *Server) writePreviewFile(w http.ResponseWriter, r *http.Request, sessionID, project, rel, abs string, atOrigin bool) {
	data, err := os.ReadFile(abs)
	if err != nil {
		s.servePreviewMiss(w, r, sessionID, project, rel, atOrigin)
		return
	}

	w.Header().Set("X-Preview-Path", rel)
	// Generated apps legitimately load JS/CSS/fonts from public CDNs, so the
	// strict app-wide CSP would break them. Scope a permissive policy to the
	// preview document only.
	w.Header().Set("Content-Security-Policy", previewDocumentCSP(atOrigin))
	if !atOrigin && r.Header.Get("Origin") == "null" {
		// A sandboxed /preview/ document has an opaque origin, so its module
		// scripts and fetch() calls for its own files are cross-origin.
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Cache-Control", "no-store")

	ext := strings.ToLower(path.Ext(rel))
	switch ext {
	case ".html", ".htm":
		doc := string(data)
		if !atOrigin {
			doc = injectPreviewBase(doc, previewBasePath(sessionID, project))
		} else if origin := previewBridgeOrigin(r); origin != "" {
			doc = injectPreviewBridge(doc, origin)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(doc))
	case ".md", ".markdown":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(renderMarkdownPreview(path.Base(rel), string(data))))
	default:
		w.Header().Set("Content-Type", previewContentType(rel))
		_, _ = w.Write(data)
	}
}

// writePreviewPlanError explains why a project has no static entry, using the
// classifier's reason, and offers the live-preview path when one exists.
func (s *Server) writePreviewPlanError(w http.ResponseWriter, sessionID, project string, err error) {
	plan := detectPreviewMode(sessionID, project)
	reason := firstNonEmpty(plan.Reason, "No previewable entry was found in this project.")
	title := "Preview not ready"
	if plan.CanDevPreview {
		title = "This app needs a live server"
	}
	writePreviewErrorPage(w, http.StatusNotFound, title, reason, plan.CanDevPreview)
}

// servePreviewRefererAsset routes a root-relative request ("/styles.css",
// "/assets/app.js") back into the preview that asked for it.
//
// A <base> tag fixes relative URLs but the browser ignores it for absolute
// paths, and an app is free to build those at runtime. Using the Referer to
// recover the owning project catches every such request generically, whatever
// the app or framework, without rewriting its source.
func (s *Server) servePreviewRefererAsset(w http.ResponseWriter, r *http.Request) bool {
	sessionID, project, ok := previewRefererContext(r)
	if !ok {
		return false
	}
	rel := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, "/")), "/")
	if rel == "" {
		s.servePreviewPath(w, r, sessionID, project, "", false)
		return true
	}
	abs, err := projectFilePath(sessionID, project, rel)
	if err != nil {
		return false
	}
	if info, err := os.Stat(abs); err != nil || info.IsDir() {
		// Not a file in this project. Documents still belong to the preview
		// (an SPA route), so let the preview handler answer; anything else
		// falls through to Studio's own static handling.
		if isPreviewDocumentRequest(r, rel) {
			s.servePreviewPath(w, r, sessionID, project, rel, false)
			return true
		}
		// App called /api/logout (or similar) from the static preview origin.
		// SpinUI's real API routes are registered first, so this is the app's
		// own endpoint with no matching file — acknowledge so client-side
		// logout can finish instead of getting a JSON 404 from Studio.
		if isPreviewAuthAction(r) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return true
		}
		return false
	}
	s.writePreviewFile(w, r, sessionID, project, rel, abs, false)
	return true
}

// previewRefererContext recovers the owning session/project from the Referer of
// a request made by a preview document.
func previewRefererContext(r *http.Request) (sessionID, project string, ok bool) {
	ref := r.Header.Get("Referer")
	if ref == "" {
		return "", "", false
	}
	u, err := url.Parse(ref)
	if err != nil {
		return "", "", false
	}
	if u.Host != "" && r.Host != "" && !strings.EqualFold(u.Host, r.Host) {
		return "", "", false
	}
	sessionID, project, _, ok = parsePreviewPath(u.Path)
	return sessionID, project, ok
}

func projectFileExists(sessionID, project, rel string) bool {
	_, err := statProjectFile(sessionID, project, rel)
	return err == nil
}

// writePreviewErrorPage renders a readable HTML page. Preview responses are
// top-level documents in the frame, so an error must never be raw JSON.
func writePreviewErrorPage(w http.ResponseWriter, status int, title, message string, canDevPreview bool) {
	hint := ""
	if canDevPreview {
		hint = `<p class="hint">Use <strong>Start live preview</strong> in the Preview tab to run this app's dev server.</p>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", previewDocumentCSP(false))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8">
<title>%s</title><style>%s
.card{max-width:560px;margin:14vh auto;padding:28px 32px;background:#161922;border:1px solid #262b38;border-radius:14px}
h1{margin:0 0 10px;font-size:18px}
p{margin:0;color:#b6bdcc;font-size:14px}
p.hint{margin-top:16px;color:#9aa3b5;font-size:13px}
</style></head>
<body><div class="card"><h1>%s</h1><p>%s</p>%s</div></body></html>`,
		html.EscapeString(title), previewShellCSS,
		html.EscapeString(title), html.EscapeString(message), hint)
}
