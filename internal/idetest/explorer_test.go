package idetest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var badgeRuns, outsideRuns, nameBoxRuns int

// Files another agent or a terminal adds, removes or renames show in the
// explorer by themselves, as in VS Code; the page used to need a reload.
// A folder the person opened stays open, and a name they're typing for a
// new file isn't wiped: the change shows once they're done.
func TestExplorerShowsFilesChangedOutsideSpinUI(t *testing.T) {
	e := start(t)
	outsideRuns++
	files := site("Outside")
	files["src/app.js"] = "console.log('app');\n"
	dir := e.project(t, fmt.Sprintf("outside-%d", outsideRuns), files)
	p := e.open(t, dir)
	p.waitFor("src in the explorer", visible(`#explorerTree .folder-item[data-path="src"]`))
	p.click(`#explorerTree .folder-item[data-path="src"]`)
	p.waitFor("src open", visible(`#explorerTree [data-path="src/app.js"]`))

	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tree := `[...document.querySelectorAll("#explorerTree [data-path]")].map((r) => r.dataset.path).join(", ")`

	write("notes.md", "# Notes\n")
	write("src/api.js", "export {};\n")
	write("docs/guide.md", "# Guide\n")
	p.waitFor("the new files", visible(`#explorerTree [data-path="notes.md"]`)+" && "+
		visible(`#explorerTree [data-path="src/api.js"]`)+" && "+visible(`#explorerTree .folder-item[data-path="docs"]`), tree)
	if p.text(`String(!!document.querySelector('#explorerTree [data-path="docs/guide.md"]'))`) != "false" {
		t.Errorf("a new folder opened by itself: %s", p.text(tree))
	}

	if err := os.Rename(filepath.Join(dir, "notes.md"), filepath.Join(dir, "todo.md")); err != nil {
		t.Fatal(err)
	}
	p.waitFor("the rename", visible(`#explorerTree [data-path="todo.md"]`)+
		` && !document.querySelector('#explorerTree [data-path="notes.md"]')`, tree)
	if p.text("String("+visible(`#explorerTree [data-path="src/app.js"]`)+")") != "true" {
		t.Errorf("src closed when the tree was drawn again: %s", p.text(tree))
	}

	// While a new file's name is typed, a change outside waits for it.
	p.eval(`void promptNewFile()`)
	p.waitFor("the new file's name box", visible(`#explorerTree .inline-create-input`))
	p.typeInto(`#explorerTree .inline-create-input`, "dra")
	write("late.md", "# Late\n")
	// Past one of the explorer's checks, then one more for certain.
	time.Sleep(3500 * time.Millisecond)
	p.eval(`checkExplorerForOutsideChanges().then(() => true)`)
	if got := p.text(`(() => { const box = document.querySelector("#explorerTree .inline-create-input");
  return !box ? "gone" : box.value + (document.activeElement === box ? " (typing)" : " (not focused)"); })()`); got != "dra (typing)" {
		t.Fatalf("the name box after a change outside: %s", got)
	}
	if p.text("String("+visible(`#explorerTree [data-path="late.md"]`)+")") == "true" {
		t.Errorf("the tree was drawn again under the name box")
	}
	p.press("Escape")
	p.waitFor("the change after the name box closed", visible(`#explorerTree [data-path="late.md"]`), tree)
}

