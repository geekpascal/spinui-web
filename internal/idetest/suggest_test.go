package idetest

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// After a finished turn the empty composer shows the message the model
// suggests sending next, dimmed, as its placeholder. Enter alone sends
// nothing; Tab fills it in and Enter sends it. Typing hides it, Esc
// dismisses it, and the Settings switch turns it off.
func TestComposerSuggestsTheNextMessage(t *testing.T) {
	e := start(t)
	const suggestion = "Run the tests, and if any of them fail, fix the contact form so it checks the email field before sending"
	e.model.script("suggest", script{
		reply:   "Added the contact form. The tests haven't run yet.",
		suggest: suggestion,
	})
	dir := e.project(t, "suggest", site("Suggest"))
	p := e.open(t, dir)

	idle := p.text(`COMPOSER_PLACEHOLDER_IDLE`)
	shows := func(text string) string {
		return fmt.Sprintf(`!isRunning && document.querySelector("#taskInput").value === "" &&
			document.querySelector("#taskInput").placeholder === %q`, text)
	}
	userTurns := func() int {
		var n int
		fmt.Sscan(p.text(`String(document.querySelectorAll("#messages .chat-turn.user").length)`), &n)
		return n
	}

	// A turn finishes: the suggestion shows in the empty composer.
	p.send("[smoke:suggest] Add a contact form")
	p.waitFor("the suggestion in the composer", shows(suggestion))
	if got := p.text(`getComputedStyle(document.querySelector("#taskInput"), "::placeholder").color`); got == p.text(`getComputedStyle(document.querySelector("#taskInput")).color`) {
		t.Errorf("the suggestion is drawn in the text's own colour (%s), not dimmed", got)
	}

	// Typing hides it, and it stays gone once the box is empty again.
	p.typeInto("#taskInput", "x")
	p.waitFor("the suggestion hidden by typing", `document.querySelector("#taskInput").placeholder !== `+jsString(suggestion))
	p.eval(`(() => { const el = document.querySelector("#taskInput"); el.value = ""; el.dispatchEvent(new Event("input")); })()`)
	if got := p.text(`document.querySelector("#taskInput").placeholder`); got != idle {
		t.Errorf("after typing and deleting, the placeholder is %q", got)
	}

	// Esc dismisses it.
	p.send("[smoke:suggest] Add a contact form again")
	p.waitFor("the suggestion after the second turn", shows(suggestion))
	// It takes two lines here, and the box grows to show all of it.
	height := func() int {
		var n int
		fmt.Sscan(p.text(`String(document.querySelector("#taskInput").offsetHeight)`), &n)
		return n
	}
	withSuggestion := height()
	p.focusOn("#taskInput")
	p.press("Escape")
	p.waitFor("the suggestion dismissed by Esc", shows(idle))
	if idleHeight := height(); withSuggestion <= idleHeight {
		t.Errorf("the composer is %dpx tall with a two-line suggestion and %dpx without: the suggestion is cut off", withSuggestion, idleHeight)
	}

	// Enter alone sends nothing; Tab fills it in, and Enter sends it.
	p.send("[smoke:suggest] One more time")
	p.waitFor("the suggestion after the third turn", shows(suggestion))
	before := userTurns()
	p.focusOn("#taskInput")
	p.press("Enter")
	time.Sleep(300 * time.Millisecond)
	if n := userTurns(); n != before || string(p.eval(`isRunning`)) == "true" {
		t.Fatalf("Enter on the empty composer sent something (%d user turns, was %d)", n, before)
	}
	p.press("Tab")
	p.waitFor("Tab to fill in the suggestion", `document.querySelector("#taskInput").value === `+jsString(suggestion)+
		` && document.activeElement === document.querySelector("#taskInput")`)
	p.press("Enter")
	p.waitFor("the suggestion sent as the next message", fmt.Sprintf(`[...document.querySelectorAll("#messages .chat-turn.user .user-brief-text")]
		.pop()?.textContent.trim() === %q && document.querySelector("#taskInput").value === ""`, suggestion))
	p.waitFor("that turn to end", `!isRunning`)

	// The Settings switch turns it off.
	t.Cleanup(func() {
		p.eval(`fetch("/api/suggestions", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ enabled: true }) }).then(() => true)`)
	})
	if string(p.eval(`document.querySelector("#suggestNextInput").checked`)) != "true" {
		t.Fatal("the switch starts off")
	}
	if desc := p.text(`document.querySelector("#suggestNextInput").closest("label").textContent`); !strings.Contains(desc, "Suggest next message") || !strings.Contains(desc, "one small extra request per turn") {
		t.Errorf("the switch says %q", desc)
	}
	p.click("#suggestNextInput")
	p.quiet(300 * time.Millisecond)
	p.send("[smoke:suggest] And once more")
	p.waitFor("that turn to end", `!isRunning && [...document.querySelectorAll("#messages .chat-turn.user .user-brief-text")]
		.pop()?.textContent.includes("And once more")`)
	p.quiet(500 * time.Millisecond)
	if got := p.text(`document.querySelector("#taskInput").placeholder`); got != idle {
		t.Errorf("with the switch off the composer shows %q", got)
	}
}
