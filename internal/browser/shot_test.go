package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// shotPage has a 200×100 blue box near the top, a red box far down that
// only shows once it's scrolled to, a box that's never shown, a hero as
// tall as the screen, and a 600×400 canvas of noise, which no PNG squeezes.
const shotPage = `<!doctype html>
<html><head><style>
body { margin: 0; background: #fff; }
.hero { height: 100vh; background: #eee; }
.box { width: 200px; height: 100px; margin: 20px; background: rgb(37, 99, 235); }
.late { width: 120px; height: 60px; margin: 2000px 20px 20px; background: rgb(220, 38, 38); opacity: 0; transition: opacity 0.1s; }
.late.in { opacity: 1; }
.never { display: none; }
</style></head><body>
<div class="box" id="top"></div>
<div class="hero"></div>
<div class="late" id="late"></div>
<div class="never" id="never">hidden</div>
<canvas id="noise" width="600" height="400" style="display:block; margin: 20px"></canvas>
<script>
const c = document.getElementById("noise").getContext("2d");
const px = c.createImageData(600, 400);
for (let i = 0; i < px.data.length; i++) px.data[i] = i % 4 === 3 ? 255 : Math.random() * 256;
c.putImageData(px, 0, 0);
new IntersectionObserver((entries) => entries.forEach((e) => e.isIntersecting && e.target.classList.add("in")))
  .observe(document.getElementById("late"));
</script>
</body></html>`

func shotServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(shotPage))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// A shot is the element with an 8-pixel margin, at the scale asked for;
// something that only shows once scrolled to is shot showing.
func TestElementShot(t *testing.T) {
	needBrowser(t)
	url := shotServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := launchForCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	vp := Viewport{Width: 800, Height: 600}

	for _, c := range []struct {
		selector string
		scale    float64
		w, h     int
		r, g, bl uint32
	}{
		{"#top", 2, (200 + 16) * 2, (100 + 16) * 2, 37, 99, 235},
		{"#top", 1, 200 + 16, 100 + 16, 37, 99, 235},
		{"#late", 2, (120 + 16) * 2, (60 + 16) * 2, 220, 38, 38},
	} {
		data, mime, err := elementShot(ctx, b, url, vp, c.selector, c.scale, PageLook{})
		if err != nil {
			t.Fatalf("%s at %vx: %v", c.selector, c.scale, err)
		}
		if mime != "image/png" {
			t.Errorf("%s at %vx is %s, want image/png", c.selector, c.scale, mime)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s at %vx: not a PNG: %v", c.selector, c.scale, err)
		}
		size := img.Bounds().Size()
		if size.X != c.w || size.Y != c.h {
			t.Errorf("%s at %vx is %dx%d, want %dx%d", c.selector, c.scale, size.X, size.Y, c.w, c.h)
		}
		r, g, bl, _ := img.At(size.X/2, size.Y/2).RGBA()
		if r>>8 != c.r || g>>8 != c.g || bl>>8 != c.bl {
			t.Errorf("%s at %vx has (%d, %d, %d) in the middle, want (%d, %d, %d)", c.selector, c.scale, r>>8, g>>8, bl>>8, c.r, c.g, c.bl)
		}
		if c.selector == "#top" && c.scale == 2 {
			// The margin is the page's white, not the box.
			if r, g, bl, _ := img.At(2, 2).RGBA(); r>>8 != 255 || g>>8 != 255 || bl>>8 != 255 {
				t.Errorf("%s's corner is (%d, %d, %d), want the page's white margin", c.selector, r>>8, g>>8, bl>>8)
			}
		}
	}

	// Noise makes a heavy PNG, so it comes back as a JPEG.
	data, mime, err := elementShot(ctx, b, url, vp, "#noise", 2, PageLook{})
	if err != nil {
		t.Fatalf("#noise: %v", err)
	}
	if mime != "image/jpeg" || len(data) > elementShotMaxPNG*2 {
		t.Errorf("#noise is %s of %d bytes, want a JPEG lighter than a PNG", mime, len(data))
	}
	var img image.Image
	if img, err = jpeg.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("#noise: not a JPEG: %v", err)
	}
	if size := img.Bounds().Size(); size.X != (600+16)*2 || size.Y != (400+16)*2 {
		t.Errorf("#noise is %dx%d, want %dx%d", size.X, size.Y, (600+16)*2, (400+16)*2)
	}

	for sel, want := range map[string]string{
		"#nothing": "nothing on the page matches #nothing",
		"#never":   "#never isn't shown",
		"[[":       "isn't a CSS selector",
	} {
		_, _, err := elementShot(ctx, b, url, vp, sel, 1, PageLook{})
		var missing *ElementMissingError
		if !errors.As(err, &missing) || !strings.Contains(err.Error(), want) {
			t.Errorf("shooting %s: got %v, want an *ElementMissingError with %q", sel, err, want)
		}
	}
}

