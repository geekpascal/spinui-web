package idetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A task in a worktree: started from Source Control, it gets its own folder,
// branch and agent tab; the agent's edit lands there and the main checkout is
// left as it was. Back in the main checkout the task's branch is in the
// branch menu as a worktree, and removing the worktree with a change asks
// twice and saves the change first.
func TestTaskInAWorktree(t *testing.T) {
	e := start(t)
	dir := e.project(t, "wt-shop", site("Shop"))
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Smoke Test"},
		{"config", "user.email", "smoke@example.invalid"},
		{"add", "-A"},
		{"commit", "-q", "-m", "First"},
	} {
		gitIn(t, dir, args...)
	}
	const task = "wt-shop-teal-heading"
	teal := "body { font-family: system-ui, sans-serif; margin: 40px; }\nh1 { color: teal; }\n"
	e.model.script("wthello", script{reply: "Hello from the main checkout."})
	e.model.script("wtfix", script{
		steps: []step{{text: "I'll make it teal.", tool: "write_file", args: map[string]any{"path": task + "/styles.css", "content": teal}}},
		reply: "The heading is teal now.",
	})
	p := e.open(t, dir)
	// A chat in the main checkout first, so its agent tab is taken.
	p.send("Hello [smoke:wthello]")
	p.waitFor("the main checkout's reply", `!isRunning && document.querySelector("#messages").textContent.includes("Hello from the main checkout.")`)
	startAgent := p.text(`currentAgentId`)

	// Source Control lists the one folder, and offers a task.
	p.click("#sourceControlButton")
	p.waitFor("the worktrees, with the main checkout here", visible(`#scWorktrees .wt-row.is-main.is-current`)+
		` && document.querySelector("#scWorktrees .wt-row-name").textContent === "main"`+
		` && !!document.querySelector('#scWorktrees .wt-hint [data-wt-action="new"]')`, wtText)

	// New task: the dialog says what it will make.
	p.click(`#scWorktrees .wt-hint [data-wt-action="new"]`)
	p.waitFor("the dialog, with its branches", `document.querySelector("#wtCreateDialog").open && document.querySelector("#wtCreateBase").value === "main"`)
	p.typeInto("#wtCreateName", "Teal heading")
	p.waitFor("the plan naming the branch", `document.querySelector("#wtCreatePlan").textContent.replace(/\s+/g, " ").includes("Branch teal-heading from main")`+
		` && !document.querySelector("#wtCreateSubmit").disabled`)
	p.click("#wtCreateSubmit")
	p.waitFor("the task open in its own agent tab", `currentProject === `+jsString(task)+
		` && !document.querySelector("#wtCreateDialog").open`+
		` && currentAgentId !== `+jsString(startAgent)+
		` && agentThreads.find((a) => a.id === currentAgentId)?.project === `+jsString(task)+
		` && document.querySelector("#scWorktrees .wt-row.is-current .wt-row-name")?.textContent === "teal-heading"`, wtText)
	tree := p.text(`document.querySelector("#scWorktrees .wt-row.is-current").dataset.path`)
	if !strings.Contains(filepath.ToSlash(tree), "/worktrees/") || filepath.Base(tree) != "teal-heading" {
		t.Fatalf("the task's folder is %s", tree)
	}
	if got := strings.TrimSpace(gitIn(t, tree, "branch", "--show-current")); got != "teal-heading" {
		t.Fatalf("the task's folder is on %q", got)
	}

	// The agent works in the task's folder; the main checkout is untouched.
	p.send("Make the heading teal [smoke:wtfix]")
	p.waitFor("the agent's reply", `!isRunning && document.querySelector("#messages").textContent.includes("The heading is teal now.")`)
	waitForFile(t, filepath.Join(tree, "styles.css"), "teal")
	if b, _ := os.ReadFile(filepath.Join(dir, "styles.css")); strings.Contains(string(b), "teal") {
		t.Fatalf("the main checkout's styles.css changed: %q", b)
	}
	if got := strings.TrimSpace(gitIn(t, dir, "status", "--porcelain")); got != "" {
		t.Fatalf("the main checkout has changes: %q", got)
	}
	p.click("#scRefreshButton")
	p.waitFor("the task's change in Source Control", visible(`#scBody .sc-row[data-path="styles.css"]`), scBodyText)

	// Back to the main checkout, from the list: its own agent tab again.
	p.click(`#scWorktrees .wt-row.is-main`)
	p.waitFor("the main checkout open, in the first tab", `currentProject === "wt-shop" && currentAgentId === `+jsString(startAgent)+
		` && document.querySelector("#scWorktrees .wt-row.is-current")?.classList.contains("is-main")`, wtText)

	// Its branch menu shows the task's branch as another folder's.
	p.click("#branchSwitcher")
	p.waitFor("teal-heading in the menu as a worktree", `!!document.querySelector('#branchMenu .branch-menu-item.is-worktree[data-branch="teal-heading"] .branch-menu-tag')`+
		` && !!document.querySelector("#branchMenu .branch-menu-task")`)
	p.press("Escape")
	p.waitFor("the menu closed", `!document.querySelector("#branchMenu")`)

	// Removing it: the change makes it ask again, and it's saved first.
	p.click(`#scWorktrees .wt-row[data-path=` + jsString(tree) + `] [data-wt-action="remove"]`)
	p.waitFor("the confirm dialog", `document.querySelector("#confirmDialog").open &&
		document.querySelector("#confirmDialogTitle").textContent === "Remove the worktree for teal-heading?"`)
	p.click("#confirmDialogAccept")
	p.waitFor("the second ask, about the change", `document.querySelector("#confirmDialog").open &&
		document.querySelector("#confirmDialogTitle").textContent === "teal-heading has 1 changed file"`)
	p.click("#confirmDialogAccept")
	p.waitFor("the worktree gone", `document.querySelectorAll("#scWorktrees .wt-row").length === 1`+
		` && document.querySelector("#toastStack").textContent.includes("saved as snapshot")`+
		` && !projects.some((x) => x.name === `+jsString(task)+`)`, wtText)
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Fatalf("the task's folder is still there: %v", err)
	}
	if gitIn(t, dir, "rev-parse", "--verify", "-q", "refs/heads/teal-heading") == "" {
		t.Error("the branch went with the worktree")
	}
	saved := strings.Fields(gitIn(t, dir, "for-each-ref", "--format=%(objectname)", "refs/spinui/safety/"))
	if len(saved) == 0 || !strings.Contains(gitIn(t, dir, "show", saved[len(saved)-1]+":styles.css"), "teal") {
		t.Errorf("the change wasn't saved: snapshots %v", saved)
	}
}

