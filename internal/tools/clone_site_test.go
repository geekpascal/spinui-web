package tools

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"spinui/internal/browser"
)

// cloneAsPublic lets clone_site reach the given servers as if they were on
// the internet, while every other address on this computer stays private.
func cloneAsPublic(t *testing.T, servers ...*httptest.Server) {
	t.Helper()
	saved := siteAccess
	t.Cleanup(func() { siteAccess = saved })
	public := map[string]bool{}
	for _, s := range servers {
		public[s.Listener.Addr().String()] = true
	}
	siteAccess.check = func(raw string) error {
		for _, s := range servers {
			if strings.HasPrefix(raw, s.URL) {
				return nil
			}
		}
		return validateFetchURL(raw)
	}
	siteAccess.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if public[addr] {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
		if host, _, _ := net.SplitHostPort(addr); host == "localhost" || net.ParseIP(host).IsLoopback() {
			return nil, fmt.Errorf("%w: %s", browser.ErrBlocked, addr)
		}
		return nil, fmt.Errorf("%s: offline in tests", addr)
	}
}

func TestCloneSiteCopiesTheSiteAndComparesIt(t *testing.T) {
	needPageBrowser(t)
	cdn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/doodle.svg" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="60"><path d="M5 50 Q 60 0 115 50" stroke="#e2470d" stroke-width="6" fill="none"/></svg>`)
	}))
	t.Cleanup(cdn.Close)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>Ileri</title>
<link rel="stylesheet" href="/site.css">
<script defer src="https://scripts.brimble.io/analytics/brimble.js"></script>
</head><body><h1>I love building <em>hard things</em></h1><img src="%s/doodle.svg" alt=""></body></html>`, cdn.URL)
		case "/site.css":
			w.Header().Set("Content-Type", "text/css")
			fmt.Fprint(w, `body { margin: 0; padding: 48px; background: #0d0d0b; color: #edebe4; font: 32px/1.3 Georgia, serif } em { color: #ff6b2c }`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	cloneAsPublic(t, site, cdn)
	_, r := outsideSetup(t)

	res := run(t, r, "clone_site", map[string]any{"url": site.URL})
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	cdnHost := cdn.Listener.Addr().String()
	for _, want := range []string{
		"Copied " + site.URL + "/ into app/: 3 files",
		"1 page, 1 stylesheet, 1 image",
		"Files from " + cdnHost + " are in app/_ext/",
		"Left out analytics and tracking: scripts.brimble.io.",
		"- desktop: top 0.0%",
		"- phone: top 0.0%",
		"They look the same.",
		"Nothing the copy asks for is missing.",
		"serve app/ as the site's root",
		"Don't rebuild any of it by hand",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("the result doesn't say %q:\n%s", want, res.Output)
		}
	}
	if len(res.Images) != 4 {
		t.Errorf("%d pictures, want the original and the copy at both sizes", len(res.Images))
	}

	root, _ := r.ProjectAbsPath("app")
	page, err := os.ReadFile(filepath.Join(root, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	local := "/_ext/" + strings.ReplaceAll(cdnHost, ":", "_") + "/doodle.svg"
	if !strings.Contains(string(page), `src="`+local+`"`) || strings.Contains(string(page), "brimble") {
		t.Errorf("the copied page:\n%s", page)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(local))); err != nil {
		t.Errorf("the CDN's doodle isn't in the copy: %v", err)
	}
	if got := r.ClonedFrom("app/index.html"); got != site.URL+"/" {
		t.Errorf("ClonedFrom %q", got)
	}
}

func TestCloneSiteRefusesThisComputerAndPrivateNetworks(t *testing.T) {
	_, r := outsideSetup(t)
	for _, u := range []string{"http://localhost:5173/", "127.0.0.1:8080", "http://192.168.1.1/", "file:///etc/passwd"} {
		res := run(t, r, "clone_site", map[string]any{"url": u})
		if !strings.Contains(res.Error, "public websites only") {
			t.Errorf("%s: %q", u, res.Error)
		}
	}
	if res := run(t, r, "clone_site", map[string]any{}); !strings.Contains(res.Error, "url is required") {
		t.Errorf("no url: %q", res.Error)
	}
}

func TestFolderForSite(t *testing.T) {
	for raw, want := range map[string]string{
		"https://ileri.wtf/":           "ileri-wtf",
		"https://www.stripe.com/about": "stripe-com",
		"::not a url":                  "site-copy",
	} {
		if got := folderForSite(raw); got != want {
			t.Errorf("%s: %s, want %s", raw, got, want)
		}
	}
}

// A copy's scripts are the site's: checking a cloned page, they reach the
// server it's served from and nothing else on this computer.
func TestCheckPageKeepsACopysScriptsOffThisComputer(t *testing.T) {
	needPageBrowser(t)
	var hits atomic.Int32
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	t.Cleanup(private.Close)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), fmt.Sprintf(`<!doctype html><html><head><meta charset="utf-8"><title>Copy</title>
<link rel="stylesheet" href="/site.css"></head><body><h1>A copied page</h1>
<script>fetch(%q).catch(() => {})</script><img src="%s/pixel.png" alt=""></body></html>`, private.URL+"/ping", private.URL))
	put(t, filepath.Join(root, "site.css"), "body { font: 20px Georgia, serif }")
	record := filepath.Join(root, ".spinui", cloneRecordFile)
	put(t, record, `{"": {"url": "https://example.com/", "at": "2026-12-11T00:00:00Z"}}`)

	check, err := r.CheckPage(context.Background(), "app/index.html", "", "desktop")
	if err != nil {
		t.Fatal(err)
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the copy's scripts reached a server on this computer %d times", n)
	}
	for _, p := range check.Problems {
		if strings.Contains(p.Message, "site.css") {
			t.Errorf("the copy's own server wasn't reachable: %s", p.Message)
		}
	}

	// The project's own pages are checked as before.
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CheckPage(context.Background(), "app/index.html", "", "desktop"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() == 0 {
		t.Errorf("without the clone record the page should load as before")
	}
}
