package tools

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"spinui/internal/browser"
)

// CheckPageAvailable reports whether a browser is installed to check pages
// with.
func CheckPageAvailable() bool { return browser.Find() != "" }

// PageCheck is the structured result of check_page, for the UI and for the
// agent's own checks before it finishes.
type PageCheck struct {
	Page     string // what was opened, e.g. "index.html" or a URL
	Problems []browser.Problem
	Views    []browser.View
	Shots    []Shot   // the screenshots, saved for the UI
	Loaded   []string // files from the page's own site that loaded, e.g. "/css/style.css"
	Options  browser.Options
	// Left counts problems left out of a dark-mode check because the check
	// in light mode found them too.
	Left int
}

// HasDarkMode reports whether the page has styles of its own for dark mode.
func (c *PageCheck) HasDarkMode() bool {
	for _, v := range c.Views {
		if v.HasDark {
			return true
		}
	}
	return false
}

func (r *Registry) checkPageTool() Tool {
	return Tool{
		Name: "check_page",
		Description: "Open a web page you built in a real browser, at desktop (1280×800) and phone (390×844) size, and see what's wrong with it: " +
			"JavaScript errors, files that fail to load, images that don't show, icons that never drew or match their background, " +
			"parts that never show because their fade-in never fires, " +
			"pages that scroll sideways on a phone, text too faint to read, and failed fonts; " +
			"also text below AA contrast, text that overlaps other text or is cut off by its box, stretched images, " +
			"tap targets too small for a phone, text under 12px, and links to a page, or a part of the page, that isn't there. " +
			"A problem's fix names the CSS rule to change, by file and line, and a value that passes, such as a colour that reaches 4.5:1. You also get screenshots when the model can see images. " +
			"Use it after building or changing a page, before telling the user it's done; fix what it finds, then check again. " +
			"Static sites and built apps (dist/, build/, out/) are served for you; for an app that needs its dev server, start it and pass url. " +
			"To check a whole site, pass pages \"all\": it also opens the pages this one links to and finds links that lead nowhere. " +
			"To check a state other than first load (an open menu, a filled form, a choice in a dropdown, dark mode), pass actions, dark or selector.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "The page in the project, e.g. index.html, about.html or dist/index.html. Leave out for the main page.",
				},
				"url": map[string]any{
					"type":        "string",
					"description": "Instead of path: a page served on this computer, e.g. http://localhost:5173/",
				},
				"size": map[string]any{
					"type":        "string",
					"enum":        []string{"both", "desktop", "phone"},
					"description": "Screen sizes to check (default both)",
				},
				"actions": map[string]any{
					"type": "array",
					"description": "Steps to do on the page first, in order, like a user: open a menu, fill in a form, choose from a dropdown, hover a card. " +
						"The screenshots and problems are then of that state, and a step that can't be done is reported. " +
						`Example: [{"do":"select","selector":"#class","text":"Yoga"},{"do":"click","selector":".book"}]. At most 10`,
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"do": map[string]any{
								"type": "string",
								"enum": []string{"click", "hover", "type", "select", "press", "scroll_to", "wait"},
							},
							"selector": map[string]any{"type": "string", "description": "CSS selector of the element (click, hover, type, select, scroll_to)"},
							"text":     map[string]any{"type": "string", "description": "What to type (type), the option to choose in a <select>, by the text it shows or its value (select), or the key to press (press): Enter, Escape, Tab, ArrowDown…"},
							"ms":       map[string]any{"type": "integer", "description": "How long to wait in milliseconds (wait), up to 5000"},
						},
						"required": []string{"do"},
					},
				},
				"dark": map[string]any{
					"type":        "boolean",
					"description": "Check the page in dark mode (prefers-color-scheme: dark)",
				},
				"selector": map[string]any{
					"type":        "string",
					"description": "CSS selector of one part of the page to crop the screenshots to, to see it up close, e.g. #pricing or .site-header",
				},
				"pages": map[string]any{
					"type": "string",
					"enum": []string{"this", "all"},
					"description": fmt.Sprintf("all: also open the pages of the same site that this page links to, nearest first, up to %d, "+
						"and report each page's problems and the links that lead nowhere. About 10 seconds a page. Default this", sitePages),
				},
			},
		},
		ExecuteContext: func(ctx context.Context, args map[string]any) Result {
			return r.runCheckPage(ctx, args)
		},
		Execute: func(args map[string]any) Result {
			return r.runCheckPage(context.Background(), args)
		},
	}
}

