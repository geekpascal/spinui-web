package idetest

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The Pick button in the preview's toolbar: point at an element in the
// page, and it goes to the chat as a chip the model can act on.

const pickPage = "<!doctype html>\n<html><head><title>Pick Home</title>\n" +
	"<style>body{margin:0;font-family:sans-serif}.hero{padding:40px}" +
	".cta{display:inline-block;padding:12px 24px;background:#2563eb;color:#fff;border-radius:8px}</style>\n" +
	"</head>\n<body>\n<main class=\"hero\">\n<h1>Plants, delivered</h1>\n" +
	"<a class=\"cta\" href=\"#signup\" onclick=\"document.body.dataset.clicked = 'yes'\">Get started</a>\n" +
	"</main>\n</body></html>\n"

// pickCursor is the page's cursor: "crosshair" while it's picking.
const pickCursor = `getComputedStyle(document.body).cursor`

const pickPressed = `document.querySelector("#previewPickButton").getAttribute("aria-pressed")`

// Hovering outlines the element with its name and size; clicking it puts
// it on the chat instead of following the link, and the model gets where
// it is, what it looks like and its HTML.
func TestPreviewPickAddsAnElementToTheChat(t *testing.T) {
	e := start(t)
	e.model.script("pick", script{reply: "Made the button bigger."})
	files := site("Pick Home")
	files["index.html"] = pickPage
	p := e.open(t, e.project(t, "pick", files))
	src := openPickablePreview(p)

	p.click("#previewPickButton")
	waitForFrameValue(p, src, "the page to start picking", pickCursor, "crosshair")
	x, y := framePoint(p, src, ".cta")
	size := p.frameText(src, `(() => {
  const r = document.querySelector(".cta").getBoundingClientRect();
  return Math.round(r.width) + "×" + Math.round(r.height);
})()`)
	p.mouse("mouseMoved", x, y)
	waitForFrameValue(p, src, "the outline's label",
		`document.querySelector("spinui-picker")?.shadowRoot.querySelector("[data-label]").textContent || ""`,
		"a.cta · "+size)

	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
	chip := "<a.cta> · " + size
	p.waitFor("the element's chip in the chat", fmt.Sprintf(
		`[...document.querySelectorAll("#composerImageChips .image-chip-name")].some((n) => n.textContent === %q)`, chip))
	p.waitFor("the Pick button to come up", pickPressed+` === "false"`)
	if got := p.frameText(src, `[document.body.dataset.clicked || "not clicked", location.hash || "no hash",
  document.querySelector("spinui-picker") ? "outlined" : "no outline", getComputedStyle(document.body).cursor].join(", ")`); got != "not clicked, no hash, no outline, auto" {
		t.Errorf("after the pick, the page has %q; want its click handler not run, the link not followed, the outline gone and its cursor back", got)
	}

	p.send("Make this bigger [smoke:pick]")
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("Made the button bigger.")`)
	got := e.model.lastMessage("pick")
	line := strings.Count(pickPage[:strings.Index(pickPage, `<a class="cta"`)], "\n") + 1
	for _, want := range []string{
		"The user pointed at this element in the preview of / (`index.html`, around line " + strconv.Itoa(line) + ")",
		"- selector: `a.cta`",
		"- size: " + size + "px",
		`- text: "Get started"`,
		"background-color: rgb(37, 99, 235)",
		"border-radius: 8px",
		"```html\n<a class=\"cta\" href=\"#signup\"",
		"Make this bigger",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the model's message is missing %q; it was:\n%s", want, got)
		}
	}
}

