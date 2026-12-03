package tools

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinui/internal/browser"
)

func needPageBrowser(t *testing.T) {
	t.Helper()
	if !CheckPageAvailable() {
		t.Skip("no Chromium-based browser installed")
	}
	if testing.Short() {
		t.Skip("starts a real browser")
	}
}

const pageHead = `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Blood-Tracker</title>`

func TestCheckPageFindsTheEmptyIconButton(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), pageHead+`
		<link rel="stylesheet" href="css/style.css"></head><body>
		<header><span class="logo">Blood-Tracker.io</span>
		<nav><a href="#features">Features</a><a href="#pricing">Pricing</a></nav>
		<button class="theme-toggle" aria-label="Toggle dark mode"><i data-lucide="moon"></i></button>
		<a class="cta" href="#">Launch Clinic Portal</a></header>
		<img src="images/hero.jpg" alt="Clinic dashboard"></body></html>`)
	put(t, filepath.Join(root, "css", "style.css"), `.theme-toggle{width:40px;height:40px;border-radius:50%;background:#eef6f4;border:0}`)

	res := run(t, r, "check_page", map[string]any{})
	if res.Error != "" {
		t.Fatalf("check_page failed: %s", res.Error)
	}
	for _, want := range []string{
		"Opened index.html in a browser at desktop (1280×800) and phone (390×844)",
		`Lucide icon "moon" was never drawn`,
		`Toggle dark mode`,
		"images/hero.jpg",
		"run check_page again",
		`title "Blood-Tracker"`,
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("report is missing %q:\n%s", want, res.Output)
		}
	}
	if strings.Contains(res.Output, "[failed-request] Stylesheet") {
		t.Errorf("the stylesheet loaded but was reported:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "Styles and scripts it loads: css/style.css") {
		t.Errorf("the report should name the files the page loads:\n%s", res.Output)
	}
	if len(res.Images) != 2 || !strings.HasPrefix(res.Images[0].DataURL, "data:image/jpeg;base64,") {
		t.Errorf("want a desktop and a phone screenshot, got %d", len(res.Images))
	}
}

// A fix names the project's own file, as the model would open it, even for
// a page in a folder that links to ../styles.css.
func TestCheckPageFixesNameTheProjectFile(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "styles.css"), "body { margin: 0; font-family: sans-serif; }\n.lead { color: #9a9a9a; }\n")
	put(t, filepath.Join(root, "blog", "post.html"), pageHead+`
		<link rel="stylesheet" href="../styles.css"></head><body>
		<h1>Six friends, one plan</h1><p class="lead">How we planned a week in Porto without a single group chat.</p></body></html>`)

	res := run(t, r, "check_page", map[string]any{"path": "blog/post.html", "size": "desktop"})
	if res.Error != "" {
		t.Fatalf("check_page failed: %s", res.Error)
	}
	for _, want := range []string{
		"[low-contrast] Text has too little contrast: #9a9a9a on #ffffff is 2.8:1",
		"Fix: in styles.css:2 (.lead), change color: #9a9a9a to color: #767676 (4.5:1 on #ffffff)",
		"where a fix names a file and line, change that rule",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("report is missing %q:\n%s", want, res.Output)
		}
	}
}

// A check of one page also asks for the pages of the site it links to, so
// a link to a page that was never written is found without checking them.
func TestCheckPageFindsLinksToPagesThatArentThere(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "about.html"), pageHead+`</head><body><h1>About</h1></body></html>`)
	put(t, filepath.Join(root, "index.html"), pageHead+`</head><body><h1>Trips</h1>
		<nav><a href="about.html">About</a> <a href="contact.html">Contact</a> <a href="#top">Top</a>
		<a href="mailto:hi@example.com">Email</a> <a href="/logout">Log out</a></nav></body></html>`)

	res := run(t, r, "check_page", map[string]any{"size": "desktop"})
	if res.Error != "" {
		t.Fatalf("check_page failed: %s", res.Error)
	}
	if want := `[broken-link] Link "Contact" leads nowhere: /contact.html returns 404 Not Found. Fix: create /contact.html`; !strings.Contains(res.Output, want) {
		t.Errorf("report is missing %q:\n%s", want, res.Output)
	}
	for _, not := range []string{`"About" leads nowhere`, `"Email" leads nowhere`, `"Log out" leads nowhere`} {
		if strings.Contains(res.Output, not) {
			t.Errorf("only the missing page should be reported, got %q:\n%s", not, res.Output)
		}
	}
}

