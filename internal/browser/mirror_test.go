package browser

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func pngOf(c color.Color) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for x := 0; x < 4; x++ {
		for y := 0; y < 4; y++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// kiteSite is a small site with the things a copy usually misses: a script
// that loads a chunk only on demand, a font named in a stylesheet, images
// on a CDN (one in a srcset the browser doesn't pick), an image far down
// the page that loads lazily, one in a <template> that never shows, data a
// script fetches, a second page, and an analytics tag.
func kiteSite(t *testing.T) (site, cdn *httptest.Server) {
	t.Helper()
	cdn = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/img/logo.png", "/img/logo@2x.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(pngOf(color.RGBA{200, 30, 30, 255}))
		case "/img/bg.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(pngOf(color.RGBA{20, 40, 90, 255}))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(cdn.Close)

	page := `<!doctype html><html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><title>Kite</title>
<link rel="canonical" href="https://kite.example/">
<link rel="stylesheet" href="/css/site.css">
<script type="module" src="./js/app.js"></script>
<script async src="https://www.googletagmanager.com/gtag/js?id=G-1"></script>
<script>window.dataLayer=[];function gtag(){dataLayer.push(arguments)}gtag('config','G-1');</script>
</head><body>
<img id="logo" src="CDN/img/logo.png?v=2" srcset="CDN/img/logo@2x.png 2x" width="40" height="40" alt="">
<h1>Kites for everyone</h1>
<a href="/about">About</a>
<template><img src="/img/hidden.png"></template>
<div style="height:3000px"></div>
<img loading="lazy" src="/img/far.png" width="10" height="10" alt="">
</body></html>`
	about := `<!doctype html><html><head><title>About</title><link rel="stylesheet" href="/css/site.css"></head><body><h1>About</h1><a href="/">Home</a></body></html>`
	css := `@font-face { font-family: Kite; src: url(../fonts/kite.woff2) format("woff2"); }
body { margin: 0; font-family: Kite, Georgia, serif; color: #fff; background: #123 url("CDN/img/bg.png?v=3") repeat; }
h1 { font-size: 64px; margin: 40px; }`
	site = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cdnURL := cdn.URL
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, strings.ReplaceAll(page, "CDN", cdnURL))
		case "/about":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, about)
		case "/css/site.css":
			w.Header().Set("Content-Type", "text/css")
			fmt.Fprint(w, strings.ReplaceAll(css, "CDN", cdnURL))
		case "/js/app.js":
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, `const later = () => import("./chunk-lazy.js");
fetch("/api/data.json").then(r => r.json()).then(d => { document.body.dataset.ok = String(d.ok) });`)
		case "/js/chunk-lazy.js":
			w.Header().Set("Content-Type", "text/javascript")
			fmt.Fprint(w, `export const art = "/img/from-js.png";`)
		case "/fonts/kite.woff2":
			w.Header().Set("Content-Type", "font/woff2")
			fmt.Fprint(w, "wOF2-not-really-a-font")
		case "/api/data.json":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
		case "/img/far.png", "/img/hidden.png", "/img/from-js.png":
			w.Header().Set("Content-Type", "image/png")
			w.Write(pngOf(color.RGBA{10, 200, 10, 255}))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	return site, cdn
}

