package idetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// worktreeIn makes dir a repository on main, with a worktree on branch name
// inside it, where Claude Code makes them, and returns its path in dir.
func worktreeIn(t *testing.T, dir, name string) string {
	t.Helper()
	inside := ".claude/worktrees/" + name
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Smoke Test"},
		{"config", "user.email", "smoke@example.invalid"},
		{"add", "-A"},
		{"commit", "-q", "-m", "First"},
		{"worktree", "add", "-q", "-b", name, filepath.FromSlash(inside)},
	} {
		gitIn(t, dir, args...)
	}
	return inside
}

// The Preview runs the open project's app, from its folder. A worktree of the
// repository inside it, as Claude Code makes them, is another branch, which
// the Preview's page isn't: with the worktree's file open, or the agent's
// change in it, a bar says so, and its button opens the worktree as a
// project of its own, as Source Control does, whose Preview runs its app.
// The Preview runs no other folder itself: v0.4.30's picker ran worktrees
// that were never set up, and their apps stopped for want of packages.
func TestPreviewOpensTheWorktreeOfTheOpenFile(t *testing.T) {
	e := start(t)
	files := site("Shop")
	files["package.json"] = `{"name":"wt-preview","scripts":{"dev":"node server.js"}}`
	files["server.js"] = pageServer("Main page")
	files["node_modules/.keep"] = ""
	dir := e.project(t, "wt-preview", files)
	inside := worktreeIn(t, dir, "review-queue")
	tree := filepath.Join(dir, filepath.FromSlash(inside))
	// The agent's work there, not committed yet.
	if err := os.WriteFile(filepath.Join(tree, "server.js"), []byte(pageServer("Review queue page")), 0o644); err != nil {
		t.Fatal(err)
	}
	e.model.script("wtpreview-note", script{
		steps: []step{{tool: "write_file", args: map[string]any{"path": "wt-preview/" + inside + "/NOTES.md", "content": "Review queue notes.\n"}}},
		reply: "Wrote the notes.",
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
	barText := `document.getElementById("previewWorktreeBar").classList.contains("hidden") ? "" : document.getElementById("previewWorktreeBarText").textContent`
	state := `"project " + currentProject + ", view " + editorView + ", at " + devPreviewUrl + ", bar " + (` + barText + ` || "-") +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-") +
		", worktrees " + (PreviewWorktrees.forProject === currentProject ? PreviewWorktrees.list.map((w) => w.inside || (w.current ? "(project)" : w.path)).join(" ") || "none" : "not loaded") +
		", open file " + (currentFilePath || "-")`

	// The project's own app; the Preview has nothing to pick another with.
	p.click("#previewTabButton")
	p.waitFor("the project's app", `devPreviewLive`, state)
	mainURL := p.text(`devPreviewUrl`)
	if got := heading(mainURL); got != "Main page" {
		t.Fatalf("the Preview shows %q, want the project's page", got)
	}
	if got := p.text(`document.querySelector("#previewSourceButton, #previewSourceMenu") ? "there" : ""`); got != "" {
		t.Error("the Preview still has the worktree picker")
	}
	if got := p.text(barText); got != "" {
		t.Errorf("with the project's own file open, the bar says %q", got)
	}

	// The agent's change in the worktree: the bar says so, and closes.
	p.send("Write the notes [smoke:wtpreview-note]")
	p.waitFor("the reply", `!isRunning && document.querySelector("#messages").textContent.includes("Wrote the notes.")`)
	waitForFile(t, filepath.Join(tree, "NOTES.md"), "Review queue notes.")
	p.waitFor("the bar about the change", visible("#previewWorktreeBar"), state)
	if got := p.text(barText); got != "Files changed in the review-queue worktree. The preview runs this project, on main." {
		t.Errorf("after the agent's change, the bar says %q", got)
	}
	p.click("#previewWorktreeBarClose")
	p.waitFor("the bar closed", `document.getElementById("previewWorktreeBar").classList.contains("hidden")`, state)

	// The worktree's file open: the project's page still, and the bar offers the worktree.
	p.eval(`openFile(` + jsString(inside+"/index.html") + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the bar about the open file", visible("#previewWorktreeBar"), state)
	if got := p.text(barText); got != "index.html is in the review-queue worktree. The preview runs this project, on main." {
		t.Errorf("the bar says %q", got)
	}
	if got := p.text(`document.getElementById("previewWorktreeOpen").textContent`); got != "Open worktree" {
		t.Errorf("the bar's button says %q", got)
	}

	// The list is fetched again behind the page each time the Preview shows.
	// One of those that fails, a server error or no answer, keeps what was
	// known: the bar stays, rather than going for want of a list.
	for _, failure := range []string{
		`Promise.resolve(new Response("{}", { status: 500 }))`,
		`Promise.reject(new TypeError("Failed to fetch"))`,
	} {
		p.waitFor("the list fetched", `!PreviewWorktrees.loading`, state)
		p.eval(`(() => {
			const real = window.fetch;
			window.fetch = (url, options) => /^\/api\/.*worktree/.test(String(url)) ? ` + failure + ` : real(url, options);
			return PreviewWorktrees.load().finally(() => { window.fetch = real; });
		})()`)
		if got := p.text(barText); got != "index.html is in the review-queue worktree. The preview runs this project, on main." {
			t.Errorf("after a fetch of the list that failed (%s), the bar says %q (%s)", failure, got, p.text(state))
		}
	}
	p.waitFor("the project's app again", `devPreviewLive && devPreviewUrl`, state)
	if got := heading(p.text(`devPreviewUrl`)); got != "Main page" {
		t.Errorf("with the worktree's file open, the Preview shows %q, want the project's page still (%s)", got, p.text(state))
	}

	// Its button opens the worktree as the project, and the Preview runs its app.
	p.click("#previewWorktreeOpen")
	p.waitFor("the worktree opened", `currentProject !== "wt-preview" && editorView === "preview" && devPreviewLive && devPreviewUrl !== `+jsString(mainURL), state)
	if got := heading(p.text(`devPreviewUrl`)); got != "Review queue page" {
		t.Fatalf("in the worktree, the Preview shows %q, want its page", got)
	}
	if got := p.text(barText); got != "" {
		t.Errorf("in the worktree, the bar says %q", got)
	}
}

// A static site's Preview showed the open HTML file, wherever it was: one in
// a worktree inside the project showed as the project's page. The project's
// page shows, the bar offers the worktree, and opening it shows its page.
func TestStaticPreviewOffersTheWorktreeOfTheOpenPage(t *testing.T) {
	e := start(t)
	dir := e.project(t, "wt-static", site("Main site"))
	inside := worktreeIn(t, dir, "new-look")
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(inside), "index.html"), []byte(site("New look")["index.html"]), 0o644); err != nil {
		t.Fatal(err)
	}
	p := e.open(t, dir)
	var state string
	shows := func(want string) {
		t.Helper()
		got := ""
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			src := p.text(`els.previewFrame.getAttribute("src") || ""`)
			if src != "" && src != "about:blank" {
				if got = p.frameText(strings.SplitN(src, "?", 2)[0], `document.querySelector("h1")?.textContent || ""`); got == want {
					return
				}
			}
		}
		t.Fatalf("the Preview shows %q, want %q (%s)", got, want, p.text(state))
	}
	state = `"project " + currentProject + ", src " + els.previewFrame.getAttribute("src") + ", bar " + document.getElementById("previewWorktreeBarText").textContent`

	p.eval(`openFile(` + jsString(inside+"/index.html") + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the bar offering the worktree", visible("#previewWorktreeBar"), state)
	shows("Main site")

	p.click("#previewWorktreeOpen")
	p.waitFor("the worktree opened", `currentProject !== "wt-static" && editorView === "preview"`, state)
	shows("New look")
}

// venvApp is a Python app's server that runs only from a virtualenv, as one
// needing its packages does, and shows heading.
func venvApp(heading string) string {
	return `import os, socketserver, sys
if sys.prefix == sys.base_prefix:
    import spinui_smoke_needs_venv  # installed in .venv only
from http.server import BaseHTTPRequestHandler, HTTPServer

class Server(HTTPServer):
    # HTTPServer looks up the host's name between binding and listening,
    # which took more than 20 seconds on macOS CI. These tests are about
    # which Python runs, so it listens at once.
    def server_bind(self):
        socketserver.TCPServer.server_bind(self)
        self.server_name, self.server_port = "127.0.0.1", self.server_address[1]

class Page(BaseHTTPRequestHandler):
    def do_GET(self):
        body = b"<!doctype html><title>Py</title><h1>` + heading + `</h1>"
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass

port = int(os.environ.get("PORT", "8000"))
server = Server(("127.0.0.1", port), Page)
print(f"Serving on http://127.0.0.1:{port}/", flush=True)
server.serve_forever()
`
}

// needPythonVenv skips a test where python3 can't make a virtualenv.
func needPythonVenv(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	if err := exec.Command("python3", "-m", "venv", "--help").Run(); err != nil {
		t.Skip("python3 has no venv")
	}
}

// watchLoading records each message the Preview's loading screen shows, in
// window.loadingSeen.
const watchLoading = `window.loadingSeen = [];
new MutationObserver(() => {
  const text = els.previewLoading.classList.contains("hidden") ? "" : els.previewLoadingMessage.textContent;
  if (text && window.loadingSeen[window.loadingSeen.length - 1] !== text) window.loadingSeen.push(text);
}).observe(els.previewLoading, { attributes: true, childList: true, subtree: true });`

// openTheWorktree opens the worktree of the file at path, inside project,
// from the Preview's bar, and waits for its preview to run an app or fail.
func openTheWorktree(t *testing.T, p *page, project, path, state string) {
	t.Helper()
	p.eval(`openFile(` + jsString(path) + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the bar offering the worktree", visible("#previewWorktreeBar"), state)
	p.eval(watchLoading)
	p.click("#previewWorktreeOpen")
	p.waitFor("the worktree's app", `currentProject !== `+jsString(project)+` && devPreviewLive`+
		` || currentProject !== `+jsString(project)+` && !document.getElementById("previewError").classList.contains("hidden")`, state)
	if got := p.text(`document.querySelector("#previewError:not(.hidden) #previewErrorMessage")?.textContent || ""`); got != "" {
		t.Fatalf("the worktree's preview failed: %s", got)
	}
}

// A worktree is a fresh checkout, without the main checkout's ignored .venv
// and .env. v0.4.31 ran it on the main checkout's .venv, which no other
// coding agent does: those are the main checkout's branch's packages. As
// they set a worktree up, its preview installs its packages into a .venv of
// its own, saying so, with no button to press, and copies the files its
// .worktreeinclude lists, then runs its app.
func TestPreviewSetsUpAWorktreesPython(t *testing.T) {
	needPythonVenv(t)
	e := start(t)
	dir := e.project(t, "py-setup", map[string]string{
		// Offline: a constraints file neither pip nor uv needs anything for.
		"requirements.txt": "-c constraints.txt\n",
		"constraints.txt":  "",
		".gitignore":       ".venv/\n.env\n",
		".worktreeinclude": ".env\n",
		"server.py":        venvApp("Main app"),
	})
	inside := worktreeIn(t, dir, "review-queue")
	tree := filepath.Join(dir, filepath.FromSlash(inside))
	if err := os.WriteFile(filepath.Join(tree, "server.py"), []byte(venvApp("Review queue app")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("KEY=main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("python3", "-m", "venv", filepath.Join(dir, ".venv")).CombinedOutput(); err != nil {
		t.Fatalf("making the main checkout's .venv: %v\n%s", err, out)
	}

	p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== ""`)
	state := `"project " + currentProject + ", live " + devPreviewLive + ", at " + devPreviewUrl + ", loading " + JSON.stringify(window.loadingSeen || []) +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-") +
		", worktrees " + (PreviewWorktrees.forProject === currentProject ? PreviewWorktrees.list.map((w) => w.inside || (w.current ? "(project)" : w.path)).join(" ") || "none" : "not loaded") +
		", open file " + (currentFilePath || "-")`
	openTheWorktree(t, p, "py-setup", inside+"/server.py", state)
	if got := previewHeading(t, p); got != "Review queue app" {
		t.Fatalf("in the worktree, the Preview shows %q, want its own app (%s)", got, p.text(state))
	}
	if got := p.text(`(window.loadingSeen || []).join(" | ")`); !strings.Contains(got, "Setting up this worktree: installing its packages from requirements.txt into a .venv of its own") {
		t.Errorf("while setting the worktree up, the Preview said %q", got)
	}
	if _, err := os.Stat(filepath.Join(tree, ".venv", "pyvenv.cfg")); err != nil {
		t.Errorf("no .venv of the worktree's own: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(tree, ".env")); err != nil || string(data) != "KEY=main\n" {
		t.Errorf("the worktree's .env: %q, %v; want the main checkout's", data, err)
	}
}

// A Python app in a folder with no virtualenv at all, nor a main checkout
// with one, stopped on its first import. The Preview says the packages
// aren't installed, and its button installs them into .venv, as a setup
// step does, and starts the app.
func TestPreviewInstallsAPythonAppsPackages(t *testing.T) {
	needPythonVenv(t)
	e := start(t)
	dir := e.project(t, "py-packages", map[string]string{
		// Offline: nothing to download.
		"requirements.txt": "# the app's packages\n",
		"server.py":        venvApp("Python app"),
	})
	p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== ""`)
	state := `"live " + devPreviewLive + ", at " + devPreviewUrl + ", loading " + !els.previewLoading.classList.contains("hidden") +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-") +
		", worktrees " + (PreviewWorktrees.forProject === currentProject ? PreviewWorktrees.list.map((w) => w.inside || (w.current ? "(project)" : w.path)).join(" ") || "none" : "not loaded") +
		", open file " + (currentFilePath || "-")`

	p.click("#previewTabButton")
	p.waitFor("the offer to install", visible("#previewInstallButton"), state)
	if got := p.text(`document.getElementById("previewErrorMessage").textContent`); !strings.Contains(got, "packages aren't installed (No module named spinui_smoke_needs_venv)") ||
		!strings.Contains(got, "requirements.txt into .venv") {
		t.Errorf("the Preview says %q", got)
	}
	if got := p.text(`document.getElementById("previewDevButton").classList.contains("hidden") ? "" : "shown"`); got != "" {
		t.Error("Start live preview is offered too, which would stop the same way")
	}

	p.click("#previewInstallButton")
	p.waitFor("the app", `devPreviewLive`, state)
	url := p.text(`devPreviewUrl`)
	got := ""
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if got = p.frameText(strings.TrimSuffix(url, "/"), `document.querySelector("h1")?.textContent || ""`); got != "" {
			break
		}
	}
	if got != "Python app" {
		t.Fatalf("after installing, the Preview shows %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, ".venv", "pyvenv.cfg")); err != nil {
		t.Errorf("no .venv in the project: %v", err)
	}
}

// nodeApp is a Node server that needs the spinui-greet package to start.
func nodeApp(heading string) string {
	return `require("spinui-greet");
require("http").createServer((req, res) => {
  res.setHeader("Content-Type", "text/html");
  res.end("<!doctype html><title>Node app</title><h1>` + heading + `</h1>");
}).listen(process.env.PORT, "127.0.0.1");
`
}

// nodePackage is a package.json whose one package is a folder of the
// project's own, so installing it needs no network.
const nodePackage = `{"name":"node-app","private":true,"scripts":{"dev":"node server.js"},` +
	`"dependencies":{"spinui-greet":"file:./vendor/spinui-greet"}}`

func greetPackage(files map[string]string) map[string]string {
	files["vendor/spinui-greet/package.json"] = `{"name":"spinui-greet","version":"1.0.0","main":"index.js"}`
	files["vendor/spinui-greet/index.js"] = "module.exports = 'hello'\n"
	return files
}

// The same for a Node app. v0.4.31 ran a worktree inside its main checkout
// on the main checkout's node_modules, which Node finds by climbing the
// folders; here its branch adds a package those haven't got. Its preview
// installs the branch's packages into a node_modules of its own, saying so,
// and runs its app.
func TestPreviewSetsUpAWorktreesNodeApp(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("no npm")
	}
	e := start(t)
	dir := e.project(t, "node-setup", greetPackage(map[string]string{
		"package.json": nodePackage,
		".gitignore":   "node_modules/\n",
		"server.js":    nodeApp("Main app"),
	}))
	inside := worktreeIn(t, dir, "review-queue")
	tree := filepath.Join(dir, filepath.FromSlash(inside))
	for name, body := range map[string]string{
		// The branch adds a package, a folder of its own: offline.
		"package.json": `{"name":"node-app","private":true,"scripts":{"dev":"node server.js"},` +
			`"dependencies":{"spinui-greet":"file:./vendor/spinui-greet","spinui-extra":"file:./vendor/spinui-extra"}}`,
		"vendor/spinui-extra/package.json": `{"name":"spinui-extra","version":"1.0.0","main":"index.js"}`,
		"vendor/spinui-extra/index.js":     "module.exports = 'extra'\n",
		"server.js":                        "require(\"spinui-extra\");\n" + nodeApp("Review queue app"),
	} {
		path := filepath.Join(tree, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The main checkout's packages, installed after the worktree was made,
	// as they're ignored.
	for name, body := range greetPackage(map[string]string{}) {
		path := filepath.Join(dir, "node_modules", strings.TrimPrefix(filepath.FromSlash(name), filepath.FromSlash("vendor/")))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== ""`)
	state := `"project " + currentProject + ", live " + devPreviewLive + ", at " + devPreviewUrl + ", loading " + JSON.stringify(window.loadingSeen || []) +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-") +
		", worktrees " + (PreviewWorktrees.forProject === currentProject ? PreviewWorktrees.list.map((w) => w.inside || (w.current ? "(project)" : w.path)).join(" ") || "none" : "not loaded") +
		", open file " + (currentFilePath || "-")`
	openTheWorktree(t, p, "node-setup", inside+"/server.js", state)
	if got := previewHeading(t, p); got != "Review queue app" {
		t.Fatalf("in the worktree, the Preview shows %q, want its own app (%s)", got, p.text(state))
	}
	if got := p.text(`(window.loadingSeen || []).join(" | ")`); !strings.Contains(got, "Setting up this worktree: installing its packages with npm install") {
		t.Errorf("while setting the worktree up, the Preview said %q", got)
	}
	if _, err := os.Stat(filepath.Join(tree, "node_modules", "spinui-extra")); err != nil {
		t.Errorf("no node_modules of the worktree's own: %v", err)
	}
}

// With no .worktreeinclude, a worktree hasn't got the main checkout's .env,
// which git ignores, and isn't given it unasked: it holds keys. Its
// Preview's bar offers it; taking the offer copies it in, lists it in a new
// .worktreeinclude for the next worktree, and starts the app again, which
// reads it.
func TestPreviewOffersAWorktreeTheMainCheckoutsEnv(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("no node")
	}
	e := start(t)
	envApp := `const fs = require("fs");
const key = fs.existsSync(".env") ? fs.readFileSync(".env", "utf8").trim() : "no .env";
require("http").createServer((req, res) => {
  res.setHeader("Content-Type", "text/html");
  res.end("<!doctype html><title>Env app</title><h1>" + key + "</h1>");
}).listen(process.env.PORT, "127.0.0.1");
`
	dir := e.project(t, "env-offer", map[string]string{
		"package.json":       `{"name":"env-app","private":true,"scripts":{"dev":"node server.js"}}`,
		"node_modules/.keep": "",
		".gitignore":         ".env\n",
		"server.js":          envApp,
	})
	inside := worktreeIn(t, dir, "review-queue")
	tree := filepath.Join(dir, filepath.FromSlash(inside))
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("KEY=main\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== ""`)
	barText := `document.getElementById("previewWorktreeBar").classList.contains("hidden") ? "" : document.getElementById("previewWorktreeBarText").textContent`
	state := `"project " + currentProject + ", live " + devPreviewLive + ", at " + devPreviewUrl + ", bar " + (` + barText + ` || "-") +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-") +
		", worktrees " + (PreviewWorktrees.forProject === currentProject ? PreviewWorktrees.list.map((w) => w.inside || (w.current ? "(project)" : w.path)).join(" ") || "none" : "not loaded") +
		", open file " + (currentFilePath || "-")`
	openTheWorktree(t, p, "env-offer", inside+"/server.js", state)
	if got := previewHeading(t, p); got != "no .env" {
		t.Fatalf("in the worktree, before the offer, the app shows %q", got)
	}
	p.waitFor("the offer of .env", visible("#previewWorktreeBar")+` && document.getElementById("previewWorktreeOpen").textContent === "Copy .env"`, state)
	if got := p.text(barText); got != "The main checkout's .env isn't in this worktree: git ignores it, so a new worktree doesn't get it. The app may need it." {
		t.Errorf("the bar says %q", got)
	}
	if _, err := os.Stat(filepath.Join(tree, ".env")); err == nil {
		t.Fatal("the worktree has a .env before the offer was taken")
	}

	p.click("#previewWorktreeOpen")
	p.waitFor("the bar closed", `document.getElementById("previewWorktreeBar").classList.contains("hidden")`, state)
	p.waitFor("the app again", `devPreviewLive && devPreviewUrl`, state)
	got := ""
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && got != "KEY=main"; time.Sleep(300 * time.Millisecond) {
		got = previewHeading(t, p)
	}
	if got != "KEY=main" {
		t.Fatalf("after copying .env, the app shows %q (%s)", got, p.text(state))
	}
	if data, err := os.ReadFile(filepath.Join(dir, ".worktreeinclude")); err != nil || !strings.HasSuffix(string(data), "\n.env\n") {
		t.Errorf("the main checkout's .worktreeinclude: %q, %v", data, err)
	}
}

// A Node app with no packages it can reach (a fresh clone, or a worktree
// outside its main checkout) isn't shown as its index.html: the Preview
// says its packages aren't installed and offers to install them with its
// package manager, then runs it.
func TestPreviewInstallsANodeAppsPackages(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("no npm")
	}
	e := start(t)
	dir := e.project(t, "node-packages", greetPackage(map[string]string{
		"package.json": nodePackage,
		"server.js":    nodeApp("Node app"),
		"index.html":   "<!doctype html><title>Not the app</title><h1>Not the app</h1>",
	}))
	p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== ""`)
	state := `"live " + devPreviewLive + ", at " + devPreviewUrl + ", loading " + !els.previewLoading.classList.contains("hidden") +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-") +
		", worktrees " + (PreviewWorktrees.forProject === currentProject ? PreviewWorktrees.list.map((w) => w.inside || (w.current ? "(project)" : w.path)).join(" ") || "none" : "not loaded") +
		", open file " + (currentFilePath || "-")`

	p.click("#previewTabButton")
	p.waitFor("the offer to install", visible("#previewInstallButton"), state)
	if got := p.text(`document.getElementById("previewErrorMessage").textContent`); !strings.Contains(got, "packages aren't installed") ||
		!strings.Contains(got, "npm install") {
		t.Errorf("the Preview says %q", got)
	}
	if got := p.text(`document.getElementById("previewDevButton").classList.contains("hidden") ? "" : "shown"`); got != "" {
		t.Error("Start live preview is offered too, which can't start without the packages")
	}

	p.click("#previewInstallButton")
	p.waitFor("the app", `devPreviewLive`, state)
	url := p.text(`devPreviewUrl`)
	got := ""
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if got = p.frameText(strings.TrimSuffix(url, "/"), `document.querySelector("h1")?.textContent || ""`); got != "" {
			break
		}
	}
	if got != "Node app" {
		t.Fatalf("after installing, the Preview shows %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "spinui-greet")); err != nil {
		t.Errorf("no node_modules in the project: %v", err)
	}
}

// previewHeading is the heading of the page the Preview frames, once it has
// one, or "" after 20 seconds.
func previewHeading(t *testing.T, p *page) string {
	t.Helper()
	url := p.text(`devPreviewUrl`)
	got := ""
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if got = p.frameText(strings.TrimSuffix(url, "/"), `document.querySelector("h1")?.textContent || ""`); got != "" {
			break
		}
	}
	return got
}