// The worktree list loads after a project switch even when another read of
// Source Control overtakes the switch's own (a file changed, the pane opened):
// the read that lands reloads the list, not only redraws it.
func TestWorktreeListAfterAnOvertakenRead(t *testing.T) {
	e := start(t)
	repo := func(name string) string {
		dir := e.project(t, name, site(name))
		for _, args := range [][]string{
			{"init", "-q", "-b", "main"},
			{"config", "user.name", "Smoke Test"},
			{"config", "user.email", "smoke@example.invalid"},
			{"add", "-A"},
			{"commit", "-q", "-m", "First"},
		} {
			gitIn(t, dir, args...)
		}
		return dir
	}
	first := repo("wt-first")
	second := repo("wt-second")
	listed := func(name string) string {
		return `currentProject === ` + jsString(name) +
			` && document.querySelector("#scWorktrees .wt-row.is-main.is-current")?.dataset.path.endsWith(` + jsString("/"+name) + `)`
	}

	p := e.open(t, first)
	p.click("#sourceControlButton")
	p.waitFor("wt-first's worktree list", visible(`#scWorktrees .wt-row.is-main.is-current`)+" && "+listed("wt-first"), wtText)

	p.eval(`Start.openFolderPath(` + jsString(second) + `)`)
	p.waitFor("wt-second's worktree list", listed("wt-second"), wtText)

	// Back to wt-first, with a read that overtakes the switch's.
	p.eval(`selectProjectByName("wt-first").then(() => { void SourceControl.refresh(); })`)
	p.waitFor("wt-first's worktree list again", visible(`#scWorktrees .wt-row.is-main.is-current`)+" && "+listed("wt-first"), wtText)
}

// wtText is the worktree list's text, for a failure message.
const wtText = `(document.querySelector("#scWorktrees")?.innerText ?? "(no list)") + " | project " + currentProject`
