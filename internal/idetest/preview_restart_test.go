package idetest

import (
	"strings"
	"testing"
	"time"
)

// pageServer is an app whose page is in its own code, as a Flask app's is in
// app.py: the running server keeps the page it started with.
func pageServer(heading string) string {
	return `require("http").createServer((req, res) => {
  res.setHeader("Content-Type", "text/html");
  res.end("<!doctype html><title>Restarts</title><h1>` + heading + `</h1>");
}).listen(process.env.PORT, "127.0.0.1");
`
}

// The agent restarts the preview server itself after changing the app's
// server code, instead of asking the user to: the chat shows the step, and
// the Preview loads the new server, with the new page.
func TestPreviewFollowsTheAgentsRestart(t *testing.T) {
	e := start(t)
	files := site("Restarts")
	files["package.json"] = `{"name":"restarts","scripts":{"dev":"node server.js"}}`
	files["server.js"] = pageServer("First answer")
	files["node_modules/.keep"] = ""
	dir := e.project(t, "restarts", files)
	e.model.script("restarts-new-code", script{
		steps: []step{
			{tool: "write_file", args: map[string]any{"path": "restarts/server.js", "content": pageServer("Second answer")}},
			{tool: "restart_preview", args: map[string]any{}},
		},
		reply: "Changed the answer and restarted the server.",
	})
	p := e.open(t, dir)
	heading := func(url string) string {
		t.Helper()
		got := ""
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			if got = p.frameText(strings.TrimSuffix(url, "/"), `document.querySelector("h1")?.textContent || ""`); got != "" {
				break
			}
		}
		return got
	}
	preview := `"preview " + devPreviewUrl + ", live " + devPreviewLive + ", error " + (document.querySelector("#previewError")?.textContent || "")`

	p.click("#previewTabButton")
	p.waitFor("the app in the Preview", `devPreviewLive`, preview)
	first := p.text(`devPreviewUrl`)
	if got := heading(first); got != "First answer" {
		t.Fatalf("the Preview shows %q at %s, want the app's first page", got, first)
	}

	p.send("Change the answer [smoke:restarts-new-code]")
	p.waitFor("the reply", `!isRunning && document.querySelector("#messages").textContent.includes("Changed the answer and restarted the server.")`)
	p.waitFor("the step in the chat", `[...document.querySelectorAll("#messages .trace-tool .trace-line")].some((row) => row.textContent.trim() === "Restarted the preview server")`,
		`[...document.querySelectorAll("#messages .trace-tool .trace-line")].map((row) => row.textContent.trim()).join(" | ")`)
	p.waitFor("the Preview on the new server", `devPreviewLive && devPreviewUrl !== `+jsString(first), preview)
	second := p.text(`devPreviewUrl`)
	if got := heading(second); got != "Second answer" {
		t.Fatalf("after the restart the Preview shows %q at %s, want the new page", got, second)
	}
}
