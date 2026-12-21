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

// A worktree is a fresh checkout: the virtualenv of the folder it was made
// from isn't in it, and a Python app's server stopped on its first import,
// "No module named flask". The Preview says the packages aren't installed,
// and its button installs them into .venv, as a worktree's setup step does,
// and starts the app.
func TestPreviewInstallsAPythonAppsPackages(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	if err := exec.Command("python3", "-m", "venv", "--help").Run(); err != nil {
		t.Skip("python3 has no venv")
	}
	e := start(t)
	dir := e.project(t, "py-packages", map[string]string{
		// Offline: nothing to download. The app runs only from a virtualenv,
		// as one needing its packages does.
		"requirements.txt": "# the app's packages\n",
		"server.py": `import os, sys
if sys.prefix == sys.base_prefix:
    import spinui_smoke_needs_venv  # installed in .venv only
from http.server import BaseHTTPRequestHandler, HTTPServer

class Page(BaseHTTPRequestHandler):
    def do_GET(self):
        body = b"<!doctype html><title>Py</title><h1>Python app</h1>"
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass

port = int(os.environ.get("PORT", "8000"))
print(f"Serving on http://127.0.0.1:{port}/", flush=True)
HTTPServer(("127.0.0.1", port), Page).serve_forever()
`,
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
