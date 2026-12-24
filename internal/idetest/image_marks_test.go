package idetest

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
)

// plainPNG is a w×h picture of one colour, as a data: URL.
func plainPNG(t *testing.T, w, h int, c color.Color) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// pixelAt is the colour of a data: URL PNG at a share of its width and height.
func pixelAt(t *testing.T, dataURL string, fx, fy float64) color.RGBA {
	t.Helper()
	_, b64, _ := strings.Cut(dataURL, ",")
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r := img.Bounds()
	return color.RGBAModel.Convert(img.At(int(fx*float64(r.Dx())), int(fy*float64(r.Dy())))).(color.RGBA)
}

// drawOn drags across the picture in the preview, through points given as
// shares of its width and height.
func drawOn(p *page, points ...[2]float64) {
	p.t.Helper()
	cx, cy := center(p, "#imagePreviewMarks")
	var w, h float64
	fmt.Sscan(p.text(`(() => { const r = document.querySelector("#imagePreviewMarks").getBoundingClientRect(); return r.width + " " + r.height; })()`), &w, &h)
	at := func(pt [2]float64) (float64, float64) { return cx + (pt[0]-0.5)*w, cy + (pt[1]-0.5)*h }
	x, y := at(points[0])
	p.mouse("mouseMoved", x, y)
	p.mouse("mousePressed", x, y)
	for i := 1; i < len(points); i++ {
		// Through the middle too, as a hand moves.
		mx, my := at([2]float64{(points[i-1][0] + points[i][0]) / 2, (points[i-1][1] + points[i][1]) / 2})
		p.mouse("mouseMoved", mx, my)
		x, y = at(points[i])
		p.mouse("mouseMoved", x, y)
	}
	p.mouse("mouseReleased", x, y)
}

const (
	previewOpen   = `document.querySelector("#imagePreviewDialog").open`
	previewClosed = `!document.querySelector("#imagePreviewDialog").open`
	markCount     = `String(imageMarks.marks.length)`
)

// openPicture opens the n-th picture of the composer in the preview.
func openPicture(p *page, n int) {
	p.t.Helper()
	p.click(fmt.Sprintf("#composerImageChips .image-chip:nth-of-type(%d) .image-preview-trigger", n))
	p.waitFor("the preview", previewOpen+` && document.querySelector("#imagePreviewImg").naturalWidth > 0 && document.querySelector("#imagePreviewMarks").width === document.querySelector("#imagePreviewImg").naturalWidth`)
}

