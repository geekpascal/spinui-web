package idetest

import (
	"testing"
	"time"
)

// The "This app needs a live server" page in the Preview tab has a Start
// live preview button that starts the app's dev server in the IDE. It used to
// point to a button in the Preview tab that wasn't on screen.
func TestLiveServerPageStartsTheLivePreview(t *testing.T) {
	e := start(t)
	files := site("Live")
	files["package.json"] = `{"scripts":{"dev":"node server.js"}}`
	files["server.js"] = "console.log(\"a stand-in server\")\n"
	files["node_modules/.keep"] = ""
	dir := e.project(t, "live", files)
	p := e.open(t, dir)

	// Count the IDE's requests to start the dev server, and answer them
	// without starting one.
	p.eval(`window.devStarts = 0;
(() => {
  const real = window.fetch;
  window.fetch = (url, opts) => {
    if (String(url).startsWith("/api/project/dev") && opts && opts.method === "POST") {
      window.devStarts++;
      return Promise.resolve(new Response(JSON.stringify({ error: "held by the test" }), { status: 500, headers: { "Content-Type": "application/json" } }));
    }
    return real(url, opts);
  };
})();
true`)
	// The page as the server sends it, in the Preview frame. The frame's
	// address for it is sandboxed, which puts it out of the test's reach,
	// so it's loaded as the frame's srcdoc: the same page and script, and
	// the IDE hears its button the same way.
	status := p.text(`(async () => {
  const res = await fetch(getPreviewDocUrl(currentSessionId, currentProject, "index.html"), { headers: { Accept: "text/html" } });
  els.previewFrame.srcdoc = await res.text();
  return String(res.status);
})()`)
	if status != "404" {
		t.Fatalf("the preview answered %s, want 404 with the live-server page", status)
	}
	prefix := "about:srcdoc"
	title := ""
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		title = p.frameText(prefix, `document.getElementById("start") && !document.getElementById("start").hidden ? document.querySelector("h1").textContent : ""`)
		if title != "" {
			break
		}
	}
	if title != "This app needs a live server" {
		t.Fatalf("the Preview frame doesn't show the live-server page with its button (title %q)", title)
	}
	p.frameText(prefix, `document.getElementById("start").click(); "clicked"`)
	p.waitFor("the IDE to start the live preview", `window.devStarts === 1`, `"starts: " + window.devStarts`)
	if got := p.frameText(prefix, `document.getElementById("start").textContent`); got != "Starting…" {
		t.Errorf("the button reads %q after the click", got)
	}
}