func (r *Registry) runCheckPage(ctx context.Context, args map[string]any) Result {
	pagePath, pageURL, size := argString(args, "path"), argString(args, "url"), argString(args, "size")
	opts, err := checkOptions(args)
	if err != nil {
		return Result{Error: err.Error()}
	}
	if strings.EqualFold(strings.TrimSpace(argString(args, "pages")), "all") {
		if len(opts.Actions) > 0 || opts.Selector != "" {
			return Result{Error: `actions and selector are for one page: leave out pages "all" (dark works with it)`}
		}
		site, err := r.CheckSite(ctx, pagePath, pageURL, size, opts.Dark)
		if err != nil {
			return Result{Error: err.Error()}
		}
		return site.Result(r.DevLogErrors())
	}
	check, err := r.CheckPageWith(ctx, pagePath, pageURL, size, opts)
	if err != nil {
		return Result{Error: err.Error()}
	}
	return check.Result(r.DevLogErrors())
}

// checkViews is the screen sizes a check's size argument asks for.
func checkViews(size string) ([]browser.Viewport, error) {
	if browser.Find() == "" {
		return nil, errors.New("can't open the page: " + browser.ErrNotFound.Error() + ". Check the code by reading it instead, and tell the user the page wasn't checked in a browser")
	}
	views := []browser.Viewport{browser.Desktop, browser.Phone}
	switch strings.ToLower(strings.TrimSpace(size)) {
	case "desktop":
		views = views[:1]
	case "phone", "mobile":
		views = views[1:]
	}
	return views, nil
}

// CheckPage opens a project page (or a local URL) in a headless browser and
// checks it.
func (r *Registry) CheckPage(ctx context.Context, pagePath, pageURL, size string) (*PageCheck, error) {
	return r.CheckPageWith(ctx, pagePath, pageURL, size, browser.Options{})
}

