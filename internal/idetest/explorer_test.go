package idetest

import (
	"fmt"
	"path/filepath"
	"testing"
)

var badgeRuns int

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
