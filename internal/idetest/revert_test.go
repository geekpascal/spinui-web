package idetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeScripts gives the fake model one script per name: "write-x" writes
// x.txt in project and replies "Made x."
func writeScripts(e *ide, project string, names ...string) {
	for _, n := range names {
		e.model.script("write-"+n, script{
			steps: []step{{tool: "write_file", args: map[string]any{"path": project + "/" + n + ".txt", "content": n + "\n"}}},
			reply: "Made " + n + ".",
		})
	}
}

// sendAndWait sends msg from an empty composer and waits for reply.
func sendAndWait(p *page, msg, reply string) {
	p.t.Helper()
	p.eval(`els.taskInput.value = "", true`)
	p.send(msg)
	p.waitFor("the reply "+reply, fmt.Sprintf(`!isRunning && document.querySelector("#messages").textContent.includes(%q)`, reply))
}

// pressRevert presses Edit and resend on the n-th message of the user's.
func pressRevert(p *page, n int) {
	p.t.Helper()
	p.eval(`document.querySelectorAll(".toast").forEach((t) => t.remove()), true`)
	p.eval(fmt.Sprintf(`[...document.querySelectorAll("#messages .chat-turn.user")][%d].querySelector(".revert-btn").click(), true`, n))
}

// revertTo goes back to the user's n-th message through the dialog and waits
// until the composer holds want.
func revertTo(p *page, n int, want string) {
	p.t.Helper()
	pressRevert(p, n)
	p.waitFor("the revert dialog", `document.querySelector("#revertDialog").open`)
	p.click(`#revertDialog button[value="confirm"]`)
	p.waitFor("the message back in the composer", fmt.Sprintf(`!document.querySelector("#revertDialog").open && els.taskInput.value === %q`, want),
		`"the composer holds " + JSON.stringify(els.taskInput.value)`)
}

// reloadChat reloads the page and waits until its chat, of the user's
// messages, has loaded and settled.
func reloadChat(p *page, messages int) {
	p.t.Helper()
	p.eval(`location.reload(), true`)
	p.waitFor("the chat to load again", fmt.Sprintf(`typeof els !== "undefined" && document.querySelectorAll("#messages .chat-turn.user").length === %d`, messages))
	p.quiet(500 * time.Millisecond)
	p.waitFor("the chat after start-up", fmt.Sprintf(`document.querySelectorAll("#messages .chat-turn.user").length === %d`, messages))
}

const chips = `JSON.stringify(attachedContext.map((c) => (c.type || "image") + ":" + (c.path || "")))`

const savedMessages = `(async () => {
  const res = await fetch("/api/agent?session=" + encodeURIComponent(currentSessionId) + "&agent=" + encodeURIComponent(currentAgentId));
  const d = await res.json();
  return JSON.stringify((d.messages || []).map((m) => m.role[0] + ":" + (m.brief ? m.brief.text : m.content)));
})()`

func savedChat(p *page) string {
	p.t.Helper()
	return p.text(savedMessages)
}