// CheckPageWith is CheckPage with steps to do first, dark mode or a crop.
func (r *Registry) CheckPageWith(ctx context.Context, pagePath, pageURL, size string, opts browser.Options) (*PageCheck, error) {
	views, err := checkViews(size)
	if err != nil {
		return nil, err
	}

	target, label, stop, err := r.pageTarget(pagePath, pageURL)
	if err != nil {
		return nil, err
	}
	defer stop()
	if pageURL == "" && r.ClonedFrom(pagePath) != "" {
		opts.Dial = copyDial(target)
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	rep, err := browser.CheckWith(ctx, target, views, opts)
	if err != nil {
		return nil, fmt.Errorf("couldn't check %s: %w", label, err)
	}
	// Links to pages of the site that aren't there, asked for while the
	// site is still served.
	if missing := browser.MissingPages(ctx, target, rep.Links); len(missing) > 0 {
		for i := range missing {
			for _, v := range rep.Views {
				missing[i].Views = append(missing[i].Views, v.Viewport.Name)
			}
		}
		rep.Problems = append(missing, rep.Problems...)
	}
	return &PageCheck{Page: label, Problems: rep.Problems, Views: rep.Views, Shots: r.saveShots(rep.Views), Loaded: rep.Loaded, Options: opts}, nil
}

// keepShots is how many check screenshots a session keeps; older ones are
// removed as new ones are saved. A site check saves up to 16.
const keepShots = 60

// saveShots writes each view's screenshot to the session's uploads folder,
// where the IDE serves it, and removes the oldest beyond keepShots.
func (r *Registry) saveShots(views []browser.View) []Shot {
	return r.saveShotsAs(views, fmt.Sprint(time.Now().UnixNano()), "")
}

// saveShotsAs saves screenshots as check-<stem>-<size>.jpg, for page (""
// in a check of one page). The stem starts with a timestamp, so the names
// sort oldest first.
func (r *Registry) saveShotsAs(views []browser.View, stem, page string) []Shot {
	dir := filepath.Join(r.workspace.rootAbs, ".uploads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	var shots []Shot
	for _, v := range views {
		if len(v.Screenshot) == 0 {
			continue
		}
		name := fmt.Sprintf("check-%s-%s.jpg", stem, v.Viewport.Name)
		if os.WriteFile(filepath.Join(dir, name), v.Screenshot, 0o644) == nil {
			shots = append(shots, Shot{Label: v.Viewport.Name, File: name, Page: page})
		}
	}
	if old, _ := filepath.Glob(filepath.Join(dir, "check-*.jpg")); len(old) > keepShots {
		sort.Strings(old) // the names start with a timestamp
		for _, f := range old[:len(old)-keepShots] {
			_ = os.Remove(f)
		}
	}
	return shots
}

// pageTarget picks the URL to open: a local URL as given, the running dev
// server, or the project's files served on a throwaway local port.
func (r *Registry) pageTarget(pagePath, pageURL string) (target, label string, stop func(), err error) {
	stop = func() {}
	if u := strings.TrimSpace(pageURL); u != "" {
		parsed, perr := url.Parse(u)
		if perr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !isLocalHost(parsed.Hostname()) {
			return "", "", stop, fmt.Errorf("url must be a page on this computer, such as http://localhost:5173/ (got %q)", u)
		}
		return u, u, stop, nil
	}

	project := r.ProjectForPath(pagePath)
	if project == "" {
		return "", "", stop, errors.New("no project is open: pass path as project/page.html")
	}
	abs, err := r.ProjectAbsPath(project)
	if err != nil {
		return "", "", stop, err
	}
	rel := strings.TrimSpace(filepath.ToSlash(pagePath))
	if p, rest, ok := splitProjectRel(rel); ok && p == project {
		rel = rest
	} else if rel == project {
		rel = ""
	}

	if rel == "" {
		entry, needsServer := mainPage(abs)
		if needsServer {
			if u := r.previewURL(project); u != "" {
				return u, u, stop, nil
			}
			return "", "", stop, errors.New("this app has to be built or served before it can be checked: run its build " +
				"(for example npm run build, then check dist/index.html), or start its dev server and pass url")
		}
		if entry == "" {
			return "", "", stop, fmt.Errorf("no HTML page found in %s: pass path", project)
		}
		rel = entry
	}
	full := filepath.Join(abs, filepath.FromSlash(rel))
	if info, serr := os.Stat(full); serr == nil && info.IsDir() {
		rel = path.Join(rel, "index.html")
		full = filepath.Join(full, "index.html")
	}
	if _, serr := os.Stat(full); serr != nil {
		return "", "", stop, fmt.Errorf("%s has no file %s", project, rel)
	}

	// A built app uses absolute paths (/assets/…), so serve its build folder
	// as the site root.
	root, page := abs, rel
	if first, rest, ok := strings.Cut(rel, "/"); ok && buildDirs[first] {
		root, page = filepath.Join(abs, first), rest
	}
	base, closeServer, err := serveDir(root)
	if err != nil {
		return "", "", stop, err
	}
	return base + "/" + (&url.URL{Path: page}).EscapedPath(), rel, closeServer, nil
}

var buildDirs = map[string]bool{"dist": true, "build": true, "out": true, "_site": true}

// previewURL is the project's running dev server, or "".
// PreviewPage is the address of a project's main page, for a person to open
// in a browser: its running dev server, or its files (or its build) served
// on a local port until stop is called. It fails for a project with no page,
// and for a bundled app with no build and no dev server running.
func (r *Registry) PreviewPage(project string) (pageURL string, stop func(), err error) {
	pageURL, _, stop, err = r.pageTarget(project, "")
	return pageURL, stop, err
}

func (r *Registry) previewURL(project string) string {
	if snap := r.previewSnapshot(project); snap.State == "ready" && snap.URL != "" {
		return snap.URL
	}
	return ""
}

// CheckTarget is a page for SpinUI to check: a project path or a local URL.
// Static is true for a plain site served from the project folder, whose
// files are the ones the page loads.
type CheckTarget struct {
	Path, URL string
	Static    bool
}

// AutoCheckTargets picks what SpinUI opens in a browser after a run changed a
// project's files, given the HTML pages it changed and when it last changed
// anything there.
//
//   - A bundled app (Vite, Next, …) is checked through its running dev
//     server, else through a build made after the last change; otherwise it
//     is skipped, since its source pages don't work as plain files.
//   - A static site gets the pages that changed (up to 3, skipping deleted
//     ones), or its main page when only styles, scripts or images did.
//   - Server-side templates (Jinja, EJS, …) are skipped for the same reason.
func (r *Registry) AutoCheckTargets(project string, changedPages []string, lastChange time.Time) []CheckTarget {
	abs, err := r.ProjectAbsPath(project)
	if err != nil {
		return nil
	}
	manifest, _ := os.ReadFile(filepath.Join(abs, "package.json"))
	if bundlerAppRE.Match(manifest) {
		if u := r.previewURL(project); u != "" {
			return []CheckTarget{{URL: u}}
		}
		if entry, _ := mainPage(abs); entry != "" {
			if info, err := os.Stat(filepath.Join(abs, filepath.FromSlash(entry))); err == nil && info.ModTime().After(lastChange) {
				return []CheckTarget{{Path: project + "/" + entry}}
			}
		}
		return nil
	}
	static := func(rel string) CheckTarget {
		first, _, _ := strings.Cut(rel, "/")
		return CheckTarget{Path: project + "/" + rel, Static: !buildDirs[first]}
	}
	var out []CheckTarget
	seen := map[string]bool{}
	for _, p := range changedPages {
		rel := path.Clean(r.projectRel(project, p))
		file := filepath.Join(abs, filepath.FromSlash(rel))
		if seen[rel] || !fileExistsAt(file) {
			continue // named twice, or deleted
		}
		seen[rel] = true
		if len(out) < 3 && !isServerTemplate(file, rel) {
			out = append(out, static(rel))
		}
	}
	if len(out) == 0 && len(changedPages) == 0 {
		if entry, _ := mainPage(abs); entry != "" && !isServerTemplate(filepath.Join(abs, filepath.FromSlash(entry)), entry) {
			out = append(out, static(entry))
		}
	}
	return out
}

// projectRel is a path inside project, without the project's name in front.
func (r *Registry) projectRel(project, p string) string {
	rel := strings.TrimPrefix(filepath.ToSlash(p), "./")
	if pp, rest, ok := splitProjectRel(rel); ok && pp == project {
		rel = rest
	}
	return rel
}

var linkRE = regexp.MustCompile(`(?i)\b(?:src|href)\s*=\s*["']([^"'#?]+)`)

// LinkedFromPages reports whether any HTML page in the project links the
// file at p (a project path) with a src or href.
func (r *Registry) LinkedFromPages(project, p string) bool {
	links, ok := r.pageLinks(project)
	return !ok || slices.Contains(links, path.Clean(r.projectRel(project, p)))
}

// LoadedTwin is the file a page loads that has the same name as p but sits
// in another folder (css/style.css for style.css), or "" when there is none
// or a page loads p itself. The result is a path inside the project.
func (r *Registry) LoadedTwin(project, p string) string {
	links, ok := r.pageLinks(project)
	want := path.Clean(r.projectRel(project, p))
	if !ok || slices.Contains(links, want) {
		return ""
	}
	for _, l := range links {
		if path.Base(l) == path.Base(want) {
			return l
		}
	}
	return ""
}

// pageLinks lists the project files its HTML pages link with a src or href,
// as paths inside the project. ok is false when the project can't be read.
func (r *Registry) pageLinks(project string) (links []string, ok bool) {
	abs, err := r.ProjectAbsPath(project)
	if err != nil {
		return nil, false
	}
	seen := 0
	_ = filepath.WalkDir(abs, func(full string, d os.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if full != abs && (strings.HasPrefix(name, ".") || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if ext := strings.ToLower(filepath.Ext(name)); ext != ".html" && ext != ".htm" {
			return nil
		}
		if seen++; seen > 200 {
			return filepath.SkipAll
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return nil
		}
		relPage, _ := filepath.Rel(abs, full)
		dir := path.Dir(filepath.ToSlash(relPage))
		for _, m := range linkRE.FindAllSubmatch(data, -1) {
			ref := string(m[1])
			if strings.Contains(ref, "://") || strings.HasPrefix(ref, "//") {
				continue
			}
			got := path.Join(dir, ref)
			if strings.HasPrefix(ref, "/") {
				got = path.Clean(strings.TrimPrefix(ref, "/"))
			}
			if !slices.Contains(links, got) {
				links = append(links, got)
			}
		}
		return nil
	})
	return links, true
}

var serverTemplateRE = regexp.MustCompile(`\{%|<%|\{\{\s*url_for|\{\{>|@extends|@section`)

// isServerTemplate reports a page a server renders (Jinja, Django, EJS, ERB,
// Handlebars partials, Blade), which shows raw tags when opened as a file.
func isServerTemplate(abs, rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if seg == "templates" || seg == "views" || seg == "_includes" || seg == "_layouts" {
			return true
		}
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return true
	}
	return serverTemplateRE.Match(data)
}

var bundlerAppRE = regexp.MustCompile(`"(vite|react-scripts|next|nuxt|@sveltejs/kit|astro|@angular/core|parcel)"\s*:`)

// mainPage picks a project's main HTML page. needsServer is true for an app
// whose pages only work through its bundler or dev server.
func mainPage(abs string) (rel string, needsServer bool) {
	manifest, _ := os.ReadFile(filepath.Join(abs, "package.json"))
	if len(manifest) > 0 {
		for _, d := range []string{"dist", "build", "out", "_site"} {
			if fileExistsAt(filepath.Join(abs, d, "index.html")) {
				return d + "/index.html", false
			}
		}
		if bundlerAppRE.Match(manifest) {
			return "", true
		}
	}
	if fileExistsAt(filepath.Join(abs, "index.html")) {
		return "index.html", false
	}
	entries, _ := os.ReadDir(abs)
	var pages []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".html") {
			pages = append(pages, e.Name())
		}
	}
	sort.Strings(pages)
	if len(pages) > 0 {
		return pages[0], false
	}
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" &&
			fileExistsAt(filepath.Join(abs, e.Name(), "index.html")) {
			return e.Name() + "/index.html", false
		}
	}
	return "", false
}

