package browser

import (
	"context"
	"image/color"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// cardSite is a page whose look is in what it's illustrated with: icons
// from a set, one from a sprite, pictures in frames, a tilted sticker, grain
// over the page, words in another hand, and cards that lift under the
// pointer. With bare, its other page has the same words and none of that.
func cardSite(t *testing.T) *httptest.Server {
	t.Helper()
	const page = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Cards</title>
<style>
body { margin: 0; background: #f6f1e7; color: #222222; font: 17px/1.6 Georgia, serif }
body::before { content: ""; position: fixed; inset: 0; pointer-events: none; background: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='180' height='180'%3E%3Cfilter id='n'%3E%3CfeTurbulence baseFrequency='.8'/%3E%3C/filter%3E%3Crect width='180' height='180' filter='url(%23n)'/%3E%3C/svg%3E"); opacity: .06; mix-blend-mode: multiply }
section { padding: 60px 24px; min-height: 420px }
.lucide { color: #e2470d; stroke: currentColor }
.hand { font-family: "Comic Sans MS", cursive }
.shot { width: 240px; height: 160px; object-fit: cover; border-radius: 12px; border: 6px solid #ffffff; transform: rotate(-3deg) }
.sticker { display: inline-block; transform: rotate(8deg); transition: scale .3s }
.sticker:hover { scale: 1.1 }
.card { background: #ffffff; padding: 24px; width: 300px; transition: transform .3s cubic-bezier(.16, 1, .3, 1) }
.card .more { opacity: 0 }
.card:hover { transform: translateY(-4px) }
.card:hover .more { opacity: 1 }
.menu { display: none }
</style></head><body>
<svg width="0" height="0" style="position:absolute"><symbol id="i-star" viewBox="0 0 20 20"><path d="M10 1l3 6 6 1-4 4 1 7-6-3-6 3 1-7-4-4 6-1z"/></symbol></svg>
<nav><a href="/" aria-label="Cards logo"><svg class="logo" width="80" height="20" viewBox="0 0 80 20"><rect width="80" height="20"/></svg></a>
<button aria-label="Search"><svg class="lucide lucide-search" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/></svg></button>
<button aria-label="Close" class="menu"><svg class="lucide lucide-x" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg></button></nav>
<section class="hero"><h1>Calm <span class="hand">cards</span></h1><p>Made slowly.</p>
<div class="sticker"><svg width="140" height="90" viewBox="0 0 140 90"><path d="M5 5h130v80H5z" fill="#1c9a52"/><circle cx="40" cy="45" r="20" fill="#ffffff"/><text x="66" y="52" fill="#ffffff">200 OK</text></svg></div></section>
<section class="list"><h2>Work</h2><div class="card"><svg width="20" height="20"><use href="#i-star"/></svg> One <span class="more">read</span></div>
<img class="shot" src="/photo.png" alt="A kiln"><img class="shot" src="/photo.png" alt="A cup"></section>
</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/photo.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngOf(color.RGBA{200, 120, 60, 255}))
		case "/", "/same":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(page))
		case "/bare":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"><style>body { margin: 0; background: #f6f1e7; color: #222222; font: 17px/1.6 Georgia, serif } section { padding: 60px 24px; min-height: 420px }</style></head>
<body><section class="hero"><h1>Calm cards</h1><p>Made slowly.</p></section><section class="list"><h2>Work</h2><div>One</div></section></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTakeDesignBringsIconsPicturesDrawingsAndHover(t *testing.T) {
	needBrowser(t)
	site := cardSite(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	kit, err := TakeDesign(ctx, site.URL+"/", DesignKitOptions{Dial: dialOnly(site)})
	if err != nil {
		t.Fatal(err)
	}

	byFile := map[string]KitDrawing{}
	for _, d := range kit.Drawings {
		byFile[d.File] = d
	}
	search := byFile["icons/search.svg"]
	if search.Set != "Lucide" || search.Icon != "search" || search.StrokeWidth != 2 || search.Colour != "#e2470d" || !search.Seen {
		t.Errorf("the search icon: %+v", search)
	}
	// The colour its stylesheet gives it is written into the file, so that
	// it draws the same on its own and takes the text's colour.
	for _, want := range []string{`xmlns="http://www.w3.org/2000/svg"`, `viewBox="0 0 24 24"`, `stroke="currentColor"`, `fill="none"`, `stroke-linecap="round"`} {
		if !strings.Contains(search.Markup, want) {
			t.Errorf("icons/search.svg lacks %q: %s", want, search.Markup)
		}
	}
	if strings.Contains(search.Markup, "class=") {
		t.Errorf("the page's classes don't belong in the file: %s", search.Markup)
	}
	if x := byFile["icons/x.svg"]; x.File == "" || x.Seen {
		t.Errorf("the icon in the closed menu is kept, and said to be hidden: %+v", x)
	}
	star := byFile["icons/i-star.svg"]
	if !strings.Contains(star.Markup, "M10 1l3 6") || strings.Contains(star.Markup, "<use") {
		t.Errorf("a sprite's icon should be put in the file: %+v", star)
	}
	var sticker, logo bool
	for _, d := range kit.Drawings {
		sticker = sticker || d.Kind == "drawing" && strings.Contains(d.Markup, "200 OK") && strings.Contains(d.Markup, "#1c9a52") && strings.Join(d.Sizes, " ") == "140×90"
		logo = logo || d.Kind == "logo"
	}
	if !sticker || !logo {
		t.Errorf("sticker %v, logo %v: %+v", sticker, logo, kit.Drawings)
	}

	var framed, grain bool
	for _, p := range kit.Pictures {
		all := strings.Join(p.Treatment, "; ")
		if p.Role == "picture" && strings.Contains(all, "object-fit cover") && strings.Contains(all, "corner radius 12px") && strings.Contains(all, "border 6px solid #ffffff") && strings.Contains(all, "tilted -3deg") {
			framed = p.File == "site/photo.png" && p.Width == 252 && p.Height == 172
		}
		grain = grain || p.Role == "texture" && strings.Contains(all, "multiply") && strings.Contains(all, "opacity 0.06")
	}
	if !framed || !grain {
		t.Errorf("framed picture %v, grain %v: %+v", framed, grain, kit.Pictures)
	}

	var lift, reveal, grow bool
	for _, r := range kit.Reactions {
		all := strings.Join(r.Changes, "; ")
		if r.State == "hover" && r.Target == "div.card" {
			lift = strings.Contains(all, "translate(0px, -4px)")
			reveal = strings.Contains(all, "span.more: opacity 0 → 1")
			if !strings.Contains(r.Transition, "cubic-bezier(0.16, 1, 0.3, 1)") {
				t.Errorf("the card's transition: %q", r.Transition)
			}
		}
		grow = grow || r.Target == "div.sticker" && strings.Contains(all, "scale none → 1.1")
	}
	if !lift || !reveal || !grow {
		t.Errorf("under the pointer: lift %v, reveal %v, grow %v: %+v", lift, reveal, grow, kit.Reactions)
	}

	kinds := map[string]bool{}
	for _, d := range kit.Details {
		kinds[d.Kind] = true
	}
	for _, want := range []string{"tilted", "phrase", "blended"} {
		if !kinds[want] {
			t.Errorf("details lack %q: %+v", want, kit.Details)
		}
	}
	if len(kit.Sections) < 2 || len(kit.Sections[0].Shot) == 0 {
		t.Errorf("sections: %d", len(kit.Sections))
	}
	if len(kit.Sheet) == 0 {
		t.Error("no sheet of the icons")
	}
	if !strings.Contains(kit.Outlines["desktop"], "icons/search.svg") {
		t.Errorf("the outline names each icon's file:\n%s", kit.Outlines["desktop"])
	}
}

func TestMatchStylesComparesIconsPicturesAndHover(t *testing.T) {
	needBrowser(t)
	site := cardSite(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	pairs := []PartPair{{Name: "work", Reference: ".list", Page: ".list"}}
	opts := MatchOptions{Dial: dialOnly(site), Views: []Viewport{Desktop}}

	m, err := MatchStyles(ctx, site.URL+"/", site.URL+"/same", pairs, opts)
	if err != nil {
		t.Fatal(err)
	}
	if d := m.Views[0].Parts[0].Diffs; len(d) > 0 {
		t.Errorf("the same page should match: %q", d)
	}
	same := strings.Join(m.Views[0].Parts[0].Same, "\n")
	for _, want := range []string{"icons: ", "pictures: ", "under the pointer: "} {
		if !strings.Contains(same, want) {
			t.Errorf("what matches lacks %q:\n%s", want, same)
		}
	}
	if len(m.Unseen) == 0 || !strings.Contains(m.Unseen[0].Heading, "Calm") {
		t.Errorf("the opening part wasn't compared, and should be named: %+v", m.Unseen)
	}

	pairs = append(pairs, PartPair{Name: "opening", Reference: ".hero", Page: ".hero"})
	if m, err = MatchStyles(ctx, site.URL+"/", site.URL+"/bare", pairs, opts); err != nil {
		t.Fatal(err)
	}
	work, opening := strings.Join(m.Views[0].Parts[0].Diffs, "\n"), strings.Join(m.Views[0].Parts[1].Diffs, "\n")
	for _, want := range []string{"icons: the reference's part has 1", "pictures: the reference's part shows 2", "under the pointer: nothing on the page's part changes", "missing detail, something set at an angle"} {
		if !strings.Contains(work, want) {
			t.Errorf("the work section's differences lack %q:\n%s", want, work)
		}
	}
	for _, want := range []string{"drawings: the reference's part has 1", "missing detail, words set apart"} {
		if !strings.Contains(opening, want) {
			t.Errorf("the opening's differences lack %q:\n%s", want, opening)
		}
	}
}
