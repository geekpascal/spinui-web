package browser

import (
	"bytes"
	"context"
	"fmt"
	"image/jpeg"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// dialOnly treats the given servers as the public internet: a page can reach
// them. Any other address on this computer is refused as private, and the
// rest of the internet (Chrome's own requests, say) is offline.
func dialOnly(public ...*httptest.Server) func(ctx context.Context, network, addr string) (net.Conn, error) {
	ok := map[string]bool{}
	for _, s := range public {
		ok[s.Listener.Addr().String()] = true
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if ok[addr] {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
		if host, _, _ := net.SplitHostPort(addr); host == "localhost" || net.ParseIP(host).IsLoopback() {
			return nil, fmt.Errorf("%w: %s", ErrBlocked, addr)
		}
		return nil, fmt.Errorf("%s: offline in tests", addr)
	}
}

const kitePage = `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Kite</title>
<style>
:root { --brand: #635bff; --pill: 999px; }
body { margin: 0; font-family: Georgia, serif; font-size: 18px; line-height: 1.5; color: #1a1f36; background: #f6f9fc; }
h1 { font-family: Arial, sans-serif; font-size: 56px; font-weight: 700; letter-spacing: -1px; line-height: 1.1; margin: 40px; }
.cta { background: var(--brand); color: #fff; border: 0; border-radius: var(--pill); padding: 12px 20px;
  font: 600 16px Arial, sans-serif; box-shadow: 0 2px 6px rgba(0, 0, 0, .2); transition: background-color .2s ease; margin: 0 40px; }
.cta:hover { background: #4b45c6; }
header { border-bottom: 1px solid #e5edf5; padding: 8px 40px; }
</style></head><body>
<header>Kite</header>
<h1>Payments for kites</h1>
<p style="margin:40px">Fly further, for less.</p>
<button class="cta">Get started</button>
</body></html>`

func lookAt(t *testing.T, pageURL string, opts LookOptions) (*Look, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return LookAt(ctx, pageURL, opts)
}

func TestLookAtReadsTheDesignAndAButtonsHover(t *testing.T) {
	needBrowser(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, kitePage)
	}))
	t.Cleanup(srv.Close)

	look, err := lookAt(t, srv.URL+"/", LookOptions{Dial: dialOnly(srv), Text: "get started"})
	if err != nil {
		t.Fatal(err)
	}
	if look.URL != srv.URL+"/" {
		t.Errorf("URL %q", look.URL)
	}
	if len(look.Views) != 2 {
		t.Fatalf("%d views", len(look.Views))
	}
	for i, want := range []int{1280, 390} {
		img, err := jpeg.Decode(bytes.NewReader(look.Views[i].Screenshot))
		if err != nil {
			t.Fatalf("%s screenshot: %v", look.Views[i].Viewport.Name, err)
		}
		if w := img.Bounds().Dx(); w != want {
			t.Errorf("%s screenshot is %dpx wide", look.Views[i].Viewport.Name, w)
		}
	}

	d := look.Design
	if d == nil {
		t.Fatal("no design")
	}
	if d.Title != "Kite" || !strings.Contains(d.Body.Font, "Georgia") || d.Body.Background != "#f6f9fc" || d.Body.Color != "#1a1f36" {
		t.Errorf("title and body: %q %+v", d.Title, d.Body)
	}
	if len(d.Headings) == 0 || d.Headings[0].Tag != "h1" || d.Headings[0].Size != "56px" || d.Headings[0].LetterSpacing != "-1px" || d.Headings[0].Weight != "700" {
		t.Errorf("headings: %+v", d.Headings)
	}
	if !slices.ContainsFunc(d.Vars, func(v []string) bool { return len(v) == 2 && v[0] == "--brand" && v[1] == "#635bff" }) {
		t.Errorf("vars: %v", d.Vars)
	}
	if !slices.ContainsFunc(d.Radii, func(c Count) bool { return c.Value == "999px" }) {
		t.Errorf("radii: %+v", d.Radii)
	}
	if len(d.Borders) != 1 || d.Borders[0] != (Count{Value: "1px solid #e5edf5", Count: 1}) {
		t.Errorf("borders: %+v", d.Borders)
	}
	if d.VarCount != 2 {
		t.Errorf("%d vars", d.VarCount)
	}
	if len(d.Buttons) != 1 || d.Buttons[0].Text != "Get started" {
		t.Errorf("buttons: %+v", d.Buttons)
	}
	if len(d.Fonts) < 2 || !slices.ContainsFunc(d.Fonts, func(f Share) bool { return f.Value == "Arial" && slices.Contains(f.Weights, "600") }) {
		t.Errorf("fonts: %+v", d.Fonts)
	}

	el := look.Element
	if el == nil {
		t.Fatalf("no element: %s", look.Missing)
	}
	want := map[string]string{
		"background-color": "#635bff", "color": "#ffffff", "border-radius": "999px", "padding": "12px 20px",
		"font-weight": "600", "font-size": "16px", "border": "none",
	}
	for k, v := range want {
		if el.Styles[k] != v {
			t.Errorf("%s: %q, want %q", k, el.Styles[k], v)
		}
	}
	if el.Tag != "button" || el.Text != "Get started" || el.Path != "button.cta" {
		t.Errorf("element %s %q %s", el.Tag, el.Text, el.Path)
	}
	if !strings.Contains(el.Styles["box-shadow"], "#000000 at 20%") {
		t.Errorf("box-shadow %q", el.Styles["box-shadow"])
	}
	if got := el.Hover["background-color"]; got != [2]string{"#635bff", "#4b45c6"} {
		t.Errorf("hover: %v", el.Hover)
	}
	if len(el.Shot) == 0 || len(el.HoverShot) == 0 || bytes.Equal(el.Shot, el.HoverShot) {
		t.Errorf("close-ups: %d and %d bytes", len(el.Shot), len(el.HoverShot))
	}
	if len(look.Blocked) != 0 {
		t.Errorf("blocked %v", look.Blocked)
	}
}

