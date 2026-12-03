package browser

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Pages with the problems a designer would point at, and one built right.
var uiPages = map[string]string{
	// Grey text under AA in five colour pairs. Only the worst three are
	// reported. A large heading and a switched-off button may be lighter.
	"/contrast.html": head + `<style>
		.a{color:#999}.b{color:#aaa}.c{color:#8f8f8f}.d{color:#949494}.e{color:#9b9b9b}
		h1{font-size:32px;color:#888}
		</style></head><body>
		<h1>Plans for every group</h1>
		<p class="a">Grey text that is hard to read on white.</p>
		<p class="a">The same grey a second time, still hard to read.</p>
		<p class="b">A lighter grey that is harder still to read.</p>
		<p class="c">A darker grey, nearly good enough.</p>
		<p class="d">Another grey that is not quite there.</p>
		<p class="e">One more grey between the others.</p>
		<button disabled style="color:#aaa;background:#fff;border:1px solid #ddd">Switched off</button>
		<p style="color:#555">Dark enough text that passes comfortably.</p>
		</body></html>`,

	// Three share buttons 18px square, side by side.
	"/taps.html": head + `<style>
		.icons button{width:18px;height:18px;padding:0;margin:0 2px;border:0;background:#eee}
		.lone{position:absolute;top:300px;left:150px;width:20px;height:20px;padding:0;border:0;background:#eee}
		</style></head><body><h1>Share</h1>
		<div class="icons"><button aria-label="Share on X">x</button><button aria-label="Share by email">@</button><button aria-label="Copy link">#</button></div>
		<p>Read our <a href="/terms">terms of service</a> before you sign up for a plan today.</p>
		<button class="lone" aria-label="Close">×</button>
		</body></html>`,

	"/small.html": head + `<style>.fine{font-size:10px}.badge{font-size:9px}</style></head><body>
		<h1>Pricing</h1><p>Plans start at five pounds a month for the whole group.</p>
		<p class="fine">Prices include VAT and can change at any time without notice.</p>
		<p>Group plan <span class="badge">NEW</span>, and the maths: E=mc<sup style="font-size:9px">2, squared, as footnoted</sup></p>
		</body></html>`,

	// A card too short for its words, spilling into the next section.
	"/overlap.html": head + `<style>
		.card{height:60px;width:300px;background:#f4f4f4}.card h2,.card p,.next{margin:0}.next{width:300px}
		</style></head><body>
		<div class="card"><h2>Porto, 4 days</h2><p>Six friends, two votes left, and a long description that wraps onto more lines than the card has room for.</p></div>
		<p class="next">The next section starts right here and gets covered.</p>
		</body></html>`,

	// A solid fixed header over the start of the page.
	"/header.html": head + `<style>
		header{position:fixed;top:0;left:0;right:0;height:64px;background:#0f3d3e;padding:0 16px}header a{color:#fff;line-height:64px}
		h1{margin:8px 16px}
		</style></head><body><header><a href="/">Kitebird</a></header>
		<h1>Plan the trip, not the group chat</h1><p>Dates, votes and the route in one place.</p>
		</body></html>`,

	"/cut.html": head + `<style>
		.cta{width:90px;height:36px;overflow:hidden;font-size:16px;line-height:18px;padding:0 6px}
		.tag{width:100px;overflow:hidden;white-space:nowrap;border:1px solid #ccc}
		.box{height:70px;overflow:hidden;width:260px;line-height:20px;margin-top:20px}
		</style></head><body>
		<button class="cta">Start planning your trip</button>
		<div class="tag">A label much longer than its box</div>
		<div class="box">Line one of this box goes on for a while. Line two is here and runs on too. Line three keeps going a bit. Line four is cut through the middle by the box. Line five and line six are never seen.</div>
		</body></html>`,

	"/stretch.html": head + `</head><body><h1>Trips</h1>
		<img src="/wide.png" alt="Porto" style="width:120px;height:120px">
		<img src="/wide.png" alt="Lisbon" style="width:120px;height:120px;object-fit:cover">
		<img src="/wide.png" alt="Faro" style="width:120px;height:auto">
		</body></html>`,

	"/anchors.html": head + `</head><body>
		<nav><a href="#features">Features</a> <a href="#pricing">Pricing</a> <a href="#">Home</a> <a href="#top">Top</a> <a href="#/about">About</a> <a href="#faq">FAQ</a></nav>
		<section id="features"><h2>Features</h2><p>Votes, dates and a route.</p></section>
		<p><a href="#pricing">See prices</a></p>
		</body></html>`,

	// Built right: every one of these is on purpose.
	"/layout-ok.html": head + `<style>
		.top{position:sticky;top:0;background:#fff;padding:12px 16px}
		.hero{position:relative;padding:40px 16px}
		.backdrop{position:absolute;top:20px;left:16px;font-size:96px;color:#000;opacity:.06}
		h1{position:relative;margin:0}
		.panel{max-height:0;overflow:hidden}
		.ell{width:100px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
		.clamp{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;width:200px}
		.excerpt{height:40px;overflow:hidden;width:200px}
		.btn{display:inline-block;height:36px;overflow:hidden;line-height:36px;padding:0 16px;background:#0f3d3e;color:#fff;text-decoration:none}
		.btn span{display:block}
		.thumb{width:120px;height:120px;object-fit:cover}
		.legal{font-size:13px;color:#595959}
		</style></head><body>
		<div class="top"><a href="#trips">Trips</a> <a href="#">Home</a> <a href="#top">Top</a> <a href="#/about">About</a></div>
		<section class="hero"><span class="backdrop" aria-hidden="true">TRIPS</span><span class="backdrop">01</span><h1>Plan the trip</h1></section>
		<button aria-expanded="false" aria-controls="faq1">How do votes work?</button>
		<div class="panel" id="faq1"><p>Everyone gets one vote per day, and the most votes wins the plan.</p></div>
		<p>After the questions comes more text, right where the panel would open.</p>
		<div class="ell">A label much longer than its box</div>
		<div class="clamp">Two lines of a longer description, then the rest is clamped away on purpose by line-clamp.</div>
		<div class="excerpt">An excerpt that shows its first lines only, with a link to read the whole story after it.</div>
		<a class="btn" href="#trips"><span>Join</span><span>Join</span></a>
		<section id="trips"><img class="thumb" src="/wide.png" alt="Porto"><img src="/wide.png" alt="Faro" style="width:120px;height:auto">
		<img src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='40' height='20'%3E%3Crect width='40' height='20' fill='%230f3d3e'/%3E%3C/svg%3E" alt="Logo" style="width:60px;height:60px"></section>
		<p class="legal">Read the <a href="/terms">terms of service</a> and the <a href="/privacy">privacy policy</a> before you join.</p>
		<div style="position:relative;height:120px"><div style="position:absolute;inset:0;background:#111"></div>
		<p style="position:absolute;top:40px;left:16px;margin:0;color:#fff">White words on a dark layer laid under them</p></div>
		</body></html>`,
}