func fileExistsAt(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func isLocalHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// serveDir serves a folder on a random loopback port until stop is called.
// Hidden files (.env, .git) are never served.
func serveDir(root string) (base string, stop func(), err error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	files := http.FileServer(http.Dir(root))
	srv := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			for _, seg := range strings.Split(req.URL.Path, "/") {
				if strings.HasPrefix(seg, ".") && seg != ".well-known" {
					http.NotFound(w, req)
					return
				}
			}
			w.Header().Set("Cache-Control", "no-store")
			files.ServeHTTP(w, req)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	return "http://" + ln.Addr().String(), func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}, nil
}

func (r *Registry) previewSnapshot(project string) PreviewLogsSnapshot {
	r.mu.Lock()
	fn := r.previewLogs
	r.mu.Unlock()
	if fn == nil || project == "" {
		return PreviewLogsSnapshot{}
	}
	return fn(project, 0)
}

var logErrorRE = regexp.MustCompile(`(?i)\b(error|failed|exception|cannot|unhandled|ERR_)\b`)

// DevLogErrors returns the latest error lines from the open project's dev
// server, if one is running.
func (r *Registry) DevLogErrors() []string {
	snap := r.previewSnapshot(r.ActiveProjectName())
	if snap.State == "" || snap.State == "stopped" {
		return nil
	}
	var out []string
	for _, line := range snap.Lines {
		if logErrorRE.MatchString(line.Text) {
			out = append(out, strings.TrimSpace(line.Text))
		}
	}
	if snap.Error != "" {
		out = append(out, snap.Error)
	}
	if len(out) > 8 {
		out = out[len(out)-8:]
	}
	return out
}

