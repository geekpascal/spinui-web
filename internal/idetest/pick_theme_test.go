package idetest

import (
	"encoding/json"
	"testing"
)

// themedPickPage chooses light or dark as it loads, the way many sites do:
// the theme its toggle saved, else the system's.
const themedPickPage = "<!doctype html>\n<html data-theme=\"light\"><head><title>Pick Home</title>\n" +
	"<script>var t = localStorage.getItem(\"theme\");\n" +
	"if (!t) t = matchMedia(\"(prefers-color-scheme: dark)\").matches ? \"dark\" : \"light\";\n" +
	"document.documentElement.setAttribute(\"data-theme\", t);</script>\n" +
	"<style>body{margin:0;font-family:sans-serif}.top{height:64px;padding:0 24px;display:flex;align-items:center;background:#fff;color:#111}" +
	"[data-theme=dark] .top{background:#111;color:#fff}main{padding:40px}</style>\n" +
	"</head>\n<body>\n<nav class=\"top\"><b>Victor</b></nav>\n<main><h1>Plants, delivered</h1></main>\n</body></html>\n"

// pictureMiddle is the colour in the middle of the picked element's picture
// on its chip, once the picture has come.
func pictureMiddle(p *page) (r, g, b int) {
	p.t.Helper()
	p.waitFor("the element's picture on its chip",
		`document.querySelector("#composerImageChips .element-chip-thumb img")?.src.startsWith("data:image/")`,
		`document.querySelector("#composerImageChips .element-chip")?.outerHTML.slice(0, 600) || "no element chip"`)
	var got struct{ R, G, B int }
	_ = json.Unmarshal(p.eval(`(async () => {
  const img = document.querySelector("#composerImageChips .element-chip-thumb img");
  await img.decode();
  const c = document.createElement("canvas");
  c.width = img.naturalWidth;
  c.height = img.naturalHeight;
  const g = c.getContext("2d");
  g.drawImage(img, 0, 0);
  const [R, G, B] = g.getImageData(Math.floor(c.width / 2), Math.floor(c.height / 2), 1, 1).data;
  return { R, G, B };
})()`), &got)
	return got.R, got.G, got.B
}

// A picked element's picture shows the page the way the preview showed it.
// The preview frame's colour scheme decides the page's light or dark mode
// (a dark system's, or SpinUI's own dark theme's), and a page's toggle saves
// its choice in the page's storage; the fresh load the picture is taken in
// has neither unless they come with the pick.
func TestPickedElementPictureKeepsThePagesTheme(t *testing.T) {
	e := start(t)
	files := site("Pick Home")
	files["index.html"] = themedPickPage
	p := e.open(t, e.project(t, "picktheme", files))
	src := openPickablePreview(p)

	pick := func(theme, how string) {
		t.Helper()
		p.eval(`attachedContext.length = 0, renderImageChips(), true`)
		// The page about to go is marked, so the wait is for the reloaded one.
		p.frameText(src, `(window.smokeGoing = true, location.reload(), "")`)
		waitForFrameValue(p, src, "the page in its "+theme+" theme", `!window.smokeGoing && document.readyState === "complete" ? document.documentElement.dataset.theme : ""`, theme)
		pickElement(p, src, "nav.top", "nav.top")
		r, g, b := pictureMiddle(p)
		dark := r < 60 && g < 60 && b < 60
		if dark != (theme == "dark") {
			t.Errorf("%s, the picture of the nav is rgb(%d, %d, %d), want it %s like the preview", how, r, g, b, theme)
		}
	}

	// A dark preview, set here so it doesn't hang on the test browser's system.
	p.eval(`document.querySelector("#previewFrame").style.colorScheme = "dark", true`)
	pick("dark", "with nothing saved, in a dark preview")

	p.frameText(src, `(localStorage.setItem("theme", "light"), "")`)
	pick("light", "after the page's toggle saved light")

	p.eval(`document.querySelector("#previewFrame").style.colorScheme = "light", true`)
	p.frameText(src, `(localStorage.setItem("theme", "dark"), "")`)
	pick("dark", "in a light preview, after the page's toggle saved dark")

	p.frameText(src, `(localStorage.removeItem("theme"), "")`)
	pick("light", "in a light preview with nothing saved")
}