func TestCheckPageServesTheBuildFolderAsRoot(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "package.json"), `{"devDependencies":{"vite":"^5.0.0"}}`)
	put(t, filepath.Join(root, "dist", "index.html"), pageHead+`<link rel="stylesheet" href="/assets/app.css"></head><body><h1>Built</h1></body></html>`)
	put(t, filepath.Join(root, "dist", "assets", "app.css"), `h1{color:#111}`)

	res := run(t, r, "check_page", map[string]any{"size": "desktop"})
	if res.Error != "" {
		t.Fatalf("check_page failed: %s", res.Error)
	}
	if !strings.Contains(res.Output, "Opened dist/index.html") || !strings.Contains(res.Output, "No problems found") {
		t.Errorf("built app should check clean from dist/:\n%s", res.Output)
	}
	if len(res.Images) != 1 {
		t.Errorf("size desktop should give one screenshot, got %d", len(res.Images))
	}
}

func TestCheckPageAsksForABuildFirst(t *testing.T) {
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "package.json"), `{"dependencies":{"react":"^18"},"devDependencies":{"vite":"^5"}}`)
	put(t, filepath.Join(root, "index.html"), `<div id="root"></div><script type="module" src="/src/main.tsx"></script>`)
	if !CheckPageAvailable() {
		t.Skip("no browser: the build check comes after the browser check")
	}
	res := run(t, r, "check_page", map[string]any{})
	if !strings.Contains(res.Error, "npm run build") {
		t.Errorf("an unbuilt Vite app should ask for a build, got %q / %q", res.Error, res.Output)
	}
}

func TestCheckPageOnlyOpensLocalURLs(t *testing.T) {
	_, r := outsideSetup(t)
	if !CheckPageAvailable() {
		t.Skip("no browser")
	}
	res := run(t, r, "check_page", map[string]any{"url": "https://example.com/"})
	if !strings.Contains(res.Error, "on this computer") {
		t.Errorf("a remote url should be refused, got %q", res.Error)
	}
}

func TestMainPage(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
		serve bool
	}{
		{"static", map[string]string{"index.html": "x"}, "index.html", false},
		{"only another page", map[string]string{"home.html": "x", "about.html": "x"}, "about.html", false},
		{"built vite", map[string]string{"package.json": `{"devDependencies":{"vite":"5"}}`, "index.html": "src", "dist/index.html": "x"}, "dist/index.html", false},
		{"unbuilt vite", map[string]string{"package.json": `{"devDependencies":{"vite":"5"}}`, "index.html": "src"}, "", true},
		{"tailwind cli site", map[string]string{"package.json": `{"devDependencies":{"tailwindcss":"3"}}`, "index.html": "x"}, "index.html", false},
		{"site in a folder", map[string]string{"site/index.html": "x"}, "site/index.html", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range c.files {
				put(t, filepath.Join(dir, filepath.FromSlash(name)), body)
			}
			got, serve := mainPage(dir)
			if got != c.want || serve != c.serve {
				t.Errorf("mainPage = %q, %v; want %q, %v", got, serve, c.want, c.serve)
			}
		})
	}
}

func TestServeDirHidesDotFiles(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "index.html"), "hello")
	put(t, filepath.Join(dir, ".env"), "SECRET=1")
	put(t, filepath.Join(dir, ".git", "config"), "[core]")
	base, stop, err := serveDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	get := func(p string) (int, string) {
		res, err := http.Get(base + p)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	if code, body := get("/index.html"); code != 200 || body != "hello" {
		t.Errorf("index.html = %d %q", code, body)
	}
	for _, p := range []string{"/.env", "/.git/config", "/%2eenv"} {
		if code, body := get(p); code != 404 || strings.Contains(body, "SECRET") {
			t.Errorf("%s = %d %q, want 404", p, code, body)
		}
	}
	_ = os.Remove(filepath.Join(dir, ".env"))
}

