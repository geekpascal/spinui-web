package browser

import (
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// A site styled the usual ways: its own stylesheets, a <style> in the
// page, and a library's stylesheet from another site. Line numbers matter:
// the fixes name them.
var fixFiles = map[string]string{
	"/css/contrast.css": `body { margin: 0; font-family: sans-serif; background: #fff; }

.lead {
  font-size: 16px;
  color: #9a9a9a;
}
.panel { color: #a3a3a3; }
`,
	"/contrast.html": `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Contrast</title>
<link rel="stylesheet" href="/css/contrast.css">
<style>
.note { color: #b0b0b0; }
</style></head><body>
<p class="lead">A lead paragraph in a grey that is too light.</p>
<div class="panel"><p class="inside">Text in a panel takes its colour from the panel.</p></div>
<p class="note">A note styled in the page's own style tag.</p>
</body></html>`,

	"/css/own.css": `body { margin: 0; font-family: sans-serif; }
.faded { opacity: 0.4; }
`,
	"/cdn.html": `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>CDN</title>
<link rel="stylesheet" href="CDN/lib.css">
<link rel="stylesheet" href="/css/own.css">
</head><body>
<p class="btn">Text styled by a library stylesheet from another site.</p>
<div class="faded"><p>Faded text that is dark enough but drawn at 40% opacity.</p></div>
</body></html>`,

	"/css/small.css": `html { font-size: 16px; }
.fine {
  font: 10px/1.4 sans-serif;
}
.meta { font-size: 0.625rem; }
`,
	"/small.html": `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Small</title>
<link rel="stylesheet" href="/css/small.css">
</head><body><h1>Pricing</h1>
<p class="fine">Prices include VAT and can change at any time without notice.</p>
<p><span class="meta">Updated every morning from the latest fares.</span></p>
</body></html>`,

	"/css/layout.css": `body { margin: 0; font-family: sans-serif; font-size: 16px; }
.card {
  height: 40px;
  overflow: hidden;
  width: 260px;
  line-height: 20px;
}
.pull { margin: -30px 0 0; }
.hero { width: 300px; height: 300px; display: block; margin-top: 40px; }
section { margin: 40px 0; }
`,
	"/layout.html": `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Layout</title>
<link rel="stylesheet" href="/css/layout.css">
</head><body>
<section><div class="card">Line one of the card goes on for a while. Line two runs on too. Line three is hidden.</div></section>
<section><p>The paragraph above the pulled one, with its own words.</p><p class="pull">Pulled up over the text above it.</p></section>
<img class="hero" src="/wide.png" alt="Porto">
</body></html>`,

	"/css/phone.css": `body { margin: 0; font-family: sans-serif; }
.wide { width: 800px; background: #eee; }
.dots a { display: inline-block; width: 10px; height: 10px; background: #333; margin: 0 2px; }
.tags a { font-size: 12px; }
`,
	"/phone.html": `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Phone</title>
<link rel="stylesheet" href="/css/phone.css">
</head><body><h1>Trips</h1>
<div class="wide">A box wider than a phone.</div>
<div class="dots"><a href="/1" aria-label="Slide 1"></a><a href="/2" aria-label="Slide 2"></a><a href="/3" aria-label="Slide 3"></a></div>
<p class="tags"><a href="/a">a</a> <a href="/b">b</a> <a href="/c">c</a></p>
</body></html>`,

	"/css/plans.css": `body { margin: 0; font-family: sans-serif; }
.plans {
  display: flex;
  gap: 16px;
}
.plan { min-width: 220px; }
`,
	"/plans.html": `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Plans</title>
<link rel="stylesheet" href="/css/plans.css">
</head><body><h1>Plans</h1>
<div class="plans"><div class="plan">Solo</div><div class="plan">Group</div></div>
</body></html>`,

	"/grid.html": `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Grid</title>
<style>
body { margin: 0; font-family: sans-serif; }
.cards { display: grid; grid-template-columns: repeat(3, 200px); gap: 12px; }
</style></head><body><h1>Trips</h1>
<div class="cards"><div>Porto</div><div>Lisbon</div><div>Faro</div></div>
</body></html>`,
}

func fixSite(t *testing.T) string {
	t.Helper()
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(".btn { color: #bbbbbb; }\n"))
	}))
	t.Cleanup(cdn.Close)
	pic := widePNG()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wide.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pic)
			return
		}
		body, ok := fixFiles[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, ".css") {
			w.Header().Set("Content-Type", "text/css")
		} else {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(body, "CDN", cdn.URL)))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// wantFix finds a problem whose fix says want, or fails.
func wantFix(t *testing.T, rep *Report, kind, want string) *Problem {
	t.Helper()
	p := findProblem(rep, kind, want)
	if p == nil {
		t.Errorf("no %s fix saying %q:%s", kind, want, dump(rep))
	}
	return p
}

var (
	newColour = regexp.MustCompile(`color: (#[0-9a-f]{6})(?: \})? \((\d\.\d):1 on #ffffff\)`)
	grows     = regexp.MustCompile(`\(it grows to the (\d+)px its content needs\)`)
)

