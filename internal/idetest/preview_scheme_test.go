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

	// SpinUI opened with the system in each mode. It opens again for each,
	// because a page that is already open isn't always restyled when the mode
	// switches under it: macOS's Chrome on CI keeps the frame's old backdrop
	// while new elements get the new one.
	for _, mode := range []string{"dark", "light"} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, err := p.p.Call(ctx, "Emulation.setEmulatedMedia", map[string]any{
			"features": []map[string]string{{"name": "prefers-color-scheme", "value": mode}},
		})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		// The old page stays up until the new one replaces it, so it's marked
		// and the wait is for a page without the mark.
		p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
		p.waitFor("SpinUI to open again in "+mode+" mode", `!window.smokeBeforeReload && document.readyState === "complete" &&
			!!document.querySelector("#explorerTree [data-path='index.html']")`)
		src := openPickablePreview(p)
		waitForFrameValue(p, src, "the page to see the system in "+mode+" mode", modeJS, mode)
		// A tab's backdrop is its canvas colour in the mode it follows, as
		// this browser gives it.
		tab := p.text(`(() => {
  const probe = document.createElement("div");
  probe.style.cssText = "color-scheme: light dark; background: Canvas";
  document.body.append(probe);
  const color = getComputedStyle(probe).backgroundColor;
  probe.remove();
  return color;
})()`)
		backdrop := p.text(`getComputedStyle(document.querySelector("#previewFrame")).backgroundColor`)
		if backdrop != tab {
			t.Errorf("in %s mode the page's backdrop is %s, want a tab's, %s", mode, backdrop, tab)
		}
		if mode == "light" && backdrop != "rgb(255, 255, 255)" {
			t.Errorf("in light mode the page's backdrop is %s, want white", backdrop)
		}
		if got := p.text(`getComputedStyle(document.body).backgroundColor`); got != spinUI {
			t.Errorf("in %s mode SpinUI's own background is %s, want it to stay %s", mode, got, spinUI)
		}
	}
}
