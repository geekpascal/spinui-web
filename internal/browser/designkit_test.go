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

// studioSite is a small portfolio styled and animated the ways real sites
// are: its own font, theme tokens with a dark theme, keyframes, a scroll
// reveal, an element.animate blob, a spinner moved by a script, a
// breakpoint and an animation library.
func studioSite(t *testing.T) *httptest.Server {
	t.Helper()
	files := map[string][2]string{
		"/": {"text/html; charset=utf-8", `<!doctype html><html><head><meta charset="utf-8"><title>Studio</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="/css/site.css">
<style>.hero h1 { letter-spacing: -0.02em }</style>
</head><body>
<header class="top svelte-x1y2z3"><a href="/" class="mark">Studio</a><nav><a href="/work">Work</a><a href="/about">About</a></nav></header>
<main>
<section class="hero"><h1>Making calm things</h1><p class="lede">A small studio.</p><div class="doodle"></div><div id="blob"></div><div id="spinner"></div></section>
<section class="cards"><div class="card">One</div><div class="card">Two</div><div class="card">Three</div><div class="card">Four</div></section>
<section class="far" style="margin-top:1800px"><p class="reveal">Hello from below</p><img src="/img/photo.png" alt="A photo" width="300" height="200"></section>
</main>
<footer class="foot">© Studio</footer>
<script src="/js/app.js"></script>
</body></html>`},
		"/css/site.css": {"text/css", `/* the studio's own type */
@font-face { font-family: "Display Sans"; src: url("../fonts/display.woff2") format("woff2"); font-weight: 400 700; font-display: swap; }
:root { --brand: #e2470d; --paper: #f6f1e7; --radius: 14px; }
[data-theme="dark"] { --paper: #121212; }
body { margin: 0; background: var(--paper); font: 16px/1.6 Georgia, serif; color: #222; }
.top { display: flex; justify-content: space-between; padding: 20px 32px; }
.hero { padding: 96px 32px; position: relative; }
.hero h1 { font-family: "Display Sans", Georgia, serif; font-size: 64px; color: var(--brand); margin: 0; }
.hero h1::after { content: ""; position: absolute; width: 40px; height: 6px; background: var(--brand); border-radius: 3px; }
.doodle { width: 30px; height: 30px; background: var(--brand); animation: float 4s ease-in-out infinite; }
#blob { width: 20px; height: 20px; background: #000; }
#spinner { width: 10px; height: 10px; background: #333; }
.cards { display: grid; grid-template-columns: repeat(4, 1fr); gap: 24px; padding: 32px; }
.card { background: #fff; border-radius: var(--radius); box-shadow: 0 2px 8px rgba(0,0,0,.08); padding: 24px; transition: transform .3s ease; }
.card:hover { transform: translateY(-4px); }
.reveal { opacity: 0; transition: opacity .6s ease; }
.reveal.in { opacity: 1; }
@keyframes float { 0%, 100% { transform: translateY(0) } 50% { transform: translateY(-8px) } }
@media (max-width: 720px) { .cards { grid-template-columns: 1fr; } }
@media (min-width: 1200px) { .hero { padding: 128px 64px; } }
`},
		"/fonts/display.woff2": {"font/woff2", "not really a font"},
		"/img/photo.png":       {"image/png", string(pngOf(color.RGBA{200, 120, 60, 255}))},
		"/js/app.js": {"text/javascript", `// gsap.registerPlugin(ScrollTrigger) would be here on a real site
document.getElementById("blob").animate([{ transform: "scale(1)" }, { transform: "scale(1.2)" }], { duration: 1500, iterations: Infinity, easing: "ease-in-out" });
const sp = document.getElementById("spinner");
let turn = 0;
(function step() { turn += 12; sp.style.transform = "rotate(" + turn + "deg)"; if (turn < 3600) requestAnimationFrame(step); })();
new IntersectionObserver((es) => es.forEach((e) => e.isIntersecting && e.target.classList.add("in"))).observe(document.querySelector(".reveal"));
`},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", f[0])
		_, _ = w.Write([]byte(f[1]))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTakeDesignReadsTheSitesTypeTokensAndMotion(t *testing.T) {
	needBrowser(t)
	site := studioSite(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	kit, err := TakeDesign(ctx, site.URL+"/", DesignKitOptions{Dial: dialOnly(site)})
	if err != nil {
		t.Fatal(err)
	}

	// Its own font, with the file that draws it.
	var font *KitFont
	for i := range kit.Fonts {
		if kit.Fonts[i].Family == "Display Sans" {
			font = &kit.Fonts[i]
		}
	}
	if font == nil || len(font.Files) != 1 || font.Files[0] != "fonts/display.woff2" || font.Weight != "400 700" {
		t.Fatalf("fonts: %+v", kit.Fonts)
	}
	if !font.Used || font.Sheet != "css/site.css" {
		t.Errorf("the font is used by the heading and comes from css/site.css: %+v", font)
	}

	// Tokens, by where they're set.
	where := map[string]string{}
	for _, v := range kit.Vars {
		for _, kv := range v.Vars {
			where[v.Where+" "+kv[0]] = kv[1]
		}
	}
	if where[":root --brand"] != "#e2470d" || where[`[data-theme="dark"] --paper`] != "#121212" {
		t.Errorf("vars: %+v", kit.Vars)
	}

	// Motion as written, and as it happened.
	if len(kit.Keyframes) != 1 || kit.Keyframes[0].Name != "float" || !strings.Contains(kit.Keyframes[0].CSS, "translateY(-8px)") {
		t.Errorf("keyframes: %+v", kit.Keyframes)
	}
	if len(kit.Animations) == 0 || kit.Animations[0].Value != "float 4s ease-in-out infinite" || kit.Animations[0].Selector != ".doodle" {
		t.Errorf("animations: %+v", kit.Animations)
	}
	found := map[string]bool{}
	for _, c := range kit.Transitions {
		found[c.Value] = true
	}
	if !found["transform .3s ease"] || !found["opacity .6s ease"] {
		t.Errorf("transitions: %+v", kit.Transitions)
	}
	moved := map[string]bool{}
	for _, m := range kit.Motion {
		moved[m.Kind+" "+m.Target] = true
	}
	for _, want := range []string{"animation div.doodle", "transition p.reveal", "script animation div#blob", "moved by a script div#spinner"} {
		if !moved[want] {
			t.Errorf("didn't see %q move: %+v", want, kit.Motion)
		}
	}
	if len(kit.Libraries) != 1 || kit.Libraries[0].Name != "GSAP" {
		t.Errorf("libraries: %+v", kit.Libraries)
	}
	var bps []string
	for _, b := range kit.Breakpoints {
		bps = append(bps, b.Value)
	}
	if strings.Join(bps, " ") != "720px 1200px" {
		t.Errorf("breakpoints: %v", bps)
	}

	// How each part is built, at both sizes.
	desk := kit.Outlines["desktop"]
	for _, want := range []string{
		"section.hero",
		`h1 "Making calm things"`,
		"700 64px",
		"Display Sans",
		"color: #e2470d",
		"letter-spacing: -1.28px",
		"::after  content: \"\"",
		"display: grid; grid-template-columns: repeat(4, ",
		"gap: 24px",
		"border-radius: 14px",
		"box-shadow: #00000014 0px 2px 8px 0px",
		"animation: float 4s ease-in-out",
		"… 1 more div.card",
		"src=/img/photo.png alt=\"A photo\"",
		"header.top",
	} {
		if !strings.Contains(desk, want) {
			t.Errorf("the desktop outline lacks %q:\n%s", want, desk)
		}
	}
	if strings.Contains(desk, "svelte-x1y2z3") {
		t.Errorf("made-up class names should be left out:\n%s", desk)
	}
	if !strings.Contains(kit.Outlines["phone"], "grid-template-columns: 350px") && !strings.Contains(kit.Outlines["phone"], "grid-template-columns: 326px") {
		t.Errorf("the phone outline should show the one-column grid:\n%s", kit.Outlines["phone"])
	}
	if len(kit.Screens["desktop"]) == 0 || len(kit.Screens["phone"]) == 0 {
		t.Errorf("screens: %d %d", len(kit.Screens["desktop"]), len(kit.Screens["phone"]))
	}
	if kit.Design == nil || len(kit.Design.Parts) == 0 {
		t.Errorf("design: %+v", kit.Design)
	}
	if len(kit.Assets) == 0 || kit.Assets[0].Path != "img/photo.png" {
		t.Errorf("assets: %+v", kit.Assets)
	}
}

func TestParseCSS(t *testing.T) {
	rules := parseCSS(`
/* a comment with { braces } */
@charset "utf-8";
@import url("x.css");
:root { --a: 1px; --b: "a;b{c}" }
@media (max-width: 600px) { @supports (display: grid) { .x { color: red; } } }
@media(min-width:900px){.y{color:blue}}
@font-face { font-family: X; src: url(a.woff2) format("woff2"), url('b.woff') }
@keyframes spin { from { transform: rotate(0) } to { transform: rotate(1turn) } }
.card { color: red; &:hover { color: blue } .title { font-weight: 700 } }
@layer base { body { margin: 0 } }
.broken { color: red
`)
	var got []string
	for _, r := range rules {
		got = append(got, strings.Join(r.Inside, " > ")+"|"+r.At+"|"+r.Prelude)
	}
	want := []string{
		"||:root",
		"@media (max-width: 600px) > @supports (display: grid)||.x",
		"@media (min-width:900px)||.y",
		"|font-face|",
		"|keyframes|spin",
		"||.card",
		"||.card:hover",
		"||.card .title",
		"@layer base||body",
		"||.broken",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rules:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	decls := cssDecls(rules[0].Body)
	if len(decls) != 2 || decls[1] != [2]string{"--b", `"a;b{c}"`} {
		t.Errorf("decls: %q", decls)
	}
	if d := cssDecls(rules[5].Body); len(d) != 1 || d[0] != [2]string{"color", "red"} {
		t.Errorf("a nested rule's declarations aren't its parent's: %q", d)
	}
	if u := cssURLs(cssDecls(rules[3].Body)[1][1]); strings.Join(u, " ") != "a.woff2 b.woff" {
		t.Errorf("urls: %q", u)
	}
	if !rootish(":root") || !rootish(`html[data-theme="dark"]`) || !rootish(".dark") || !rootish(":root, :host") || rootish(".card") || rootish("html body .x") {
		t.Errorf("rootish")
	}
}