// passes checks that the colour a fix suggests reaches 4.5:1 on white, as
// it says, and isn't far past it: the nearest colour that passes.
func passes(t *testing.T, p *Problem) {
	t.Helper()
	if p == nil {
		return
	}
	m := newColour.FindStringSubmatch(p.Message)
	if m == nil {
		t.Errorf("no colour in the fix: %s", p.Message)
		return
	}
	r := contrastHex(m[1], "#ffffff")
	if said, _ := strconv.ParseFloat(m[2], 64); r < 4.5 || r > 5.2 || math.Floor(r*10)/10 != said {
		t.Errorf("%s is %.2f:1 on white, but the fix says %s:1 and should be just past 4.5:1: %s", m[1], r, m[2], p.Message)
	}
}

func contrastHex(a, b string) float64 {
	lum := func(h string) float64 {
		var c [3]float64
		for i := range c {
			v, _ := strconv.ParseUint(h[1+2*i:3+2*i], 16, 8)
			c[i] = float64(v) / 255
			if c[i] <= 0.03928 {
				c[i] /= 12.92
			} else {
				c[i] = math.Pow((c[i]+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	}
	l1, l2 := lum(a), lum(b)
	return (math.Max(l1, l2) + 0.05) / (math.Min(l1, l2) + 0.05)
}

func TestCheckFixesNameTheRuleAndAColourThatPasses(t *testing.T) {
	needBrowser(t)
	site := fixSite(t)
	rep := check(t, site+"/contrast.html", Desktop)
	// An external stylesheet, a colour inherited from a parent's rule, and a
	// <style> in the page, each at its line.
	passes(t, wantFix(t, rep, "low-contrast", "#9a9a9a on #ffffff is 2.8:1, below the 4.5:1 that text this size needs. Fix: in css/contrast.css:5 (.lead), change color: #9a9a9a to color: #"))
	passes(t, wantFix(t, rep, "low-contrast", "Fix: in css/contrast.css:7 (.panel, inherited by p.inside), change color: #a3a3a3 to color: #"))
	passes(t, wantFix(t, rep, "low-contrast", "Fix: in contrast.html:5 (.note), change color: #b0b0b0 to color: #"))

	// A rule from another site's stylesheet is overridden in the page's own
	// CSS, and text that's dark enough but faded is given its opacity back.
	rep = check(t, site+"/cdn.html", Desktop)
	passes(t, wantFix(t, rep, "low-contrast", " sets color: #bbbbbb: override it in css/own.css, loaded after it: .btn { color: #"))
	if p := wantFix(t, rep, "low-contrast", "Fix: in css/own.css:2 (.faded), change opacity: 0.4 to opacity: 1"); p != nil && strings.Contains(p.Message, "color:") {
		t.Errorf("faded text dark enough at full opacity needs only its opacity back: %s", p.Message)
	}
}

func TestCheckFixesNameTheRuleForSizes(t *testing.T) {
	needBrowser(t)
	site := fixSite(t)
	// A size in the font shorthand, and one in rem, stay in their own terms.
	rep := check(t, site+"/small.html", Desktop)
	wantFix(t, rep, "small-text", "Fix: in css/small.css:3 (.fine), change font: 10px/1.4 sans-serif so its font-size is 12px; "+
		"in css/small.css:5 (.meta), change font-size: 0.625rem to font-size: 0.75rem")

	rep = check(t, site+"/layout.html", Desktop)
	// The height three lines need depends on the fonts: 59px on macOS, 58px
	// on Linux.
	if p := wantFix(t, rep, "clipped", "Fix: in css/layout.css:3 (.card), change height: 40px to min-height: 40px (it grows to the "); p != nil {
		px := 0
		if m := grows.FindStringSubmatch(p.Message); m != nil {
			px, _ = strconv.Atoi(m[1])
		}
		if px < 55 || px > 65 {
			t.Errorf("the card's three lines need about 60px: %s", p.Message)
		}
	}
	wantFix(t, rep, "overlap", `because p.pull has margin-top: -30px. Fix: in css/layout.css:8 (.pull), change margin: -30px 0 0 so its margin-top is 0`)
	wantFix(t, rep, "stretched", "Fix: in css/layout.css:9 (.hero), add object-fit: cover (it keeps its shape and crops to fit)")

	rep = check(t, site+"/phone.html", Phone)
	wantFix(t, rep, "overflow", "Fix: in css/phone.css:2 (.wide), add max-width: 100% next to width: 800px")
	// A box gets a min size; an inline link, padding.
	wantFix(t, rep, "tap-target", "Fix: in css/phone.css:3 (.dots a), add min-width: 24px; min-height: 24px; in css/phone.css:4 (.tags a), add padding: ")

	// Boxes in a row that doesn't wrap: the row is what to fix.
	rep = check(t, site+"/plans.html", Phone)
	wantFix(t, rep, "overflow", "Fix: in css/plans.css:2 (.plans), add flex-wrap: wrap (its boxes go onto a new line on a phone)")

	// Grid columns of a fixed size fold onto new rows instead.
	rep = check(t, site+"/grid.html", Phone)
	wantFix(t, rep, "overflow", "Fix: in grid.html:5 (.cards), change grid-template-columns: repeat(3, 200px) to grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr))")
}
