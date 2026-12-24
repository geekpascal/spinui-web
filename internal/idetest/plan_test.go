package idetest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The Plan tab shows the plan's own page: the agent proposes a plan, the
// tab opens on its page, with the design, a drawn diagram and the phases.
// An edit saved on the page is what the chat's gate card holds, and
// Approve & build on the page answers the agent with the edited plan.
func TestPlanPageInTheIDE(t *testing.T) {
	e := start(t)
	dir := e.project(t, "planner", site("Planner"))
	plan := strings.Join([]string{
		"# Plan: Planner landing page",
		"",
		"## Overview",
		"A one-page site that says what Planner does.",
		"",
		"## Design direction",
		"Calm and bright.",
		"- Ink `#111827`",
		"- Sky `#38bdf8`",
		"",
		"Type: Inter",
		"",
		"## Flow",
		"```mermaid",
		"flowchart LR",
		"  A[Visit] --> B[Read the hero] --> C[Sign up]",
		"```",
		"",
		"## Steps",
		"### Phase 1: Build",
		"- [ ] Write the hero",
		"- [ ] Style it",
		"",
	}, "\n")
	e.model.script("plan-page", script{
		steps: []step{{tool: "manage_plan", args: map[string]any{"action": "set", "content": plan}}},
		reply: "Building the approved plan.",
	})

	p := e.open(t, dir)
	p.send("[smoke:plan-page] Plan a landing page")
	p.waitFor("the plan's gate card", visible("#activePlanContainer .plan-ready-notice"))
	// The card reads like VS Code's chat confirmation: a question, the plan's
	// title as the link to it with its size, then Approve & build in blue and
	// Request changes outlined at full text colour, not greyed out. The card
	// has no box of its own.
	if got := p.text(`(() => {
		const card = document.querySelector("#activePlanContainer .plan-ready-notice");
		const style = (sel) => getComputedStyle(card.querySelector(sel));
		return [
			card.querySelector(".plan-ready-title").textContent.trim(),
			card.querySelector(".plan-ready-detail").textContent.trim(),
			[...card.querySelectorAll(".plan-ready-actions button")].map((b) => b.textContent.trim()).join(", "),
			style(".plan-ready-approve").backgroundColor,
			style(".plan-ready-revise").color,
			getComputedStyle(card).borderTopStyle,
		].join(" | ");
	})()`); got != "Build this plan? | Plan: Planner landing page · 2 steps. Nothing is built until you approve. | Approve & build, Request changes | rgb(0, 120, 212) | rgb(204, 204, 204) | none" {
		t.Errorf("the gate card reads %q", got)
	}
	// The plan's title is the way into the plan from the card.
	if got := p.text(`(setEditorView("editor"), document.querySelector("#activePlanContainer .plan-ready-open").click(), editorView)`); got != "plan" {
		t.Errorf("clicking the plan's title in the card shows the %q view, want the Plan tab", got)
	}
	p.waitFor("the Plan tab to show the plan's page", visible("#planPageFrame")+
		` && document.querySelector("#planPageFrame").src.includes("/p/")`,
		`"the frame is at " + document.querySelector("#planPageFrame").src`)

	frame := e.url + "/p/"
	inPage := func(what, js string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if p.frameText(frame, js) == "yes" {
				return
			}
			p.eval(`new Promise(r => setTimeout(r, 100))`)
		}
		t.Fatalf("on the plan's page, %s never happened; its text: %.400s", what,
			p.frameText(frame, `document.body.innerText`))
	}
	inPage("the plan to show, waiting for an OK", `(document.querySelector("h1")?.textContent.includes("Planner landing page") &&
		!document.querySelector("#approve").hidden) ? "yes" : "no"`)
	inPage("the diagram to be drawn", `document.querySelector(".diagram svg") ? "yes" : "no"`)
	inPage("the swatches to show", `document.querySelectorAll(".swatch").length >= 2 ? "yes" : "no"`)
	if got := p.frameText(frame, `document.documentElement.classList.contains("embedded") ? "yes" : "no"`); got != "yes" {
		t.Errorf("the page in the Plan tab isn't in its embedded layout")
	}
	// In the tab the IDE already says whose plan it is: no logo or name,
	// and Approve & build stays on screen.
	if got := p.frameText(frame, `[document.querySelector("a.brand").offsetWidth, document.querySelector("#approve").offsetWidth > 0].join(" ")`); got != "0 true" {
		t.Errorf("in the Plan tab, the logo's width and whether Approve shows = %q, want \"0 true\"", got)
	}

	// Edit the plan on the page, then approve it there.
	p.frameText(frame, `(document.querySelector("#edit").click(), "clicked")`)
	inPage("the editor to open", `!document.querySelector("#source").hidden ? "yes" : "no"`)
	if got := p.frameText(frame, `(() => {
		const src = document.querySelector("#source-text");
		src.value = src.value.replace("- [ ] Style it", "- [ ] Style it\n- [ ] Add a sign-up form");
		src.dispatchEvent(new Event("input", { bubbles: true }));
		document.querySelector("#approve").click();
		return "clicked";
	})()`); got != "clicked" {
		t.Fatalf("couldn't edit and approve on the page")
	}
	p.waitFor("the chat to know the edited plan", `typeof activePlanContent === "string" && activePlanContent.includes("Add a sign-up form")`,
		`"the plan in the chat: " + JSON.stringify((activePlanContent || "").slice(-120))`)
	p.waitFor("the agent to go on and finish", `document.querySelector("#messages").innerText.includes("Building the approved plan.")`)
	p.waitFor("the gate card to go", `!document.querySelector("#activePlanContainer .plan-ready-notice")`)
	if p.text(`pendingPlanApproval ? "pending" : "none"`) != "none" {
		t.Errorf("the IDE still holds the plan as waiting for an OK")
	}

	// The card that follows the build reads the same way: where the build is,
	// the plan's title as the link with the steps done, and Continue, since
	// the agent stopped with steps left. The steps are VS Code's todo list:
	// collapsed, the twisty names the next step; open, it reads "Steps (0/3)".
	p.waitFor("the card to show the build paused", `document.querySelector("#activePlanContainer .plan-progress-title")?.textContent.trim() === "Plan paused"`,
		`"the card reads " + JSON.stringify(document.querySelector("#activePlanContainer")?.innerText)`)
	if got := p.text(`(() => {
		const card = document.querySelector("#activePlanContainer .active-plan-card");
		return [
			card.querySelector(".plan-progress-detail").textContent.trim(),
			[...card.querySelectorAll(".plan-progress-actions button")].map((b) => b.textContent.trim()).join(", "),
			getComputedStyle(card.querySelector(".plan-progress-build")).backgroundColor,
			getComputedStyle(card).borderTopStyle,
			card.querySelectorAll(".active-plan-step .codicon-circle-outline").length,
		].join(" | ");
	})()`); got != "Plan: Planner landing page · 0 of 3 steps done. | Continue | rgb(0, 120, 212) | none | 3" {
		t.Errorf("the card after approval reads %q", got)
	}
	twisty := `(() => {
		const h = document.querySelector("#activePlanContainer .active-plan-header");
		return [h.getAttribute("aria-expanded"), h.textContent.trim(),
			document.querySelector("#activePlanContainer .active-plan-list").classList.contains("hidden")].join(" | ");
	})()`
	p.text(`(() => {
		const h = document.querySelector("#activePlanContainer .active-plan-header");
		if (h.getAttribute("aria-expanded") === "true") h.click();
	})()`)
	if got := p.text(twisty); got != "false | Write the hero (0/3) | true" {
		t.Errorf("collapsed, the steps' twisty reads %q", got)
	}
	p.text(`document.querySelector("#activePlanContainer .active-plan-header").click()`)
	if got := p.text(twisty); got != "true | Steps (0/3) | false" {
		t.Errorf("open, the steps' twisty reads %q", got)
	}
	// The Plan tab agrees: with the agent stopped, the page says the build
	// is paused, not still going.
	inPage("the page to say the build is paused", `document.querySelector("#status .state-text")?.textContent === "Paused · 0 of 3" ? "yes" : "no"`)

	approved, err := os.ReadFile(filepath.Join(dir, ".spinui", "plan.approved.md"))
	if err != nil {
		t.Fatalf("no approved plan: %v", err)
	}
	if !strings.Contains(string(approved), "Add a sign-up form") {
		t.Errorf("the approved plan isn't the one edited on the page:\n%s", approved)
	}
	if msg := e.model.lastMessage("plan-page"); msg == "" {
		t.Errorf("the model never got the message")
	}

	// The steps stay as the user left them: open, they stay open while the
	// agent ticks a step off, as VS Code's todo list does.
	ticked := strings.Replace(p.text(`activePlanContent`), "- [ ] Write the hero", "- [x] Write the hero", 1)
	e.model.script("plan-tick", script{
		steps: []step{{tool: "manage_plan", args: map[string]any{"action": "set", "content": ticked}}},
		reply: "Wrote the hero.",
	})
	p.send("[smoke:plan-tick] Build the next step")
	p.waitFor("the card to count the step done", `document.querySelector("#activePlanContainer .plan-progress-detail")?.textContent.includes("1 of 3 steps done")`,
		`"the card reads " + JSON.stringify(document.querySelector("#activePlanContainer")?.innerText)`)
	if got := p.text(twisty); got != "true | Steps (1/3) | false" {
		t.Errorf("after the agent ticked a step, the open steps' twisty reads %q, want it still open", got)
	}
}

