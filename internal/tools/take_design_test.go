package tools

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func designSite(t *testing.T) *httptest.Server {
	t.Helper()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Paper</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="/assets/site.css"></head><body>
<header class="bar"><a href="/">Paper</a></header>
<main><section class="hero"><h1>Calm things, <em>made by hand</em></h1><p>A studio.</p><span class="dot"></span></section></main>
<footer>© Paper</footer></body></html>`)
		case "/assets/site.css":
			w.Header().Set("Content-Type", "text/css")
			fmt.Fprint(w, `@font-face { font-family: "Hand Serif"; src: url("./fonts/hand-serif.latin.woff2?v=2") format("woff2"); font-weight: 400; }
:root { --brand: #e2470d; --paper: #f6f1e7; --radius-card: 14px }
@media (prefers-color-scheme: dark) { :root { --paper: #0d0d0b } }
body { margin: 0; background: var(--paper); color: #222; font: 17px/1.6 Georgia, serif }
.bar { display: flex; padding: 16px 24px }
.hero { padding: 80px 24px }
h1 { font-family: "Hand Serif", Georgia, serif; font-size: 56px; margin: 0 }
em { color: var(--brand) }
.dot { display: inline-block; width: 12px; height: 12px; border-radius: 50%; background: var(--brand); animation: pulse 2s ease-in-out infinite }
@keyframes pulse { 50% { transform: scale(1.4) } }`)
		case "/assets/fonts/hand-serif.latin.woff2":
			w.Header().Set("Content-Type", "font/woff2")
			fmt.Fprint(w, "font bytes")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	return site
}

func TestTakeDesignSavesAKitInTheProject(t *testing.T) {
	needPageBrowser(t)
	site := designSite(t)
	cloneAsPublic(t, site)
	_, r := outsideSetup(t)

	res := run(t, r, "take_design", map[string]any{"url": site.URL})
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	root, _ := r.ProjectAbsPath("app")
	kitDir := filepath.Join(root, ".spinui", "reference", folderForSite(site.URL))
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(kitDir, rel))
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		return string(data)
	}

	tokens := read("tokens.css")
	for _, want := range []string{
		`font-family: "Hand Serif"`,
		`url("fonts/hand-serif.latin.woff2")`,
		"--brand: #e2470d;",
		"@media (prefers-color-scheme: dark) {\n  :root {\n    --paper: #0d0d0b;\n  }\n}",
	} {
		if !strings.Contains(tokens, want) {
			t.Errorf("tokens.css lacks %q:\n%s", want, tokens)
		}
	}
	if got := read("fonts/hand-serif.latin.woff2"); got != "font bytes" {
		t.Errorf("the font file: %q", got)
	}
	if motion := read("motion.css"); !strings.Contains(motion, "@keyframes pulse") {
		t.Errorf("motion.css:\n%s", motion)
	}
	outline := read("outline-desktop.md")
	for _, want := range []string{"## section.hero", `h1 "Calm things,"`, "56px", `em "made by hand"`, "color: #e2470d", "animation: pulse 2s ease-in-out infinite"} {
		if !strings.Contains(outline, want) {
			t.Errorf("outline-desktop.md lacks %q:\n%s", want, outline)
		}
	}
	if _, err := os.Stat(filepath.Join(kitDir, "outline-phone.md")); err != nil {
		t.Error(err)
	}
	kitMD := read("kit.md")
	for _, want := range []string{"# Design kit: ", "## Type", `"Hand Serif", weights 400: fonts/hand-serif.latin.woff2`, "## Motion", "pulse", "## Tokens"} {
		if !strings.Contains(kitMD, want) {
			t.Errorf("kit.md lacks %q:\n%s", want, kitMD)
		}
	}
	if !strings.Contains(read("site/index.html"), "Calm things") {
		t.Error("the site's own files go in site/")
	}

	// Out of git, and judged as the site's, not the project's.
	ignore, err := os.ReadFile(filepath.Join(root, ".spinui", "reference", ".gitignore"))
	if err != nil || !strings.Contains(string(ignore), "\n*\n") {
		t.Errorf(".gitignore: %q %v", ignore, err)
	}
	sitePage := "app/.spinui/reference/" + folderForSite(site.URL) + "/site/index.html"
	if got := r.ClonedFrom(sitePage); !strings.HasPrefix(got, site.URL) {
		t.Errorf("ClonedFrom(%s) = %q", sitePage, got)
	}
	if r.ClonedFrom("app/index.html") != "" {
		t.Error("the project's own pages aren't a copy")
	}

	for _, want := range []string{"Took the design of", "kit.md", "Hand Serif", "compare_design", "belong to its owner", "licence"} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("the result lacks %q:\n%s", want, res.Output)
		}
	}
	if len(res.Images) != 2 {
		t.Errorf("images: %d", len(res.Images))
	}
	if got := r.DesignReferences("app"); len(got) != 1 || got[0] != folderForSite(site.URL) {
		t.Errorf("DesignReferences: %q", got)
	}
}

func TestTakeDesignRefusesThisComputer(t *testing.T) {
	_, r := outsideSetup(t)
	res := run(t, r, "take_design", map[string]any{"url": "http://127.0.0.1:9/"})
	if res.Error == "" || !strings.Contains(res.Error, "public websites only") {
		t.Errorf("got %+v", res)
	}
}
