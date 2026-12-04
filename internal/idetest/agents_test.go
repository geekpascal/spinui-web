package idetest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// tabSel picks an agent tab's button.
func tabSel(agentID string) string {
	return fmt.Sprintf(`.session-tab[data-agent-id=%q] .session-tab-main`, agentID)
}

// tabRun is true when an agent tab's badge shows state: running, waiting,
// done, failed, or "" for none.
func tabRun(agentID, state string) string {
	return fmt.Sprintf(`(document.querySelector('.session-tab[data-agent-id=%q]')?.dataset.run ?? "-") === %q`, agentID, state)
}

const tabRuns = `"the tabs: " + [...document.querySelectorAll(".session-tab[data-agent-id]")]
  .map((t) => t.textContent.trim() + "=" + (t.dataset.run || "none")).join(", ")`

const runButton = "#messages .command-card.state-pending .cmd-inline.run"

// followState says which tab is open, which run the page follows, and what
// the server says of the open tab's run.
const followState = `fetch("/api/agent/runs?session=" + encodeURIComponent(currentSessionId)).then((r) => r.json()).then((d) =>
  "the open tab is " + currentAgentId + ", following " + (followedRun?.agentId || "nothing") + (isRunning ? ", running" : "") +
  "; the server's runs: " + d.runs.map((r) => r.agentId + "=" + r.state).join(", "))`