func TestAutoCheckTargets(t *testing.T) {
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), "<h1>Home</h1>")
	put(t, filepath.Join(root, "about.html"), "<h1>About</h1>")
	put(t, filepath.Join(root, "templates", "base.html"), "{% block body %}{% endblock %}")
	put(t, filepath.Join(root, "page.ejs.html"), "<h1><%= title %></h1>")
	now := time.Now()
	paths := func(ts []CheckTarget) string {
		var out []string
		for _, c := range ts {
			s := c.Path + c.URL
			if c.Static {
				s += " (static)"
			}
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}

	if got := paths(r.AutoCheckTargets("app", nil, now)); got != "app/index.html (static)" {
		t.Errorf("only styles changed: want the main page, got %v", got)
	}
	got := paths(r.AutoCheckTargets("app", []string{"app/about.html", "app/templates/base.html", "app/page.ejs.html"}, now))
	if got != "app/about.html (static)" {
		t.Errorf("want the changed page and no server templates, got %v", got)
	}

	put(t, filepath.Join(root, "package.json"), `{"devDependencies":{"vite":"5"}}`)
	if got := r.AutoCheckTargets("app", []string{"app/index.html"}, now); len(got) != 0 {
		t.Errorf("an unbuilt Vite app has nothing to check, got %v", got)
	}
	put(t, filepath.Join(root, "dist", "index.html"), "<h1>Built</h1>")
	if got := r.AutoCheckTargets("app", nil, now.Add(time.Hour)); len(got) != 0 {
		t.Errorf("a build older than the change is stale, got %v", got)
	}
	if got := paths(r.AutoCheckTargets("app", nil, now.Add(-time.Hour))); got != "app/dist/index.html" {
		t.Errorf("a fresh build should be checked (and isn't static), got %v", got)
	}
}

func TestLinkedFromPages(t *testing.T) {
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), `<link rel="stylesheet" href="css/style.css"><script src="./js/script.js?v=2"></script>`)
	put(t, filepath.Join(root, "blog", "post.html"), `<link href="../css/blog.css" rel="stylesheet"><script src="/js/post.js"></script>`)
	for p, want := range map[string]bool{
		"app/css/style.css": true,
		"app/js/script.js":  true,
		"css/blog.css":      true,
		"app/js/post.js":    true,
		"app/script.js":     false, // the page loads js/script.js, not this one
		"app/style.css":     false,
	} {
		if got := r.LinkedFromPages("app", p); got != want {
			t.Errorf("LinkedFromPages(%s) = %v, want %v", p, got, want)
		}
	}
	for p, want := range map[string]string{
		"app/style.css":     "css/style.css",
		"app/script.js":     "js/script.js",
		"app/css/style.css": "", // the page loads it
		"app/pricing.css":   "", // no file of that name is loaded
	} {
		if got := r.LoadedTwin("app", p); got != want {
			t.Errorf("LoadedTwin(%s) = %q, want %q", p, got, want)
		}
	}
}

func TestUIProblemSplitsTheMessage(t *testing.T) {
	for _, tc := range []struct {
		in   browser.Problem
		want PageProblem
	}{
		{
			browser.Problem{Kind: "icon", Where: `button#themeToggle "Toggle dark mode" → i`, Views: []string{"desktop", "phone"},
				Message: `Lucide icon "moon" was never drawn: lucide.createIcons() didn't run. Fix: just before </body>, add <script src="https://unpkg.com/lucide@latest"></script><script>lucide.createIcons();</script> (that exact URL), or replace the tag with an inline <svg>`},
			PageProblem{Kind: "icon", Title: `Lucide icon "moon" was never drawn`, Detail: "lucide.createIcons() didn't run",
				Fix:   `just before </body>, add <script src="https://unpkg.com/lucide@latest"></script><script>lucide.createIcons();</script> (that exact URL), or replace the tag with an inline <svg>`,
				Where: `button#themeToggle "Toggle dark mode" → i`, Views: []string{"desktop", "phone"}},
		},
		{
			browser.Problem{Kind: "js-error", Message: "TypeError: Cannot read properties of null (reading 'addEventListener')", Where: "/js/script.js:9"},
			PageProblem{Kind: "js-error", Title: "TypeError: Cannot read properties of null (reading 'addEventListener')", Where: "/js/script.js:9"},
		},
		{
			browser.Problem{Kind: "overflow", Message: "The page is 900px wide on a 390px screen, so it scrolls sideways"},
			PageProblem{Kind: "overflow", Title: "The page is 900px wide on a 390px screen, so it scrolls sideways"},
		},
	} {
		got := uiProblem(tc.in)
		if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", tc.want) {
			t.Errorf("uiProblem(%q)\n got %+v\nwant %+v", tc.in.Message, got, tc.want)
		}
	}
}
