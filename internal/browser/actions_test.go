package browser

import (
	"bytes"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Pages whose problems only show in some state: with the menu open, while
// a card is hovered, in dark mode.
var statePages = map[string]string{
	// The menu opens fine-looking, but its script throws, and the open menu
	// is too wide for a phone.
	"/menu.html": head + `<style>
		.menu{position:absolute;top:60px;left:0;width:600px;background:#f4f4f4;padding:12px}
		.menu a{margin-right:12px}
		@media (min-width: 601px){.only-phone{display:none}}
		</style></head><body>
		<header><h1>Kitebird</h1><button class="menu-toggle" aria-label="Open menu">Menu</button> <button class="only-phone">More</button></header>
		<nav class="menu" hidden><a href="#">Trips</a><a href="#">Pricing</a><a href="#">About</a></nav>
		<script>
		document.querySelector(".menu-toggle").addEventListener("click", () => {
		  document.querySelector(".menu").hidden = false;
		  document.querySelector(".menu-close").focus(); // there is no close button
		});
		</script></body></html>`,

	// The tip that shows on hover is the colour of its card.
	"/hover.html": head + `<style>
		.card{width:240px;padding:16px;background:#fff8e1}.tip{display:none;color:#fff8e1}.card:hover .tip{display:block}
		</style></head><body><h1>Plans</h1>
		<div class="card"><h2>Group plan</h2><p class="tip">Hover tip text</p></div></body></html>`,

	// Fine in light mode; in dark mode the note is the page's own colour.
	"/dark.html": head + `<style>
		@media (prefers-color-scheme: dark){body{background:#111;color:#eee}.note{color:#151515}}
		</style></head><body><h1>Settings</h1><p class="note">Dark mode fine print</p></body></html>`,

	// A form that goes to a thank-you page, and a buy button under an
	// invisible overlay.
	"/form.html": head + `</head><body><h1>Join</h1>
		<form action="/thanks.html"><input id="email" name="email"></form></body></html>`,
	"/thanks.html":  head + `</head><body><h1>Thanks!</h1></body></html>`,
	"/covered.html": head + `<style>.overlay{position:fixed;inset:0}</style></head><body><h1>Shop</h1><button id="buy">Buy</button><div class="overlay"></div></body></html>`,
}

func stateServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := statePages[r.URL.Path]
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

func checkWith(t *testing.T, url string, opts Options, views ...Viewport) *Report {
	t.Helper()
	rep, err := CheckWith(t.Context(), url, views, opts)
	if err != nil {
		t.Fatalf("CheckWith(%s): %v", url, err)
	}
	return rep
}

func TestCheckFindsAMenuThatBreaksWhenOpened(t *testing.T) {
	needBrowser(t)
	srv := stateServer(t)
	closed := checkWith(t, srv.URL+"/menu.html", Options{}, Phone)
	if len(closed.Problems) != 0 {
		t.Fatalf("with the menu closed the page is fine, got:%s", dump(closed))
	}
	open := checkWith(t, srv.URL+"/menu.html", Options{Actions: []Action{{Do: "click", Selector: ".menu-toggle"}}}, Phone)
	if findProblem(open, "js-error", "focus") == nil {
		t.Errorf("missed the menu's script error:%s", dump(open))
	}
	if findProblem(open, "overflow", "") == nil {
		t.Errorf("missed the open menu running off the phone screen:%s", dump(open))
	}
}

func TestCheckReportsStepsThatCantBeDone(t *testing.T) {
	needBrowser(t)
	srv := stateServer(t)
	rep := checkWith(t, srv.URL+"/menu.html", Options{Actions: []Action{
		{Do: "click", Selector: "#nope"},
		{Do: "click", Selector: ".menu-toggle"},
	}}, Desktop)
	p := findProblem(rep, "action", "Step 1 (click #nope) couldn't be done: nothing on the page matches #nope, so step 2 wasn't either")
	if p == nil {
		t.Errorf("missed the step that couldn't be done:%s", dump(rep))
	}
	if findProblem(rep, "js-error", "") != nil {
		t.Errorf("step 2 opens the menu and must not run after step 1 failed:%s", dump(rep))
	}

	both := checkWith(t, srv.URL+"/menu.html", Options{Actions: []Action{{Do: "click", Selector: ".only-phone"}}})
	p = findProblem(both, "action", "is on the page but not shown at this size")
	if p == nil || strings.Join(p.Views, ",") != "desktop" {
		t.Errorf("a phone-only button can't be clicked on desktop only, got:%s", dump(both))
	}
}

func TestCheckHoversTypesAndPresses(t *testing.T) {
	needBrowser(t)
	srv := stateServer(t)
	hover := checkWith(t, srv.URL+"/hover.html", Options{Actions: []Action{{Do: "hover", Selector: ".card"}}}, Desktop)
	if findProblem(hover, "contrast", "Hover tip text") == nil {
		t.Errorf("missed the unreadable tip that shows on hover:%s", dump(hover))
	}

	form := checkWith(t, srv.URL+"/form.html", Options{Actions: []Action{
		{Do: "type", Selector: "#email", Text: "ana@example.com"},
		{Do: "press", Text: "Enter"},
	}}, Desktop)
	if got := form.Views[0].After; !strings.HasSuffix(got, "/thanks.html?email=ana%40example.com") {
		t.Errorf("after typing and pressing Enter the page should be the thank-you page, got %q", got)
	}
	if !strings.Contains(form.Views[0].Outline, "Thanks!") {
		t.Errorf("the check should be of the page the steps led to: %q", form.Views[0].Outline)
	}

	covered := checkWith(t, srv.URL+"/covered.html", Options{Actions: []Action{{Do: "click", Selector: "#buy"}}}, Desktop)
	if findProblem(covered, "covered", "#buy is covered by div.overlay") == nil {
		t.Errorf("missed the overlay on top of the button:%s", dump(covered))
	}
}

func TestCheckInDarkMode(t *testing.T) {
	needBrowser(t)
	srv := stateServer(t)
	if light := checkWith(t, srv.URL+"/dark.html", Options{}, Desktop); len(light.Problems) != 0 {
		t.Fatalf("in light mode the page is fine, got:%s", dump(light))
	}
	dark := checkWith(t, srv.URL+"/dark.html", Options{Dark: true}, Desktop)
	if findProblem(dark, "contrast", "Dark mode fine print") == nil {
		t.Errorf("missed the note you can't read in dark mode:%s", dump(dark))
	}
}

func TestCheckCropsTheScreenshot(t *testing.T) {
	needBrowser(t)
	srv := stateServer(t)
	rep := checkWith(t, srv.URL+"/menu.html", Options{Selector: ".menu-toggle"}, Desktop)
	img, err := jpeg.Decode(bytes.NewReader(rep.Views[0].Screenshot))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() > 200 || b.Dy() > 100 {
		t.Errorf("the screenshot should be cropped to the button, got %dx%d", b.Dx(), b.Dy())
	}
	missing := checkWith(t, srv.URL+"/menu.html", Options{Selector: "#pricing"}, Desktop)
	if findProblem(missing, "action", "Couldn't crop the screenshot to #pricing: nothing on the page matches #pricing, so it shows the whole page") == nil {
		t.Errorf("a crop that can't be done should say so:%s", dump(missing))
	}
}
