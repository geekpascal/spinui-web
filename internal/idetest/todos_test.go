package idetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The agent ticks finished steps with manage_plan's check, the card in the
// agent pane follows, and once the run ends with every step done the card
// leaves the pane (as Claude Code clears its todo list) and a line in the
// chat says the plan was built. Opening the chat again shows the same.
func TestBuiltPlanLeavesThePane(t *testing.T) {
	e := start(t)
	plan := strings.Join([]string{
		"# Greeting files",
		"",
		"## Steps",
		"- [ ] Write hello.txt",
		"- [ ] Write bye.txt",
		"",
	}, "\n")
	files := site("Todos")
	files[".spinui/plan.md"] = plan
	dir := e.project(t, "todos", files)
	e.model.script("todos", script{
		steps: []step{
			{text: "Checking the plan.", tool: "manage_plan", args: map[string]any{"action": "view"}},
			{tool: "write_file", args: map[string]any{"path": "todos/hello.txt", "content": "hello\n"}},
			{tool: "manage_plan", args: map[string]any{"action": "check", "steps": []any{"Write hello.txt"}}},
			{tool: "write_file", args: map[string]any{"path": "todos/bye.txt", "content": "bye\n"}},
			{tool: "manage_plan", args: map[string]any{"action": "check", "steps": []any{"write bye.txt"}}},
		},
		reply: "Both greeting files are written.",
		pause: 1500 * time.Millisecond, // time to see the ticked card before the run ends
	})
	p := e.open(t, dir)
	p.send("[smoke:todos] Build the plan")

	card := `#activePlanContainer .active-plan-card`
	p.waitFor("the card with both steps ticked while the run finishes", visible(card)+` &&
		document.querySelector("`+card+` .plan-progress-detail").textContent.includes("All 2 steps are done.")`)
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("Both greeting files are written.")`)
	p.waitFor("the card to leave the pane", `document.querySelector("#activePlanContainer").classList.contains("hidden") &&
		!document.querySelector("`+card+`")`)
	record := `#messages .plan-built-record`
	p.waitFor("the built line in the chat", visible(record)+` &&
		document.querySelector("`+record+`").textContent.includes("Plan built: Greeting files. All 2 steps are done.")`)

	data, _ := os.ReadFile(filepath.Join(dir, ".spinui", "plan.md"))
	if !strings.Contains(string(data), "- [x] Write hello.txt") || !strings.Contains(string(data), "- [x] Write bye.txt") {
		t.Fatalf("plan.md after the run:\n%s", data)
	}

	// Opened again, the chat has the line and the pane has no card.
	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the IDE to start again", `!window.smokeBeforeReload && document.readyState === "complete"`)
	p.waitFor("the reopened chat's built line", visible(record))
	if got := p.text(`document.querySelector("#activePlanContainer").classList.contains("hidden") ? "" : document.querySelector("#activePlanContainer").textContent.trim()`); got != "" {
		t.Fatalf("after a reload the pane shows: %s", got)
	}
}

// A long plan title wraps with the rest of the "Plan built" sentence, as a
// link in the text: not a box of its own with the "." on a line after it.
func TestBuiltPlanLineWrapsAsText(t *testing.T) {
	e := start(t)
	title := "Tally: a one-page product landing site with sign-up, pricing, testimonials and a theme switch (Grammarly style)"
	files := site("Longtitle")
	files[".spinui/plan.md"] = "# " + title + "\n\n## Steps\n- [ ] Write hello.txt\n"
	dir := e.project(t, "longtitle", files)
	e.model.script("longtitle", script{
		steps: []step{
			{tool: "manage_plan", args: map[string]any{"action": "view"}},
			{tool: "write_file", args: map[string]any{"path": "longtitle/hello.txt", "content": "hello\n"}},
			{tool: "manage_plan", args: map[string]any{"action": "check", "steps": []any{"Write hello.txt"}}},
		},
		reply: "Done.",
	})
	p := e.open(t, dir)
	p.send("[smoke:longtitle] Build the plan")
	record := `#messages .plan-built-record`
	p.waitFor("the built line", visible(record))
	got := p.text(`(() => {
		const link = document.querySelector("` + record + ` .plan-built-open");
		const lines = link.getClientRects();
		if (lines.length < 2) return "the title is one box of " + lines.length + " line, not wrapped text";
		const dot = document.createRange();
		dot.setStart(link.nextSibling, 0);
		dot.setEnd(link.nextSibling, 1);
		const at = dot.getBoundingClientRect(), last = lines[lines.length - 1];
		if (Math.abs(at.top - last.top) > 3 || at.left < last.right - 1) return "the \".\" isn't right after the title";
		return "ok";
	})()`)
	if got != "ok" {
		t.Error(got)
	}
}
