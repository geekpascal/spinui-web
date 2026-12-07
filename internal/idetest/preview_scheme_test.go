package idetest

import (
	"context"
	"testing"
	"time"
)

// The page in the preview sees the system's light or dark mode, as in a
// browser tab, on the backdrop a tab would give it; SpinUI itself stays dark.
func TestPreviewFollowsTheSystemsLightOrDarkMode(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "previewscheme", site("Pick Home")))
	src := openPickablePreview(p)
	spinUI := p.text(`getComputedStyle(document.body).backgroundColor`)
	const modeJS = `matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"`

	// The system as it is: SpinUI's own page sees it, whatever its theme.
	system := p.text(modeJS)
	waitForFrameValue(p, src, "the page to see the system's "+system+" mode", modeJS, system)

	// Switching it. The switch reaches every frame whatever its scheme, so
	// here the backdrop tells whether the frame follows it.
	for _, mode := range []string{"dark", "light"} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, err := p.p.Call(ctx, "Emulation.setEmulatedMedia", map[string]any{
			"features": []map[string]string{{"name": "prefers-color-scheme", "value": mode}},
		})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		waitForFrameValue(p, src, "the page to see the system in "+mode+" mode", modeJS, mode)
		backdrop := p.text(`getComputedStyle(document.querySelector("#previewFrame")).backgroundColor`)
		if white := backdrop == "rgb(255, 255, 255)"; white != (mode == "light") {
			t.Errorf("in %s mode the page's backdrop is %s, want it %s", mode, backdrop, map[bool]string{true: "white", false: "dark"}[mode == "light"])
		}
		if got := p.text(`getComputedStyle(document.body).backgroundColor`); got != spinUI {
			t.Errorf("in %s mode SpinUI's own background is %s, want it to stay %s", mode, got, spinUI)
		}
	}
}
