package tools

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/browser"
)

// The kit holds the site's icons and drawings as files and a picture of
// each section, and says how its pictures are shown, what changes under
// the pointer and how all of it comes into the project.
func TestTakeDesignSavesIconsDrawingsAndSections(t *testing.T) {
	needPageBrowser(t)
	photo, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Kiln</title><meta name="viewport" content="width=device-width, initial-scale=1">
<style>body { margin: 0; font: 17px/1.6 Georgia, serif } section { padding: 60px 24px; min-height: 600px } .lucide { color: #e2470d }
.shot { width: 240px; height: 160px; object-fit: cover; border-radius: 12px; transform: rotate(-3deg) } a { transition: color .2s } a:hover { color: #e2470d }</style></head><body>
<section class="hero"><h1>Kiln</h1><a href="/shop"><svg class="lucide lucide-arrow-right" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M5 12h14"/><path d="m12 5 7 7-7 7"/></svg> Shop</a>
<svg class="doodle" width="160" height="90" viewBox="0 0 160 90"><path d="M5 80C40 10 90 10 155 80" fill="none" stroke="#1c9a52" stroke-width="3"/></svg></section>
<section class="work"><h2>Work</h2><img class="shot" src="/cup.png" alt="A cup"></section></body></html>`)
		case "/cup.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(photo)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	cloneAsPublic(t, site)
	_, r := outsideSetup(t)

	res := run(t, r, "take_design", map[string]any{"url": site.URL})
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	root, _ := r.ProjectAbsPath("app")
	kitDir := filepath.Join(root, ".spinui", "reference", folderForSite(site.URL))
	for _, f := range []string{"icons/arrow-right.svg", "drawings/doodle.svg", "sections/01-kiln.jpg", "sections/02-work.jpg", "icons.jpg"} {
		if fi, err := os.Stat(filepath.Join(kitDir, f)); err != nil || fi.Size() == 0 {
			t.Errorf("the kit has no %s: %v", f, err)
		}
	}
	for _, want := range []string{
		"from Lucide, by the page's own class names: the package lucide-react",
		"lines 2px thick with round ends, on a 24 grid",
		"corner radius 12px, tilted -3deg",
		"site/cup.png",
		"drawings/doodle.svg, 160×90",
		"Under the pointer",
		"#e2470d; over color 0.2s",
		"put an icon everywhere the site has one",
		"Never an empty box",
		"copy their icons and images too",
		"sections/01-kiln.jpg",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("the result lacks %q:\n%s", want, res.Output)
		}
	}
	if last := res.Images[len(res.Images)-1].Path; !strings.Contains(last, "icons and drawings") {
		t.Errorf("the last picture should be of the icons: %q", last)
	}
}

func TestCompareDesignNamesThePartsNotCompared(t *testing.T) {
	m := &browser.StyleMatch{Reference: "https://example.com", Views: []browser.MatchView{{Viewport: browser.Desktop}},
		Unseen: []browser.KitSection{{Name: "section.hero", Heading: "Calm things", Y: 0}, {Name: "footer", Y: 2400}}}
	out := compareDesignResult(m, "index.html").Output
	if !strings.Contains(out, `Parts of the reference not compared: section.hero ("Calm things") at y 0; footer at y 2400.`) {
		t.Errorf("%s", out)
	}
}