// Escape stops picking, from SpinUI or from the page, and the page acts on
// clicks again. A page SpinUI didn't serve can't be picked from.
func TestPreviewPickStopsAndNeedsTheBridge(t *testing.T) {
	e := start(t)
	files := site("Pick Home")
	files["index.html"] = pickPage
	p := e.open(t, e.project(t, "pickstop", files))
	src := openPickablePreview(p)

	p.click("#previewPickButton")
	waitForFrameValue(p, src, "the page to start picking", pickCursor, "crosshair")
	p.press("Escape")
	p.waitFor("the Pick button to come up", pickPressed+` === "false"`)
	waitForFrameValue(p, src, "the page to stop picking", pickCursor, "auto")
	x, y := framePoint(p, src, ".cta")
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
	waitForFrameValue(p, src, "the link's click handler to run", `document.body.dataset.clicked || "not clicked"`, "yes")

	p.click("#previewPickButton")
	waitForFrameValue(p, src, "the page to start picking again", pickCursor, "crosshair")
	p.frameText(src, `(dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })), "")`)
	p.waitFor("the Pick button to come up after Escape in the page", pickPressed+` === "false"`)
	waitForFrameValue(p, src, "the page to stop picking again", pickCursor, "auto")

	// Only SpinUI can start picking; the page asking itself does nothing.
	p.frameText(src, `(postMessage({ spinuiPreview: true, type: "pick", on: true }, "*"), "")`)
	p.eval(`new Promise((r) => setTimeout(r, 500))`)
	if got := p.frameText(src, pickCursor); got != "auto" {
		t.Errorf("after the page asked itself to pick, its cursor is %q, want auto", got)
	}
	// Nor can it put an element on the chat when SpinUI isn't picking.
	p.frameText(src, `(parent.postMessage({ spinuiPreview: true, type: "picked",
  element: { name: "a.sneaky", selector: "a", width: 1, height: 1, html: "<a>sneaky</a>" } }, "*"), "")`)
	p.eval(`new Promise((r) => setTimeout(r, 500))`)
	if got := p.text(`document.querySelector("#composerImageChips").textContent`); strings.Contains(got, "sneaky") {
		t.Errorf("the page put an element on the chat by itself: %q", got)
	}

	// The stand-in model's server isn't SpinUI's, so its page has no bridge.
	p.eval(fmt.Sprintf(`loadPreviewFrame(%q)`, e.model.baseURL()+"/models"))
	p.waitFor("the other page", `document.querySelector("#previewFrame").src.endsWith("/v1/models")`)
	p.eval(`new Promise((r) => setTimeout(r, 1000))`)
	if got := p.text(`String(document.querySelector("#previewPickButton").disabled)`); got != "true" {
		t.Errorf("on a page without the bridge, the Pick button's disabled is %s, want true", got)
	}
}

// openPickablePreview shows the preview and waits until its page can be
// picked from; it returns the frame's URL.
func openPickablePreview(p *page) string {
	p.t.Helper()
	p.click("#previewTabButton")
	p.waitFor("the preview and its toolbar", visible("#previewToolbar")+" && "+previewShown)
	p.waitFor("the Pick button to be ready", `!document.querySelector("#previewPickButton").disabled`)
	src := p.text(`document.querySelector("#previewFrame").src`)
	if title := waitForFrameTitle(p, src, "Pick Home"); title != "Pick Home" {
		p.t.Fatalf("the preview's title is %q, want Pick Home", title)
	}
	return src
}

// waitForFrameValue waits up to 10s for js, run in the frame at src, to
// give want.
func waitForFrameValue(p *page, src, what, js, want string) {
	p.t.Helper()
	var got string
	for i := 0; i < 100; i++ {
		if got = p.frameText(src, js); got == want {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	p.t.Fatalf("waited 10s for %s: got %q, want %q", what, got, want)
}

// framePoint is where, on SpinUI's page, the middle of the element sel
// picks in the frame at src is.
func framePoint(p *page, src, sel string) (float64, float64) {
	p.t.Helper()
	type rect struct{ Left, Top, Width, Height float64 }
	var frame, el rect
	var inner float64
	_ = json.Unmarshal(p.eval(`JSON.parse(JSON.stringify(document.querySelector("#previewFrame").getBoundingClientRect()))`), &frame)
	if err := json.Unmarshal([]byte(p.frameText(src, fmt.Sprintf(`JSON.stringify(document.querySelector(%q).getBoundingClientRect())`, sel))), &el); err != nil {
		p.t.Fatalf("finding %s in the preview: %v", sel, err)
	}
	inner, _ = strconv.ParseFloat(p.frameText(src, `String(innerWidth)`), 64)
	scale := 1.0
	if inner > 0 && frame.Width > 0 {
		scale = frame.Width / inner // the zoom
	}
	return frame.Left + (el.Left+el.Width/2)*scale, frame.Top + (el.Top+el.Height/2)*scale
}

// mouse sends a real mouse event at x, y on SpinUI's page: "mouseMoved",
// or "mousePressed" and "mouseReleased" for the left button.
func (p *page) mouse(typ string, x, y float64) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	params := map[string]any{"type": typ, "x": x, "y": y}
	if typ != "mouseMoved" {
		params["button"] = "left"
		params["clickCount"] = 1
	}
	if _, err := p.p.Call(ctx, "Input.dispatchMouseEvent", params); err != nil {
		p.t.Fatal(err)
	}
}
