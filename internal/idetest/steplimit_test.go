package idetest

import (
	"path/filepath"
	"testing"
)

// A run that reaches the step limit ends with its summary and a card asking
// whether to pick up where it left off: Continue sends "continue" and starts
// the next run, and Not now puts the buttons away. Only the latest pause
// keeps its buttons.
func TestStepLimitOffersContinue(t *testing.T) {
	e := start(t)
	t.Setenv("MAX_ITERATIONS", "2") // read by each new run's agent
	dir := e.project(t, "paused", site("Paused"))
	write := func(name string) step {
		return step{text: "Writing " + name + ".", tool: "write_file",
			args: map[string]any{"path": "paused/" + name, "content": name + "\n"}}
	}
	e.model.script("limit", script{
		steps: []step{write("one.txt"), write("two.txt"), write("three.txt")},
		reply: "Wrote all three.",
	})
	p := e.open(t, dir)
	p.send("[smoke:limit] Write three files")

	card := `#messages .run-partial-banner`
	p.waitFor("the paused card", visible(card+` .run-partial-continue`))
	waitForFile(t, filepath.Join(dir, "one.txt"), "one.txt")
	if got := p.text(`document.querySelector("` + card + ` .run-partial-title").textContent.trim()`); got != "Step limit reached (2 rounds)" {
		t.Errorf("the card's title is %q", got)
	}
	if got := p.text(`document.querySelector("` + card + ` .run-partial-sub").textContent.trim()`); got != "1 file change saved. Pick up where it left off?" {
		t.Errorf("the card's question is %q", got)
	}

	p.click(card + ` .run-partial-continue`)
	p.waitFor("continue sent", `[...document.querySelectorAll("#messages .chat-turn.user .user-brief-text")]
		.some(el => el.textContent.trim() === "continue")`)
	// The next run pauses too, and only its card has buttons.
	p.waitFor("the second paused card", `document.querySelectorAll("`+card+`").length === 2 &&
		document.querySelectorAll("#messages .run-partial-actions").length === 1 &&
		!!document.querySelectorAll("`+card+`")[1].querySelector(".run-partial-continue")`)

	p.click(`#messages .run-partial-dismiss`)
	p.waitFor("Not now to put the buttons away", `!document.querySelector("#messages .run-partial-actions") &&
		[...document.querySelectorAll("`+card+` .run-partial-sub")].pop().textContent.includes('Send "continue" when you want to pick it up.')`)
}
