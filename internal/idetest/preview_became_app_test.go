package idetest

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// standInVite stands in for Vite in node_modules/.bin: it serves a page on
// the port it's given, as `vite --host 127.0.0.1 --port N` would.
const standInVite = `#!/usr/bin/env node
const http = require("http");
const args = process.argv.slice(2);
const at = args.indexOf("--port");
const port = Number(at >= 0 ? args[at + 1] : process.env.PORT);
http.createServer((req, res) => {
  res.setHeader("Content-Type", "text/html");
  res.end("<!doctype html><title>Vite app</title><h1>The app itself</h1>");
}).listen(port, "127.0.0.1", () => console.log("  Local:   http://127.0.0.1:" + port + "/"));
`

// A project the Preview first showed as a static site, which npm install
// then made a Vite app: the agent wrote package.json and index.html, then
// installed Vite. The Preview kept showing the static site, which only says
// "This app needs a live server", and Start live preview showed it again. It
// now starts the app.
func TestPreviewStartsTheAppAStaticSiteBecame(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for Vite is a script with a #! line")
	}
	e := start(t)
	files := site("Before npm install")
	files["package.json"] = `{"name":"became","scripts":{"dev":"vite"}}`
	dir := e.project(t, "became", files)
	p := e.open(t, dir)
	p.click("#previewTabButton")
	p.waitFor("the static preview", `!!devPreviewUrl && !devPreviewLive`, `"preview " + devPreviewUrl + ", live " + devPreviewLive`)
	static := p.text(`devPreviewUrl`)

	// npm install: Vite, then package.json listing it.
	bin := filepath.Join(dir, "node_modules", ".bin", "vite")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte(standInVite), 0o755); err != nil {
		t.Fatal(err)
	}
	e.project(t, "became", map[string]string{
		"package.json": `{"name":"became","scripts":{"dev":"vite"},"devDependencies":{"vite":"^8.0.0"}}`,
	})
	p.eval(`maybeRefreshPreview(currentProject, "package.json"); true`)

	p.waitFor("the app in the Preview", `devPreviewLive`, `"preview " + devPreviewUrl + ", live " + devPreviewLive + ", error " + (document.querySelector("#previewError")?.textContent || "")`)
	frame := p.text(`devPreviewUrl`)
	var heading string
	for deadline := time.Now().Add(20 * time.Second); heading == "" && time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		heading = p.frameText(strings.TrimSuffix(frame, "/"), `document.querySelector("h1")?.textContent || ""`)
	}
	if heading != "The app itself" {
		t.Fatalf("the Preview shows %q at %s, want the app's page (the static preview was %s)", heading, frame, static)
	}
}
