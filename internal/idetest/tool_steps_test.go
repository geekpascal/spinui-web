package idetest

import (
	"context"
	"strconv"
	"testing"
	"time"

	"spinui/internal/steps"
	"spinui/internal/tools"
)

// standInTool answers take_design in the tool's place: the real one opens
// public websites, which a test can't reach.
type standInTool struct {
	run func(ctx context.Context) tools.Result
}

func (s standInTool) Definitions() []map[string]any         { return nil }
func (s standInTool) Handles(name string) bool              { return name == "take_design" }
func (s standInTool) NeedsApproval(string) bool             { return false }
func (s standInTool) ReadOnly(string) bool                  { return false }
func (s standInTool) Describe(name string) (string, string) { return "", name }
func (s standInTool) Call(string, string) tools.Result      { return s.run(context.Background()) }
func (s standInTool) CallContext(ctx context.Context, _, _ string) tools.Result {
	return s.run(ctx)
}

// toolRow is the tool's row in the chat, on one line: what it says, then
// each step under it that shows ("*" for the one going on).
const toolRow = `(() => {
  const row = [...document.querySelectorAll("#messages .trace-tool")].pop();
  if (!row) return "no row";
  const said = (el) => el.textContent.replace(/\s+/g, " ").trim();
  const steps = [...row.querySelectorAll(".trace-steps > li")].filter((li) => li.offsetParent).map((li) =>
    (li.classList.contains("is-going") ? "*" : "") + li.querySelector(".trace-step-text").textContent +
    (li.querySelector(".trace-step-count").textContent ? " (" + li.querySelector(".trace-step-count").textContent + ")" : ""));
  return [said(row.querySelector(".trace-line")).replace(/ (\d+m|(\d+m )?\d+s)$/, " TIME"), ...steps].join(" | ");
})()`

// toolRowSeconds is how long the row says the tool has been at it.
const toolRowSeconds = `(([...document.querySelectorAll("#messages .trace-tool .trace-meta")].pop()?.textContent || "").match(/^(\d+)s$/) || [])[1] || "none"`

// A tool that takes a minute or more shows each step as it happens, with how
// far it is and how long it has been at it, where it only had a spinner. A
// page opened halfway shows the same. Once it's done the steps fold into its
// row, and they're still there when the chat is reopened.
func TestLongToolShowsItsSteps(t *testing.T) {
	e := start(t)
	dir := e.project(t, "steps", site("Steps"))
	next := make(chan struct{})
	tools.SetExternalTools(standInTool{func(ctx context.Context) tools.Result {
		s := steps.Start(ctx, "Opening it at desktop size")
		s.Now("Scrolling through it at desktop size")
		<-next
		s.Done("Scrolled through it at desktop size", "167 files")
		s = steps.Start(ctx, "Scrolling through it at phone size")
		time.Sleep(1100 * time.Millisecond) // a count goes out once a second
		s.Count("201 files")
		<-next
		s.Done("Scrolled through it at phone size", "225 files")
		return tools.Result{Output: "Took it."}
	}})
	t.Cleanup(func() { tools.SetExternalTools(nil) })
	e.model.script("steps", script{
		steps: []step{{tool: "take_design", args: map[string]any{"url": "https://www.example.com/"}}},
		reply: "I have its design.",
	})
	p := e.open(t, dir)
	p.send("[smoke:steps] Take the design of example.com")

	is := func(want string) string { return toolRow + ` === ` + strconv.Quote(want) }
	p.waitFor("the step it's at", is("Taking the design of example.com TIME | *Scrolling through it at desktop size"), toolRow)
	next <- struct{}{}
	halfway := "Taking the design of example.com TIME | Scrolled through it at desktop size (167 files) | *Scrolling through it at phone size (201 files)"
	p.waitFor("the next step and its count", is(halfway), toolRow)
	p.waitFor("the time to go on", `Number(`+toolRowSeconds+`) >= 3`, toolRowSeconds)

	// Opened again while it's at it, with nothing new to hear since.
	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the same steps after a reload", `!window.smokeBeforeReload && `+is(halfway), toolRow)
	if got, _ := strconv.Atoi(p.text(toolRowSeconds)); got < 3 {
		t.Errorf("after a reload it says the tool has been at it for %s, which is less than before", p.text(toolRowSeconds))
	}

	next <- struct{}{}
	for _, when := range []string{"once it's done", "when the chat is reopened"} {
		if when == "when the chat is reopened" {
			p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
		}
		p.waitFor("the folded turn "+when, `!window.smokeBeforeReload && !!document.querySelector("#messages .trace-fold > .trace-toggle")`)
		p.eval(`document.querySelector("#messages .trace-fold > .trace-toggle").click(), true`)
		if got, want := p.text(toolRow), "Took the design of example.com TIME"; got != want {
			t.Errorf("%s the row reads %q, want %q", when, got, want)
		}
		p.click("#messages .trace-tool > .trace-toggle")
		if got, want := p.text(toolRow), "Took the design of example.com TIME | Scrolled through it at desktop size (167 files) | Scrolled through it at phone size (225 files)"; got != want {
			t.Errorf("%s its steps read %q, want %q", when, got, want)
		}
	}
}

// Stopping the agent stops the tool, and its row: nothing goes on spinning
// or counting, even when the tool takes longer to stop than the page waits.
func TestStoppedToolStopsCounting(t *testing.T) {
	e := start(t)
	dir := e.project(t, "stopped", site("Stopped"))
	t.Cleanup(func() { tools.SetExternalTools(nil) })
	for _, c := range []struct {
		name string
		slow bool
		row  string // how it reads once stopped
	}{
		{"quick", false, "Took the design of example.com couldn't read it: context canceled"},
		{"slow", true, "Taking the design of example.com stopped"},
	} {
		t.Run(c.name, func(t *testing.T) {
			release, ended := make(chan struct{}), make(chan struct{})
			tools.SetExternalTools(standInTool{func(ctx context.Context) tools.Result {
				defer close(ended)
				steps.Start(ctx, "Scrolling through it at desktop size")
				<-ctx.Done()
				if c.slow {
					<-release
				}
				return tools.Result{Error: "couldn't read it: context canceled"}
			}})
			e.model.script("stopped-"+c.name, script{
				steps: []step{{tool: "take_design", args: map[string]any{"url": "https://www.example.com/"}}},
				reply: "I have its design.",
			})
			p := e.open(t, dir)
			p.send("[smoke:stopped-" + c.name + "] Take the design of example.com")
			p.waitFor("the step it's at", toolRow+`.includes("*Scrolling through it at desktop size")`, toolRow)
			p.click("#sendButton.is-stop")
			p.waitFor("the run to stop", `!isRunning`)
			if got := p.text(toolRow); got != c.row {
				t.Errorf("the stopped row reads %q, want %q", got, c.row)
			}
			if got := p.text(`String(document.querySelectorAll("#messages .trace-tool :is(.codicon-modifier-spin, .text-shimmer), #messages .trace-tool.is-running").length)`); got != "0" {
				t.Errorf("%s parts of the tool's row still say it's running", got)
			}
			p.click("#messages .trace-tool > .trace-toggle")
			if got, want := p.text(toolRow), c.row+" | Scrolling through it at desktop size"; got != want {
				t.Errorf("opened, it reads %q, want %q", got, want)
			}
			close(release)
			<-ended
		})
	}
}
