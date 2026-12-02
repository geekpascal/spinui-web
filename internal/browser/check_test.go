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
	"/clean.html": head + `</head><body>
		<header><nav><a href="#a">Features</a> <a href="#b">Pricing</a></nav></header>
		<h1>Blood Tracker</h1>
		<button style="background:#e11d48;color:#fff;border:0;padding:8px">
		  <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor"><circle cx="8" cy="8" r="6"/></svg> Launch
		</button>
		<p>Track every reading.</p></body></html>`,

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
