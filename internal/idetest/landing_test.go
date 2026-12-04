package idetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lines is n lines, "line 1" to "line n".
func lines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// Reviewing a task and landing it: the agent changes three files in a
// task's folder; the review keeps one, undoes another and one hunk of the
// third, commits what's left with the task's name, squashes it into main,
// and removes the task's folder and branch.
func TestReviewAndLandATask(t *testing.T) {
	e := start(t)
	files := site("Shop")
	files["notes.md"] = lines(30)
	dir := e.project(t, "rl-shop", files)
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Smoke Test"},
		{"config", "user.email", "smoke@example.invalid"},
		{"add", "-A"},
		{"commit", "-q", "-m", "First"},
	} {
		gitIn(t, dir, args...)
	}
	const task = "rl-shop-teal-heading"
	notes := strings.Replace(strings.Replace(lines(30), "line 2\n", "line two\n", 1), "line 28\n", "line twenty-eight\n", 1)
	e.model.script("rlwork", script{
		steps: []step{
			{text: "Teal first.", tool: "write_file", args: map[string]any{"path": task + "/styles.css", "content": "h1 { color: teal; }\n"}},
			{tool: "write_file", args: map[string]any{"path": task + "/notes.md", "content": notes}},
			{tool: "write_file", args: map[string]any{"path": task + "/draft.txt", "content": "a scratch file\n"}},
		},
		reply: "Done: teal, notes and a draft.",
	})
	p := e.open(t, dir)

	// A task, started as the New task dialog does.
	p.eval(`(async () => {
		const res = await fetch("/api/git/worktrees", { method: "POST", headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ sessionId: currentSessionId, project: currentProject, name: "Teal heading", base: "main" }) });
		const data = await res.json();
		await loadApps(data.project, { autoSelect: false });
	})()`)
	p.waitFor("the task open", `currentProject === `+jsString(task))
	p.send("Make it teal [smoke:rlwork]")
	p.waitFor("the agent's reply", `!isRunning && document.querySelector("#messages").textContent.includes("Done: teal, notes and a draft.")`)
	tree := strings.TrimSpace(gitIn(t, dir, "worktree", "list", "--porcelain"))
	tree = strings.TrimPrefix(strings.Split(strings.Split(tree, "\n\n")[1], "\n")[0], "worktree ")
	waitForFile(t, filepath.Join(tree, "draft.txt"), "scratch")

	// The card in Source Control.
	p.click("#sourceControlButton")
	p.waitFor("the task's card", visible(`#scTaskCard .tr-card`)+
		` && document.querySelector("#scTaskCard .tr-card-name").textContent === "Teal heading"`+
		` && document.querySelector("#scTaskCard .tr-card-facts").textContent.includes("changes not committed")`,
		`document.querySelector("#scTaskCard")?.innerText ?? "(no card)"`)
	p.click(`#scTaskCard [data-tr="review"]`)
	p.waitFor("the review, with three files", `document.querySelector("#taskReviewDialog").open &&
		document.querySelectorAll("#taskReviewDiff .tr-file").length === 3 &&
		document.querySelectorAll("#taskReviewFiles .tr-nav-item").length === 3 &&
		document.querySelector("#taskReviewHeading").textContent === "Review Teal heading"`, trText)

	// Keep styles.css: it folds and is ticked in the list.
	p.click(`#taskReviewDiff .tr-file[data-path="styles.css"] [data-tr="keep"]`)
	p.waitFor("styles.css kept", `!!document.querySelector('#taskReviewDiff .tr-file.is-kept.is-folded[data-path="styles.css"]') &&
		!!document.querySelector("#taskReviewFiles .tr-nav-item.is-kept .tr-nav-kept")`)

	// Undo the draft: gone from the review and from disk.
	p.click(`#taskReviewDiff .tr-file[data-path="draft.txt"] [data-tr="undo-file"]`)
	p.waitFor("the draft undone", `document.querySelectorAll("#taskReviewDiff .tr-file").length === 2 &&
		!document.querySelector('#taskReviewDiff .tr-file[data-path="draft.txt"]')`, trText)
	if _, err := os.Stat(filepath.Join(tree, "draft.txt")); !os.IsNotExist(err) {
		t.Fatalf("draft.txt is still there: %v", err)
	}

	// Undo the first of notes.md's two hunks; styles.css stays kept.
	p.waitFor("notes.md's two hunks", `document.querySelectorAll('#taskReviewDiff .tr-file[data-path="notes.md"] .tr-hunk').length === 2`)
	p.click(`#taskReviewDiff .tr-file[data-path="notes.md"] .tr-hunk [data-tr="undo-hunk"]`)
	p.waitFor("one hunk left", `document.querySelectorAll('#taskReviewDiff .tr-file[data-path="notes.md"] .tr-hunk').length === 1 &&
		!!document.querySelector('#taskReviewDiff .tr-file.is-kept[data-path="styles.css"]')`, trText)
	if b, _ := os.ReadFile(filepath.Join(tree, "notes.md")); !strings.Contains(string(b), "line 2\n") || !strings.Contains(string(b), "line twenty-eight\n") {
		t.Fatalf("notes.md after undoing its first hunk:\n%s", b)
	}
	if got := strings.TrimSpace(gitIn(t, dir, "status", "--porcelain")); got != "" {
		t.Fatalf("the main checkout changed: %q", got)
	}

	// Commit with the task's name, then squash into main.
	p.waitFor("the commit box", `document.querySelector("#taskReviewMessage")?.value === "Teal heading" && !!document.querySelector('#taskReviewFoot [data-tr="commit"]')`)
	p.click(`#taskReviewFoot [data-tr="commit"]`)
	p.waitFor("squash, ready", `!!document.querySelector('#taskReviewFoot [data-tr="land"]:not([disabled])') &&
		document.querySelector('#taskReviewFoot [data-tr="land"]').textContent.trim() === "Squash into main"`,
		`document.querySelector("#taskReviewFoot")?.innerText ?? ""`)
	p.click(`#taskReviewFoot [data-tr="land"]`)
	p.waitFor("landed", `document.querySelector("#taskReviewDiff .tr-landed h3")?.textContent === "Landed on main" &&
		!!document.querySelector('#taskReviewFoot [data-tr="remove"]')`, trText)
	if got := strings.TrimSpace(gitIn(t, dir, "log", "-1", "--format=%s")); got != "Teal heading" {
		t.Errorf("main's last commit is %q", got)
	}
	if got := strings.TrimSpace(gitIn(t, dir, "rev-list", "--count", "HEAD")); got != "2" {
		t.Errorf("main has %s commits, want 2", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "styles.css")); !strings.Contains(string(b), "teal") {
		t.Errorf("the main checkout's styles.css is %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "notes.md")); strings.Contains(string(b), "line two") || !strings.Contains(string(b), "line twenty-eight") {
		t.Errorf("the main checkout's notes.md is\n%s", b)
	}

	// Remove the task: back in the main checkout, folder and branch gone.
	p.click(`#taskReviewFoot [data-tr="remove"]`)
	p.waitFor("the task removed", `!document.querySelector("#taskReviewDialog").open && currentProject === "rl-shop" &&
		document.querySelectorAll("#scWorktrees .wt-row").length === 1 &&
		document.querySelector("#toastStack").textContent.includes("its branch teal-heading") &&
		document.querySelector("#scTaskCard").hidden`, trText)
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Errorf("the task's folder is still there: %v", err)
	}
	if got := strings.TrimSpace(gitIn(t, dir, "branch", "--list", "teal-heading")); got != "" {
		t.Errorf("the branch is still there: %q", got)
	}
}

// trText is the review's text, for a failure message.
const trText = `(document.querySelector("#taskReviewDialog")?.innerText ?? "(no dialog)").slice(0, 600) + " | project " + currentProject`