// Summary is one line for UIs: "No problems · desktop + phone" or "3 problems".
func (c *PageCheck) Summary() string {
	var sizes []string
	for _, v := range c.Views {
		sizes = append(sizes, v.Viewport.Name)
	}
	where := strings.Join(sizes, " + ")
	switch n := len(c.Problems); n {
	case 0:
		return "No problems · " + where
	case 1:
		return "1 problem · " + where
	default:
		return fmt.Sprintf("%d problems · %s", n, where)
	}
}

// Report is the text the model reads.
func (c *PageCheck) Report(logErrors []string) string {
	b := c.Findings(logErrors)
	if len(c.Problems) > 0 {
		return b + "\n\nFix each problem at its cause (not by hiding the element): where a fix names a file and line, change that rule. Then run check_page again to confirm."
	}
	return b + "\n\nIf you can see the screenshots, also make sure the layout and look match what the user asked for."
}

// Findings is what was opened and what was found, without advice.
func (c *PageCheck) Findings(logErrors []string) string {
	var b strings.Builder
	var sizes []string
	for _, v := range c.Views {
		sizes = append(sizes, fmt.Sprintf("%s (%d×%d)", v.Viewport.Name, v.Viewport.Width, v.Viewport.Height))
	}
	fmt.Fprintf(&b, "Opened %s in a browser at %s.\n", c.Page, strings.Join(sizes, " and "))
	writeOptions(&b, c.Options, c.Views)
	if c.Left == 1 {
		b.WriteString("Left out: 1 problem the check in light mode found too.\n")
	} else if c.Left > 1 {
		fmt.Fprintf(&b, "Left out: %d problems the check in light mode found too.\n", c.Left)
	}
	if len(c.Views) > 0 && c.Views[0].Outline != "" {
		fmt.Fprintf(&b, "What's on the page: %s\n", c.Views[0].Outline)
	}
	var code []string
	for _, f := range c.Loaded {
		switch strings.ToLower(path.Ext(f)) {
		case ".css", ".js", ".mjs":
			code = append(code, strings.TrimPrefix(f, "/"))
		}
	}
	if len(code) > 12 {
		code = append(code[:12], "…")
	}
	if len(code) > 0 {
		fmt.Fprintf(&b, "Styles and scripts it loads: %s\n", strings.Join(code, ", "))
	}
	if len(c.Problems) == 0 {
		b.WriteString("\nNo problems found: no script errors or failed files, every image and icon shows, nothing scrolls sideways on a phone, and the text is readable.\n")
	} else {
		fmt.Fprintf(&b, "\n%d problem", len(c.Problems))
		if len(c.Problems) != 1 {
			b.WriteString("s")
		}
		b.WriteString(":\n")
		for i, p := range c.Problems {
			writeProblem(&b, i+1, p, len(c.Views))
		}
	}
	writeLogErrors(&b, logErrors)
	return strings.TrimRight(b.String(), "\n")
}

