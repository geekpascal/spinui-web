// Package planview serves a plan as a page in the browser: its diagrams
// drawn by Mermaid, its mockups live at desktop and phone size, its
// snapshots, palette and type, and its phases, all editable, with the
// buttons that approve the plan or send it back. The terminal links to it
// when a plan holds more than text can show.
package planview

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"

	"spinui/internal/plan"
)

//go:embed web
var webFS embed.FS

// Host is what the page needs from the program showing the plan.
type Host struct {
	// Dir is the project's folder, where .spinui/ is.
	Dir func() string
	// Pending is the plan waiting for the user's OK, if one is.
	Pending func() (string, bool)
	// Revise replaces the plan waiting for an OK with the user's edit.
	Revise func(md string)
	// Decide answers the plan waiting for an OK.
	Decide func(Decision)
	// Save writes an edit to a plan already approved (.spinui/plan.md).
	Save func(dir, md string) error
	// Building reports whether the agent is at work now. When it isn't, an
	// approved plan with steps left reads as paused, not building. Nil means
	// the page can't tell, and a plan with steps left reads as building.
	Building func() bool
}

// Decision is the user's answer to a plan, from the page.
type Decision struct {
	Approve bool   // build it
	Plan    string // the plan as the user left it
	Notes   string // what should change, when not approved
}

// Server serves one program's plan page.
type Server struct {
	host  Host
	token string
	ln    net.Listener
	srv   *http.Server

	mu     sync.Mutex
	subs   map[chan struct{}]bool
	done   chan struct{}
	drafts map[string]string // edits being previewed, by version
	order  []string
	seen   map[string]time.Time // when each version of a waiting plan was first shown

	// mounted is a page served by another app's server (Pages), whose own
	// guard checks the Host header: it may answer to more names than these.
	mounted bool
}

// Start serves the plan page on a free port of this computer only. The
// page's address carries a random token: nothing without it gets in.
func Start(host Host) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := New(host)
	s.ln = ln
	s.srv = &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = s.srv.Serve(ln) }()
	go s.watch()
	return s, nil
}

// New makes a plan page server without a listener, to mount elsewhere.
func New(host Host) *Server {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return &Server{host: host, token: hex.EncodeToString(b), subs: map[chan struct{}]bool{}, done: make(chan struct{}), drafts: map[string]string{}}
}

// URL is the page's address.
func (s *Server) URL() string {
	if s.ln == nil {
		return ""
	}
	return "http://" + s.ln.Addr().String() + s.Path()
}

// Path is the page's path on whichever server serves it.
func (s *Server) Path() string { return "/p/" + s.token + "/" }

// Close stops serving.
func (s *Server) Close() {
	s.mu.Lock()
	select {
	case <-s.done:
	default:
		close(s.done)
	}
	s.mu.Unlock()
	if s.srv != nil {
		_ = s.srv.Close()
	}
}

// Notify tells open pages the plan changed.
func (s *Server) Notify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// watch notices changes on disk (the agent ticking steps, a new snapshot)
// and the agent starting or stopping, and tells open pages. It looks only
// while a page is open, and tells them on its first look too: a page that
// loaded just before a change, and before that look, would miss it.
func (s *Server) watch() {
	last := ""
	t := time.NewTicker(800 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
		}
		s.mu.Lock()
		n := len(s.subs)
		s.mu.Unlock()
		if n == 0 {
			continue
		}
		if v := s.fingerprint(); v != last {
			s.Notify()
			last = v
		}
	}
}

func (s *Server) fingerprint() string {
	md, status := s.current()
	var b strings.Builder
	b.WriteString(status + plan.Version(md))
	if s.host.Building != nil {
		// The agent starting or stopping changes what the page says.
		b.WriteString(strconv.FormatBool(s.host.Building()))
	}
	if dir := s.dir(); dir != "" {
		for _, f := range []string{"design.md", "plan"} {
			if info, err := os.Stat(filepath.Join(dir, ".spinui", f)); err == nil {
				b.WriteString(info.ModTime().String())
			}
		}
	}
	return b.String()
}

