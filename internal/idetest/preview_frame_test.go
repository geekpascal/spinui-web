package idetest

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// An app whose server refuses to be framed (X-Frame-Options and a CSP
// frame-ancestors, as Flask security setups, Django, Rails and helmet send
// by default) used to show "localhost refused to connect" in the Preview,
// though it opened fine in a tab. The frame now shows it through SpinUI's
// frame proxy; Open in new tab and the address still give the app's own
// address.
func TestPreviewShowsAnAppThatRefusesFrames(t *testing.T) {
	e := start(t)
	files := site("Framed")
	files["package.json"] = `{"name":"framed","scripts":{"dev":"node server.js"}}`
	files["server.js"] = `const http = require("http");
http.createServer((req, res) => {
  res.setHeader("X-Frame-Options", "SAMEORIGIN");
  res.setHeader("Content-Security-Policy", "default-src 'self'; frame-ancestors 'self'");
  res.setHeader("Content-Type", "text/html");
  res.end("<!doctype html><title>Framed app</title><h1>Shown in the preview</h1>");
}).listen(Number(process.env.PORT), "127.0.0.1");
`
	files["node_modules/.keep"] = ""
	dir := e.project(t, "framed", files)
	p := e.open(t, dir)
	p.click("#previewTabButton")

	if got := p.text(`startDevPreview().then(String)`); got != "true" {
		t.Fatalf("the live preview didn't start (%s): %s", got, p.text(`document.querySelector("#previewError")?.textContent || ""`))
	}
	frame := p.text(`devPreviewUrl`)
	own := p.text(`devPreviewOwnUrl`)
	fu, err1 := url.Parse(frame)
	ou, err2 := url.Parse(own)
	if err1 != nil || err2 != nil || fu.Port() == "" || ou.Port() == "" || fu.Port() == ou.Port() {
		t.Fatalf("the frame's address %q and the app's own %q: want the frame through the proxy, on another port", frame, own)
	}

	// A frame the app refuses is Chrome's error page, at another address.
	var heading string
	for deadline := time.Now().Add(20 * time.Second); heading == "" && time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		heading = p.frameText(strings.TrimSuffix(frame, "/"), `document.querySelector("h1")?.textContent || ""`)
	}
	if heading != "Shown in the preview" {
		t.Fatalf("the preview frame shows %q, want the app's page", heading)
	}

	// Open in new tab goes to the app itself, and the address says so.
	p.eval(`window.opened = []; window.open = (u) => { window.opened.push(u); return null; }; true`)
	p.click("#previewOpenTabButton")
	if got := p.text(`window.opened.join(" ")`); !strings.HasPrefix(got, "http://") || !strings.Contains(got, ":"+ou.Port()+"/") {
		t.Errorf("Open in new tab opened %q, want the app's own address (port %s)", got, ou.Port())
	}
	if got := p.text(`document.getElementById("previewAddressOrigin")?.textContent || ""`); !strings.HasSuffix(got, ":"+ou.Port()) {
		t.Errorf("the address shows %q, want the app's own host (port %s)", got, ou.Port())
	}
}