// planOfColours is a plan whose design section names only colours: the page
// shows them as swatches, which leaves the section no text of its own.
const planOfColours = "# Plan: Recolour the library\n\n" +
	"The site gets new colours.\n\n" +
	"## Design direction\n- Violet `#7C3AED` (links)\n- Ink `#111827`\n\n" +
	"## Commands\n```\nmake css\n```\n\n" +
	"## Steps\n### Phase 1: Tokens\n- [ ] Change the tokens\n\n" +
	"## Risks\n- Old screenshots show the old colours\n"

// planFrame opens the plan's page in the Plan tab, and returns its address
// and a wait for js to be "yes" in it.
func planFrame(t *testing.T, e *ide, p *page) (string, func(what, js string)) {
	t.Helper()
	p.waitFor("the Plan tab to show the plan's page", visible("#planPageFrame"))
	frame := e.url + "/p/"
	return frame, func(what, js string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if p.frameText(frame, js) == "yes" {
				return
			}
			p.eval(`new Promise(r => setTimeout(r, 100))`)
		}
		t.Fatalf("on the plan's page, %s never happened; its text: %.600q", what, p.frameText(frame, `document.body.innerText`))
	}
}

// planParts is JavaScript for what the page shows of a plan.
const planParts = `[...document.querySelectorAll("#main h1, #main h2")].map((h) => h.dataset.title || h.textContent).join(" | ")`

