package idetest

import (
	"regexp"
	"testing"
	"time"
)

// The strip under the title bar says SpinUI stopped answering only when it
// has. A request that got no answer while SpinUI runs leaves it closed; once
// /api/health gets no answer either, it comes up, checks again every few
// seconds, and closes by itself when SpinUI answers.
func TestConnectionStripOnlyWhenSpinUIStopsAnswering(t *testing.T) {
	e := start(t)
	dir := e.project(t, "strip", site("Strip"))
	p := e.open(t, dir)
	strip := visible("#connectionStrip")

	// SpinUI is running: a caller that thinks it didn't answer asks
	// /api/health, which answers, so nothing shows.
	p.eval(`markServerUnreachable(); true`)
	time.Sleep(1500 * time.Millisecond)
	if p.text(`String(`+strip+`)`) != "false" {
		t.Fatalf("the connection strip came up while SpinUI was running and answering /api/health")
	}

	// SpinUI stops answering: its health check fails like a stopped server's.
	p.eval(`window.__healthCalls = 0;
window.__realFetch = window.fetch;
window.fetch = (url, opts) => {
  if (String(url).startsWith("/api/health")) {
    window.__healthCalls++;
    return Promise.reject(new TypeError("Failed to fetch"));
  }
  return window.__realFetch(url, opts);
};
markServerUnreachable(); true`)
	p.waitFor("the connection strip", strip)
	line := p.text(`document.querySelector("#connectionStrip").textContent.replace(/\s+/g, " ").trim()`)
	if !regexp.MustCompile(`^Lost the connection to SpinUI\. Reconnecting in [1-4]s… Reconnect now$`).MatchString(line) {
		t.Fatalf("the connection strip reads %q", line)
	}
	// It sits under the title bar and pushes the workspace down, not over it.
	if got := p.text(`(() => {
  const bar = document.querySelector(".top-app-bar").getBoundingClientRect();
  const s = document.querySelector("#connectionStrip").getBoundingClientRect();
  const w = document.querySelector("#workspace").getBoundingClientRect();
  return Math.round(s.top - bar.bottom) + " " + Math.round(s.height) + " " + Math.round(w.top - s.bottom);
})()`); got != "0 26 0" {
		t.Fatalf("strip top under the title bar, its height, workspace top under the strip = %q, want \"0 26 0\"", got)
	}

	// It checks again by itself, and "Reconnect now" checks at once.
	p.waitFor("a second health check, by itself", `window.__healthCalls >= 2`)
	before := p.text(`String(window.__healthCalls)`)
	p.click("#connectionStripReconnect")
	p.waitFor("a health check from Reconnect now", `window.__healthCalls > `+before)
	p.waitFor("the strip after Reconnect now", strip)

	// After 30s without an answer it says SpinUI isn't running, and how to
	// start it on this page's port.
	p.eval(`serverDownSince = Date.now() - 31000; renderConnectionStrip(false); true`)
	line = p.text(`document.querySelector("#connectionStrip").textContent.replace(/\s+/g, " ").trim()`)
	if !regexp.MustCompile(`^SpinUI isn't running\. Start it again with spinui web --port \d+\. This page reconnects by itself\. Reconnect now$`).MatchString(line) {
		t.Fatalf("after 30s the connection strip reads %q", line)
	}

	// SpinUI answers again: the strip closes by itself.
	p.eval(`window.fetch = window.__realFetch; true`)
	p.waitFor("the strip to close once SpinUI answers", `!`+strip+` && !document.body.classList.contains("has-connection-strip")`)
	if got := p.text(`String(Math.round(document.querySelector("#workspace").getBoundingClientRect().top - document.querySelector(".top-app-bar").getBoundingClientRect().bottom))`); got != "0" {
		t.Fatalf("with the strip closed the workspace sits %spx under the title bar, want 0", got)
	}
}
