package idetest

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// traceChain lists the rows in the turn's fold, in order, one per line:
// "thought: Thought for 1s | <its text>", "tool: Read index.html",
// "command: Ran ls". The fold is opened to read them.
const traceChain = `(() => {
  const fold = [...document.querySelectorAll("#messages .trace-fold")].pop();
  if (!fold) return "no fold";
  return [...fold.querySelector(".trace-chain").children].map((row) => {
    if (row.matches(".trace-thought")) {
      return "thought: " + row.querySelector(".trace-label").textContent.trim() + " | " + row.querySelector(".trace-thought-text").textContent.trim();
    }
    if (row.matches(".trace-tool")) return "tool: " + row.querySelector(".trace-line").textContent.trim();
    if (row.matches(".command-card")) return "command: " + row.querySelector(".command-card-title").textContent.trim();
    if (row.matches(".trace-said")) return "said: " + row.textContent.trim();
    return "other: " + row.className;
  }).join("\n");
})()`

// foldLine is the fold's own row: "Worked for 2s · 3 thoughts, 2 tool
// calls", and whether it is open.
const foldLine = `(() => {
  const fold = [...document.querySelectorAll("#messages .trace-fold")].pop();
  if (!fold) return "no fold";
  return fold.querySelector(":scope > .trace-toggle").textContent.replace(/\s+/g, " ").trim() + (fold.classList.contains("open") ? " (open)" : "");
})()`

// A turn's thinking and tool calls are one chain of rows in the order they
// happened. A thought streams live under "Thinking" and then reads "Thought
// for 1s"; each thought keeps its own text (they used to be run together in
// one box at the top of the turn). Once the reply lands the chain folds into
// one "Worked for …" row, closed, and it is the same when the chat is
// reopened.
func TestTraceListsThoughtsAndToolsInOrderThenFolds(t *testing.T) {
	e := start(t)
	dir := e.project(t, "tracing", site("Tracing"))
	e.model.script("trace", script{
		steps: []step{
			{think: "First I'll read the page.", tool: "read_file", args: map[string]any{"path": "tracing/index.html"}},
			{think: "Now I'll list the folder.", tool: "run_command", args: map[string]any{"command": "ls"}},
		},
		think:    "Both done, so I can answer.",
		thinkFor: 2 * time.Second,
		reply:    "The page and the folder look fine.",
	})
	p := e.open(t, dir)
	p.eval(`els.autoApproveInput.checked = true; els.autoApproveInput.dispatchEvent(new Event("change")); true`)
	p.send("[smoke:trace] Look at the page")

	// While the model thinks: a live row, "Thinking", showing what it is thinking.
	p.waitFor("the live thought", `(() => {
  const row = [...document.querySelectorAll("#messages .trace-thought.is-live")].pop();
  return !!row && !!row.offsetParent && row.querySelector(".trace-label").textContent.trim() === "Thinking" &&
    row.querySelector(".trace-thought-text").textContent.includes("Both done, so I can answer.");
})()`, `[...document.querySelectorAll("#messages .trace-step")].map(r => r.className + ": " + r.textContent.trim()).join(" | ") || "no rows"`)

	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("The page and the folder look fine.")`)
	p.waitFor("the folded chain", `!!document.querySelector("#messages .trace-fold")`)

	check := func(when string) {
		t.Helper()
		line := p.text(foldLine)
		if !regexp.MustCompile(`^Worked for \d+s · 3 thoughts, 2 tool calls$`).MatchString(line) {
			t.Errorf("%s: the fold reads %q, want \"Worked for Ns · 3 thoughts, 2 tool calls\", closed", when, line)
		}
		if p.text(`String(!![...document.querySelectorAll("#messages .trace-fold .trace-chain")].pop().offsetParent)`) != "false" {
			t.Errorf("%s: the folded steps show before the fold is opened", when)
		}
		p.eval(`[...document.querySelectorAll("#messages .trace-fold")].pop().querySelector(":scope > .trace-toggle").click(); true`)
		chain := p.text(traceChain)
		want := []string{
			`thought: Thought for \d+s \| First I'll read the page\.`,
			`tool: Read index\.html`,
			`thought: Thought for \d+s \| Now I'll list the folder\.`,
			`command: Ran ls`,
			`thought: Thought for \d+s \| Both done, so I can answer\.`,
		}
		rows := strings.Split(chain, "\n")
		if len(rows) != len(want) {
			t.Fatalf("%s: the chain has %d rows, want %d:\n%s", when, len(rows), len(want), chain)
		}
		for i, w := range want {
			if !regexp.MustCompile("^" + w + "$").MatchString(rows[i]) {
				t.Errorf("%s: row %d is %q, want %s", when, i+1, rows[i], w)
			}
		}
		// The reply is the turn's own text, after the fold, not in it.
		if p.text(`String(!![...document.querySelectorAll("#messages .trace-fold")].pop().textContent.includes("The page and the folder look fine."))`) != "false" {
			t.Errorf("%s: the reply is inside the fold", when)
		}
	}
	check("live")

	reopenChat(p)
	p.waitFor("the reopened chat's reply", `document.querySelector("#messages").textContent.includes("The page and the folder look fine.")`)
	check("reopened")
}