// Agents side by side: the main checkout's agent waits for a yes while a
// task's agent works in its own folder. Each tab's badge says how its run
// is doing; leaving a tab, or reloading, doesn't stop its run, and coming
// back shows it from the start, still waiting. A second agent in a folder
// that's taken is refused, with a task suggested. Only Stop ends a run.
func TestAgentsSideBySide(t *testing.T) {
	e := start(t)
	dir := e.project(t, "duo", site("Duo"))
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.name", "Smoke Test"},
		{"config", "user.email", "smoke@example.invalid"},
		{"add", "-A"},
		{"commit", "-q", "-m", "First"},
	} {
		gitIn(t, dir, args...)
	}
	const task = "duo-second-look"
	command := func(file string) []step {
		return []step{{tool: "run_command", args: map[string]any{"command": "touch " + file}}}
	}
	e.model.script("duo-main", script{steps: command("from-main.txt"), reply: "Main is done."})
	e.model.script("duo-task", script{
		steps: []step{{tool: "write_file", args: map[string]any{"path": task + "/task.txt", "content": "from the task\n"}}},
		reply: "The task is done.",
		pause: 3 * time.Second,
	})
	e.model.script("duo-busy", script{reply: "This shouldn't run."})
	e.model.script("duo-again", script{steps: command("again.txt"), reply: "Again, done."})
	e.model.script("duo-stop", script{steps: command("never.txt"), reply: "This shouldn't be said."})
	p := e.open(t, dir)

	// The main checkout's agent asks before it runs a command.
	p.send("Make a file [smoke:duo-main]")
	p.waitFor("the command's Run button", visible(runButton))
	main := p.text(`currentAgentId`)

	// A task started meanwhile opens in a tab of its own; the main tab's
	// run goes on, waiting, and its badge says so.
	p.click("#sourceControlButton")
	p.waitFor("the New task link", visible(`#scWorktrees .wt-hint [data-wt-action="new"]`))
	p.click(`#scWorktrees .wt-hint [data-wt-action="new"]`)
	p.waitFor("the New task dialog", `document.querySelector("#wtCreateDialog").open`)
	p.typeInto("#wtCreateName", "Second look")
	p.waitFor("the dialog ready", `!document.querySelector("#wtCreateSubmit").disabled`)
	p.click("#wtCreateSubmit")
	p.waitFor("the task in its own tab", `currentProject === `+jsString(task)+` && currentAgentId !== `+jsString(main)+` && !followedRun`)
	p.waitFor("the main tab needing you", tabRun(main, "waiting"), tabRuns)
	p.waitFor("the task's folder in Source Control", `document.querySelector("#scWorktrees .wt-row.is-current .wt-row-name")?.textContent === "second-look"`)
	tree := p.text(`document.querySelector("#scWorktrees .wt-row.is-current").dataset.path`)

	// The task's agent works at the same time, in its own folder.
	p.send("Write task.txt [smoke:duo-task]")
	taskAgent := p.text(`currentAgentId`)
	p.waitFor("the task's agent at work", `isRunning && `+tabRun(taskAgent, "running"), tabRuns)

	// Back to the main tab while it works: the main run, from its start,
	// still waiting for the yes; the task's tab says it's working, then done.
	p.click(tabSel(main))
	p.waitFor("the main run, picked up", `currentAgentId === `+jsString(main)+` && followedRun?.agentId === `+jsString(main)+
		` && isRunning && `+visible(runButton)+
		` && document.querySelector("#messages").textContent.includes("Make a file")`, followState)
	p.waitFor("the task's tab working", tabRun(taskAgent, "running"), tabRuns)
	p.waitFor("the task's tab done", tabRun(taskAgent, "done"), tabRuns)
	waitForFile(t, filepath.Join(tree, "task.txt"), "from the task")
	if _, err := os.Stat(filepath.Join(dir, "task.txt")); err == nil {
		t.Error("the task's file is in the main checkout")
	}

	// A second agent in the main checkout's folder is refused, and pointed
	// at a task.
	p.click(".session-tab-new")
	p.waitFor("a new tab", `currentAgentId !== `+jsString(main)+` && currentAgentId !== `+jsString(taskAgent)+` && currentProject === "duo"`)
	// The project list reloads when a run ends; here it answers late, as on
	// a slow machine, so the tab switch below comes before it lands.
	p.eval(`(() => {
		window.smokeRealFetch = window.fetch;
		window.fetch = async (url, opts) => {
			const res = await window.smokeRealFetch(url, opts);
			if (String(url).startsWith("/api/projects")) await new Promise((r) => setTimeout(r, 1500));
			return res;
		};
		return true;
	})()`)
	p.send("Hello [smoke:duo-busy]")
	p.waitFor("the refusal, with a task to start", visible("#messages .run-refused-card .run-refused-task")+
		` && document.querySelector("#messages .run-refused-card").textContent.replace(/\s+/g, " ").includes("duo is busy Another agent is working in it.")`+
		` && !isRunning && !document.querySelector("#messages .run-refused-card").closest(".chat-turn").classList.contains("is-streaming")`)
	p.waitFor("the main tab still needing you", tabRun(main, "waiting"), tabRuns)

	// Opening the task's tab clears its done badge.
	p.click(tabSel(taskAgent))
	p.waitFor("the task's chat", `currentAgentId === `+jsString(taskAgent)+` && document.querySelector("#messages").textContent.includes("The task is done.")`,
		followState, tabRuns)
	// The late reload of the project list, from the refused run's end,
	// lands now: it mustn't take the page back to duo and its newest tab.
	time.Sleep(2 * time.Second)
	if got := p.text(`currentAgentId + " in " + currentProject`); got != taskAgent+" in "+task {
		t.Fatalf("a project list reload from before the switch took the page to %s; want the task's tab in %s", got, task)
	}
	p.eval(`window.fetch = window.smokeRealFetch; true`)
	p.click(tabSel(main))
	p.waitFor("the task's tab, seen", tabRun(taskAgent, ""), tabRuns)

	// The yes, after all that: the main run finishes.
	p.waitFor("the main run's Run button", `followedRun?.agentId === `+jsString(main)+` && `+visible(runButton), followState, tabRuns)
	p.click(runButton)
	p.waitFor("the main run's reply", `!isRunning && document.querySelector("#messages").textContent.includes("Main is done.")`)
	waitForFile(t, filepath.Join(dir, "from-main.txt"), "")
	p.waitFor("no badge on the main tab", tabRun(main, ""), tabRuns)

	// A reload leaves a run going; the page picks it up where it is.
	p.send("Once more [smoke:duo-again]")
	p.waitFor("the second command's Run button", visible(runButton))
	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the IDE to start again", `!window.smokeBeforeReload && document.readyState === "complete" &&
		typeof followedRun !== "undefined" && !!document.querySelector("#explorerTree [data-path='index.html']")`)
	p.waitFor("the run, picked up after the reload", `currentAgentId === `+jsString(main)+` && followedRun?.agentId === `+jsString(main)+
		` && isRunning && `+visible(runButton)+` && document.querySelector("#messages").textContent.includes("Once more")`, followState)
	p.click(runButton)
	p.waitFor("the reply after the reload", `!isRunning && document.querySelector("#messages").textContent.includes("Again, done.")`)
	waitForFile(t, filepath.Join(dir, "again.txt"), "")

	// Stop ends a run.
	p.send("Stop me [smoke:duo-stop]")
	p.waitFor("the third command's Run button", visible(runButton))
	p.click("#sendButton")
	p.waitFor("the run stopped", `!isRunning && !!document.querySelector("#messages .agent-stopped-banner")`+
		` && !document.querySelector("#messages .error-card")`, followState)
	state := p.text(`fetch("/api/agent/runs?session=" + encodeURIComponent(currentSessionId)).then((r) => r.json())
		.then((d) => d.runs.find((r) => r.agentId === currentAgentId)?.state || "none")`)
	if state != "stopped" {
		t.Errorf("after Stop the run is %q", state)
	}
	if _, err := os.Stat(filepath.Join(dir, "never.txt")); err == nil {
		t.Error("the stopped run's command ran")
	}
}