func mirrorFor(t *testing.T, site, cdn *httptest.Server, pages int) *Mirror {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	m, err := MirrorSite(ctx, site.URL+"/", MirrorOptions{Dial: dialOnly(site, cdn), MaxPages: pages})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func mirrorPaths(m *Mirror) []string {
	var out []string
	for _, f := range m.Files {
		out = append(out, f.Path)
	}
	return out
}

func mirrorFile(t *testing.T, m *Mirror, p string) string {
	t.Helper()
	for _, f := range m.Files {
		if f.Path == p {
			return string(f.Data)
		}
	}
	t.Fatalf("no %s in the copy: %v", p, mirrorPaths(m))
	return ""
}

func TestMirrorKeepsEverythingThePageUses(t *testing.T) {
	needBrowser(t)
	site, cdn := kiteSite(t)
	m := mirrorFor(t, site, cdn, 1)

	cdnDir := "_ext/" + strings.ReplaceAll(cdn.Listener.Addr().String(), ":", "_") + "/"
	paths := mirrorPaths(m)
	for _, want := range []string{
		"index.html", "css/site.css", "js/app.js",
		"js/chunk-lazy.js",         // loaded only on demand: found in app.js
		"img/from-js.png",          // named in that chunk
		"fonts/kite.woff2",         // named in the stylesheet
		"api/data.json",            // fetched by the script
		"img/far.png",              // lazy, far down the page
		"img/hidden.png",           // in a <template>
		cdnDir + "img/logo@2x.png", // in a srcset the browser didn't pick
	} {
		if !slices.Contains(paths, want) {
			t.Errorf("the copy has no %s: %v", want, paths)
		}
	}
	var logo, bg string
	for _, p := range paths {
		switch {
		case strings.HasPrefix(p, cdnDir+"img/logo-") && strings.HasSuffix(p, ".png"):
			logo = p
		case strings.HasPrefix(p, cdnDir+"img/bg-") && strings.HasSuffix(p, ".png"):
			bg = p
		}
	}
	if logo == "" || bg == "" {
		t.Fatalf("the CDN's images with a query aren't in the copy: %v", paths)
	}
	if slices.Contains(paths, "about/index.html") {
		t.Errorf("copied a second page when asked for one")
	}
	if !slices.Equal(m.Pages, []string{"index.html"}) {
		t.Errorf("pages %v", m.Pages)
	}

	page := mirrorFile(t, m, "index.html")
	if strings.Contains(page, cdn.URL) {
		t.Errorf("the page still loads from the CDN:\n%s", page)
	}
	if !strings.Contains(page, `src="/`+logo+`"`) || !strings.Contains(page, `"/`+cdnDir+`img/logo@2x.png 2x"`) {
		t.Errorf("the page's images don't point at their copies:\n%s", page)
	}
	if strings.Contains(page, "googletagmanager") || strings.Contains(page, "gtag(") {
		t.Errorf("the analytics tag is still in the page:\n%s", page)
	}
	if !strings.Contains(page, `href="https://kite.example/"`) {
		t.Errorf("the canonical link changed:\n%s", page)
	}
	if !slices.Contains(m.Trackers, "www.googletagmanager.com") {
		t.Errorf("trackers %v", m.Trackers)
	}
	if css := mirrorFile(t, m, "css/site.css"); strings.Contains(css, cdn.URL) || !strings.Contains(css, `url("/`+bg+`")`) {
		t.Errorf("the stylesheet still loads from the CDN:\n%s", css)
	}
	if data := mirrorFile(t, m, "api/data.json"); data != `{"ok":true}` {
		t.Errorf("data %q", data)
	}
}

func TestMirrorFollowsLinksToMorePages(t *testing.T) {
	needBrowser(t)
	site, cdn := kiteSite(t)
	m := mirrorFor(t, site, cdn, 2)
	if !slices.Equal(m.Pages, []string{"index.html", "about/index.html"}) {
		t.Errorf("pages %v", m.Pages)
	}
}

func writeMirror(t *testing.T, m *Mirror) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range m.Files {
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCompareCopyMatchesTheOriginalAndFindsWhatsMissing(t *testing.T) {
	needBrowser(t)
	site, cdn := kiteSite(t)
	m := mirrorFor(t, site, cdn, 1)
	dir := writeMirror(t, m)
	copySrv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	t.Cleanup(copySrv.Close)

	compare := func() *Comparison {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		c, err := CompareCopy(ctx, site.URL+"/", copySrv.URL+"/", CompareOptions{Dial: dialOnly(site, cdn), Views: []Viewport{Desktop}})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	c := compare()
	if len(c.Views) != 1 || len(c.Views[0].Spots) != 3 {
		t.Fatalf("views %+v", c.Views)
	}
	if _, worst := c.Worst(); worst.Diff > 0.01 {
		t.Errorf("the copy differs from the original by %.1f%% at the %s", worst.Diff*100, worst.Label)
	}
	if len(c.Missing) > 0 || len(c.Live) > 0 {
		t.Errorf("missing %v, still live %v", c.Missing, c.Live)
	}
	if v := c.Views[0]; v.OriginalHeight != v.CopyHeight || v.OriginalHeight < 3000 {
		t.Errorf("heights %d and %d", v.OriginalHeight, v.CopyHeight)
	}
	for _, s := range c.Views[0].Spots {
		if len(s.Original) == 0 || len(s.Copy) == 0 {
			t.Errorf("no pictures at the %s", s.Label)
		}
	}

	// Without its stylesheet, the copy looks different and says what's missing.
	if err := os.Remove(filepath.Join(dir, "css", "site.css")); err != nil {
		t.Fatal(err)
	}
	c = compare()
	if _, worst := c.Worst(); worst.Diff < 0.2 {
		t.Errorf("a copy without its stylesheet differs by only %.1f%%", worst.Diff*100)
	}
	if !slices.Contains(c.Missing, "/css/site.css (404)") {
		t.Errorf("missing %v", c.Missing)
	}
}

func TestMirrorPathsAndRewrites(t *testing.T) {
	m := &mirrorer{}
	m.origin = mustURL(t, "https://ileri.wtf")
	for raw, want := range map[string]string{
		"https://ileri.wtf/":                             "index.html",
		"https://ileri.wtf/me/ileri.jpg":                 "me/ileri.jpg",
		"https://ileri.wtf/blog/":                        "blog/index.html",
		"https://ileri.wtf/.well-known/x.json":           "_well-known/x.json",
		"https://cdn.sanity.io/images/a/b/c-32x32.png":   "_ext/cdn.sanity.io/images/a/b/c-32x32.png",
		"https://fonts.example.com:8443/f.woff2":         "_ext/fonts.example.com_8443/f.woff2",
		"https://fonts.googleapis.com/css2?family=Inter": "_ext/fonts.googleapis.com/css2-", // + hash + .css
	} {
		u := mustURL(t, raw)
		mt := "image/png"
		switch {
		case strings.Contains(raw, "css2"):
			mt = "text/css"
		case strings.HasSuffix(raw, ".woff2"):
			mt = "font/woff2"
		case strings.HasSuffix(raw, ".json"):
			mt = "application/json"
		}
		got := m.pathFor(u, mt, false)
		if strings.HasSuffix(want, "-") {
			if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, ".css") {
				t.Errorf("%s: %s", raw, got)
			}
			continue
		}
		if got != want {
			t.Errorf("%s: %s, want %s", raw, got, want)
		}
	}
	if got := m.pathFor(mustURL(t, "https://ileri.wtf/about"), "text/html", true); got != "about/index.html" {
		t.Errorf("a page: %s", got)
	}
	if got := m.pathFor(mustURL(t, "https://ileri.wtf/../x"), "text/html", true); strings.Contains(got, "..") {
		t.Errorf("escaping path: %q", got)
	}

	text := `a "https://x.com/a.js" b "https://x.com/a.jsx" c https:\/\/x.com\/a.js d //x.com/a.js e cdn.x.com/a.js`
	for _, form := range urlForms("https://x.com/a.js", "/_ext/x.com/a.js") {
		text = replaceURL(text, form[0], form[1])
	}
	text = replaceURL(text, "//x.com/a.js", "/_ext/x.com/a.js")
	want := `a "/_ext/x.com/a.js" b "https://x.com/a.jsx" c \/_ext\/x.com\/a.js d /_ext/x.com/a.js e cdn.x.com/a.js`
	if text != want {
		t.Errorf("rewrote\n%s\nwant\n%s", text, want)
	}

	page := `<head>
  <script defer src="https://scripts.brimble.io/analytics/brimble.js" data-website-id="x"></script>
  <script type="module" src="https://static.cloudflareinsights.com/beacon.min.js/v1"></script>
  <script src="/_app/start.js"></script>
  <script>console.log("hi")</script>
</head>`
	seen := map[string]bool{}
	out, n := stripTrackers(page, seen)
	if n != 2 || strings.Contains(out, "brimble.js") || strings.Contains(out, "cloudflareinsights") ||
		!strings.Contains(out, "/_app/start.js") || !strings.Contains(out, `console.log("hi")`) {
		t.Errorf("stripped %d:\n%s", n, out)
	}
	if !seen["scripts.brimble.io"] || !seen["static.cloudflareinsights.com"] {
		t.Errorf("seen %v", seen)
	}

	for raw, want := range map[string]bool{
		"https://www.googletagmanager.com/gtag/js?id=G-1":                true,
		"https://unpkg.com/web-vitals@4.2.4/dist/web-vitals.iife.js":     true,
		"https://ileri.wtf/cdn-cgi/rum?":                                 true,
		"https://us.i.posthog.com/static/array.js":                       true,
		"https://unpkg.com/three@0.160.0/build/three.module.js":          false,
		"https://ileri.wtf/_app/immutable/chunks/BxK-iVGW.js":            false,
		"https://cdn.sanity.io/images/wo95thtu/production/a-32x32.png":   false,
		"https://ileri.wtf/cdn-cgi/scripts/5c5dd728/email-decode.min.js": false,
	} {
		if got := isTracker(mustURL(t, raw)); got != want {
			t.Errorf("isTracker(%s) = %v", raw, got)
		}
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// An image service sends every picture from one address, and picks which by
// the query; a stylesheet's address can be the folder its fonts are in. Each
// file is kept, and the pages name it where it is.
func TestMirrorSiteKeepsFilesThatShareAnAddress(t *testing.T) {
	needBrowser(t)
	pics := map[string][]byte{"/red.png": pngOf(color.RGBA{200, 30, 30, 255}), "/blue.png": pngOf(color.RGBA{30, 30, 200, 255})}
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><link rel="stylesheet" href="/type/fonts?families=Kite,400&v=1"></head><body>
<a href="/library">Library</a>
<img id="red" src="/_next/image?url=%2Fred.png&amp;w=64&amp;q=75" srcset="/_next/image?url=%2Fred.png&amp;w=64&amp;q=75 1x">
<img id="blue" src="/_next/image?url=%2Fblue.png&amp;w=64&amp;q=75">
<script>fetch("/library?_rsc=1"); fetch("/library/books?_rsc=1");</script>
</body></html>`)
		case "/_next/image":
			w.Header().Set("Content-Type", "image/png")
			w.Write(pics[r.URL.Query().Get("url")])
		case "/type/fonts":
			w.Header().Set("Content-Type", "text/css")
			fmt.Fprint(w, `@font-face { font-family: Kite; src: url("/type/fonts/kite.woff2") format("woff2"); } body { font-family: Kite; color: rgb(1, 2, 3) }`)
		case "/type/fonts/kite.woff2":
			w.Header().Set("Content-Type", "font/woff2")
			fmt.Fprint(w, "font bytes")
		case "/library", "/library/books":
			w.Header().Set("Content-Type", "text/x-component")
			fmt.Fprint(w, "0:data of "+r.URL.Path)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	m, err := MirrorSite(ctx, site.URL+"/", MirrorOptions{Dial: dialOnly(site)})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]*MirrorFile{}
	for _, f := range m.Files {
		files[f.Path] = f
	}
	page := string(files["index.html"].Data)
	for id, pic := range map[string]string{"red": "/red.png", "blue": "/blue.png"} {
		_, after, _ := strings.Cut(page, `id="`+id+`" src="`)
		src, _, _ := strings.Cut(after, `"`)
		p := strings.TrimPrefix(src, "/")
		if i := strings.Index(p, "?"); i >= 0 {
			p = p[:i]
		}
		if f := files[p]; f == nil || !bytes.Equal(f.Data, pics[pic]) {
			t.Errorf("the %s picture's src is %q, which isn't its file", id, src)
		}
	}
	if files["type/fonts.css"] == nil || files["type/fonts/kite.woff2"] == nil || !strings.Contains(page, `href="/type/fonts.css"`) {
		t.Errorf("the stylesheet and the font under it: %v\n%s", files, page)
	}
	if !strings.Contains(page, `<a href="/library">`) {
		t.Errorf("a link to a page should stay as it is:\n%s", page)
	}
	// A folder and a file can't have one name.
	for p := range files {
		for q := range files {
			if strings.HasPrefix(q, p+"/") {
				t.Errorf("%s is in the way of %s", p, q)
			}
		}
	}
	if files["library/books"] == nil && files["library/books.txt"] == nil {
		t.Errorf("the data under /library isn't kept")
	}
}