// A design section with only colours in it once left the whole page blank
// under "Waiting for your OK": it had no text once the swatches were taken
// out, and the page stopped drawing there.
func TestPlanPageShowsADesignOfOnlyColours(t *testing.T) {
	e := start(t)
	dir := e.project(t, "recolour", site("Recolour"))
	e.model.script("plan-colours", script{
		steps: []step{{tool: "manage_plan", args: map[string]any{"action": "set", "content": planOfColours}}},
		reply: "Building it.",
	})
	p := e.open(t, dir)
	p.send("[smoke:plan-colours] Plan the new colours")
	frame, inPage := planFrame(t, e, p)
	inPage("the page to say the plan waits", `document.querySelector("#status .state-text")?.textContent === "Waiting for your OK" ? "yes" : "no"`)
	inPage("the plan to show", `document.querySelector("#main h1") ? "yes" : "no"`)

	if got, want := p.frameText(frame, planParts), "Plan: Recolour the library | Design direction | Commands | Steps | Risks"; got != want {
		t.Errorf("the page shows the parts %q, want %q", got, want)
	}
	if got := p.frameText(frame, `[...document.querySelectorAll(".swatch-name")].map((s) => s.textContent).join(", ")`); got != "Violet, Ink" {
		t.Errorf("the swatches are %q, want \"Violet, Ink\"", got)
	}
	if got := p.frameText(frame, `String(document.querySelectorAll("#main .step").length)`); got != "1" {
		t.Errorf("the page shows %s steps, want 1", got)
	}
	if got := p.frameText(frame, `document.querySelector("#main .code-block").textContent`); got != "make css" {
		t.Errorf("a code block with no language reads %q, want only its code", got)
	}
	p.click("#activePlanContainer .plan-ready-approve")
	p.waitFor("the agent to finish", `document.querySelector("#messages").innerText.includes("Building it.")`)
}

