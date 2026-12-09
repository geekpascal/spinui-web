package idetest

import (
	"strings"
	"testing"
)

// staffApp is a live app as many are: behind a sign-in (an HttpOnly
// cookie), with a strict Content-Security-Policy that refuses frames and
// inline scripts, its pages gzipped, and a script of its own.
const staffApp = `const http = require("http");
const zlib = require("zlib");
const page = (body) => "<!doctype html><html><head><title>Staff</title><link rel=stylesheet href=/app.css>" +
  "<script src=/app.js></script></head><body>" + body + "</body></html>";
http.createServer((req, res) => {
  res.setHeader("X-Frame-Options", "SAMEORIGIN");
  res.setHeader("Content-Security-Policy", "default-src 'self'; frame-ancestors 'self'");
  if (req.url === "/app.css") {
    res.setHeader("Content-Type", "text/css");
    return res.end("body{margin:0;font-family:sans-serif}nav.top{height:64px;background:rgb(22,163,74);color:#fff}");
  }
  if (req.url === "/app.js") {
    res.setHeader("Content-Type", "text/javascript");
    return res.end("addEventListener('DOMContentLoaded', () => { document.body.dataset.appScript = 'ran'; });");
  }
  if (req.url === "/login") {
    res.writeHead(302, { "Set-Cookie": "sid=ok; HttpOnly; Path=/", Location: "/" });
    return res.end();
  }
  const signedIn = /(^|; )sid=ok(;|$)/.test(req.headers.cookie || "");
  const html = page(signedIn ? '<nav class="top">Fidossi staff</nav><main><h1>Orders</h1></main>' : "<h1>Sign in</h1>");
  res.setHeader("Content-Type", "text/html; charset=utf-8");
  if (/gzip/.test(req.headers["accept-encoding"] || "")) {
    res.setHeader("Content-Encoding", "gzip");
    return res.end(zlib.gzipSync(html));
  }
  res.end(html);
}).listen(Number(process.env.PORT), "127.0.0.1");
`

// Pick works on a live dev server SpinUI started, as on a static preview:
// the element comes to the chat with a picture of it as the frame showed
// it, signed in, and the chip names the page's route, not a file.
func TestPickOnALiveDevServer(t *testing.T) {
	e := start(t)
	files := site("Staff")
	files["package.json"] = `{"name":"staff","scripts":{"dev":"node server.js"}}`
	files["server.js"] = staffApp
	files["node_modules/.keep"] = ""
	dir := e.project(t, "picklive", files)
	p := e.open(t, dir)
	p.click("#previewTabButton")
	if got := p.text(`startDevPreview().then(String)`); got != "true" {
		t.Fatalf("the live preview didn't start (%s): %s", got, p.text(`document.querySelector("#previewError")?.textContent || ""`))
	}
	frame := strings.TrimSuffix(p.text(`devPreviewUrl`), "/")

	// Signing in, in the frame, as the user would.
	waitForFrameValue(p, frame, "the sign-in page", `document.readyState === "complete" ? document.querySelector("h1")?.textContent || "" : ""`, "Sign in")
	p.frameText(frame, `(window.smokeGoing = true, location.assign("/login"), "")`)
	waitForFrameValue(p, frame, "the staff page, signed in, its own script run",
		`!window.smokeGoing && document.readyState === "complete" && document.body.dataset.appScript === "ran" ? document.querySelector("nav.top")?.textContent || "" : ""`,
		"Fidossi staff")

	p.waitFor("the Pick button to be ready", `!document.querySelector("#previewPickButton").disabled`,
		`"the button says " + JSON.stringify(document.querySelector("#previewPickButton").title)`)
	// Picking: the outline draws under the app's strict policy too.
	p.click("#previewPickButton")
	waitForFrameValue(p, frame, "the page to start picking", pickCursor, "crosshair")
	x, y := framePoint(p, frame, "nav.top")
	size := p.frameText(frame, `(() => {
  const r = document.querySelector("nav.top").getBoundingClientRect();
  return Math.round(r.width) + "×" + Math.round(r.height);
})()`)
	p.mouse("mouseMoved", x, y)
	waitForFrameValue(p, frame, "the nav outlined", `(() => {
  const root = document.querySelector("spinui-picker")?.shadowRoot;
  if (!root) return "";
  const [box, label] = root.querySelectorAll("div");
  return getComputedStyle(box).borderTopWidth + " " + getComputedStyle(box).display + " " + label.textContent;
})()`, "2px block nav.top · "+size)
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
	p.waitFor("the nav.top chip in the chat", elementChipJS("nav.top", size))
	if r, g, b := pictureMiddle(p); abs(r-22) > 4 || abs(g-163) > 4 || abs(b-74) > 4 {
		t.Errorf("the picture of the staff nav is rgb(%d, %d, %d), want the signed-in page's green, rgb(22, 163, 74)", r, g, b)
	}
	if got := p.text(`attachedContext.find((i) => i.source === "preview")?.path || ""`); got != "/" {
		t.Errorf("the chip's page is %q, want the route, /", got)
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