// themedShotPage picks its theme as it loads: from what it saved in this
// tab, else what it saved for good (under another name, so each storage is
// told apart), else the system's.
const themedShotPage = `<!doctype html>
<html><head><script>
const t = sessionStorage.getItem("tab-theme") || localStorage.getItem("theme") ||
  (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
document.documentElement.dataset.theme = t;
</script><style>
body { margin: 0; }
#bar { width: 300px; height: 60px; margin: 20px; background: #fff; }
[data-theme=dark] #bar { background: #111; }
</style></head><body><div id="bar"></div></body></html>`

// A shot loads the page as the user saw it: offered their colour scheme,
// and with what the page saved already in its storage.
func TestElementShotLooksAsTheUserSawIt(t *testing.T) {
	needBrowser(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := launchForCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	// Offered no scheme, the page gets the browser's own, which follows the
	// computer's appearance, as the preview does: dark on a Mac in Dark
	// mode, light on most CI machines.
	ownDark := browserPrefersDark(ctx, t, b)

	for _, c := range []struct {
		name string
		look PageLook
		dark bool
	}{
		{"nothing", PageLook{}, ownDark},
		{"a dark scheme", PageLook{ColorScheme: "dark"}, true},
		{"a light scheme", PageLook{ColorScheme: "light"}, false},
		{"dark saved for good", PageLook{ColorScheme: "light", LocalStorage: map[string]string{"theme": "dark"}}, true},
		{"dark saved in the tab", PageLook{SessionStorage: map[string]string{"tab-theme": "dark"}}, true},
		{"light saved, in a dark scheme", PageLook{ColorScheme: "dark", LocalStorage: map[string]string{"theme": "light"}}, false},
	} {
		// Each on an origin of its own, as the browser keeps a page's storage.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(themedShotPage))
		}))
		data, _, err := elementShot(ctx, b, srv.URL, Viewport{Width: 800, Height: 600}, "#bar", 1, c.look)
		srv.Close()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		size := img.Bounds().Size()
		r, g, bl, _ := img.At(size.X/2, size.Y/2).RGBA()
		if dark := r>>8 < 60 && g>>8 < 60 && bl>>8 < 60; dark != c.dark {
			t.Errorf("with %s, the bar is (%d, %d, %d), want it dark: %v", c.name, r>>8, g>>8, bl>>8, c.dark)
		}
	}
}

// browserPrefersDark reports whether b offers pages dark mode when nothing
// asks it for a scheme.
func browserPrefersDark(ctx context.Context, t *testing.T, b *Browser) bool {
	t.Helper()
	p, err := b.NewPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	res, err := evaluate(ctx, p, `matchMedia("(prefers-color-scheme: dark)").matches`)
	if err != nil {
		t.Fatal(err)
	}
	var dark bool
	if err := json.Unmarshal(res, &dark); err != nil {
		t.Fatalf("the browser's own scheme: %s: %v", res, err)
	}
	return dark
}