// writeProblem writes one numbered problem of a report.
func writeProblem(b *strings.Builder, n int, p browser.Problem, views int) {
	fmt.Fprintf(b, "%d. [%s] %s", n, p.Kind, p.Message)
	if p.Where != "" {
		fmt.Fprintf(b, " — at %s", p.Where)
	}
	if len(p.Views) > 0 && len(p.Views) < views {
		fmt.Fprintf(b, " (%s only)", strings.Join(p.Views, ", "))
	}
	b.WriteString("\n")
}

func writeLogErrors(b *strings.Builder, logErrors []string) {
	if len(logErrors) > 0 {
		b.WriteString("\nRecent errors in the dev server's log:\n")
		for _, l := range logErrors {
			fmt.Fprintf(b, "  %s\n", clipText(l, 240))
		}
	}
}

// Result is the tool result: the report plus a screenshot per screen size.
// PageProblem is one problem a page check found, split up for the UI: a
// short title, the detail after it, the fix the model was given, where on
// the page it is, and the screen sizes it showed at.
type PageProblem struct {
	Kind   string   `json:"kind"`
	Title  string   `json:"title"`
	Detail string   `json:"detail,omitempty"`
	Fix    string   `json:"fix,omitempty"`
	Where  string   `json:"where,omitempty"`
	Views  []string `json:"views,omitempty"`
	Page   string   `json:"page,omitempty"` // which page, in a check of several
}