// updated is when the plan last changed: the saved plan's file time, or
// when this version of a waiting plan was first shown.
func (s *Server) updated(version, status string) time.Time {
	if status == "saved" {
		if dir := s.dir(); dir != "" {
			if info, err := os.Stat(filepath.Join(dir, ".spinui", "plan.md")); err == nil {
				return info.ModTime()
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t, ok := s.seen[version]; ok {
		return t
	}
	if s.seen == nil || len(s.seen) >= 64 {
		s.seen = map[string]time.Time{}
	}
	t := time.Now()
	s.seen[version] = t
	return t
}

func (s *Server) dir() string {
	if s.host.Dir == nil {
		return ""
	}
	return s.host.Dir()
}

// current is the plan to show: the one waiting for an OK, else the saved
// one, with which it is.
func (s *Server) current() (md, status string) {
	if s.host.Pending != nil {
		if p, ok := s.host.Pending(); ok {
			return p, "waiting"
		}
	}
	if dir := s.dir(); dir != "" {
		if data, err := os.ReadFile(filepath.Join(dir, ".spinui", "plan.md")); err == nil {
			return string(data), "saved"
		}
	}
	return "", "none"
}

// ServeHTTP serves /p/<token>/…
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.mounted && !localHost(r.Host) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	prefix := "/p/" + s.token + "/"
	rest, ok := strings.CutPrefix(r.URL.Path, "/p/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	tok, rest, _ := strings.Cut(rest, "/")
	if subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) != 1 {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == strings.TrimSuffix(prefix, "/") {
		http.Redirect(w, r, prefix, http.StatusFound)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")

	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		switch rest {
		case "api/plan":
			s.save(w, r)
		case "api/preview":
			s.preview(w, r)
		case "api/decide":
			s.decide(w, r)
		default:
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	switch {
	case rest == "":
		s.page(w)
	case rest == "api/plan":
		md, status := s.current()
		writeJSON(w, s.state(md, status))
	case rest == "api/events":
		s.events(w, r)
	case rest == "file":
		s.file(w, r)
	case strings.HasPrefix(rest, "mockup/"):
		s.mockup(w, r, strings.TrimPrefix(rest, "mockup/"))
	case strings.HasPrefix(rest, "assets/"):
		s.asset(w, r, strings.TrimPrefix(rest, "assets/"))
	default:
		http.NotFound(w, r)
	}
}

// localHost is whether a request names this computer, so a page on another
// site can't reach the plan by pointing its own name here.
func localHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return host == "127.0.0.1" || host == "localhost" || host == "::1" || strings.HasSuffix(host, ".localhost")
}

// sameOrigin is whether a POST comes from the plan page itself, not a page
// on another site or a mockup (which has no origin of its own).
func sameOrigin(r *http.Request) bool {
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		return false
	}
	return true
}

const pageCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src 'self' data: https://fonts.gstatic.com https://api.fontshare.com https://cdn.fontshare.com; " +
	"img-src 'self' data: blob: https:; frame-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; " +
	"form-action 'none'; frame-ancestors 'self'"

func (s *Server) page(w http.ResponseWriter) {
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", pageCSP)
	_, _ = w.Write(data)
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request, name string) {
	name = path.Clean("/" + name)[1:]
	file := "web/" + name
	if strings.HasPrefix(name, "vendor/") || name == "mermaid.min.js" {
		file = "web/vendor/" + path.Base(name)
	}
	data, err := webFS.ReadFile(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.Contains(file, "/vendor/") {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

// events streams "plan" whenever the plan or what it shows changes.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.subs[ch] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()
	_, _ = io.WriteString(w, "retry: 1500\n\n")
	fl.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case <-ch:
			_, _ = io.WriteString(w, "event: plan\ndata: {}\n\n")
		case <-ping.C:
			_, _ = io.WriteString(w, ": ping\n\n")
		}
		fl.Flush()
	}
}

const maxBody = 4 << 20

type editRequest struct {
	Markdown string `json:"markdown"`
	Base     string `json:"base"` // the version the edit started from
	Action   string `json:"action"`
	Notes    string `json:"notes"`
}

func readEdit(w http.ResponseWriter, r *http.Request) (editRequest, bool) {
	var req editRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return req, false
	}
	req.Markdown = strings.ReplaceAll(req.Markdown, "\r\n", "\n")
	return req, true
}

// save keeps an edit: as the plan waiting for an OK, or in plan.md.
func (s *Server) save(w http.ResponseWriter, r *http.Request) {
	req, ok := readEdit(w, r)
	if !ok {
		return
	}
	md, status := s.current()
	if req.Base != "" && req.Base != plan.Version(md) {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"error": "The plan changed since you opened it.", "state": s.state(md, status)})
		return
	}
	if strings.TrimSpace(req.Markdown) == "" {
		http.Error(w, "the plan is empty", http.StatusBadRequest)
		return
	}
	switch status {
	case "waiting":
		if s.host.Revise == nil {
			http.Error(w, "can't change this plan", http.StatusConflict)
			return
		}
		s.host.Revise(req.Markdown)
	default:
		dir := s.dir()
		if s.host.Save == nil || dir == "" {
			http.Error(w, "can't save the plan here", http.StatusConflict)
			return
		}
		if err := s.host.Save(dir, req.Markdown); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		status = "saved"
	}
	s.Notify()
	writeJSON(w, s.state(req.Markdown, status))
}