// When the page can't draw a part of a plan, it shows that part's text, and
// the whole plan's text when it can't draw any of it: the user is asked to
// approve the plan, so they must be able to read it.
func TestPlanPageShowsTheTextOfWhatItCantDraw(t *testing.T) {
	e := start(t)
	dir := e.project(t, "undrawn", site("Undrawn"))
	e.model.script("plan-undrawn", script{
		steps: []step{{tool: "manage_plan", args: map[string]any{"action": "set", "content": planOfColours}}},
		reply: "Building it.",
	})
	p := e.open(t, dir)
	// The plan reaches the page damaged: first one colour without its value,
	// then no counts at all.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := p.p.Call(ctx, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `if (location.pathname.startsWith("/p/")) {
		const real = window.fetch;
		window.fetch = async (...args) => {
			const res = await real(...args);
			if (args[0] !== "api/plan") return res;
			const plan = await res.json();
			if (localStorage.getItem("idetest.damage") === "counts") delete plan.counts;
			else delete plan.palette[0].hex;
			return new Response(JSON.stringify(plan), { status: res.status });
		};
	}`}); err != nil {
		t.Fatal(err)
	}
	p.text(`localStorage.removeItem("idetest.damage")`)
	p.send("[smoke:plan-undrawn] Plan the new colours")
	frame, inPage := planFrame(t, e, p)

	inPage("the plan to show", `document.querySelector("#main h1") ? "yes" : "no"`)
	if got, want := p.frameText(frame, planParts), "Plan: Recolour the library | Design direction | Commands | Steps | Risks"; got != want {
		t.Errorf("with one part damaged, the page shows %q, want %q", got, want)
	}
	if got := p.frameText(frame, `document.querySelector("#main .section.undrawn")?.innerText || ""`); !strings.Contains(got, "couldn't be drawn") ||
		!strings.Contains(got, "- Violet `#7C3AED` (links)\n- Ink `#111827`") || strings.Contains(got, "make css") {
		t.Errorf("the damaged part reads %q, want a note and its own text only", got)
	}
	if got := p.frameText(frame, `document.querySelector("#main .undrawn h2").id`); got != "design-direction" {
		t.Errorf("the damaged part's link is #%s, want #design-direction as when it's drawn", got)
	}

	p.text(`localStorage.setItem("idetest.damage", "counts")`)
	p.frameText(frame, `(location.reload(), "reloading")`)
	inPage("the whole plan's text to show", `document.querySelector("#main .code-block")?.textContent.includes("## Risks") ? "yes" : "no"`)
	if got := p.frameText(frame, `document.querySelector("#main .code-block").textContent`); got != strings.TrimSpace(planOfColours) {
		t.Errorf("the plan's text on the page isn't the plan:\n%q", got)
	}
	if got := p.frameText(frame, `document.querySelector("#approve").hidden ? "hidden" : "shown"`); got != "shown" {
		t.Errorf("Approve & build is %s, want it shown", got)
	}
	p.text(`localStorage.removeItem("idetest.damage")`)
	p.click("#activePlanContainer .plan-ready-approve")
	p.waitFor("the agent to finish", `document.querySelector("#messages").innerText.includes("Building it.")`)
}

// Request changes on the page sends the agent back to revise, and the
// notes show in the chat as the plan's feedback.
func TestPlanPageRequestChanges(t *testing.T) {
	e := start(t)
	dir := e.project(t, "replanner", site("Replanner"))
	plan := "# Plan: Replanner page\n\n## Overview\nA page.\n\n## Steps\n- [ ] Write the hero\n"
	e.model.script("plan-changes", script{
		steps: []step{{tool: "manage_plan", args: map[string]any{"action": "set", "content": plan}}},
		reply: "I'll revise the plan.",
	})

	p := e.open(t, dir)
	stillMotion(t, p)
	p.send("[smoke:plan-changes] Plan a page")
	p.waitFor("the Plan tab to show the plan's page", visible("#planPageFrame"))
	frame := e.url + "/p/"
	for i := 0; i < 100 && p.frameText(frame, `document.querySelector("#approve")?.hidden === false ? "yes" : "no"`) != "yes"; i++ {
		p.eval(`new Promise(r => setTimeout(r, 100))`)
	}
	if got := p.frameText(frame, `(() => {
		document.querySelector("#changes").click();
		const icon = document.querySelector("#changes-dialog .dialog-icon");
		if (!icon || icon.offsetWidth === 0) return "the dialog's heading has no icon";
		document.querySelector("#changes-notes").value = "Make it darker.";
		document.querySelector("#changes-form").requestSubmit();
		return "sent";
	})()`); got != "sent" {
		t.Fatalf("couldn't request changes on the page: %s", got)
	}
	p.waitFor("the notes in the chat", `[...document.querySelectorAll("#messages .chat-turn")].some((turn) =>
		turn.classList.contains("plan-feedback") && turn.innerText.includes("Make it darker."))`)
	p.waitFor("the agent to go on", `document.querySelector("#messages").innerText.includes("I'll revise the plan.")`)
	p.waitFor("the gate card to go", `!document.querySelector("#activePlanContainer .plan-ready-notice")`)
	if _, err := os.Stat(filepath.Join(dir, ".spinui", "plan.approved.md")); err == nil {
		t.Errorf("a plan sent back for changes was recorded as approved")
	}
	feedbackInOrder(t, p, "Plan: Replanner page", "Make it darker.", "I'll revise the plan.")
}