func TestLookAtSaysWhenTheElementIsntThere(t *testing.T) {
	needBrowser(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, kitePage)
	}))
	t.Cleanup(srv.Close)
	look, err := lookAt(t, srv.URL+"/", LookOptions{Dial: dialOnly(srv), Views: []Viewport{Desktop}, Selector: ".pricing"})
	if err != nil {
		t.Fatal(err)
	}
	if look.Element != nil || look.Missing != "nothing on the page matches .pricing" {
		t.Errorf("element %+v, missing %q", look.Element, look.Missing)
	}
}

// A page from the internet can't reach this computer or the local network:
// not by redirecting the browser there, and not with an image, a stylesheet
// or a script's fetch.
func TestLookAtNeverReachesAPrivateAddress(t *testing.T) {
	needBrowser(t)
	var hits atomic.Int32
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprint(w, "the router's admin page")
	}))
	t.Cleanup(private.Close)
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	t.Cleanup(secure.Close)

	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/go":
			http.Redirect(w, r, private.URL+"/admin", http.StatusFound)
		case "/go-secure":
			http.Redirect(w, r, secure.URL+"/admin", http.StatusFound)
		default:
			fmt.Fprintf(w, `<!doctype html><html><head><title>Public</title>
				<link rel="stylesheet" href="%[1]s/style.css"></head><body>
				<h1>Hello</h1><img src="%[1]s/pixel.png" alt=""><img src="%[2]s/pixel.png" alt="">
				<script>fetch(%[1]q + "/api").catch(() => {}); new Image().src = %[2]q + "/beacon";</script>
				</body></html>`, private.URL, secure.URL)
		}
	}))
	t.Cleanup(public.Close)
	opts := LookOptions{Dial: dialOnly(public), Views: []Viewport{Desktop}}

	look, err := lookAt(t, public.URL+"/", opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*httptest.Server{private, secure} {
		if !slices.Contains(look.Blocked, s.Listener.Addr().String()) {
			t.Errorf("blocked %v, want %s in it", look.Blocked, s.Listener.Addr())
		}
	}
	for _, path := range []string{"/go", "/go-secure"} {
		_, err := lookAt(t, public.URL+path, opts)
		if err == nil || !strings.Contains(err.Error(), "private network") {
			t.Errorf("%s: %v", path, err)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the private servers got %d requests", n)
	}
}

const partsPage = `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Parts</title>
<style>
body { margin: 0; font: 16px/1.5 Arial, sans-serif; color: #222222; }
header { position: sticky; top: 0; display: flex; justify-content: space-between; align-items: center; padding: 16px 40px; background: #ffffff; }
#features { padding: 64px 40px; background: #f4f4f8; }
.grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 24px; max-width: 960px; margin: 0 auto; }
.card { background: #ffffff; border-radius: 12px; padding: 24px; box-shadow: 0 1px 2px rgba(0, 0, 0, .1); transition: box-shadow .2s; }
.card:hover { box-shadow: 0 8px 24px rgba(0, 0, 0, .15); }
footer { padding: 40px; background: #111111; color: #eeeeee; }
</style></head><body>
<header><a class="logo" href="#">Kite</a><nav><a href="#features">Features</a> <a href="#">Pricing</a></nav></header>
<section id="features"><h2>Why Kite</h2><div class="grid">
  <div class="card"><h3>Fast</h3><p>Up in a minute.</p></div>
  <div class="card"><h3>Light</h3><p>Folds into a bag.</p></div>
  <div class="card"><h3>Strong</h3><p>Flies in any wind.</p></div>
</div></section>
<footer>Kite, 2026</footer>
</body></html>`

// Any part of a page can be looked at closely, not only a button: the page's
// parts come with selectors, and a grid or a card gives its layout, what's
// inside it and its hover.
func TestLookAtAnyPartOfThePage(t *testing.T) {
	needBrowser(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, partsPage)
	}))
	t.Cleanup(srv.Close)
	opts := LookOptions{Dial: dialOnly(srv), Views: []Viewport{Desktop}, Selector: ".grid"}

	look, err := lookAt(t, srv.URL+"/", opts)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range look.Design.Parts {
		got = append(got, fmt.Sprintf("%s|%s|%s|%s|%s|%s", p.Selector, p.Position, p.Background, p.Layout, p.Inside, p.Heading))
	}
	want := []string{
		"header|sticky|#ffffff|flex row|1 × a.logo, 1 × nav|",
		"#features||#f4f4f8||1 × h2, 1 × div.grid|Why Kite",
		"footer||#111111|||",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("parts:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	el := look.Element
	if el == nil {
		t.Fatalf("no element: %s", look.Missing)
	}
	if el.Path != "div.grid" || el.Inside != "3 × div.card" {
		t.Errorf("path %q, inside %q", el.Path, el.Inside)
	}
	if el.Styles["display"] != "grid" || len(strings.Fields(el.Styles["grid-template-columns"])) != 3 ||
		el.Styles["gap"] != "24px" || el.Styles["max-width"] != "960px" {
		t.Errorf("grid styles: %v", el.Styles)
	}

	opts.Selector = ".card"
	look, err = lookAt(t, srv.URL+"/", opts)
	if err != nil {
		t.Fatal(err)
	}
	if el := look.Element; el == nil || el.Path != "div.card:nth-of-type(1)" || el.Styles["border-radius"] != "12px" ||
		el.Hover["box-shadow"] != [2]string{"#000000 at 10% 0px 1px 2px 0px", "#000000 at 15% 0px 8px 24px 0px"} {
		t.Errorf("card: %+v", el)
	}
}