// The user draws on an attached picture in the preview, and the model gets
// the picture with the marks on it, and is told whose they are and where.
// The picture as it was stays with the attachment, so the marks can be
// undone or cleared until the message goes.
func TestDrawOnAPictureForTheAgent(t *testing.T) {
	e := start(t)
	e.model.script("marks", script{reply: "I see the box."})
	e.model.script("again", script{reply: "And the arrow."})
	p := e.open(t, e.project(t, "marks", site("Marks")))
	grey, blue := plainPNG(t, 800, 500, color.RGBA{120, 120, 120, 255}), plainPNG(t, 300, 600, color.RGBA{20, 40, 160, 255})
	p.eval(fmt.Sprintf(`currentConfig.model = "smoke-vision",
  attachedContext.push({ filename: "first.png", mimeType: "image/png", dataUrl: %q }, { filename: "page.png", mimeType: "image/png", dataUrl: %q }),
  renderImageChips(), true`, blue, grey))

	openPicture(p, 2)
	if got := p.text(`document.querySelector("#imagePreviewImg").src === ` + fmt.Sprintf("%q", grey) + ` ? "as it was" : "changed"`); got != "as it was" {
		t.Errorf("the preview shows the picture %s", got)
	}
	// The tools and the picture fit in the window.
	if got := p.text(`(() => { const r = document.querySelector(".image-preview-shell").getBoundingClientRect(); return r.top >= 0 && r.bottom <= innerHeight && r.left >= 0 && r.right <= innerWidth ? "fits" : JSON.stringify(r) + " in " + innerWidth + "x" + innerHeight; })()`); got != "fits" {
		t.Errorf("the preview doesn't fit the window: %s", got)
	}

	// A click alone isn't a mark.
	drawOn(p, [2]float64{0.5, 0.5})
	if got := p.text(markCount); got != "0" {
		t.Errorf("a click drew %s marks", got)
	}
	// A box, and a pen line that's undone and brought back.
	p.click(`[data-mark-tool="box"]`)
	drawOn(p, [2]float64{0.2, 0.2}, [2]float64{0.6, 0.7})
	p.click(`[data-mark-tool="pen"]`)
	p.click(`[data-mark-colour="yellow"]`)
	drawOn(p, [2]float64{0.7, 0.9}, [2]float64{0.8, 0.85}, [2]float64{0.9, 0.9})
	if got := p.text(markCount); got != "2" {
		t.Fatalf("after a box and a line there are %s marks", got)
	}
	p.click("#imageMarkUndo")
	p.eval(`redoImageMark(), true`)
	p.click("#imageMarkUndo")
	if got := p.text(markCount); got != "1" {
		t.Errorf("after undoing the line there are %s marks, want the box", got)
	}

	// Moving to the other picture keeps the drawing, and that picture is clean.
	p.click("#imagePreviewPrev")
	p.waitFor("the other picture", `imageMarks.marks.length === 0 && document.querySelector("#imagePreviewImg").naturalWidth === 300`)
	if got := p.text(`JSON.stringify(attachedContext.map((c) => (c.marks || []).length + (c.unmarked ? " kept" : "")))`); got != `["0","1 kept"]` {
		t.Errorf("the attachments' marks are %s", got)
	}
	p.click("#imagePreviewNext")
	p.waitFor("the drawing again", `imageMarks.marks.length === 1 && document.querySelector("#imagePreviewImg").naturalWidth === 800`)
	if got := p.text(`document.querySelector("#imagePreviewImg").src === ` + fmt.Sprintf("%q", grey) + ` ? "under the marks" : "with marks burnt in"`); got != "under the marks" {
		t.Errorf("opened again, the picture is %s", got)
	}
	// Escape closes it and loses nothing.
	p.press("Escape")
	p.waitFor("the preview to close", previewClosed)

	p.send("What's wrong here? [smoke:marks]")
	// Until the run ends too: Send is Stop while it goes on.
	p.waitFor("the reply", `!isRunning && document.querySelector("#messages").textContent.includes("I see the box.")`)
	imgs := e.model.lastImages("marks")
	if len(imgs) != 2 || imgs[0] != blue || imgs[1] == grey {
		t.Fatalf("the model got %d pictures; want the first as it was and the second with its marks", len(imgs))
	}
	if c := pixelAt(t, imgs[1], 0.2, 0.45); c.R < 200 || c.G > 120 {
		t.Errorf("the box's left side is %v in the picture sent, want red", c)
	}
	if c := pixelAt(t, imgs[1], 0.4, 0.45); c != (color.RGBA{120, 120, 120, 255}) {
		t.Errorf("inside the box the picture sent is %v, want it untouched", c)
	}
	msg := e.model.lastMessage("marks")
	for _, want := range []string{"I drew on the attached image", "mine, not part of the picture", "- image 2 (page.png): a red box around 20% to 60% across, 20% to 70% down", "What's wrong here?"} {
		if !strings.Contains(msg, want) {
			t.Errorf("the model isn't told %q; it got:\n%s", want, msg)
		}
	}
	if got := p.text(`[...document.querySelectorAll("#messages .user-brief-text")].pop().textContent.trim()`); strings.Contains(got, "I drew on") {
		t.Errorf("the note for the model shows in the chat: %q", got)
	}

	// Drawing on a picture already sent attaches a marked copy to the next message.
	p.click(`#messages .user-brief-images .image-preview-trigger`)
	p.waitFor("the sent picture", previewOpen+` && document.querySelector("#imagePreviewImg").naturalWidth === 300`)
	if got := p.text(`document.querySelector("#imageMarkDone").textContent + " " + document.querySelector("#imageMarkDone").disabled`); got != "Add to message true" {
		t.Errorf("on a sent picture with no marks the button is %q", got)
	}
	p.click(`[data-mark-tool="arrow"]`)
	drawOn(p, [2]float64{0.2, 0.2}, [2]float64{0.5, 0.5})
	p.click("#imageMarkDone")
	p.waitFor("the preview to close", previewClosed)
	if got := p.text(`JSON.stringify(attachedContext.map((c) => c.filename))`); got != `["first-marked.png"]` {
		t.Errorf("the composer holds %s, want the marked copy", got)
	}
	// Cleared, it goes back to the picture as it was.
	openPicture(p, 1)
	p.click("#imageMarkClear")
	p.click("#imageMarkDone")
	p.waitFor("the preview to close", previewClosed)
	if got := p.text(`attachedContext[0].dataUrl === ` + fmt.Sprintf("%q", blue) + ` && !attachedContext[0].marks ? "as it was" : "still marked"`); got != "as it was" {
		t.Errorf("cleared, the attachment is %s", got)
	}
	openPicture(p, 1)
	p.eval(`redoImageMark(), true`) // a new look at it has nothing to redo
	p.click(`[data-mark-colour="blue"]`)
	drawOn(p, [2]float64{0.9, 0.9}, [2]float64{0.5, 0.5})
	p.press("Escape")
	p.waitFor("the preview to close", previewClosed)
	p.send("[smoke:again] and this")
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("And the arrow.")`)
	if msg := e.model.lastMessage("again"); !strings.Contains(msg, "- image 1 (first-marked.png): a blue arrow pointing at 50% across, 50% down") {
		t.Errorf("the model isn't told where the arrow points; it got:\n%s", msg)
	}
}

// Escape with a picture open is the picture's: it closes the preview and
// keeps the drawing, and the agent at work carries on. With nothing open,
// it stops the agent.
func TestEscapeClosesThePictureNotTheRun(t *testing.T) {
	e := start(t)
	reply := make(chan struct{})
	t.Cleanup(sync.OnceFunc(func() { close(reply) }))
	e.model.script("busy", script{reply: "Still here.", hold: reply})
	p := e.open(t, e.project(t, "marks-busy", site("Marks")))
	p.send("[smoke:busy]")
	p.waitFor("the run to start", `isRunning`)
	p.eval(fmt.Sprintf(`attachedContext.push({ filename: "page.png", mimeType: "image/png", dataUrl: %q }), renderImageChips(), true`,
		plainPNG(t, 400, 300, color.RGBA{120, 120, 120, 255})))

	openPicture(p, 1)
	drawOn(p, [2]float64{0.2, 0.2}, [2]float64{0.6, 0.7})
	p.press("Escape")
	p.waitFor("the preview to close", previewClosed)
	if got := p.text(`isRunning + " " + (attachedContext[0].marks || []).length`); got != "true 1" {
		t.Errorf("after Escape in the preview, running and marks are %q, want the run going and the line kept", got)
	}

	p.eval(`document.activeElement?.blur(), true`)
	p.press("Escape")
	p.waitFor("the run to stop", `!isRunning`)
}

// A picture attached right after sending, before the server has answered, is
// for the next message: it stays in the composer, and only what was sent goes.
func TestPictureAttachedWhileSendingIsKept(t *testing.T) {
	e := start(t)
	e.model.script("slow", script{reply: "Got it."})
	p := e.open(t, e.project(t, "marks-slow", site("Marks")))
	attach := func(name string, c color.Color) {
		p.eval(fmt.Sprintf(`attachedContext.push({ filename: %q, mimeType: "image/png", dataUrl: %q }), renderImageChips(), true`, name, plainPNG(t, 40, 30, c)))
	}
	p.eval(`currentConfig.model = "smoke-vision", window.realFetch = window.fetch, window.fetch = async (url, ...rest) => {
  const res = await window.realFetch(url, ...rest);
  if (url === "/api/chat") await new Promise((answer) => { window.answer = answer; });
  return res;
}, true`)

	attach("sent.png", color.RGBA{120, 120, 120, 255})
	p.send("[smoke:slow]")
	p.waitFor("the server's answer to be held back", `isRunning && !!window.answer`)
	attach("next.png", color.RGBA{20, 40, 160, 255})
	p.eval(`window.answer(), true`)
	p.waitFor("the run to end", `!isRunning`)

	const left = `attachedContext.map((i) => i.filename).join(" ") + ", " + document.querySelectorAll("#composerImageChips .image-chip").length + " shown"`
	if got := p.text(left); got != "next.png, 1 shown" {
		t.Errorf("after sending, the composer has %q, want only the picture attached since", got)
	}
}
