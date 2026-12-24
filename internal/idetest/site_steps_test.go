package idetest

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	_ "unsafe" // for go:linkname
)

// siteAccess is the tools' own: which websites they may open, and how. They
// refuse this computer, where a test's sites are, so tests swap it.
//
//go:linkname siteAccess spinui/internal/tools.siteAccess
var siteAccess struct {
	check func(raw string) error
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
}

// heldSite is a small website the tools may open. Its page doesn't finish
// loading until release is called.
func heldSite(t *testing.T) (site *httptest.Server, release func()) {
	t.Helper()
	held := make(chan struct{})
	site = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><html><head><meta charset="utf-8"><title>Kiln</title><meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="/site.css"></head><body><section><h1>Kiln</h1><img src="/cup.svg" alt="A cup"></section></body></html>`)
		case "/site.css":
			w.Header().Set("Content-Type", "text/css")
			fmt.Fprint(w, `body { margin: 0; font: 17px/1.6 Georgia, serif } section { padding: 60px 24px }`)
		case "/cup.svg":
			select {
			case <-held:
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Content-Type", "image/svg+xml")
			fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><circle cx="20" cy="20" r="18"/></svg>`)
		default:
			http.NotFound(w, r)
		}
	}))
	before := siteAccess
	siteAccess.check = func(raw string) error {
		if strings.HasPrefix(raw, site.URL) {
			return nil
		}
		return before.check(raw)
	}
	siteAccess.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == site.Listener.Addr().String() {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		}
		return before.dial(ctx, network, addr)
	}
	open := true
	release = func() {
		if open {
			open = false
			close(held)
		}
	}
	t.Cleanup(func() {
		release()
		siteAccess = before
		site.Close()
	})
	return site, release
}

// toolRow is the tool's row in the chat, on one line: what it says, then
// each step under it that shows ("*" for the one going on).
const toolRow = `(() => {
  const row = [...document.querySelectorAll("#messages .trace-tool")].pop();
  if (!row) return "no row";
  const said = (el) => el.textContent.replace(/\s+/g, " ").trim();
  const steps = [...row.querySelectorAll(".trace-steps > li")].filter((li) => li.offsetParent).map((li) =>
    (li.classList.contains("is-going") ? "*" : "") + li.querySelector(".trace-step-text").textContent +
    (li.querySelector(".trace-step-count").textContent ? " (" + li.querySelector(".trace-step-count").textContent + ")" : ""));
  return [said(row.querySelector(".trace-line")).replace(/ (\d+m|(\d+m )?\d+s)$/, " TIME"), ...steps].join(" | ");
})()`

// toolRowSeconds is how long the row says the tool has been at it.
const toolRowSeconds = `(([...document.querySelectorAll("#messages .trace-tool .trace-meta")].pop()?.textContent || "").match(/^(\d+)s$/) || [])[1] || "none"`

// waitForTool waits until js is true, for as long as a tool may take on a slow
// computer: page.waitFor gives up after 20s, which is for what the IDE does.
func waitForTool(p *page, what, js string) {
	p.t.Helper()
	for until := time.Now().Add(2 * time.Minute); time.Now().Before(until); time.Sleep(200 * time.Millisecond) {
		v, err := p.tryEval("!!(" + js + ")")
		if err != nil && !cutOffByNavigation(err) {
			p.t.Fatal(err)
		}
		if string(v) == "true" {
			return
		}
	}
	p.t.Fatalf("waited 2m for %s: %s", what, p.text(toolRow))
}

// The three tools that read a website for a minute or more list what they're
// doing under their row as they do it, and how long they've been at it. All
// the chat showed was a spinner.
func TestReadingASiteShowsEachStep(t *testing.T) {
	e := start(t)
	dir := e.project(t, "reading", site("Reading"))
	design, designOpens := heldSite(t)
	copied, copiedOpens := heldSite(t)
	compared, comparedOpens := heldSite(t)
	e.model.script("reading", script{
		steps: []step{
			{tool: "take_design", args: map[string]any{"url": design.URL}},
			{tool: "clone_site", args: map[string]any{"url": copied.URL, "into": "reading/copy"}},
			{tool: "compare_design", args: map[string]any{"reference": compared.URL, "path": "reading/index.html"}},
		},
		reply: "All three are done.",
	})
	p := e.open(t, dir)
	p.send("[smoke:reading] Read these sites")
	for _, c := range []struct {
		site      *httptest.Server
		opens     func()
		verb      string
		at, after string
	}{
		{design, designOpens, "Taking the design of", "Opening it at desktop size", "Scrolled through it at desktop size"},
		{copied, copiedOpens, "Copying", "Opening it at desktop size", "Scrolled through it at desktop size"},
		{compared, comparedOpens, "Comparing with", "Comparing them at desktop size", "Compared them at desktop size"},
	} {
		row := c.verb + " " + c.site.Listener.Addr().String() + " TIME | "
		// The site hasn't answered yet, so the tool is at its first step.
		p.waitFor("the step it's at", toolRow+`.startsWith(`+jsString(row+"*"+c.at)+`)`, toolRow)
		p.waitFor("the time to go up", `Number(`+toolRowSeconds+`) >= 2`, toolRowSeconds)
		c.opens()
		p.waitFor("that step done and the next one going", `((row) => row.startsWith(`+jsString(row+c.after)+`) && row.includes(" | *"))(`+toolRow+`)`, toolRow)
		waitForTool(p, "the tool to finish", `![...document.querySelectorAll("#messages .trace-tool.is-running")].some((row) => row.textContent.includes(`+jsString(c.site.Listener.Addr().String())+`))`)
	}
}

// Once a tool is done its steps fold into its row, a click away, and they're
// kept with the chat.
func TestStepsOfAReadSiteAreKept(t *testing.T) {
	e := start(t)
	dir := e.project(t, "kept", site("Kept"))
	website, opens := heldSite(t)
	opens()
	e.model.script("kept", script{
		steps: []step{{tool: "take_design", args: map[string]any{"url": website.URL}}},
		reply: "I have its design.",
	})
	p := e.open(t, dir)
	p.send("[smoke:kept] Take that site's design")
	took := "Took the design of " + website.Listener.Addr().String() + " TIME"
	steps := []string{
		took,
		"Scrolled through it at desktop size (3 files)",
		"Read its colours, fonts, sizes and icons",
		"Took pictures of its sections",
		"Found nothing that reacts to the pointer",
		"Scrolled through it at phone size (3 files)",
		"Wrote the design kit",
	}
	for _, when := range []string{"once it's done", "after a reload"} {
		if when == "after a reload" {
			p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
		}
		waitForTool(p, "the finished turn "+when, `!window.smokeBeforeReload && !!document.querySelector("#messages .trace-fold > .trace-toggle")`)
		p.click("#messages .trace-fold > .trace-toggle")
		if got := p.text(toolRow); got != took {
			t.Errorf("%s the row reads %q, want %q", when, got, took)
		}
		p.eval(`document.querySelector("#messages .trace-tool > .trace-toggle")?.click(), true`)
		if got, want := p.text(toolRow), strings.Join(steps, " | "); got != want {
			t.Errorf("%s, opened, it reads\n%q, want\n%q", when, got, want)
		}
	}
}
