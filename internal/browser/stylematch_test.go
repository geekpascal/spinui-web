package browser

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const matchCSS = `body { margin: 0; background: #f6f1e7; color: #222222; font: 17px/1.6 Georgia, serif }
%[1]s { padding: 80px 24px }
%[1]s h1 { margin: 0; font: 700 56px/1.1 "Courier New", monospace; letter-spacing: -1px; color: #e2470d }
.btn { display: inline-block; background: #e2470d; color: #ffffff; border-radius: 999px; padding: 12px 20px; text-decoration: none; transition: transform .3s cubic-bezier(.16, 1, .3, 1) }
.dot { display: inline-block; width: 12px; height: 12px; border-radius: 50%%; background: #e2470d; animation: pulse 2s cubic-bezier(.16, 1, .3, 1) infinite }
@keyframes pulse { 50%% { transform: scale(1.4) } }
%[2]s`

func matchSites(t *testing.T) (ref, page *httptest.Server) {
	t.Helper()
	ref = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<style>`+matchCSS+`</style></head><body><section class="hero"><h1>Making calm things</h1>
<p>A small studio for slow software, in a quiet corner of the internet.</p><a class="btn" href="/hello">Say hello</a> <span class="dot"></span></section></body></html>`, ".hero", "")
	}))
	t.Cleanup(ref.Close)
	page = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		extra := ""
		if r.URL.Path == "/off" {
			// Another font, size and colour, tighter padding, a square
			// button, and nothing moving.
			extra = `#intro { padding: 40px 24px } #intro h1 { font: 400 40px/1.1 Georgia, serif; color: #333333; letter-spacing: 0 }
.btn { border-radius: 4px; transition: none } .dot { animation: none }`
		}
		fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<style>`+matchCSS+`</style></head><body><main><div id="intro"><h1>Hi, I'm Ada</h1>
<p>I build small tools for people who read the manual, and I write about it.</p><a class="btn" href="/contact">Email me</a> <span class="dot"></span></div></main></body></html>`, "#intro", extra)
	}))
	t.Cleanup(page.Close)
	return ref, page
}

func TestMatchStylesFindsNoDifferenceInTheSameDesign(t *testing.T) {
	needBrowser(t)
	ref, page := matchSites(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	m, err := MatchStyles(ctx, ref.URL+"/", page.URL+"/same", []PartPair{{Name: "hero", Reference: ".hero", Page: "#intro"}}, MatchOptions{Dial: dialOnly(ref)})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Views) != 2 {
		t.Fatalf("views: %d", len(m.Views))
	}
	for _, v := range m.Views {
		pm := v.Parts[0]
		if pm.Problem != "" || len(pm.Diffs) > 0 {
			t.Errorf("%s: the same design, other words, should match: %q %q", v.Viewport.Name, pm.Problem, pm.Diffs)
		}
		joined := strings.Join(pm.Same, "\n")
		for _, want := range []string{"heading text: ", "56px", "body text: ", "colours: ", "button: ", "motion: ", "cubic-bezier(0.16, 1, 0.3, 1)"} {
			if !strings.Contains(joined, want) {
				t.Errorf("%s: what matches lacks %q:\n%s", v.Viewport.Name, want, joined)
			}
		}
		if len(pm.ReferenceShot) == 0 || len(pm.PageShot) == 0 {
			t.Errorf("%s: shots %d and %d bytes", v.Viewport.Name, len(pm.ReferenceShot), len(pm.PageShot))
		}
	}
	if m.Differences() != 0 {
		t.Errorf("differences: %d", m.Differences())
	}
}

func TestMatchStylesNamesWhatDiffers(t *testing.T) {
	needBrowser(t)
	ref, page := matchSites(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	m, err := MatchStyles(ctx, ref.URL+"/", page.URL+"/off", []PartPair{
		{Name: "hero", Reference: ".hero", Page: "#intro"},
		{Name: "missing", Reference: ".hero", Page: "#nope"},
	}, MatchOptions{Dial: dialOnly(ref), Views: []Viewport{Desktop}})
	if err != nil {
		t.Fatal(err)
	}
	hero := m.Views[0].Parts[0]
	diffs := strings.Join(hero.Diffs, "\n")
	for _, want := range []string{
		"heading text (\"Making calm things\" → \"Hi, I'm Ada\"): font ",
		"size 56px → 40px", "weight 700 → 400", "colour #e2470d → #333333", "letter spacing -1px → 0",
		"the part's box: ", "padding 80px 24px → 40px 24px",
		"button (", "corner radius 999px → 4px",
		"motion: nothing animates on the page's part; on the reference's 1 element does (pulse 2s)",
	} {
		if !strings.Contains(diffs, want) {
			t.Errorf("the differences lack %q:\n%s", want, diffs)
		}
	}
	// The font is the one the browser drew with, not the one named.
	if strings.Contains(diffs, "font Courier New → Courier New") || strings.Contains(diffs, "font monospace") {
		t.Errorf("fonts should be the drawn ones:\n%s", diffs)
	}
	if missing := m.Views[0].Parts[1]; !strings.Contains(missing.Problem, "on the page, nothing on the page matches #nope") {
		t.Errorf("problem: %q", missing.Problem)
	}
	if m.Differences() < 5 {
		t.Errorf("differences: %d", m.Differences())
	}
}

func TestColourDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		far  bool
	}{
		{"#ff6b2c", "#ff6b2c", false},
		{"#ff6b2c", "#fe6c2d", false},
		{"#ff6b2c", "#c53e0b", true},
		{"#edebe4", "#ffffff", true}, // a warm off-white is not white
		{"#edebe4", "#eeece5", false},
		{"#000000", "#00000080", true},
		{"#17160f1c", "#17160f1c", false},
		{"bad", "#ffffff", true},
	} {
		if got := colourDistance(c.a, c.b) > 6; got != c.far {
			t.Errorf("%s vs %s: distance %.1f", c.a, c.b, colourDistance(c.a, c.b))
		}
	}
}
