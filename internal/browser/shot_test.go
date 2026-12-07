package browser

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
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

	for _, c := range []struct {
		name string
		look PageLook
		dark bool
	}{
		{"nothing", PageLook{}, false},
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
