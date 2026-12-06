package idetest

import (
	"path/filepath"
	"testing"
)

// A run that reaches MAX_ITERATIONS ends with its summary and one quiet
// "Paused" row, like the Stopped line, with a Continue button at its end:
// Continue sends "continue" and starts the next run. Only the latest pause
// keeps its button.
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

	note := `#messages .run-paused`
	p.waitFor("the paused note", visible(note+` .run-partial-continue`))
	waitForFile(t, filepath.Join(dir, "one.txt"), "one.txt")
	if got := p.text(`document.querySelector("` + note + ` .agent-stopped-label").textContent.trim()`); got != "Paused" {
		t.Errorf("the note's label is %q", got)
	}
	if got := p.text(`document.querySelector("` + note + ` .agent-stopped-detail").textContent.trim()`); got != "2 steps · 1 file change saved" {
		t.Errorf("the note's detail is %q", got)
	}

	p.click(note + ` .run-partial-continue`)
	p.waitFor("continue sent", `[...document.querySelectorAll("#messages .chat-turn.user .user-brief-text")]
		.some(el => el.textContent.trim() === "continue")`)
	// The next run pauses too, and only its note has a button.
	p.waitFor("the second paused note", `document.querySelectorAll("`+note+`").length === 2 &&
		document.querySelectorAll("#messages .run-partial-continue").length === 1 &&
		!!document.querySelectorAll("`+note+`")[1].querySelector(".run-partial-continue")`)
}

// A finished run ends with its answer, as the model wrote it, as in Claude:
// no "Task Complete" card under it and no template around it.
func TestFinishedRunShowsOnlyItsAnswer(t *testing.T) {
	e := start(t)
	dir := e.project(t, "finished", site("Finished"))
	e.model.script("finish", script{
		steps: []step{{text: "Writing the note.", tool: "write_file",
			args: map[string]any{"path": "finished/note.txt", "content": "hello\n"}}},
		reply: "Wrote note.txt with a greeting.",
	})
	p := e.open(t, dir)
	p.send("[smoke:finish] Write a note")

	p.waitFor("the answer", `!isRunning && document.querySelector("#messages").textContent.includes("Wrote note.txt with a greeting.")`)
	waitForFile(t, filepath.Join(dir, "note.txt"), "hello")
	if string(p.eval(`!!document.querySelector("#messages .file-change-card")`)) != "true" {
		t.Fatal("the run's file change isn't shown, so this run didn't do the work the card used to report")
	}
	for _, gone := range []string{"Task Complete", "Next Steps", "Preview it live"} {
		if string(p.eval(`document.querySelector("#messages").textContent.includes(`+jsString(gone)+`)`)) == "true" {
			t.Errorf("the chat still shows %q", gone)
		}
	}
	if string(p.eval(`!!document.querySelector("#messages .run-complete-banner, #messages .run-paused")`)) == "true" {
		t.Error("a card sits under the finished run's answer")
	}
}
