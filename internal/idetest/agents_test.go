package idetest

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	// The task's run lasts until the test has seen it working from the main
	// tab; a fixed pause could end first on a slow machine (macOS CI).
	taskReply := make(chan struct{})
	var replyOnce sync.Once
	finishTask := func() { replyOnce.Do(func() { close(taskReply) }) }
	t.Cleanup(finishTask)
	e.model.script("duo-task", script{
		steps: []step{{tool: "write_file", args: map[string]any{"path": task + "/task.txt", "content": "from the task\n"}}},
		reply: "The task is done.",
		hold:  taskReply,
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
	finishTask()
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

// cutChatStream makes the page's next /api/chat stream one the test can cut,
// as Chrome does to open requests when the network changes (even to
// localhost): window.cutChatStream() fails the page's read with "network
// error" and lets go of the connection. The run goes on in SpinUI.
const cutChatStream = `(() => {
  const realFetch = window.fetch;
  window.fetch = async (...args) => {
    const res = await realFetch(...args);
    const url = String(args[0]?.url || args[0]);
    if (!url.includes("/api/chat") || !res.ok || !res.body) return res;
    window.fetch = realFetch;
    const reader = res.body.getReader();
    const body = new ReadableStream({
      start(controller) {
        window.cutChatStream = () => {
          controller.error(new TypeError("network error"));
          reader.cancel().catch(() => {});
        };
      },
      async pull(controller) {
        const { done, value } = await reader.read();
        if (done) controller.close();
        else controller.enqueue(value);
      },
    });
    return new Response(body, { status: res.status, headers: res.headers });
  };
  return true;
})()`

const somethingWentWrong = `"errors: " + [...document.querySelectorAll("#messages .error-card, #messages .activity-item.error, #messages .run-refused-card")].map((el) => el.textContent.trim()).join(" | ")`

// A failed run shows one error box, with the provider's own words under Show
// details. After a reload it is still one box, without the stand-in reply the
// server saves for the model ("(Agent run was interrupted or failed)").
func TestAFailedRunShowsOneErrorBox(t *testing.T) {
	e := start(t)
	dir := e.project(t, "fails", site("Fails"))
	e.model.script("fails", script{fail: http.StatusNotFound})
	p := e.open(t, dir)
	p.send("[smoke:fails] Make a page")

	const boxes = `String(document.querySelectorAll("#messages .error-card").length)`
	p.waitFor("the error box", `!isRunning && !!document.querySelector("#messages .error-card")`, somethingWentWrong)
	p.quiet(time.Second)
	if n := p.text(boxes); n != "1" {
		t.Fatalf("the failed run shows %s error boxes; want 1 (%s)", n, p.text(somethingWentWrong))
	}
	if got := p.text(`document.querySelector("#messages .error-details")?.textContent || ""`); !strings.Contains(got, "does not exist") {
		t.Errorf("Show details holds %q; want the provider's message", got)
	}
	p.click("#messages .error-details-toggle")
	p.waitFor("the details open", `document.querySelector("#messages .error-details").classList.contains("open")`+
		` && document.querySelector("#messages .error-details-toggle").textContent === "Hide details"`)

	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the failed turn after a reload", `!window.smokeBeforeReload && document.readyState === "complete"`+
		` && !!document.querySelector("#messages .error-card .error-details")`, somethingWentWrong)
	if n := p.text(boxes); n != "1" {
		t.Errorf("after a reload the failed run shows %s error boxes; want 1 (%s)", n, p.text(somethingWentWrong))
	}
	if chat := p.text(`document.querySelector("#messages").textContent`); strings.Contains(chat, "interrupted or failed") {
		t.Error("after a reload the failed turn repeats the server's stand-in reply under its error box")
	}
}

// When the page loses an agent's stream mid-run, it finds the run again and
// shows it from the start, still waiting for its Run click, instead of
// "Something went wrong — network error" with the run going on unseen.
func TestDroppedStreamFollowsTheRunAgain(t *testing.T) {
	e := start(t)
	dir := e.project(t, "dropped", site("Dropped"))
	e.model.script("dropped", script{
		steps: []step{{tool: "run_command", args: map[string]any{"command": "touch after-the-drop.txt"}}},
		reply: "Made it after the drop.",
	})
	p := e.open(t, dir)
	p.eval(cutChatStream)
	p.send("[smoke:dropped] Make a file")
	p.waitFor("the command's Run button", visible(runButton))

	p.eval(`window.cutChatStream(); true`)
	p.waitFor("the page to follow the run again", `followedRun && isRunning && !!document.querySelector(`+jsString(runButton)+`)`,
		followState, somethingWentWrong)
	if errs := p.text(somethingWentWrong); errs != "errors: " {
		t.Errorf("the dropped stream showed an error: %s", errs)
	}
	p.click(runButton)
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("Made it after the drop.")`, followState)
	waitForFile(t, filepath.Join(dir, "after-the-drop.txt"), "")
	if got := p.text(`String((document.querySelector("#messages").textContent.match(/Made it after the drop\./g) || []).length)`); got != "1" {
		t.Errorf("the reply shows %s times, want once", got)
	}
}

// A message sent while the tab's own agent is still at work, which the page
// had lost track of, isn't refused with "already working": the page shows
// the run, and the message waits in the queue and goes once the run is done.
func TestMessageToABusyAgentWaitsForIt(t *testing.T) {
	e := start(t)
	dir := e.project(t, "busy", site("Busy"))
	e.model.script("busy-first", script{
		steps: []step{{tool: "run_command", args: map[string]any{"command": "touch first.txt"}}},
		reply: "First is done.",
	})
	e.model.script("busy-next", script{reply: "Next is done."})
	p := e.open(t, dir)
	p.send("[smoke:busy-first] Make a file")
	p.waitFor("the command's Run button", visible(runButton))

	// The page loses the run, as when its stream dropped before this fix.
	p.eval(`detachFromRun(); true`)
	p.send("[smoke:busy-next] Then this")
	p.waitFor("the page to follow the run, with the message queued",
		`followedRun && isRunning && messageQueue.length === 1 && !!document.querySelector(`+jsString(runButton)+`)`,
		followState, somethingWentWrong)
	if txt := p.text(`document.querySelector("#messages").textContent`); strings.Contains(txt, "already working") {
		t.Errorf("the page still says the agent is already working: %s", p.text(somethingWentWrong))
	}
	p.click(runButton)
	p.waitFor("the first reply, then the queued message's", `document.querySelector("#messages").textContent.includes("First is done.") &&
  document.querySelector("#messages").textContent.includes("Next is done.") && messageQueue.length === 0`, followState)
}
