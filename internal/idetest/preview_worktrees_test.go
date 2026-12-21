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
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-")`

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

// A worktree is a fresh checkout, without the main checkout's ignored .venv.
// v0.4.31's first build offered to install its packages into a .venv of its
// own, a minute and hundreds of megabytes on hyperhat for packages the main
// checkout had. Its app runs on the main checkout's .venv, with nothing to
// install, and shows the worktree's own code.
func TestPreviewRunsAWorktreeOnTheMainCheckoutsPython(t *testing.T) {
	needPythonVenv(t)
	e := start(t)
	dir := e.project(t, "py-shared", map[string]string{
		"requirements.txt": "# the app's packages\n",
		".gitignore":       ".venv/\n",
		"server.py":        venvApp("Main app"),
	})
	inside := worktreeIn(t, dir, "review-queue")
	tree := filepath.Join(dir, filepath.FromSlash(inside))
	if err := os.WriteFile(filepath.Join(tree, "server.py"), []byte(venvApp("Review queue app")), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("python3", "-m", "venv", filepath.Join(dir, ".venv")).CombinedOutput(); err != nil {
		t.Fatalf("making the main checkout's .venv: %v\n%s", err, out)
	}

	p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== ""`)
	state := `"project " + currentProject + ", live " + devPreviewLive + ", at " + devPreviewUrl +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-")`
	heading := func() string {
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

	p.eval(`openFile(` + jsString(inside+"/server.py") + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the main checkout's app", `devPreviewLive`, state)
	mainURL := p.text(`devPreviewUrl`)
	if got := heading(); got != "Main app" {
		t.Fatalf("the Preview shows %q, want the main checkout's app", got)
	}
	p.waitFor("the bar offering the worktree", visible("#previewWorktreeBar"), state)
	p.click("#previewWorktreeOpen")
	p.waitFor("the worktree's app", `currentProject !== "py-shared" && devPreviewLive && devPreviewUrl !== `+jsString(mainURL)+
		` || !document.getElementById("previewError").classList.contains("hidden")`, state)
	if got := p.text(`document.querySelector("#previewError:not(.hidden) #previewErrorMessage")?.textContent || ""`); got != "" {
		t.Fatalf("the worktree's preview failed: %s", got)
	}
	if got := heading(); got != "Review queue app" {
		t.Fatalf("in the worktree, the Preview shows %q, want its own app", got)
	}
	if _, err := os.Stat(filepath.Join(tree, ".venv")); !os.IsNotExist(err) {
		t.Errorf("the worktree got a .venv of its own (%v)", err)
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
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-")`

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

// A worktree inside its main checkout runs its Node app on the main
// checkout's node_modules, which Node finds from it, as a Python worktree
// runs on the main checkout's .venv: no install, and no node_modules of its
// own.
func TestPreviewRunsAWorktreeOnTheMainCheckoutsNodeModules(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("no node")
	}
	e := start(t)
	dir := e.project(t, "node-shared", greetPackage(map[string]string{
		"package.json": nodePackage,
		".gitignore":   "node_modules/\n",
		"server.js":    nodeApp("Main app"),
	}))
	inside := worktreeIn(t, dir, "review-queue")
	tree := filepath.Join(dir, filepath.FromSlash(inside))
	if err := os.WriteFile(filepath.Join(tree, "server.js"), []byte(nodeApp("Review queue app")), 0o644); err != nil {
		t.Fatal(err)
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
	state := `"project " + currentProject + ", live " + devPreviewLive + ", at " + devPreviewUrl +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-")`
	heading := func() string {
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

	p.eval(`openFile(` + jsString(inside+"/server.js") + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the main checkout's app", `devPreviewLive`, state)
	mainURL := p.text(`devPreviewUrl`)
	if got := heading(); got != "Main app" {
		t.Fatalf("the Preview shows %q, want the main checkout's app", got)
	}
	p.waitFor("the bar offering the worktree", visible("#previewWorktreeBar"), state)
	p.click("#previewWorktreeOpen")
	p.waitFor("the worktree's app", `currentProject !== "node-shared" && devPreviewLive && devPreviewUrl !== `+jsString(mainURL)+
		` || !document.getElementById("previewError").classList.contains("hidden")`, state)
	if got := p.text(`document.querySelector("#previewError:not(.hidden) #previewErrorMessage")?.textContent || ""`); got != "" {
		t.Fatalf("the worktree's preview failed: %s", got)
	}
	if got := heading(); got != "Review queue app" {
		t.Fatalf("in the worktree, the Preview shows %q, want its own app", got)
	}
	if _, err := os.Stat(filepath.Join(tree, "node_modules", "spinui-greet")); !os.IsNotExist(err) {
		t.Errorf("the worktree got packages of its own (%v)", err)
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
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-")`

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

// openWorktreeNeedingItsOwnPackages opens the worktree of the file at path
// from the Preview's bar, and expects its preview to say that its branch
// changes its packages, naming file, and to offer to install them.
func openWorktreeNeedingItsOwnPackages(t *testing.T, p *page, project, path, file string) {
	t.Helper()
	state := `"project " + currentProject + ", live " + devPreviewLive + ", at " + devPreviewUrl +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-")`
	p.eval(`openFile(` + jsString(path) + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the main checkout's app", `devPreviewLive`, state)
	if got := previewHeading(t, p); got != "Main app" {
		t.Fatalf("the Preview shows %q, want the main checkout's app", got)
	}
	p.waitFor("the bar offering the worktree", visible("#previewWorktreeBar"), state)
	p.click("#previewWorktreeOpen")
	p.waitFor("the offer to install the branch's packages", `currentProject !== `+jsString(project)+` && `+visible("#previewInstallButton"), state)
	if got := p.text(`document.getElementById("previewErrorMessage").textContent`); !strings.Contains(got, "changes its packages (its "+file+" isn't the main checkout's)") {
		t.Errorf("the Preview says %q", got)
	}
	p.click("#previewInstallButton")
	p.waitFor("the worktree's app", `devPreviewLive`, state)
	if got := previewHeading(t, p); got != "Review queue app" {
		t.Fatalf("after installing, the Preview shows %q, want the worktree's app", got)
	}
}

// A worktree whose branch changes its packages would run on the wrong ones
// in the main checkout's .venv: its preview offers to install its own,
// into a .venv of its own, and then runs it there.
func TestPreviewInstallsAWorktreesOwnPythonPackages(t *testing.T) {
	needPythonVenv(t)
	e := start(t)
	dir := e.project(t, "py-branch-packages", map[string]string{
		"requirements.txt": "# the app's packages\n",
		".gitignore":       ".venv/\n",
		"server.py":        venvApp("Main app"),
	})
	inside := worktreeIn(t, dir, "review-queue")
	tree := filepath.Join(dir, filepath.FromSlash(inside))
	// The branch's packages: offline, a constraints file pip needs nothing
	// for.
	for name, body := range map[string]string{
		"server.py":        venvApp("Review queue app"),
		"requirements.txt": "-c constraints.txt\n",
		"constraints.txt":  "",
	} {
		if err := os.WriteFile(filepath.Join(tree, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("python3", "-m", "venv", filepath.Join(dir, ".venv")).CombinedOutput(); err != nil {
		t.Fatalf("making the main checkout's .venv: %v\n%s", err, out)
	}

	p := e.openWhen(t, dir, `typeof currentFilePath === "string" && currentFilePath !== ""`)
	openWorktreeNeedingItsOwnPackages(t, p, "py-branch-packages", inside+"/server.py", "requirements.txt")
	if _, err := os.Stat(filepath.Join(tree, ".venv", "pyvenv.cfg")); err != nil {
		t.Errorf("no .venv in the worktree: %v", err)
	}
}

// The same for a Node app: a branch that adds a package gets its own
// node_modules, installed from the Preview, and runs on it.
func TestPreviewInstallsAWorktreesOwnNodePackages(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("no npm")
	}
	e := start(t)
	dir := e.project(t, "node-branch-packages", greetPackage(map[string]string{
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
	openWorktreeNeedingItsOwnPackages(t, p, "node-branch-packages", inside+"/server.js", "package.json")
	if _, err := os.Stat(filepath.Join(tree, "node_modules", "spinui-extra")); err != nil {
		t.Errorf("no node_modules in the worktree: %v", err)
	}
}