// A name being typed in the explorer's box stays while the explorer is drawn
// again from elsewhere: git's status read, the agent writing a file, a run
// ending. When git's answer landed mid-word, the box went with what was
// typed. What changed meanwhile shows once the name is in.
func TestNameBoxOutlastsRedraws(t *testing.T) {
	e := start(t)
	nameBoxRuns++
	dir := e.project(t, fmt.Sprintf("namebox-%d", nameBoxRuns), site("Box"))
	gitIn(t, dir, "init", "-q", "-b", "main")
	p := e.open(t, dir)
	p.waitFor("index.html in the explorer", visible(`#explorerTree [data-path="index.html"]`))
	box := `(() => { const box = document.querySelector("#explorerTree .inline-create-input");
  return !box ? "gone" : box.value + (document.activeElement === box ? " (typing)" : " (not focused)"); })()`

	p.eval(`void promptNewFile()`)
	p.waitFor("the new file's name box", visible(`#explorerTree .inline-create-input`))
	p.typeInto(`#explorerTree .inline-create-input`, "dra")
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("# Notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.eval(`refreshGitFileStatus()
		.then(() => refreshProjectTreeInExplorer(currentProject, { preserveScroll: true }))
		.then(() => loadApps(currentProject))
		.then(() => true)`)
	// Past the box's blur, which made a file of what it held.
	time.Sleep(600 * time.Millisecond)
	if got := p.text(box); got != "dra (typing)" {
		t.Fatalf("the name box after the explorer was drawn again: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "dra")); err == nil {
		t.Errorf("the half-typed name was made a file")
	}

	p.insertText("ft.md")
	p.press("Enter")
	p.waitFor("draft.md made and notes.md shown", visible(`#explorerTree [data-path="draft.md"]`)+" && "+
		visible(`#explorerTree [data-path="notes.md"]`)+` && !document.querySelector("#explorerTree .inline-create-input")`,
		`[...document.querySelectorAll("#explorerTree [data-path]")].map((r) => r.dataset.path).join(", ")`)
	waitForFile(t, filepath.Join(dir, "draft.md"), "")
}

// The explorer's M/U/D badges come from git alone. A file the agent writes
// used to get a guessed badge straight away, and the guess stayed when git's
// answer didn't arrive: a .env that git ignores kept an M. Here git's answer
// is held back while the agent writes .env and a tracked file, so any badge
// would be a guess; once git answers, only the tracked file is marked.
func TestExplorerBadgesComeFromGit(t *testing.T) {
	e := start(t)
	badgeRuns++
	name := fmt.Sprintf("badges-%d", badgeRuns)
	files := site("Badges")
	files[".gitignore"] = ".env\n"
	dir := e.project(t, name, files)
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "Smoke Test")
	gitIn(t, dir, "config", "user.email", "smoke@example.invalid")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "First")

	e.model.script("badges", script{
		steps: []step{
			{text: "Setting the key.", tool: "write_file",
				args: map[string]any{"path": name + "/.env", "content": "API_KEY=test\n"}},
			{text: "Styling the heading.", tool: "write_file",
				args: map[string]any{"path": name + "/styles.css", "content": "h1 { color: teal; }\n"}},
		},
		reply: "Set the key and styled the heading.",
	})
	p := e.open(t, dir)
	p.eval(`(() => {
		const realFetch = window.fetch;
		window.holdGitStatus = true;
		window.fetch = (url, ...rest) => window.holdGitStatus && String(url).includes("/api/git/status")
			? Promise.resolve(new Response('{"error":"held back by the test"}', { status: 503 }))
			: realFetch(url, ...rest);
	})()`)
	p.send("[smoke:badges] Add the key and style the heading")
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("Set the key and styled the heading.")`)
	waitForFile(t, filepath.Join(dir, ".env"), "API_KEY=test")
	waitForFile(t, filepath.Join(dir, "styles.css"), "color: teal")
	p.waitFor(".env in the explorer", visible(`#explorerTree [data-path=".env"]`))
	if got := p.text(`[...document.querySelectorAll("#explorerTree .tree-status-badge")]
		.map(b => b.closest("[data-path]").dataset.path + " " + b.textContent).join(", ")`); got != "" {
		t.Fatalf("badges before git answered: %s", got)
	}

	p.eval(`window.holdGitStatus = false; void refreshGitFileStatus()`)
	p.waitFor("styles.css marked M", visible(`#explorerTree [data-path="styles.css"] .tree-status-badge.status-m`))
	if got := p.text(`document.querySelector('#explorerTree [data-path=".env"] .tree-status-badge')?.textContent || ""`); got != "" {
		t.Fatalf(".env, which git ignores, is marked %s", got)
	}
}
