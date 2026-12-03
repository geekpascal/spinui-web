package tools

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckPageAllChecksTheWholeSite(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	nav := `<nav><a href="index.html">Home</a> <a href="about.html">About</a> <a href="contact.html">Contact</a></nav>`
	put(t, filepath.Join(root, "index.html"), pageHead+`</head><body>`+nav+`<a href="blog.html">Blog</a><h1>Kitebird</h1><p>Plan a trip with friends.</p></body></html>`)
	put(t, filepath.Join(root, "about.html"), pageHead+`</head><body>`+nav+`<h1>About</h1><img src="images/team.jpg" alt="The team"></body></html>`)
	put(t, filepath.Join(root, "contact.html"), pageHead+`</head><body>`+nav+`<h1>Contact</h1><p>hello@kitebird.test</p></body></html>`)

	res := run(t, r, "check_page", map[string]any{"pages": "all", "size": "desktop"})
	if res.Error != "" {
		t.Fatalf("check_page failed: %s", res.Error)
	}
	for _, want := range []string{
		"Opened 3 pages of the site in a browser at desktop (1280×800).",
		"Started at index.html and followed its links to about.html, contact.html.",
		"- about.html: title",
		"3 problems:",
		"index.html — 1 problem:\n1. [broken-link] Link \"Blog\" leads nowhere: /blog.html returns 404 Not Found",
		"about.html — 2 problems:\n2. [broken-image]",
		"images/team.jpg",
		"Nothing wrong on contact.html.",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("report is missing %q:\n%s", want, res.Output)
		}
	}
	if strings.Contains(res.Output, "No problems found") {
		t.Errorf("only a clean site may say \"No problems found\" (it clears the pages left to check):\n%s", res.Output)
	}

	pages := map[string]string{}
	for _, p := range res.Problems {
		pages[p.Kind] = p.Page
	}
	if pages["broken-link"] != "index.html" || pages["broken-image"] != "about.html" {
		t.Errorf("each problem should name its page, got %v", pages)
	}
	var shotPages []string
	for _, s := range res.Shots {
		shotPages = append(shotPages, s.Page)
	}
	if strings.Join(shotPages, " ") != "index.html about.html contact.html" {
		t.Errorf("want a screenshot of each page, got %v", shotPages)
	}
	var seen []string
	for _, img := range res.Images {
		seen = append(seen, img.Path)
	}
	if strings.Join(seen, "; ") != "index.html at desktop size; about.html at desktop size; contact.html at desktop size" {
		t.Errorf("the model should see the first page, then pages with problems first: %v", seen)
	}
}

func TestSiteLabels(t *testing.T) {
	served := siteLabels("http://127.0.0.1:4000/index.html", "dist/index.html")
	for in, want := range map[string]string{
		"http://127.0.0.1:4000/index.html":     "dist/index.html",
		"http://127.0.0.1:4000/":               "dist/index.html",
		"http://127.0.0.1:4000/about.html":     "dist/about.html",
		"http://127.0.0.1:4000/docs/":          "dist/docs/index.html",
		"http://127.0.0.1:4000/my%20page.html": "dist/my page.html",
	} {
		if got := served(in); got != want {
			t.Errorf("served %s = %q, want %q", in, got, want)
		}
	}
	dev := siteLabels("http://localhost:5173/", "http://localhost:5173/")
	for in, want := range map[string]string{
		"http://localhost:5173/":               "/",
		"http://localhost:5173/pricing?plan=2": "/pricing?plan=2",
	} {
		if got := dev(in); got != want {
			t.Errorf("dev %s = %q, want %q", in, got, want)
		}
	}
}
