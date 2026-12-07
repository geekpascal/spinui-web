package browser

import (
	"bytes"
	"context"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const head = `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Test</title>
<style>body{margin:0;font-family:sans-serif;background:#fff;color:#111}</style>`

var pages = map[string]string{
	// A long page that scrolls smoothly, under a sticky red navbar.
	"/smooth.html": head + `
		<style>html{scroll-behavior:smooth} nav{position:sticky;top:0;height:64px;background:#e11d48;color:#fff}
		section{height:900px;border-top:1px solid #ddd}</style>
		</head><body><nav>Navbar</nav>` + strings.Repeat("<section><h2>Section</h2></section>", 12) + `</body></html>`,

	"/clean.html": head + `</head><body>
		<header><nav><a href="#a">Features</a> <a href="#b">Pricing</a></nav></header>
		<h1 id="a">Blood Tracker</h1>
		<button style="background:#e11d48;color:#fff;border:0;padding:8px">
		  <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"><circle cx="8" cy="8" r="6"/></svg> Launch
		</button>
		<p id="b">Track every reading.</p></body></html>`,

	// The bug from the screenshot: an icon button whose icon never shows.
	"/icons.html": head + `
		<style>.toggle{width:40px;height:40px;border-radius:50%;background:#eef6f4;border:1px solid #dde}</style>
		</head><body>
		<h1>Blood-Tracker</h1>
		<button class="toggle" aria-label="Toggle theme"><i data-lucide="moon"></i></button>
		<button class="same" style="background:#ffffff;color:#ffffff;border:1px solid #ccc;padding:6px">
		  <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"><path d="M2 2 L14 14"/></svg>
		</button>
		<a class="social" href="#"><i class="fa-brands fa-twitter"></i></a>
		</body></html>`,

	"/broken.html": head + `</head><body>
		<h1>Gallery</h1>
		<img class="hero" src="/missing-hero.jpg" alt="Hero photo" width="300" height="200">
		<script>window.addEventListener("load", () => { startCarousel(); });</script>
		</body></html>`,

	"/wide.html": head + `</head><body>
		<h1>Pricing</h1>
		<div class="plans" style="display:flex;gap:16px"><div style="min-width:300px">A</div><div style="min-width:300px">B</div></div>
		<p style="color:#fdfdfd">Hidden fine print</p>
		</body></html>`,

	"/noviewport.html": `<!doctype html><html><head><title>Old</title></head><body><h1>Hi</h1></body></html>`,

	// A small model's edit ran twice; the ticker's copy is meant to be there.
	"/twice.html": head + `</head><body>
		<h1>Blood-Tracker</h1>
		<div class="pricing"><h2>Pricing Plans</h2><div class="plan"><h3>Clinic</h3><p>Start with basic services for one clinic. $100/month</p></div></div>
		<div class="pricing"><h2>Pricing Plans</h2><div class="plan"><h3>Clinic</h3><p>Start with basic services for one clinic. $100/month</p></div></div>
		<div class="ticker"><ul><li><h4>Trusted by clinics</h4> across the country, from small labs to big hospitals.</li></ul></div>
		<div class="ticker" aria-hidden="true"><ul><li><h4>Trusted by clinics</h4> across the country, from small labs to big hospitals.</li></ul></div>
		</body></html>`,

	// Things a landing page hides on purpose, none of them a problem: colour
	// bars and dots drawn with empty <i>s, an arrow that shows on hover, the
	// text of closed tabs, a line that fades in after a delay, a tooltip, and
	// a section that fades in only while it's on screen.
	"/on-purpose.html": head + `<style>
		.strip{display:flex;height:8px;width:200px}.strip i.g{background:#16a34a}.strip i.r{background:#dc2626}
		.dots i{display:inline-block;width:8px;height:8px;border-radius:50%}.dots i.ok{background:#16a34a}
		.cell .arr{opacity:0;transition:opacity .2s}.cell:hover .arr{opacity:1}
		.col .desc{opacity:0;transition:opacity .3s}.col.is-active .desc{opacity:1}
		.term .line{opacity:0;transition:opacity .3s}.term.is-live .line{opacity:1}.term.is-live .line:nth-child(2){transition-delay:30s}
		.tip{position:absolute;opacity:0;pointer-events:none}
		.reveal{opacity:0;transition:opacity .2s}.reveal.visible{opacity:1}
		</style></head><body>
		<h1>Status</h1>
		<div class="strip"><i class="g" style="flex:62"></i><i class="r" style="flex:38"></i></div>
		<span class="dots"><i class="ok"></i> All good</span>
		<a class="cell" href="#">Docs <span class="arr">open them</span></a>
		<div class="col is-active"><h3>One</h3><p class="desc">The first column's text</p></div>
		<div class="col"><h3>Two</h3><p class="desc">The second column's text</p></div>
		<div class="term"><p class="line">npm run build</p><p class="line">Built in 2.1s</p></div>
		<span class="tip">Copied to clipboard</span>
		<div style="height:1600px"></div>
		<section class="reveal"><h2>Fades in on screen</h2></section>
		<script>
		  // After the first paint, so the second line really waits out its delay.
		  addEventListener("load", () => setTimeout(() => document.querySelector(".term").classList.add("is-live"), 50));
		  new IntersectionObserver((es) => es.forEach((e) => e.target.classList.toggle("visible", e.isIntersecting)))
		    .observe(document.querySelector(".reveal"));
		</script>
		</body></html>`,

	// Fade-ins whose trigger never fires, so the parts stay invisible.
	"/stuck.html": head + `<style>
		.reveal{opacity:0;transition:opacity .6s}.reveal.visible{opacity:1}
		.hero-title{opacity:0;animation:fadeInUp .3s forwards}
		[data-aos]{opacity:0}
		.badge{opacity:0;animation:pop .05s}@keyframes pop{from{opacity:0}to{opacity:1}}
		</style></head><body>
		<h1 class="hero-title">Blood-Tracker</h1>
		<p>Track every reading.</p>
		<section class="reveal"><h2>Features</h2><p>Charts for every reading.</p></section>
		<section class="reveal"><h2>Pricing</h2><p>Free for one clinic.</p></section>
		<div data-aos="fade-up"><h2>Testimonials</h2></div>
		<span class="badge">New this week</span>
		</body></html>`,
}

func testServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func needBrowser(t *testing.T) {
	t.Helper()
	if Find() == "" {
		t.Skip("no Chromium-based browser installed")
	}
	if testing.Short() {
		t.Skip("starts a real browser")
	}
}

func check(t *testing.T, url string, views ...Viewport) *Report {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rep, err := Check(ctx, url, views)
	if err != nil {
		t.Fatalf("Check(%s): %v", url, err)
	}
	return rep
}

func findProblem(rep *Report, kind, contains string) *Problem {
	for i := range rep.Problems {
		p := &rep.Problems[i]
		if p.Kind == kind && strings.Contains(p.Message+" "+p.Where, contains) {
			return p
		}
	}
	return nil
}

func dump(rep *Report) string {
	var b strings.Builder
	for _, p := range rep.Problems {
		b.WriteString("\n  " + p.Kind + ": " + p.Message + " @ " + p.Where + " " + strings.Join(p.Views, ","))
	}
	return b.String()
}

func TestCheckCleanPage(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/clean.html")
	if len(rep.Problems) != 0 {
		t.Fatalf("clean page reported problems:%s", dump(rep))
	}
	if len(rep.Views) != 2 {
		t.Fatalf("want desktop and phone views, got %d", len(rep.Views))
	}
	for _, v := range rep.Views {
		img, err := jpeg.Decode(bytes.NewReader(v.Screenshot))
		if err != nil {
			t.Fatalf("%s screenshot: %v", v.Viewport.Name, err)
		}
		if w := img.Bounds().Dx(); w != v.Viewport.Width {
			t.Errorf("%s screenshot is %dpx wide, want %d", v.Viewport.Name, w, v.Viewport.Width)
		}
		if !strings.Contains(v.Outline, "Blood Tracker") {
			t.Errorf("%s outline misses the h1: %q", v.Viewport.Name, v.Outline)
		}
	}
}

// On a page with scroll-behavior: smooth, the check's jumps (through the
// page, then back to the top) glided, and the screenshot was taken while
// the page was still on its way up: the sticky navbar wasn't at the top.
func TestCheckShowsTheTopOfASmoothScrollingPage(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/smooth.html", Desktop)
	img, err := jpeg.Decode(bytes.NewReader(rep.Views[0].Screenshot))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(Desktop.Width/2, 32).RGBA()
	if r>>8 < 180 || g>>8 > 90 || b>>8 > 110 {
		t.Fatalf("the top of the screenshot is rgb(%d,%d,%d), not the red navbar", r>>8, g>>8, b>>8)
	}
}

func TestCheckFindsInvisibleIcons(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/icons.html", Desktop)
	if p := findProblem(rep, "icon", `Lucide icon "moon" was never drawn`); p == nil || !strings.Contains(p.Where, "Toggle theme") {
		t.Errorf("missed the undrawn Lucide icon in the toggle button:%s", dump(rep))
	}
	if findProblem(rep, "icon", "same colour as its background") == nil {
		t.Errorf("missed the white-on-white icon:%s", dump(rep))
	}
	if findProblem(rep, "icon", "fa-twitter") == nil {
		t.Errorf("missed the Font Awesome icon with no stylesheet:%s", dump(rep))
	}
}

func TestCheckFindsBrokenImageAndScriptError(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/broken.html", Desktop)
	if findProblem(rep, "broken-image", "missing-hero.jpg") == nil {
		t.Errorf("missed the broken image:%s", dump(rep))
	}
	if findProblem(rep, "failed-request", "404") == nil {
		t.Errorf("missed the 404:%s", dump(rep))
	}
	if findProblem(rep, "js-error", "startCarousel") == nil {
		t.Errorf("missed the script error:%s", dump(rep))
	}
}

func TestCheckFindsPhoneOverflowAndFaintText(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/wide.html")
	p := findProblem(rep, "overflow", "scrolls sideways")
	if p == nil {
		t.Fatalf("missed the sideways scroll on a phone:%s", dump(rep))
	}
	if strings.Join(p.Views, ",") != "phone" {
		t.Errorf("overflow should be phone-only, got %v", p.Views)
	}
	if !strings.Contains(p.Where, "div.plans") && !strings.Contains(p.Where, "div") {
		t.Errorf("overflow should name the wide element, got %q", p.Where)
	}
	if findProblem(rep, "contrast", "Hidden fine print") == nil {
		t.Errorf("missed the near-white text:%s", dump(rep))
	}
}

func TestCheckFindsMissingViewportMeta(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/noviewport.html", Phone)
	if findProblem(rep, "viewport", "viewport") == nil {
		t.Errorf("missed the missing viewport tag:%s", dump(rep))
	}
}

func TestCheckFindsASectionThatIsThereTwice(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/twice.html", Desktop)
	var repeats []Problem
	for _, p := range rep.Problems {
		if p.Kind == "repeat" {
			repeats = append(repeats, p)
		}
	}
	if len(repeats) != 1 {
		t.Fatalf("want one repeat (the pricing, not the ticker's hidden copy), got %d:%s", len(repeats), dump(rep))
	}
	if !strings.Contains(repeats[0].Message, "Pricing Plans") || !strings.Contains(repeats[0].Where, "div.pricing") {
		t.Errorf("repeat should name the pricing block: %+v", repeats[0])
	}
}

func TestCheckReportsPageThatWontLoad(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	url := srv.URL + "/clean.html"
	srv.Close()
	rep := check(t, url, Desktop)
	if findProblem(rep, "load", "didn't load") == nil {
		t.Errorf("missed the refused connection:%s", dump(rep))
	}
}

func TestCheckLetsThingsHiddenOnPurposeGo(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/on-purpose.html")
	if len(rep.Problems) != 0 {
		t.Fatalf("things hidden on purpose were reported:%s", dump(rep))
	}
}

func TestCheckFindsPartsThatNeverShow(t *testing.T) {
	needBrowser(t)
	srv := testServer(t)
	rep := check(t, srv.URL+"/stuck.html")
	for _, want := range []struct{ name, text, fix string }{
		{"the reveal sections", `2 parts of the page never show: they wait at opacity 0 for a "visible" class`, `classList.add("visible")`},
		{"the missing @keyframes", "no @keyframes fadeInUp", "@keyframes fadeInUp {"},
		{"AOS that never loaded", `AOS (data-aos="fade-up") but AOS's script never loaded`, "AOS.init()"},
		{"the animation without forwards", `shows for a moment, then vanishes: the "pop" animation ends`, "animation-fill-mode: forwards"},
	} {
		p := findProblem(rep, "hidden", want.text)
		if p == nil {
			t.Errorf("missed %s:%s", want.name, dump(rep))
			continue
		}
		if !strings.Contains(p.Message, "Fix: ") || !strings.Contains(p.Message, want.fix) {
			t.Errorf("%s: the fix should mention %q, got %q", want.name, want.fix, p.Message)
		}
	}
	for _, p := range rep.Problems {
		if p.Kind != "hidden" {
			t.Errorf("only the parts that never show should be reported, got %s: %s", p.Kind, p.Message)
		}
	}
}