// Edit and resend puts the message back as it was written: its text and the
// chips it carried, not the attached file's contents the agent read. That
// holds for a message sent from this page and for one loaded from the saved
// chat, whose bubble shows the text and chips too. A message the user hasn't
// sent yet is about to be replaced, so the dialog says so. Only the agent's
// files go: a file of the user's own, made after that message, stays, and the
// agent's commits leave the project's branch.
func TestEditAndResendPutsBackWhatWasSent(t *testing.T) {
	e := start(t)
	dir := e.project(t, "resend", site("Resend"))
	writeScripts(e, "resend", "a", "b")
	p := e.open(t, dir)

	p.eval(`addToAgentFiles(currentProject, "index.html", false), true`)
	sendAndWait(p, "[smoke:write-a] make a", "Made a.")
	waitForFile(t, filepath.Join(dir, "a.txt"), "a\n")
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("my notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.eval(`attachedContext.push({ type: "selection", project: currentProject, path: "index.html", startLine: 1, endLine: 1, text: "<!doctype html>", language: "html", source: "file" }), renderImageChips(), true`)
	sendAndWait(p, "[smoke:write-b] make b", "Made b.")
	waitForFile(t, filepath.Join(dir, "b.txt"), "b\n")

	// From this page: the text and the selection come back.
	revertTo(p, 1, "[smoke:write-b] make b")
	if got := p.text(chips); got != `["selection:index.html"]` {
		t.Errorf("after going back to make b the composer's chips are %s, want the selection", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err == nil {
		t.Error("b.txt, the agent's file from make b, is still there")
	}

	// From the saved chat: the bubble is the message as written, with its chip.
	reloadChat(p, 1)
	const firstBubble = `(() => {
		const turn = document.querySelector("#messages .chat-turn.user");
		if (!turn) return "";
		return (turn.querySelector(".user-brief-text")?.textContent || "") + " | " + [...turn.querySelectorAll(".image-chip-name")].map((c) => c.textContent.trim()).join(",");
	})()`
	p.waitFor("the first message, as written, after a reload",
		`typeof els !== "undefined" && document.querySelectorAll("#messages .chat-turn.user").length === 1 && `+firstBubble+` === "[smoke:write-a] make a | index.html"`,
		firstBubble)

	// A draft in the composer: the dialog says it will be replaced.
	p.typeInto("#taskInput", "an unsent draft")
	pressRevert(p, 0)
	p.waitFor("the revert dialog", `document.querySelector("#revertDialog").open`)
	if got := p.text(`(() => { const n = document.querySelector("#revertDialog .revert-draft-note"); return n.offsetParent ? n.textContent : "hidden"; })()`); got != "The message you haven't sent yet will be replaced by this one." {
		t.Errorf("with a draft the dialog's note is %q", got)
	}
	p.click(`#revertDialog button[value="confirm"]`)
	p.waitFor("make a back in the composer", `els.taskInput.value === "[smoke:write-a] make a"`,
		`"the composer holds " + JSON.stringify(els.taskInput.value)`)
	if got := p.text(chips); got != `["file:index.html"]` {
		t.Errorf("after going back to make a the composer's chips are %s, want the attached file", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil {
		t.Error("a.txt, the agent's file from make a, is still there")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "notes.md")); err != nil || string(data) != "my notes\n" {
		t.Errorf("the user's own notes.md, made after make a, is %q (%v), want it kept", data, err)
	}
	if log := gitIn(t, dir, "log", "--oneline"); strings.Contains(log, "\n") {
		t.Errorf("the branch still has the agent's commits:\n%s", log)
	}

	// Without a draft the note stays out of the way.
	p.eval(`els.taskInput.value = "", attachedContext.length = 0, renderImageChips(), true`)
	sendAndWait(p, "[smoke:write-a] make a", "Made a.")
	pressRevert(p, 0)
	p.waitFor("the revert dialog", `document.querySelector("#revertDialog").open`)
	if got := p.text(`document.querySelector("#revertDialog .revert-draft-note").offsetParent ? "shown" : "hidden"`); got != "hidden" {
		t.Errorf("with no draft the dialog's draft note is %s", got)
	}
	p.click(`#revertDialog button[value="cancel"]`)
}

// Plan feedback shows in the chat as a message of the user's but isn't one of
// the chat's saved messages, so it doesn't shift the ones after it: going
// back to the next message cuts the chat there, not one later.
func TestEditAndResendAfterPlanFeedback(t *testing.T) {
	e := start(t)
	dir := e.project(t, "replan", site("Replan"))
	writeScripts(e, "replan", "a", "b")
	e.model.script("plan", script{
		steps: []step{{tool: "manage_plan", args: map[string]any{"action": "set", "content": "# Plan: Page\n\n## Steps\n- [ ] Write it\n"}}},
		reply: "Planned.",
	})
	p := e.open(t, dir)
	sendAndWait(p, "[smoke:write-a] make a", "Made a.")
	p.eval(`els.taskInput.value = "", true`)
	p.send("[smoke:plan] plan a page")
	p.waitFor("the plan's gate card", visible("#activePlanContainer .plan-ready-notice"))
	p.send("make it blue")
	p.waitFor("the plan's reply", `!isRunning && document.querySelector("#messages").textContent.includes("Planned.")`)
	sendAndWait(p, "[smoke:write-b] make b", "Made b.")
	waitForFile(t, filepath.Join(dir, "b.txt"), "b\n")

	// make b is the user's fourth message on screen, after the feedback.
	revertTo(p, 3, "[smoke:write-b] make b")
	if got, want := savedChat(p), `["u:[smoke:write-a] make a","a:Made a.","u:[smoke:plan] plan a page","a:Planned."]`; got != want {
		t.Errorf("the saved chat after going back to make b is %s, want %s", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err == nil {
		t.Error("b.txt is still there")
	}
	waitForFile(t, filepath.Join(dir, "a.txt"), "a\n")
}

// While the agent works, Edit and resend says to stop it first instead of
// opening the dialog the server would then refuse; once the run ends, it
// works again.
func TestEditAndResendWaitsForTheAgent(t *testing.T) {
	e := start(t)
	dir := e.project(t, "rewait", site("Rewait"))
	writeScripts(e, "rewait", "a")
	hold := make(chan struct{})
	released := false
	release := func() {
		if !released {
			released = true
			close(hold)
		}
	}
	t.Cleanup(release)
	e.model.script("slow", script{reply: "Slow done.", hold: hold})
	p := e.open(t, dir)
	sendAndWait(p, "[smoke:write-a] make a", "Made a.")
	p.eval(`els.taskInput.value = "", true`)
	p.send("[smoke:slow] think slowly")
	p.waitFor("the run", `isRunning`)

	if got := p.text(`JSON.stringify([...document.querySelectorAll("#messages .revert-btn")].map((b) => b.getAttribute("aria-disabled") + " " + b.title))`); got != `["true Stop the agent to go back to this message","true Stop the agent to go back to this message"]` {
		t.Errorf("while the agent works the revert buttons are %s", got)
	}
	pressRevert(p, 0)
	p.waitFor("the toast", `[...document.querySelectorAll(".toast")].some((t) => t.textContent.includes("Stop the agent first, then go back to this message."))`)
	if p.text(`String(document.querySelector("#revertDialog").open)`) != "false" {
		t.Error("the revert dialog opened while the agent works")
	}

	release()
	p.waitFor("the slow reply", `!isRunning && document.querySelector("#messages").textContent.includes("Slow done.")`)
	if got := p.text(`JSON.stringify([...document.querySelectorAll("#messages .revert-btn")].map((b) => b.getAttribute("aria-disabled")))`); got != `["false","false"]` {
		t.Errorf("after the run the revert buttons are %s", got)
	}
	revertTo(p, 1, "[smoke:slow] think slowly")
}

// A window whose chat another window changed is told so when it tries to go
// back, and shows the chat as it is now, with nothing cut. Here the other
// window went back to make b and sent make c instead: the chat has as many
// messages as before, but not the same ones.
func TestEditAndResendInAChatAnotherWindowChanged(t *testing.T) {
	e := start(t)
	dir := e.project(t, "restale", site("Restale"))
	writeScripts(e, "restale", "a", "b", "c")
	p := e.open(t, dir)
	sendAndWait(p, "[smoke:write-a] make a", "Made a.")
	sendAndWait(p, "[smoke:write-b] make b", "Made b.")

	if got := p.text(`(async () => {
		const q = "?session=" + encodeURIComponent(currentSessionId) + "&agent=" + encodeURIComponent(currentAgentId);
		const back = await fetch("/api/agent/revert" + q, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ turnIndex: 2, shown: 4, text: "[smoke:write-b] make b" }) });
		const task = "[smoke:write-c] make c";
		const run = await fetch("/api/chat", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ task, sessionId: currentSessionId, agentId: currentAgentId, activeProject: currentProject, config: currentConfig, brief: { text: task } }) });
		await run.text();
		return back.status + " " + run.status;
	})()`); got != "200 200" {
		t.Fatalf("the other window's revert and send: %s", got)
	}
	waitForFile(t, filepath.Join(dir, "c.txt"), "c\n")

	pressRevert(p, 1)
	p.waitFor("the revert dialog", `document.querySelector("#revertDialog").open`)
	p.click(`#revertDialog button[value="confirm"]`)
	p.waitFor("the toast", `[...document.querySelectorAll(".toast")].some((t) => t.textContent.includes("This chat changed in another window, so it has been reloaded. Try again."))`)
	p.waitFor("the chat as it is now", `[...document.querySelectorAll("#messages .chat-turn.user .user-brief-text")].map((t) => t.textContent).join("|") === "[smoke:write-a] make a|[smoke:write-c] make c"`)
	if got := savedChat(p); got != `["u:[smoke:write-a] make a","a:Made a.","u:[smoke:write-c] make c","a:Made c."]` {
		t.Errorf("the saved chat is %s", got)
	}
	if got := p.text(`els.taskInput.value`); got != "" {
		t.Errorf("the composer holds %q after a refused revert", got)
	}
	waitForFile(t, filepath.Join(dir, "c.txt"), "c\n")

	// Shown as it is now, make c can be gone back to.
	revertTo(p, 1, "[smoke:write-c] make c")
	if _, err := os.Stat(filepath.Join(dir, "c.txt")); err == nil {
		t.Error("c.txt is still there")
	}
}

// A picture attached to a message comes back with it while the page that
// sent it is open. The saved chat doesn't keep pictures, so after a reload
// going back says to attach it again.
func TestEditAndResendWithAPicture(t *testing.T) {
	e := start(t)
	dir := e.project(t, "repic", site("Repic"))
	writeScripts(e, "repic", "a")
	p := e.open(t, dir)
	const dot = `{ type: "image", name: "dot.png", mimeType: "image/png", dataUrl: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==" }`
	// A model that can see, as the pick test has it.
	p.eval(`currentConfig.model = "smoke-vision", attachedContext.push(` + dot + `), renderImageChips(), true`)
	sendAndWait(p, "[smoke:write-a] make a", "Made a.")
	revertTo(p, 0, "[smoke:write-a] make a")
	if got := p.text(chips); got != `["image:"]` {
		t.Errorf("after going back from the page that sent it the chips are %s, want the picture", got)
	}

	sendAndWait(p, "[smoke:write-a] make a", "Made a.")
	if imgs := e.model.lastImages("write-a"); len(imgs) != 1 {
		t.Errorf("the resent message reached the model with %d pictures, want its one", len(imgs))
	}
	reloadChat(p, 1)
	revertTo(p, 0, "[smoke:write-a] make a")
	p.waitFor("the toast", `[...document.querySelectorAll(".toast")].some((t) => t.textContent.includes("Reverted. Attach the picture again: pictures aren't kept with the chat."))`)
}
