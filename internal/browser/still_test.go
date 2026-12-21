package browser

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Stickers that small screens hide, each with an entrance that starts a
// second after it shows. A tall screenshot lays the page out at 1×1 for a
// moment, which hides them and starts their entrances over.
const entrancePage = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Stickers</title><style>
body { margin: 0; height: 1500px; background: #ffffff; color: #111111; font: 16px/1.5 Georgia, serif }
h1 { position: absolute; top: 620px; left: 20px }
.sticker { position: absolute; top: 100px; width: 100px; height: 100px }
.in { width: 100px; height: 100px; background: #d01010; animation: slap .3s ease-out 1s backwards }
.drawn::before { content: ""; display: block; width: 100px; height: 100px; background: #1010d0; animation: slap .3s ease-out 1s backwards }
.held { width: 100px; height: 100px; background: #10a010; animation: slap .3s ease-out backwards paused }
.spin { width: 100px; height: 100px; background: #101010; animation: spin 4s linear infinite }
@keyframes slap { 0% { opacity: 0; transform: scale(1.7) } }
@keyframes spin { to { rotate: 360deg } }
@media (max-width: 1023px) { .sticker { display: none } }
</style></head><body><h1>Stickers</h1>
<div class="sticker" style="left: 100px"><div class="in"></div></div>
<div class="sticker" style="left: 300px"><div class="drawn"></div></div>
<div class="sticker" style="left: 500px"><div class="held"></div></div>
<div class="sticker" style="left: 700px"><div class="spin" style="animation-delay: 0.1s"></div></div>
</body></html>`

func TestScreenshotsKeepEntrancesThatHaveEnded(t *testing.T) {
	needBrowser(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(entrancePage))
	}))
	t.Cleanup(site.Close)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	look := func(what string, jpeg []byte) {
		t.Helper()
		img, _, err := image.Decode(bytes.NewReader(jpeg))
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		for _, s := range []struct {
			name string
			x    int
			want color.RGBA
		}{
			{"the sticker", 150, color.RGBA{0xd0, 0x10, 0x10, 255}},
			{"the one drawn with ::before", 350, color.RGBA{0x10, 0x10, 0xd0, 255}},
			{"the one whose entrance is paused at its start", 550, color.RGBA{255, 255, 255, 255}},
			{"the one that never stops", 750, color.RGBA{0x10, 0x10, 0x10, 255}},
		} {
			r, g, b, _ := img.At(s.x, 150).RGBA()
			near := func(a uint32, b uint8) bool { d := int(a>>8) - int(b); return d > -24 && d < 24 }
			if !near(r, s.want.R) || !near(g, s.want.G) || !near(b, s.want.B) {
				t.Errorf("%s: %s is #%02x%02x%02x, want #%02x%02x%02x", what, s.name, r>>8, g>>8, b>>8, s.want.R, s.want.G, s.want.B)
			}
		}
	}

	rep, err := Check(ctx, site.URL, []Viewport{Desktop})
	if err != nil {
		t.Fatal(err)
	}
	look("the page check", rep.Views[0].Screenshot)

	b, err := launchForCheck(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	p, err := b.NewPage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{"width": 1280, "height": 800, "deviceScaleFactor": 1, "mobile": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Call(ctx, "Page.navigate", map[string]any{"url": site.URL}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // the entrances are still to come
	const state = `JSON.stringify([...document.querySelectorAll(".sticker > *")].map((e) => [e.outerHTML, getComputedStyle(e).animationDelay, getComputedStyle(e, "::before").animationDelay])) + document.adoptedStyleSheets.length`
	before, err := evaluate(ctx, p, state)
	if err != nil {
		t.Fatal(err)
	}
	clip := map[string]any{"x": 0, "y": 0, "width": 1280, "height": 1500, "scale": 1}
	look("the first picture", screenshot(ctx, p, clip, 90))
	look("another right after it", screenshot(ctx, p, clip, 90)) // the first one starts them over too
	if after, _ := evaluate(ctx, p, state); string(after) != string(before) {
		t.Errorf("the page isn't left as it was:\n%s\n%s", before, after)
	}
}