// preview reads an edit without keeping it, for the editor's live view.
func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	req, ok := readEdit(w, r)
	if !ok {
		return
	}
	_, status := s.current()
	st := s.state(req.Markdown, status)
	s.mu.Lock()
	if _, ok := s.drafts[st.Version]; !ok {
		s.drafts[st.Version] = req.Markdown
		s.order = append(s.order, st.Version)
		if len(s.order) > 8 {
			delete(s.drafts, s.order[0])
			s.order = s.order[1:]
		}
	}
	s.mu.Unlock()
	st.Draft = st.Version
	writeJSON(w, st)
}

// decide answers the plan waiting for an OK.
func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	req, ok := readEdit(w, r)
	if !ok {
		return
	}
	md, status := s.current()
	if status != "waiting" || s.host.Decide == nil {
		w.WriteHeader(http.StatusConflict)
		writeJSON(w, map[string]any{"error": "No plan is waiting for your OK.", "state": s.state(md, status)})
		return
	}
	if strings.TrimSpace(req.Markdown) == "" {
		req.Markdown = md
	}
	switch req.Action {
	case "approve":
		s.host.Decide(Decision{Approve: true, Plan: req.Markdown})
	case "changes":
		s.host.Decide(Decision{Plan: req.Markdown, Notes: strings.TrimSpace(req.Notes)})
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// file serves an image a plan shows: a snapshot in .spinui/plan/, or any
// image in the project.
func (s *Server) file(w http.ResponseWriter, r *http.Request) {
	s.image(w, r, r.URL.Query().Get("path"))
}

// image serves the project's image at p (see resolve), and nothing else.
func (s *Server) image(w http.ResponseWriter, r *http.Request, p string) {
	abs, ok := s.resolve(p)
	if !ok {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(filepath.Ext(abs))
	ct, image := imageTypes[ext]
	if !image {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	if ext == ".svg" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

var imageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".svg": "image/svg+xml",
}

// resolve finds a file a plan names: relative to .spinui/ first, then to the
// project. Nothing outside the project.
func (s *Server) resolve(p string) (string, bool) {
	dir := s.dir()
	p = strings.TrimSpace(p)
	if dir == "" || p == "" || strings.Contains(p, "://") || strings.HasPrefix(p, "//") {
		return "", false
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	p = strings.TrimPrefix(filepath.FromSlash(p), string(filepath.Separator))
	for _, base := range []string{filepath.Join(root, ".spinui"), root} {
		abs := filepath.Join(base, p)
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			abs = real
		} else {
			continue
		}
		if rel, err := filepath.Rel(root, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return abs, true
		}
	}
	return "", false
}

// mockup serves the plan's nth mockup as its own sandboxed document. Any
// other path under mockup/ is an image a mockup names the way the page does,
// from the project's root (src="images/logo.svg"), so a mockup shows the
// product's own logo and pictures.
func (s *Server) mockup(w http.ResponseWriter, r *http.Request, n string) {
	i, err := strconv.Atoi(n)
	if err != nil && strings.Contains(n, ".") {
		s.image(w, r, n)
		return
	}
	md, _ := s.current()
	if v := r.URL.Query().Get("draft"); v != "" {
		// The editor's live view: the edit isn't saved yet.
		s.mu.Lock()
		md = s.drafts[v]
		s.mu.Unlock()
	}
	var mocks []plan.Block
	for _, sec := range plan.Parse(md).Sections {
		for _, b := range sec.Blocks {
			if b.Kind == plan.Mockup {
				mocks = append(mocks, b)
			}
		}
	}
	if err != nil || i < 0 || i >= len(mocks) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Its own origin, scripts allowed (Tailwind, Alpine), and no way to
	// reach the plan's own API.
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-popups; frame-ancestors 'self'")
	_, _ = io.WriteString(w, mockupDocument(mocks[i].Text))
}

var docStartRe = regexp.MustCompile(`(?is)^\s*(<!doctype|<html)`)

// mockupDocument makes a mockup's HTML a whole page, if it's only a part.
func mockupDocument(h string) string {
	if docStartRe.MatchString(h) {
		return h
	}
	return "<!doctype html><html><head><meta charset=utf-8><meta name=viewport content=\"width=device-width, initial-scale=1\">" +
		"<style>html{-webkit-text-size-adjust:100%}body{margin:0;font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif}</style>" +
		"</head><body>" + h + "</body></html>"
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// The page's view of a plan.

type stateJSON struct {
	Version  string        `json:"version"`
	Status   string        `json:"status"` // waiting, saved or none
	Markdown string        `json:"markdown"`
	Project  string        `json:"project"`
	Title    string        `json:"title"`
	Counts   plan.Counts   `json:"counts"`
	Paused   bool          `json:"paused,omitempty"` // approved, steps left, and the agent isn't at work
	Palette  []swatchJSON  `json:"palette"`
	Fonts    []string      `json:"fonts"`
	Design   *designJSON   `json:"design,omitempty"`
	Sections []sectionJSON `json:"sections"`
	Draft    string        `json:"draft,omitempty"`
	Updated  string        `json:"updated,omitempty"` // when the plan last changed, RFC 3339
}

type swatchJSON struct {
	Hex  string `json:"hex"`
	Name string `json:"name"`
}

type designJSON struct {
	Path    string       `json:"path"`
	Palette []swatchJSON `json:"palette"`
	Fonts   []string     `json:"fonts"`
}

type sectionJSON struct {
	Title  string      `json:"title"`
	Kind   string      `json:"kind"`
	Blocks []blockJSON `json:"blocks"`
}

type blockJSON struct {
	Kind   string      `json:"kind"`
	HTML   string      `json:"html"` // sent even when empty: the page reads it
	Text   string      `json:"text"`
	Lang   string      `json:"lang,omitempty"`
	Title  string      `json:"title,omitempty"`
	Src    string      `json:"src,omitempty"`
	Mockup int         `json:"mockup"`
	Start  int         `json:"start"`
	End    int         `json:"end"`
	Phases []phaseJSON `json:"phases,omitempty"`
}

type phaseJSON struct {
	Title string     `json:"title"`
	Steps []stepJSON `json:"steps"`
}

type stepJSON struct {
	Text string `json:"text"`
	HTML string `json:"html"`
	Done bool   `json:"done"`
	Line int    `json:"line"`
}

var md = goldmark.New(goldmark.WithExtensions(extension.GFM))

// markdownHTML renders markdown without any raw HTML in it.
func markdownHTML(src string) string {
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		return ""
	}
	return b.String()
}

// inlineHTML renders one line of markdown, without its paragraph.
func inlineHTML(src string) string {
	h := strings.TrimSpace(markdownHTML(src))
	h = strings.TrimPrefix(h, "<p>")
	return strings.TrimSuffix(h, "</p>")
}

func (s *Server) state(mdText, status string) stateJSON {
	d := plan.Parse(mdText)
	st := stateJSON{
		Version:  plan.Version(mdText),
		Status:   status,
		Markdown: mdText,
		Title:    d.Title,
		Counts:   d.Count(),
		Palette:  swatches(d.Palette),
		Fonts:    strs(d.Fonts),
		Sections: []sectionJSON{},
		Updated:  s.updated(plan.Version(mdText), status).UTC().Format(time.RFC3339),
	}
	if c := st.Counts; status == "saved" && c.Steps > 0 && c.Done < c.Steps && s.host.Building != nil {
		st.Paused = !s.host.Building()
	}
	if dir := s.dir(); dir != "" {
		st.Project = filepath.Base(dir)
		if data, err := os.ReadFile(filepath.Join(dir, ".spinui", "design.md")); err == nil {
			dd := plan.Parse(string(data))
			pal, fonts := dd.Palette, dd.Fonts
			if len(pal) == 0 {
				pal = allSwatches(string(data))
			}
			if len(pal) > 0 || len(fonts) > 0 {
				st.Design = &designJSON{Path: ".spinui/design.md", Palette: swatches(pal), Fonts: strs(fonts)}
			}
		}
	}
	mock := 0
	swatchesShown := false // the first design section shows the swatches and type
	for _, sec := range d.Sections {
		sj := sectionJSON{Title: sec.Title, Kind: sec.Kind, Blocks: []blockJSON{}}
		prose := false
		if sec.Kind == "design" && !swatchesShown {
			swatchesShown = true
			prose = len(d.Palette) > 0 || len(d.Fonts) > 0
		}
		for _, b := range sec.Blocks {
			bj := blockJSON{Kind: string(b.Kind), Start: b.Start, End: b.End, Title: b.Title, Lang: b.Lang, Mockup: -1}
			switch b.Kind {
			case plan.Text:
				text := b.Text
				if prose {
					text = plan.DesignProse(text) // the swatches show the rest
				}
				bj.HTML = markdownHTML(text)
			case plan.Diagram, plan.Code:
				bj.Text = b.Text
			case plan.Mockup:
				bj.Mockup = mock
				mock++
			case plan.Snapshot:
				if strings.HasPrefix(b.Path, "https://") || strings.HasPrefix(b.Path, "http://") {
					bj.Src = b.Path
				} else {
					bj.Src = "file?path=" + urlQueryEscape(b.Path)
				}
			case plan.Steps:
				for _, p := range b.Phases {
					pj := phaseJSON{Title: p.Title, Steps: []stepJSON{}}
					for _, step := range p.Steps {
						pj.Steps = append(pj.Steps, stepJSON{Text: step.Text, HTML: inlineHTML(step.Text), Done: step.Done, Line: step.Line})
					}
					bj.Phases = append(bj.Phases, pj)
				}
			}
			sj.Blocks = append(sj.Blocks, bj)
		}
		st.Sections = append(st.Sections, sj)
	}
	return st
}

// allSwatches is every colour a doc names, for a design.md without a
// design heading.
func allSwatches(text string) []plan.Swatch {
	var out []plan.Swatch
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		for _, sw := range plan.SwatchesIn(line) {
			if !seen[sw.Hex] && len(out) < 16 {
				seen[sw.Hex] = true
				out = append(out, sw)
			}
		}
	}
	return out
}

func swatches(in []plan.Swatch) []swatchJSON {
	out := []swatchJSON{}
	for _, s := range in {
		out = append(out, swatchJSON{Hex: s.Hex, Name: s.Name})
	}
	return out
}

// strs is a list the page can always read: [] rather than null.
func strs(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func urlQueryEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_.~/", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