// A shot gets the cookies it's given, on the page's own address only, so a
// page behind a sign-in is shot signed in.
func TestElementShotSignsInWithTheCookies(t *testing.T) {
	needBrowser(t)
	var thirdParty atomic.Value
	thirdParty.Store("never asked")
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		thirdParty.Store(r.Header.Get("Cookie"))
		w.Header().Set("Content-Type", "image/gif")
	}))
	defer other.Close()
	// The other server is another site: localhost, where the page is 127.0.0.1.
	otherURL := strings.Replace(other.URL, "127.0.0.1", "localhost", 1)
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if c, err := r.Cookie("sid"); err != nil || c.Value != "s3cret" {
			_, _ = w.Write([]byte(`<!doctype html><h1 id="signin">Sign in</h1>`))
			return
		}
		_, _ = w.Write([]byte(`<!doctype html><body style="margin:0"><img src="` + otherURL + `/pixel.gif" width="1" height="1">` +
			`<nav id="staff" style="width:300px;height:60px;margin:20px;background:rgb(22,163,74)"></nav></body>`))
	}))
	defer app.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	b, err := launchForCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	vp := Viewport{Width: 800, Height: 600}

	var missing *ElementMissingError
	if _, _, err := elementShot(ctx, b, app.URL+"/staff", vp, "#staff", 1, PageLook{}); !errors.As(err, &missing) {
		t.Errorf("without cookies: got %v, want the sign-in page, where #staff is missing", err)
	}
	data, _, err := elementShot(ctx, b, app.URL+"/staff", vp, "#staff", 1, PageLook{Cookies: "theme=dark; sid=s3cret; =bad; junk"})
	if err != nil {
		t.Fatalf("with the cookies: %v", err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, bl, _ := img.At(img.Bounds().Dx()/2, img.Bounds().Dy()/2).RGBA(); r>>8 != 22 || g>>8 != 163 || bl>>8 != 74 {
		t.Errorf("the signed-in nav is (%d, %d, %d), want (22, 163, 74)", r>>8, g>>8, bl>>8)
	}
	if got := thirdParty.Load().(string); got != "" {
		t.Errorf("another site's picture was sent the cookies: %q", got)
	}
}

// slowPage scrolls smoothly and shows its parts the way many sites do: a
// card that fades in over 0.6s once it's scrolled to, an icon in it that
// loads late, a section taller than the screen whose parts each wait to be
// scrolled to, a card a script fades in, one whose fade halts halfway as on a
// busy computer, an icon that never stops floating, and a card that nothing on
// this page shows.
const slowPage = `<!doctype html>
<html><head><style>
html { scroll-behavior: smooth; }
body { margin: 0; background: #fff; }
.gap { height: 3000px; }
.card { width: 200px; height: 100px; margin: 20px; background: rgb(37, 99, 235); }
.reveal { opacity: 0; transform: translateY(16px); transition: opacity .6s, transform .6s; }
.reveal.in { opacity: 1; transform: none; }
.card img { display: block; width: 48px; height: 48px; }
#tall .card { height: 300px; margin: 0 0 500px; }
#float { animation: float 2s ease-in-out infinite alternate; }
@keyframes float { to { transform: translateY(10px); } }
#unseen { opacity: 0; }
</style></head><body>
<div class="gap"></div>
<a class="card reveal" id="card" style="display:block"><img id="icon" src="/icon.png" loading="lazy" width="48" height="48"></a>
<div class="gap"></div>
<section id="tall"><div class="card reveal"></div><div class="card reveal"></div><div class="card reveal"></div></section>
<div class="card" id="script" style="opacity:0"></div>
<div class="gap"></div>
<div class="card" id="halting" style="opacity:0"></div>
<div class="card" id="float"></div>
<div class="card" id="unseen"></div>
<script>
const io = new IntersectionObserver((entries) => entries.forEach((e) => {
	if (!e.isIntersecting) return;
	io.unobserve(e.target);
	if (e.target.id === "halting") {
		setTimeout(() => (e.target.style.opacity = 0.5), 100);
		setTimeout(() => (e.target.style.opacity = 1), 800);
		return;
	}
	if (e.target.id !== "script") return e.target.classList.add("in");
	const from = performance.now() + 300;
	requestAnimationFrame(function step(now) {
		e.target.style.opacity = Math.min(1, Math.max(0, (now - from) / 500));
		if (now < from + 500) requestAnimationFrame(step);
	});
}), { rootMargin: "0px 0px -8% 0px" });
document.querySelectorAll(".reveal, #script, #halting").forEach((el) => io.observe(el));
</script>
</body></html>`

// A picked element's picture shows it as the user sees it, however slowly
// the page brings it in, never the blank page it wasn't on yet; one the page
// doesn't show at all is said to be missing instead of pictured blank.
func TestElementShotWaitsForWhatIsComing(t *testing.T) {
	needBrowser(t)
	var icon bytes.Buffer
	square := image.NewRGBA(image.Rect(0, 0, 48, 48))
	draw.Draw(square, square.Bounds(), image.NewUniform(color.RGBA{220, 38, 38, 255}), image.Point{}, draw.Src)
	if err := png.Encode(&icon, square); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/icon.png" {
			time.Sleep(1200 * time.Millisecond)
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(icon.Bytes())
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(slowPage))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	b, err := launchForCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	vp := Viewport{Width: 800, Height: 600}
	blue, red := color.RGBA{37, 99, 235, 255}, color.RGBA{220, 38, 38, 255}

	for _, c := range []struct {
		what, selector string
		at             []image.Point // in CSS pixels from the element's corner
		want           color.RGBA
	}{
		{"a card that fades in", "#card", []image.Point{{150, 50}}, blue},
		{"an icon that loads late in it", "#icon", []image.Point{{24, 24}}, red},
		{"each part of a section taller than the screen", "#tall", []image.Point{{100, 150}, {100, 950}, {100, 1750}}, blue},
		{"a card a script fades in", "#script", []image.Point{{100, 50}}, blue},
		{"a card whose fade halts halfway for a moment", "#halting", []image.Point{{100, 50}}, blue},
		{"a card that never stops moving", "#float", []image.Point{{100, 50}}, blue},
	} {
		data, _, err := elementShot(ctx, b, srv.URL, vp, c.selector, 1, PageLook{})
		if err != nil {
			t.Errorf("%s: %v", c.what, err)
			continue
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: not a PNG: %v", c.what, err)
		}
		for _, at := range c.at {
			// The section sits at the window's left edge, with no margin there.
			x := at.X + elementShotPad
			if c.selector == "#tall" {
				x = at.X
			}
			if got := color.RGBAModel.Convert(img.At(x, at.Y+elementShotPad)); got != c.want {
				t.Errorf("%s: the picture is %v at %v, want %v", c.what, got, at, c.want)
			}
		}
	}

	var missing *ElementMissingError
	if _, _, err := elementShot(ctx, b, srv.URL, vp, "#unseen", 1, PageLook{}); !errors.As(err, &missing) || !strings.Contains(err.Error(), "isn't shown") {
		t.Errorf("a card the page doesn't show: %v, want an error saying it isn't shown", err)
	}
}
