package idetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The Preview runs the app from the open project's folder. A worktree of the
// repository inside it (as Claude Code makes them under .claude/worktrees)
// is another branch, which the Preview didn't show: with the worktree's
// index.html open, it showed the project's own page, from its own branch,
// with nothing to say so. The address now names the branch the Preview
// runs; a bar offers the worktree of the open file, or of the agent's latest
// change; and its menu runs the app from any worktree, and back.
func TestPreviewRunsTheWorktreePicked(t *testing.T) {
	e := start(t)
	files := site("Shop")
	files["package.json"] = `{"name":"wt-preview","scripts":{"dev":"node server.js"}}`
	files["server.js"] = pageServer("Main page")
	files["node_modules/.keep"] = ""
	dir := e.project(t, "wt-preview", files)
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Smoke Test"},
		{"config", "user.email", "smoke@example.invalid"},
		{"add", "-A"},
		{"commit", "-q", "-m", "First"},
		{"worktree", "add", "-q", "-b", "review-queue", filepath.Join(".claude", "worktrees", "review-queue")},
	} {
		gitIn(t, dir, args...)
	}
	const inside = ".claude/worktrees/review-queue"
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
	state := `"runs " + (document.getElementById("previewSourceButton").hidden ? "-" : document.getElementById("previewSourceName").textContent) +
		", at " + devPreviewUrl + ", bar " + (document.getElementById("previewSourceBar").classList.contains("hidden") ? "-" : document.getElementById("previewSourceBarText").textContent) +
		", error " + (document.querySelector("#previewError:not(.hidden)")?.textContent.trim() || "-")`
	barText := `document.getElementById("previewSourceBar").classList.contains("hidden") ? "" : document.getElementById("previewSourceBarText").textContent`

	// The project's own app, on its own branch: the address says so.
	p.click("#previewTabButton")
	p.waitFor("the project's app, on main", `devPreviewLive && !document.getElementById("previewSourceButton").hidden && document.getElementById("previewSourceName").textContent === "main"`, state)
	mainURL := p.text(`devPreviewUrl`)
	if got := heading(mainURL); got != "Main page" {
		t.Fatalf("the Preview shows %q, want the project's page", got)
	}
	if got := p.text(barText); got != "" {
		t.Errorf("with the project's own file open, the bar says %q", got)
	}

	// The worktree's index.html open: still the project's app, and the bar says why.
	p.eval(`openFile(` + jsString(inside+"/index.html") + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the bar offering the worktree", visible("#previewSourceBar"), state)
	if got := p.text(barText); got != "index.html is in the review-queue worktree. This preview runs main." {
		t.Errorf("the bar says %q", got)
	}
	if got := p.text(`document.getElementById("previewSourceSwitch").textContent`); got != "Preview review-queue" {
		t.Errorf("the bar's button says %q", got)
	}

	// Its button runs the worktree's app; the editor stays in the project.
	p.click("#previewSourceSwitch")
	p.waitFor("the worktree's app", `devPreviewLive && devPreviewUrl !== `+jsString(mainURL)+
		` && document.getElementById("previewSourceName").textContent === "review-queue"`+
		` && document.getElementById("previewSourceBar").classList.contains("hidden")`, state)
	if got := heading(p.text(`devPreviewUrl`)); got != "Review queue page" {
		t.Fatalf("after switching, the Preview shows %q, want the worktree's page", got)
	}
	if got := p.text(`currentProject`); got != "wt-preview" {
		t.Errorf("previewing the worktree opened %q in the editor, want the project still", got)
	}

	// The menu lists both, the one shown first, and goes back.
	p.click("#previewSourceButton")
	p.waitFor("the menu", visible("#previewSourceMenu .branch-menu-item"))
	items := `[...document.querySelectorAll("#previewSourceMenu .branch-menu-item")].map((el) => el.querySelector(".branch-menu-name").textContent + (el.classList.contains("is-current") ? " (shown)" : "") + " " + el.querySelector(".branch-menu-meta").textContent).join(", ")`
	if got := p.text(items); got != "review-queue (shown) worktree, main this project" {
		t.Errorf("the menu lists %q", got)
	}
	p.press("ArrowDown")
	p.press("Enter")
	p.waitFor("the project's app again", `devPreviewLive && document.getElementById("previewSourceName").textContent === "main" && !document.getElementById("previewSourceMenu")`, state)
	if got := heading(p.text(`devPreviewUrl`)); got != "Main page" {
		t.Fatalf("back on main, the Preview shows %q", got)
	}
	// The open file is still in the worktree, so the bar offers it again.
	p.waitFor("the bar again", visible("#previewSourceBar"), state)
	p.click("#previewSourceBarClose")
	p.waitFor("the bar closed", `document.getElementById("previewSourceBar").classList.contains("hidden")`, state)

	// The agent's change in the worktree, with a file of the project open, is offered too.
	p.eval(`openFile("server.js", true)`)
	p.click("#previewTabButton")
	p.waitFor("the Preview on main", `devPreviewLive && document.getElementById("previewSourceName").textContent === "main"`, state)
	p.send("Write the notes [smoke:wtpreview-note]")
	p.waitFor("the reply", `!isRunning && document.querySelector("#messages").textContent.includes("Wrote the notes.")`)
	waitForFile(t, filepath.Join(tree, "NOTES.md"), "Review queue notes.")
	p.waitFor("the bar offering the changed worktree", visible("#previewSourceBar"), state)
	if got := p.text(barText); got != "Files changed in the review-queue worktree. This preview runs main." {
		t.Errorf("after the agent's change, the bar says %q", got)
	}
}

// A static site's Preview showed the open HTML file, wherever it was: one in
// a worktree inside the project showed under the project's own branch. Now
// the project's page shows, the bar offers the worktree, and picking it shows
// the worktree's page.
func TestStaticPreviewOffersTheWorktreeOfTheOpenPage(t *testing.T) {
	e := start(t)
	dir := e.project(t, "wt-static", site("Main site"))
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Smoke Test"},
		{"config", "user.email", "smoke@example.invalid"},
		{"add", "-A"},
		{"commit", "-q", "-m", "First"},
		{"worktree", "add", "-q", "-b", "new-look", filepath.Join(".claude", "worktrees", "new-look")},
	} {
		gitIn(t, dir, args...)
	}
	const inside = ".claude/worktrees/new-look"
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(inside), "index.html"), []byte(site("New look")["index.html"]), 0o644); err != nil {
		t.Fatal(err)
	}
	p := e.open(t, dir)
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
		t.Fatalf("the Preview shows %q, want %q", got, want)
	}
	state := `"runs " + document.getElementById("previewSourceName").textContent + ", src " + els.previewFrame.getAttribute("src") + ", bar " + document.getElementById("previewSourceBarText").textContent`

	p.eval(`openFile(` + jsString(inside+"/index.html") + `, true)`)
	p.click("#previewTabButton")
	p.waitFor("the bar offering the worktree", visible("#previewSourceBar")+` && document.getElementById("previewSourceName").textContent === "main"`, state)
	shows("Main site")

	p.click("#previewSourceSwitch")
	p.waitFor("the worktree's site", `document.getElementById("previewSourceName").textContent === "new-look" && document.getElementById("previewSourceBar").classList.contains("hidden")`, state)
	shows("New look")
}
