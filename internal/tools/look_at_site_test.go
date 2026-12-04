package tools

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"spinui/internal/browser"
)

// look_at_site opens public websites only: this computer, the local network
// and other kinds of address are refused before a browser starts.
func TestLookAtSiteRefusesThisComputerAndPrivateNetworks(t *testing.T) {
	_, r := outsideSetup(t)
	for _, u := range []string{
		"http://localhost:5173/", "127.0.0.1:8080", "http://192.168.1.1/", "http://10.0.0.2/admin",
		"http://169.254.169.254/latest/meta-data/", "http://[::1]/", "http://printer.local/",
		"file:///etc/passwd", "ftp://example.com/", "http://user:pass@example.com/",
	} {
		res := run(t, r, "look_at_site", map[string]any{"url": u})
		if !strings.Contains(res.Error, "public websites only") {
			t.Errorf("%s: %q", u, res.Error)
		}
	}
	if res := run(t, r, "look_at_site", map[string]any{}); !strings.Contains(res.Error, "url is required") {
		t.Errorf("no url: %q", res.Error)
	}
}

// The browser's connections are refused for a name or an address on this
// computer, in a way its proxy can tell from a network that's down.
func TestPublicDialRefusesThisComputer(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:80", "[::1]:443", "localhost:8080", "10.1.2.3:80", "169.254.169.254:80"} {
		c, err := publicDial(context.Background(), "tcp", addr)
		if c != nil {
			c.Close()
		}
		if !errors.Is(err, browser.ErrBlocked) {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

// lookAsPublic lets look_at_site open srv as if it were on the internet,
// while every other address on this computer stays private.
func lookAsPublic(t *testing.T, srv *httptest.Server) {
	t.Helper()
	saved := siteAccess
	t.Cleanup(func() { siteAccess = saved })
	public := srv.Listener.Addr().String()
	siteAccess.check = func(raw string) error {
		if strings.HasPrefix(raw, srv.URL) {
			return nil
		}
		return validateFetchURL(raw)
	}
	siteAccess.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == public {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
		if host, _, _ := net.SplitHostPort(addr); host == "localhost" || net.ParseIP(host).IsLoopback() {
			return nil, fmt.Errorf("%w: %s", browser.ErrBlocked, addr)
		}
		return nil, fmt.Errorf("%s: offline in tests", addr)
	}
}

func TestLookAtSiteDescribesThePageAndAButton(t *testing.T) {
	needPageBrowser(t)
	var hits atomic.Int32
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	t.Cleanup(private.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Kite</title>
<style>
:root { --brand: #635bff; }
body { margin: 0; font: 18px/1.5 Georgia, serif; color: #1a1f36; background: #f6f9fc; }
h1 { font: 700 56px/1.1 Arial, sans-serif; letter-spacing: -1px; margin: 40px; }
.cta { background: var(--brand); color: #fff; border: 0; border-radius: 8px; padding: 12px 20px; margin: 0 40px;
  font: 600 16px Arial, sans-serif; transition: background-color .2s; }
.cta:hover { background: #4b45c6; }
</style></head><body><h1>Payments for kites</h1>
<a class="cta" href="#">Get started</a><img src="%s/tracker.gif" alt=""></body></html>`, private.URL)
	}))
	t.Cleanup(srv.Close)
	lookAsPublic(t, srv)
	_, r := outsideSetup(t)

	res := run(t, r, "look_at_site", map[string]any{"url": srv.URL + "/", "text": "Get started"})
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	for _, want := range []string{
		`Looked at ` + srv.URL + `/ ("Kite") at desktop (1280×800) and phone (390×844).`,
		"- body: Georgia, serif 18px/27px, weight 400, #1a1f36 on #f6f9fc\n",
		`- h1 "Payments for kites": Arial, sans-serif 56px/61.6px, weight 700, letter-spacing -1px, #1a1f36` + "\n",
		"--brand: #635bff",
		`- <a> "Get started": #ffffff on #635bff, Arial 16px weight 600, padding 12px 20px, radius 8px`,
		"\nThe element: <a> \"Get started\" (a.cta), ",
		"- background-color: #635bff\n- font-family: Arial, sans-serif\n",
		"On hover:\n- background-color: #635bff → #4b45c6\n",
		"SpinUI blocked it: " + private.Listener.Addr().String(),
		"Don't copy the site's logo, images or text",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("the result doesn't say %q:\n%s", want, res.Output)
		}
	}
	var labels []string
	for _, img := range res.Images {
		labels = append(labels, img.Path)
		if img.MimeType != "image/jpeg" || !strings.HasPrefix(img.DataURL, "data:image/jpeg;base64,") {
			t.Errorf("%s: %s", img.Path, img.MimeType)
		}
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	if got, want := strings.Join(labels, " | "), host+" at desktop size | "+host+" at phone size | the element up close | the element on hover"; got != want {
		t.Errorf("pictures %q, want %q", got, want)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the private server got %d requests", n)
	}
}

// The result lists the page's parts with their selectors, and says how a
// section is laid out and what's in it.
func TestLookResultListsThePartsOfThePage(t *testing.T) {
	res := lookResult(&browser.Look{
		URL: "https://kite.example/",
		Design: &browser.Design{Title: "Kite", Parts: []browser.Part{
			{Selector: "header", Top: 0, Height: 64, Position: "sticky", Background: "#ffffff", Layout: "flex row", Inside: "1 × a.logo, 1 × nav"},
			{Selector: "#features", Top: 64, Height: 480, Background: "#f4f4f8", Inside: "1 × h2, 1 × div.grid", Heading: "Why Kite"},
			{Selector: "footer", Top: 544, Height: 120},
		}},
		Element: &browser.Element{Tag: "div", Path: "div.grid", Inside: "3 × div.card", Styles: map[string]string{
			"size": "960×200", "display": "grid", "grid-template-columns": "304px 304px 304px", "gap": "24px", "max-width": "960px", "margin": "0px 160px",
		}},
	})
	for _, want := range []string{
		"\nParts of the page, top to bottom (pass a selector to look at one closely)\n" +
			"- header: at 0px, 64px tall, sticky, #ffffff, flex row, inside: 1 × a.logo, 1 × nav\n" +
			"- #features: at 64px, 480px tall, #f4f4f8, inside: 1 × h2, 1 × div.grid; \"Why Kite\"\n" +
			"- footer: at 544px, 120px tall\n",
		"\nThe element: <div> \"\" (div.grid), 960×200\n- inside: 3 × div.card\n" +
			"- display: grid\n- grid-template-columns: 304px 304px 304px\n- gap: 24px\n- max-width: 960px\n- margin: 0px 160px\n",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("the result doesn't say %q:\n%s", want, res.Output)
		}
	}
}