// A failed test run is one closed row, "Tests failed in <project>" with how
// many failed, read from the runner's summary, and it opens to the output
// with the failing test in red. It stays out of the fold: it is what came of
// the turn. It used to be a red box with the whole output, always open.
func TestFailedTestsRowOpensToItsOutput(t *testing.T) {
	e := start(t)
	files := site("Tested")
	files["package.json"] = `{"name":"tested","version":"1.0.0","scripts":{"test":"node --test"}}`
	files["mail.test.js"] = `const test = require("node:test");
const assert = require("node:assert");
test("the routes are registered", () => {});
test("support mail comes from SUPPORT_EMAIL", () => { assert.equal("old@example.com", "SUPPORT_EMAIL"); });
`
	dir := e.project(t, "tested", files)
	e.model.script("tests", script{
		steps: []step{
			{tool: "write_file", args: map[string]any{"path": "tested/mailer.js", "content": "module.exports = {};\n"}},
			{tool: "run_command", args: map[string]any{"command": "ls"}},
		},
		reply: "One test still fails.",
	})
	p := e.open(t, dir)
	p.eval(`els.autoApproveInput.checked = true; els.autoApproveInput.dispatchEvent(new Event("change")); true`)
	p.send("[smoke:tests] Add the mailer")
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("One test still fails.")`)

	row := `[...document.querySelectorAll("#messages .test-failure-card")].pop()`
	check := func(when string) {
		t.Helper()
		p.waitFor("the failed tests' row", `!!`+row+` && !!`+row+`.offsetParent`)
		if got := p.text(row + `.querySelector(".trace-toggle").textContent.replace(/\s+/g, " ").trim()`); got != "Tests failed in tested 1 of 2 · npm test" {
			t.Errorf("%s: the row reads %q, want \"Tests failed in tested 1 of 2 · npm test\"", when, got)
		}
		if p.text(`String(!!`+row+`.closest(".trace-fold"))`) != "false" {
			t.Errorf("%s: the failed tests' row is inside the fold", when)
		}
		if p.text(`String(!!`+row+`.querySelector(".test-failure-output").offsetParent)`) != "false" {
			t.Errorf("%s: the test output shows before the row is opened", when)
		}
		p.eval(row + `.querySelector(".trace-toggle").click(); true`)
		out := `` + row + `.querySelector(".test-failure-output")`
		if p.text(`String(!!`+out+`.offsetParent && `+out+`.textContent.includes("the routes are registered"))`) != "true" {
			t.Errorf("%s: opening the row doesn't show the test output: %s", when, p.text(out+`.textContent`))
		}
		if got := p.text(`[...` + out + `.querySelectorAll(".trace-out-fail")].map(el => el.textContent).join(" | ")`); !strings.Contains(got, "support mail comes from SUPPORT_EMAIL") {
			t.Errorf("%s: the failing test isn't marked red; the red lines are %q", when, got)
		}
	}
	check("live")

	reopenChat(p)
	p.waitFor("the reopened chat's reply", `document.querySelector("#messages").textContent.includes("One test still fails.")`)
	check("reopened")
}

var quietRuns int

// While the reply hasn't come, the dots by the agent's name say it is at
// work, and the reply holds nothing: no "Thinking." line (the chain has its
// own Thinking row for a model that does think).
func TestWaitingForTheReplyShowsOnlyTheDots(t *testing.T) {
	quietRuns++
	name := fmt.Sprintf("quiet-%d", quietRuns)
	e := start(t)
	dir := e.project(t, name, site("Quiet"))
	reply := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(reply) }) }
	t.Cleanup(release)
	e.model.script("quiet", script{reply: "Hello there.", hold: reply})
	p := e.open(t, dir)
	p.send("hi [smoke:quiet]")

	const lastTurn = `[...document.querySelectorAll("#messages .chat-turn.assistant")].pop()`
	p.waitFor("the dots by SpinUI", `isRunning && (() => {
  const pill = `+lastTurn+`?.querySelector(".streaming-pill");
  return !!pill && getComputedStyle(pill).display !== "none" && !!pill.offsetParent;
})()`)
	shown := `(() => {
  const turn = ` + lastTurn + `;
  const body = [...turn.querySelectorAll(".turn-body")].map((b) => b.innerText).join(" ").replace(/\s+/g, " ").trim();
  return JSON.stringify({ body, placeholder: !!turn.querySelector(".agent-tool-state-row") });
})()`
	for _, after := range []time.Duration{0, time.Second} {
		time.Sleep(after)
		if got := p.text(shown); got != `{"body":"","placeholder":false}` {
			t.Fatalf("while the reply is held, the turn shows %s, want only the dots", got)
		}
	}

	release()
	p.waitFor("the reply", `!isRunning && `+lastTurn+`.querySelector(".turn-body").innerText.includes("Hello there.")`)
}