// Feedback typed in the chat while the plan waits goes back with the plan,
// and shows as the user's message with the agent's answer under it.
func TestPlanFeedbackFromTheChat(t *testing.T) {
	e := start(t)
	dir := e.project(t, "rechat", site("Rechat"))
	plan := "# Plan: Rechat page\n\n## Steps\n- [ ] Write the hero\n"
	e.model.script("plan-chat", script{
		steps: []step{{tool: "manage_plan", args: map[string]any{"action": "set", "content": plan}}},
		reply: "I'll make it darker.",
	})
	p := e.open(t, dir)
	stillMotion(t, p)
	p.send("[smoke:plan-chat] Plan a page")
	p.waitFor("the plan to wait for an OK", `document.body.classList.contains("plan-review-pending")`)
	p.send("Make the hero darker.")
	p.waitFor("the agent to go on", `document.querySelector("#messages").innerText.includes("I'll make it darker.")`)
	feedbackInOrder(t, p, "Plan: Rechat page", "Make the hero darker.", "I'll make it darker.")
}

// stillMotion puts the page in the state macOS CI's browser was in: the
// system asks for reduced motion, so darkmode.css gives every property a
// 0.01ms transition, and no transition ever moves on. A turn restyled after
// it was drawn then stays as it was drawn.
func stillMotion(t *testing.T, p *page) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, call := range []struct {
		method string
		params map[string]any
	}{
		{"Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-reduced-motion", "value": "reduce"}}}},
		{"Animation.enable", nil},
		{"Animation.setPlaybackRate", map[string]any{"playbackRate": 0}},
	} {
		if _, err := p.p.Call(ctx, call.method, call.params); err != nil {
			t.Fatalf("%s: %v", call.method, err)
		}
	}
}

// feedbackInOrder checks the chat shows the plan feedback once, as the
// user's reply to the plan (titled plan) without Edit or a bubble, with the
// agent's reply in a turn under it; and the same after a reload, from the
// saved turn. Then the reply's link opens the plan.
func feedbackInOrder(t *testing.T, p *page, plan, feedback, reply string) {
	t.Helper()
	order := `(() => {
		const turns = [...document.querySelectorAll("#messages .chat-turn")];
		const notes = turns.filter((turn) => turn.classList.contains("plan-feedback"));
		if (notes.length !== 1) return "the feedback shows " + notes.length + " times";
		if (!notes[0].innerText.includes(` + jsString(feedback) + `)) return "the feedback reads " + JSON.stringify(notes[0].innerText);
		if (notes[0].querySelector(".revert-btn")) return "the feedback has an Edit button";
		const who = notes[0].querySelector(".turn-kicker")?.textContent;
		if (who !== "You") return "the feedback's heading reads " + JSON.stringify(who);
		const ref = notes[0].querySelector(".plan-reply-ref")?.innerText.trim();
		if (ref !== "Replying to the plan " + ` + jsString(plan) + `) return "the reply line reads " + JSON.stringify(ref);
		const body = notes[0].querySelector(".turn-body");
		const bubble = getComputedStyle(body).backgroundColor;
		if (bubble !== "rgba(0, 0, 0, 0)") {
			return "the notes have a bubble: " + bubble + " (" + body.getAnimations().length + " transitions running)";
		}
		const at = turns.indexOf(notes[0]);
		const answer = turns.findIndex((turn) => turn.classList.contains("assistant") && turn.innerText.includes(` + jsString(reply) + `));
		if (answer < 0) return "no reply";
		if (answer < at) return "the reply is above the feedback";
		if (!turns.slice(0, at).some((turn) => turn.classList.contains("assistant"))) return "no agent turn above the feedback";
		return "ok";
	})()`
	if got := p.text(order); got != "ok" {
		t.Errorf("live: %s", got)
	}
	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the IDE to start again", `!window.smokeBeforeReload && document.readyState === "complete"`)
	p.waitFor("the reopened chat's reply", `document.querySelector("#messages").innerText.includes(`+jsString(reply)+`)`)
	if got := p.text(order); got != "ok" {
		t.Errorf("after a reload: %s", got)
	}
	p.eval(`setEditorView("editor"), true`)
	p.click(`#messages .chat-turn.plan-feedback .plan-reply-open`)
	p.waitFor("the reply's link to open the plan", `editorView === "plan"`)
}
