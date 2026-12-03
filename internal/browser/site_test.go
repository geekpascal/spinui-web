package browser

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// A small site: the home page links to two pages, a page that doesn't
// exist, a log-out link, a PDF, another site, and a sign-in link that
// redirects to another site. The about page has a broken
// image; pricing is fine and links to the missing page too.
var sitePages = map[string]string{
	"/site/": head + `</head><body>
		<nav><a href="about.html">About</a> <a href="pricing.html">Pricing</a> <a href="blog.html">Blog</a>
		<a href="/site/logout">Log out</a> <a href="brochure.pdf">Brochure</a> <a href="https://example.com/">Elsewhere</a> <a href="#top">Top</a> <a href="sso">Sign in</a></nav>
		<h1>Kitebird</h1><p>Plan a trip with friends.</p></body></html>`,
	"/site/about.html": head + `</head><body>
		<nav><a href="/site/">Home</a> <a href="pricing.html">Pricing</a></nav>
		<h1>About us</h1><img src="/site/team.jpg" alt="The team" width="200" height="100"></body></html>`,
	"/site/pricing.html": head + `</head><body>
		<nav><a href="index.html">Home</a> <a href="blog.html">Blog</a></nav>
		<h1>Pricing</h1><p>Free for small groups.</p></body></html>`,
}

func siteServer(t *testing.T) (*httptest.Server, func(string) int) {
	t.Helper()
	var mu sync.Mutex
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		if r.URL.Path == "/site/sso" {
			http.Redirect(w, r, "https://accounts.example.invalid/sign-in", http.StatusFound)
			return
		}
		body, ok := sitePages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, func(p string) int {
		mu.Lock()
		defer mu.Unlock()
		return hits[p]
	}
}

func TestCheckSiteFollowsLinks(t *testing.T) {
	needBrowser(t)
	srv, hits := siteServer(t)
	ctx := t.Context()
	site, err := CheckSite(ctx, srv.URL+"/site/", []Viewport{Desktop}, 8, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var opened []string
	for _, p := range site.Pages {
		opened = append(opened, strings.TrimPrefix(p.URL, srv.URL))
	}
	if strings.Join(opened, " ") != "/site/ /site/about.html /site/pricing.html" {
		t.Fatalf("opened %v, want the home page, about and pricing in that order", opened)
	}

	home, about, pricing := site.Pages[0], site.Pages[1], site.Pages[2]
	if len(home.Problems) != 1 || home.Problems[0].Kind != "broken-link" {
		t.Fatalf("the home page should have just the broken link, got %+v", home.Problems)
	}
	if msg := home.Problems[0].Message; !strings.Contains(msg, `Link "Blog" leads nowhere: /site/blog.html returns 404 Not Found (2 of the pages checked link to it)`) ||
		!strings.Contains(msg, "Fix: create /site/blog.html") {
		t.Errorf("broken link message: %q", msg)
	}
	if findIn(about.Problems, "broken-image") == nil {
		t.Errorf("missed about's broken image: %+v", about.Problems)
	}
	if len(pricing.Problems) != 0 {
		t.Errorf("pricing is fine, got %+v (its link to the missing page is reported once, on the home page)", pricing.Problems)
	}

	if len(site.Skipped) != 1 || !strings.HasSuffix(site.Skipped[0], "/site/logout") {
		t.Errorf("the log-out link should be skipped, got %v", site.Skipped)
	}
	for _, p := range []string{"/site/logout", "/site/brochure.pdf"} {
		if n := hits(p); n != 0 {
			t.Errorf("%s was requested %d times; it must never be opened", p, n)
		}
	}
	if n := hits("/site/sso"); n != 1 {
		t.Errorf("the sign-in link should be asked for once and, as it leads to another site, not opened (got %d requests)", n)
	}
	if n := hits("/site/index.html"); n != 0 {
		t.Errorf("index.html is the home page again and shouldn't be opened (got %d hits)", n)
	}
}

func TestCheckSiteStopsAtThePageLimit(t *testing.T) {
	needBrowser(t)
	srv, hits := siteServer(t)
	site, err := CheckSite(t.Context(), srv.URL+"/site/", []Viewport{Desktop}, 2, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(site.Pages) != 2 {
		t.Fatalf("want 2 pages opened, got %d", len(site.Pages))
	}
	if len(site.NotOpened) != 1 || !strings.HasSuffix(site.NotOpened[0], "/site/pricing.html") {
		t.Errorf("pricing should be listed as not opened, got %v", site.NotOpened)
	}
	if hits("/site/pricing.html") != 1 {
		t.Errorf("pricing should be asked for once over HTTP (to find broken links) and not opened, got %d requests", hits("/site/pricing.html"))
	}
}

func findIn(ps []Problem, kind string) *Problem {
	for i := range ps {
		if ps[i].Kind == kind {
			return &ps[i]
		}
	}
	return nil
}
