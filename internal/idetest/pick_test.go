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

	// Its picture is on the chip before the message goes.
	p.waitFor("the element's picture on its chip", `document.querySelector("#composerImageChips .element-chip-thumb img")`)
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
	// The stand-in model can't see, so it isn't sent the element's picture.
	if imgs := e.model.lastImages("pick"); len(imgs) != 0 || strings.Contains(got, "a picture of it") {
		t.Errorf("a model that can't see got %d images, and a message that says %q", len(imgs), got)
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

// pickShotPage is pickPage with a button that adds a paragraph, which isn't
// there when the page first loads.
var pickShotPage = strings.Replace(pickPage, "</main>",
	"<button id=\"more\" onclick=\"this.insertAdjacentHTML('afterend', '<p class=&quot;later&quot;>Added later</p>')\">More</button>\n</main>", 1)

// A picked element's chip shows a picture of it, taken afresh. Hovering
// the chip shows the picture bigger, with the element's name, size, place
// and selector; clicking it opens it full size; and a model that can see
// gets it with the message. An element the page only adds once it's used
// has no picture, so its card shows its HTML.
func TestPreviewPickShowsAPictureOfTheElement(t *testing.T) {
	e := start(t)
	e.model.script("pickshot", script{reply: "That's the sign-up button."})
	files := site("Pick Home")
	files["index.html"] = pickShotPage
	p := e.open(t, e.project(t, "pickshot", files))
	src := openPickablePreview(p)

	size := pickElement(p, src, ".cta", "a.cta")
	p.waitFor("the element's picture on its chip",
		`document.querySelector("#composerImageChips .element-chip-thumb img")?.src.startsWith("data:image/png;base64,")`,
		`document.querySelector("#composerImageChips .element-chip")?.outerHTML.slice(0, 600) || "no element chip"`)
	shot := p.text(`document.querySelector("#composerImageChips .element-chip-thumb img").src`)

	// The picture is the button, with a margin: twice its size, and its
	// blue just inside its left edge.
	var w, h int
	fmt.Sscanf(size, "%d×%d", &w, &h)
	var got struct{ W, H, R, G, B int }
	_ = json.Unmarshal(p.eval(`(async () => {
  const img = document.querySelector("#composerImageChips .element-chip-thumb img");
  await img.decode();
  const c = document.createElement("canvas");
  c.width = img.naturalWidth;
  c.height = img.naturalHeight;
  const g = c.getContext("2d");
  g.drawImage(img, 0, 0);
  const [R, G, B] = g.getImageData(22, Math.floor(c.height / 2), 1, 1).data;
  return { W: c.width, H: c.height, R, G, B };
})()`), &got)
	near := func(a, b, by int) bool { return a-b <= by && b-a <= by }
	if !near(got.W, (w+16)*2, 2) || !near(got.H, (h+16)*2, 2) {
		t.Errorf("the picture is %d×%d, want about %d×%d: the %s button at twice its size, with an 8px margin", got.W, got.H, (w+16)*2, (h+16)*2, size)
	}
	if !near(got.R, 37, 4) || !near(got.G, 99, 4) || !near(got.B, 235, 4) {
		t.Errorf("just inside the button's left edge the picture is rgb(%d, %d, %d), want its blue, rgb(37, 99, 235)", got.R, got.G, got.B)
	}

	// Hovering the chip shows the card above the composer, on top of the chat.
	p.hover("#composerImageChips .element-chip .image-chip-name")
	p.waitFor("the card over the chip", `getComputedStyle(document.querySelector(".element-chip .element-card")).opacity === "1"`)
	line := strings.Count(pickShotPage[:strings.Index(pickShotPage, `<a class="cta"`)], "\n") + 1
	if got, want := p.text(`document.querySelector(".element-card-meta").textContent`), "<a.cta> · "+size+" · index.html:"+strconv.Itoa(line); got != want {
		t.Errorf("the card says %q, want %q", got, want)
	}
	if got := p.text(`document.querySelector(".element-card-selector").textContent`); got != "a.cta" {
		t.Errorf("the card's selector is %q, want a.cta", got)
	}
	if got := p.text(`document.querySelector(".element-card-picture img")?.src || "no picture"`); got != shot {
		t.Errorf("the card's picture isn't the chip's: %.80s", got)
	}
	if got := p.text(`(() => {
  const card = document.querySelector(".element-card").getBoundingClientRect();
  const surface = document.querySelector(".composer-surface").getBoundingClientRect();
  const top = document.elementFromPoint(card.left + card.width / 2, card.top + card.height / 2);
  return [card.top >= 0 && card.bottom <= surface.top ? "above the composer" : "at " + card.top + "-" + card.bottom + ", composer at " + surface.top,
    top?.closest(".element-card") ? "on top" : "under " + (top?.className || "nothing")].join(", ");
})()`); got != "above the composer, on top" {
		t.Errorf("the card is %s; want it above the composer and on top", got)
	}

	// Clicking the thumbnail, or the card's picture, opens it full size.
	for _, sel := range []string{"#composerImageChips .element-chip-thumb", ".element-card-picture"} {
		p.hover("#composerImageChips .element-chip .image-chip-name")
		p.waitFor("the card over the chip", `getComputedStyle(document.querySelector(".element-chip .element-card")).opacity === "1"`)
		x, y := center(p, sel)
		p.mouse("mousePressed", x, y)
		p.mouse("mouseReleased", x, y)
		p.waitFor("the viewer, from "+sel, fmt.Sprintf(`document.querySelector("#imagePreviewDialog").open && document.querySelector("#imagePreviewImg").src === %q`, shot))
		p.press("Escape")
		p.waitFor("the viewer to close", `!document.querySelector("#imagePreviewDialog").open`)
	}

	// A model that can see gets the picture with the message, and is told
	// what it is; the message in the chat shows it on the element's chip.
	p.eval(`currentConfig.model = "smoke-vision"`)
	p.send("What is this? [smoke:pickshot]")
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("That's the sign-up button.")`)
	if imgs := e.model.lastImages("pickshot"); len(imgs) != 1 || imgs[0] != shot {
		t.Errorf("the model got %d images with the message, want the element's picture", len(imgs))
	}
	if msg := e.model.lastMessage("pickshot"); !strings.Contains(msg, "- a picture of it, taken as the page first loads, is attached") {
		t.Errorf("the model isn't told the picture is the element's; it got:\n%s", msg)
	}
	if got := p.text(`document.querySelector("#messages .user-brief-files .element-chip-thumb img")?.src || "no picture"`); got != shot {
		t.Errorf("the sent message's chip has no picture of the element: %.80s", got)
	}

	// An element the page adds once it's used isn't there for the picture.
	p.frameText(src, `(document.querySelector("#more").click(), "")`)
	waitForFrameValue(p, src, "the added paragraph", `document.querySelector(".later")?.textContent || ""`, "Added later")
	pickElement(p, src, ".later", "p.later")
	p.waitFor("the chip to give up on a picture", `document.querySelector("#composerImageChips .element-chip .element-card-note")`)
	if got := p.text(`document.querySelector("#composerImageChips .element-chip .image-chip-fallback img") ? "the page's icon" : "no icon"`); got != "the page's icon" {
		t.Errorf("without a picture the chip shows %s, want the page's icon", got)
	}
	if got := p.text(`document.querySelector(".element-card-note").textContent`); got != "No picture: nothing on the page matches p.later when it first loads" {
		t.Errorf("the card says %q", got)
	}
	if got := p.text(`document.querySelector(".element-card-html").textContent`); got != `<p class="later">Added later</p>` {
		t.Errorf("the card's HTML is %q, want the paragraph's", got)
	}
}

// pickElement picks the element sel finds in the frame at src, named name,
// and waits for its chip; it gives the element's size, as "W×H".
func pickElement(p *page, src, sel, name string) string {
	p.t.Helper()
	p.click("#previewPickButton")
	waitForFrameValue(p, src, "the page to start picking", pickCursor, "crosshair")
	x, y := framePoint(p, src, sel)
	size := p.frameText(src, fmt.Sprintf(`(() => {
  const r = document.querySelector(%q).getBoundingClientRect();
  return Math.round(r.width) + "×" + Math.round(r.height);
})()`, sel))
	p.mouse("mouseMoved", x, y)
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
	p.waitFor("the "+name+" chip in the chat", fmt.Sprintf(
		`[...document.querySelectorAll("#composerImageChips .image-chip-name")].some((n) => n.textContent === %q)`, "<"+name+"> · "+size))
	return size
}

// center is the middle of the element sel picks on SpinUI's page.
func center(p *page, sel string) (float64, float64) {
	p.t.Helper()
	var r struct{ X, Y float64 }
	if err := json.Unmarshal(p.eval(fmt.Sprintf(`(() => {
  const r = document.querySelector(%q).getBoundingClientRect();
  return { X: r.left + r.width / 2, Y: r.top + r.height / 2 };
})()`, sel)), &r); err != nil {
		p.t.Fatalf("finding %s: %v", sel, err)
	}
	return r.X, r.Y
}

// hover moves the mouse to the middle of the element sel picks.
func (p *page) hover(sel string) {
	p.t.Helper()
	x, y := center(p, sel)
	p.mouse("mouseMoved", x, y)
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
