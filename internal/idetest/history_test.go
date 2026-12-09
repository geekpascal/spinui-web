package idetest

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// An open Git History (js/history.js) shows a commit the agent made with git
// itself, as soon as the command has run: SpinUI makes no commit of its own
// in a repository the user brought, so no commit event says so. It used to
// show the old head, and "Uncommitted edits", until its Refresh button was
// clicked. A read that finds nothing new leaves the list as it was, with a
// message the user opened still open.
func TestHistoryShowsTheAgentsOwnCommit(t *testing.T) {
	e := start(t)
	versionedRuns++
	dir := e.project(t, fmt.Sprintf("history-%d", versionedRuns), site("History"))
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "Smoke Test")
	gitIn(t, dir, "config", "user.email", "smoke@example.invalid")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "First")
	css := filepath.Join(dir, "styles.css")
	if err := os.WriteFile(css, []byte("body { font-family: system-ui, sans-serif; margin: 40px; }\nh1 { color: teal; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// The run lasts until the test has seen the history move.
	reply := make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(reply) }) }
	t.Cleanup(finish)
	e.model.script("history-commit", script{
		steps: []step{{tool: "run_command", args: map[string]any{"command": `git commit -qam "Made by the agent"`}}},
		reply: "Committed the teal heading.",
		hold:  reply,
	})
	p := e.open(t, dir)

	const items = `#historyBody .history-item`
	const head = items + `.is-head .history-message`
	listed := `[...document.querySelectorAll("#historyBody .history-message")].map(el => el.textContent).join(" | ") +
		(document.querySelector("#historyBody .history-dirty") ? " (uncommitted edits)" : "")`
	p.click("#historyButton")
	p.waitFor("the history with First and the edit", `document.querySelectorAll(`+jsString(items)+`).length === 1 &&
		document.querySelector(`+jsString(head)+`)?.textContent === "First" &&
		!!document.querySelector("#historyBody .history-dirty")`, listed)

	p.send("[smoke:history-commit] Commit the change")
	p.waitFor("the command's Run button", visible(runButton))
	p.click(runButton)
	p.waitFor("the agent's commit in the history", `document.querySelectorAll(`+jsString(items)+`).length === 2 &&
		document.querySelector(`+jsString(head)+`)?.textContent === "Made by the agent" &&
		!document.querySelector("#historyBody .history-dirty")`, listed)
	if got := gitIn(t, dir, "log", "-1", "--format=%s"); got != "Made by the agent" {
		t.Fatalf("the last commit is %q, want the agent's", got)
	}
	if p.text(`String(isRunning)`) != "true" {
		t.Fatal("the run ended before the history was checked: the history may have moved with the run's end, not the command")
	}

	// The run's end reads the history again and finds nothing new.
	p.click(head)
	p.waitFor("the message to open", `document.querySelector(`+jsString(head)+`).classList.contains("is-expanded")`)
	finish()
	p.waitFor("the reply", `!isRunning && document.querySelector("#messages").textContent.includes("Committed the teal heading.")`)
	p.quiet(500 * time.Millisecond)
	if p.text(`String(document.querySelector(`+jsString(head)+`).classList.contains("is-expanded"))`) != "true" {
		t.Errorf("the run's end drew the history again and closed the opened message: %s", p.text(listed))
	}
}