// widePNG is a 200×100 image.
func widePNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			img.Set(x, y, color.RGBA{uint8(x), 90, uint8(y * 2), 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func uiServer(t *testing.T) *httptest.Server {
	t.Helper()
	pic := widePNG()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wide.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pic)
			return
		}
		body, ok := uiPages[r.URL.Path]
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

func problemsOf(rep *Report, kind string) []Problem {
	var out []Problem
	for _, p := range rep.Problems {
		if p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

func TestCheckFindsLowContrastText(t *testing.T) {
	needBrowser(t)
	rep := check(t, uiServer(t).URL+"/contrast.html", Desktop)
	low := problemsOf(rep, "low-contrast")
	if len(low) != 3 {
		t.Fatalf("want the 3 worst colour pairs, got %d:%s", len(low), dump(rep))
	}
	if !strings.HasPrefix(low[0].Message, "Text has too little contrast: #aaaaaa on #ffffff is 2.3:1, below the 4.5:1") {
		t.Errorf("the worst pair should come first: %s", low[0].Message)
	}
	if findProblem(rep, "low-contrast", "#999999 on #ffffff is 2.8:1, below the 4.5:1 that text this size needs, in 2 places. Fix: in contrast.html:4 (.a), change color:#999 to color: #757575 (4.6:1 on #ffffff)") == nil {
		t.Errorf("missed the grey used twice:%s", dump(rep))
	}
	for _, p := range rep.Problems {
		if strings.Contains(p.Where, "Plans for every group") || strings.Contains(p.Where, "Switched off") {
			t.Errorf("large text and a switched-off button may be lighter: %s @ %s", p.Message, p.Where)
		}
	}
}

func TestCheckFindsTapTargetsTooSmall(t *testing.T) {
	needBrowser(t)
	rep := check(t, uiServer(t).URL+"/taps.html")
	p := findProblem(rep, "tap-target", "3 links and buttons are too small to tap reliably on a phone")
	if p == nil {
		t.Fatalf("missed the share buttons:%s", dump(rep))
	}
	if strings.Join(p.Views, ",") != "phone" {
		t.Errorf("tap targets are a phone problem, got %v", p.Views)
	}
	for _, want := range []string{`"Share on X" (18×18px)`, `"Copy link" (18×18px)`} {
		if !strings.Contains(p.Where, want) {
			t.Errorf("where should list %s: %s", want, p.Where)
		}
	}
	if strings.Contains(p.Where, "terms of service") || strings.Contains(p.Where, "Close") {
		t.Errorf("a link in a sentence and a small button with room around it are fine: %s", p.Where)
	}
}

func TestCheckFindsSmallText(t *testing.T) {
	needBrowser(t)
	rep := check(t, uiServer(t).URL+"/small.html", Desktop)
	p := findProblem(rep, "small-text", "Text is too small to read comfortably: 1 place uses 10px, under 12px")
	if p == nil || !strings.Contains(p.Where, "Prices include VAT") {
		t.Errorf("missed the 10px fine print (and only that):%s", dump(rep))
	}
}

func TestCheckFindsOverlappingText(t *testing.T) {
	needBrowser(t)
	srv := uiServer(t)
	rep := check(t, srv.URL+"/overlap.html", Desktop)
	if findProblem(rep, "overlap", `runs into "The next section starts right…", because div.card is 60px tall but its content needs`) == nil {
		t.Errorf("missed the card spilling into the next section:%s", dump(rep))
	}
	head := check(t, srv.URL+"/header.html", Desktop)
	p := findProblem(head, "overlap", `The fixed header covers the top of the page: "Plan the trip, not the group c…" is under it. Fix: in header.html:3 (body), add padding-top: 64px (the height of the header)`)
	if p == nil || len(head.Problems) != 1 {
		t.Errorf("want only the header over the heading:%s", dump(head))
	}
}

func TestCheckFindsCutOffText(t *testing.T) {
	needBrowser(t)
	rep := check(t, uiServer(t).URL+"/cut.html", Desktop)
	for _, want := range []string{
		"Text is cut off: button.cta is 36px tall with overflow: hidden, but its text needs",
		`Text is cut off: div.tag is 102px wide with overflow: hidden, but "A label much longer than its box" needs`,
		"Text is cut off: div.box is 70px tall with overflow: hidden",
	} {
		if findProblem(rep, "clipped", want) == nil {
			t.Errorf("missed %q:%s", want, dump(rep))
		}
	}
}

func TestCheckFindsStretchedImages(t *testing.T) {
	needBrowser(t)
	rep := check(t, uiServer(t).URL+"/stretch.html", Desktop)
	got := problemsOf(rep, "stretched")
	if len(got) != 1 || !strings.HasPrefix(got[0].Message, "Image is stretched out of shape: wide.png is 200×100 but drawn at 120×120, so it looks squeezed narrow. Fix: in the style attribute of img, add object-fit: cover (it keeps its shape and crops to fit)") ||
		!strings.Contains(got[0].Where, "Porto") {
		t.Errorf("want only the squeezed image, not the cropped or auto-height ones:%s", dump(rep))
	}
}

func TestCheckFindsLinksToMissingAnchors(t *testing.T) {
	needBrowser(t)
	rep := check(t, uiServer(t).URL+"/anchors.html", Desktop)
	got := problemsOf(rep, "broken-link")
	if len(got) != 2 {
		t.Fatalf("want #pricing and #faq, got:%s", dump(rep))
	}
	if findProblem(rep, "broken-link", `Link "Pricing" leads nowhere: nothing on the page has id="pricing", and 1 more link goes there too. Fix: add id="pricing"`) == nil ||
		findProblem(rep, "broken-link", `Link "FAQ" leads nowhere: nothing on the page has id="faq".`) == nil {
		t.Errorf("missed a link to a missing part:%s", dump(rep))
	}
}

func TestCheckLetsLayoutsBuiltRightGo(t *testing.T) {
	needBrowser(t)
	rep := check(t, uiServer(t).URL+"/layout-ok.html")
	if len(rep.Problems) != 0 {
		t.Errorf("everything on this page is on purpose, got:%s", dump(rep))
	}
}