// uiProblem splits a problem's message, which is written for the model, into
// the parts the IDE shows on their own lines.
func uiProblem(p browser.Problem) PageProblem {
	out := PageProblem{Kind: p.Kind, Where: p.Where, Views: p.Views}
	msg := strings.TrimSpace(p.Message)
	if i := strings.Index(msg, "Fix: "); i >= 0 {
		out.Fix = strings.TrimSpace(strings.TrimRight(msg[i+len("Fix: "):], ". "))
		msg = strings.TrimSpace(msg[:i])
	}
	msg = strings.TrimRight(msg, ". ")
	// "Lucide icon "moon" was never drawn: lucide.createIcons() didn't run"
	// reads better as a title and a detail. A script error stays whole: its
	// name ("TypeError") alone says nothing.
	if p.Kind != "js-error" {
		if i := strings.Index(msg, ": "); i > 0 && i <= 80 {
			out.Title, out.Detail = msg[:i], strings.TrimSpace(msg[i+2:])
		} else if i := strings.Index(msg, ". "); i > 0 && i <= 120 {
			out.Title, out.Detail = msg[:i], strings.TrimSpace(msg[i+2:])
		}
	}
	if out.Title == "" {
		out.Title = msg
	}
	// "its stylesheet didn't load" starts a line of its own in the IDE, so it
	// gets a capital; "lucide.createIcons() didn't run" is code and stays.
	if word, _, _ := strings.Cut(out.Detail, " "); word != "" && strings.IndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) }) < 0 {
		out.Detail = strings.ToUpper(out.Detail[:1]) + out.Detail[1:]
	}
	return out
}

func (c *PageCheck) Result(logErrors []string) Result {
	res := Result{Output: c.Report(logErrors), Shots: c.Shots}
	for _, p := range c.Problems {
		res.Problems = append(res.Problems, uiProblem(p))
	}
	shotOf := c.Page
	if c.Options.Selector != "" {
		shotOf += " (" + c.Options.Selector + ")"
	}
	for _, v := range c.Views {
		if len(v.Screenshot) == 0 {
			continue
		}
		res.Images = append(res.Images, Image{
			Path:     fmt.Sprintf("%s at %s size", shotOf, v.Viewport.Name),
			MimeType: "image/jpeg",
			DataURL:  "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(v.Screenshot),
		})
	}
	return res
}

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
