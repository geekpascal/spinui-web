package idetest

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// The editor is CodeMirror. These tests drive it through the keyboard the
// way a person would, and read it through SpinEditor (js/code-editor.js).

// openInEditor opens path from the explorer and waits until the editor
// shows text containing want.
func openInEditor(p *page, path, want string) {
	p.t.Helper()
	p.click(fmt.Sprintf(`#explorerTree [data-path=%q]`, path))
	p.waitFor(path+" in the editor", fmt.Sprintf(`document.querySelector("#openFileLabel").textContent.trim() === %q &&
		SpinEditor.getValue().includes(%q)`, path, want))
}

// pressShortcut presses Ctrl+key, or Cmd+key on macOS, where CodeMirror's
// shortcuts use Cmd. Most of them only work with the cursor in the editor,
// so it makes sure the editor has focus first.
func pressShortcut(p *page, key, code string, keyCode int) {
	p.t.Helper()
	focusEditor(p)
	modifier := 2 // Ctrl
	if p.text(`/Mac/.test(navigator.platform) ? "mac" : ""`) == "mac" {
		modifier = 4 // Meta
	}
	// Note where the key lands and whether anything handles it, for
	// waitForEditor to report.
	p.eval(describeElementJS + `window.__lastKey = "no key reached the page";
document.addEventListener("keydown", (e) => {
  const where = describeElement(e.target);
  setTimeout(() => {
    window.__lastKey = "the key went to " + where + " and " + (e.defaultPrevented ? "was handled" : "nothing handled it");
  });
}, { capture: true, once: true });`)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, typ := range []string{"rawKeyDown", "keyUp"} {
		params := map[string]any{"type": typ, "key": key, "code": code, "windowsVirtualKeyCode": keyCode, "modifiers": modifier}
		if _, err := p.p.Call(ctx, "Input.dispatchKeyEvent", params); err != nil {
			p.t.Fatal(err)
		}
	}
}

// focusEditor puts focus in the editor and waits until the editor has kept
// it for two checks in a row, 200ms apart, so a step the IDE finishes late
// (start-up ends by focusing the chat box) can't take it back just before a
// key press. On the macOS CI runner, the first Cmd+/ of a run didn't
// comment the line, while shortcuts the page also handles worked.
func focusEditor(p *page) {
	p.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	held, took := 0, ""
	for {
		// "" while the editor has focus; otherwise what has it, before
		// focusing the editor again.
		holder := p.text(describeElementJS + `SpinEditor.hasFocus() ? "" :
  ((who) => (SpinEditor.focus(), who + (document.hasFocus() ? "" : ", and the page doesn't have focus")))(describeElement(document.activeElement))`)
		if holder == "" {
			held++
		} else {
			held, took = 0, holder
		}
		if held == 2 {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("the editor didn't keep focus for 5s: %s took it", took)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// describeElementJS defines describeElement(el), which names an element by
// its id or its tag and first class.
const describeElementJS = `function describeElement(el) {
  if (!(el instanceof Element)) return "nothing";
  return el.id ? "#" + el.id : el.tagName.toLowerCase() + (el.classList[0] ? "." + el.classList[0] : "");
}
`

// waitForEditor waits up to 10 seconds for js to be true of the editor. If it
// isn't, it says which file is open, what has focus, the editor's first line
// and where the last shortcut went.
func waitForEditor(p *page, what, js string) {
	p.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ok bool
		_ = json.Unmarshal(p.eval("!!("+js+")"), &ok)
		if ok {
			return
		}
		if time.Now().After(deadline) {
			p.t.Fatalf("waited 10s for %s: %s", what, p.text(describeElementJS+`"the open file is " + document.querySelector("#openFileLabel").textContent.trim() +
  ", the editor " + (SpinEditor.hasFocus() ? "has" : "doesn't have") + " focus (" + describeElement(document.activeElement) + " has it)" +
  ", its first line is " + JSON.stringify(SpinEditor.getValue().split("\n")[0]) +
  ", and " + (window.__lastKey || "no shortcut was pressed")`))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// selectText selects the nth (0-based) occurrence of text in the editor and
// focuses it.
func selectText(p *page, text string, nth int) {
	p.t.Helper()
	p.eval(fmt.Sprintf(`(() => {
  const value = SpinEditor.getValue();
  let at = -1;
  for (let i = 0; i <= %d; i++) {
    at = value.indexOf(%q, at + 1);
    if (at < 0) throw new Error("the editor has no %d of " + %q);
  }
  SpinEditor.select(at, at + %d, { focus: true });
})()`, nth, text, nth+1, text, len(text)))
}

// The editor highlights code while you type, comments a line with
// Ctrl/Cmd+/, edits every occurrence at once with Ctrl/Cmd+D, and saves
// what it changes.
func TestEditorHighlightsAndEdits(t *testing.T) {
	e := start(t)
	files := site("Code")
	files["app.js"] = "const greet = (name) => `Hello, ${name}`;\nconsole.log(greet(\"x\"), greet(\"y\"));\n"
	dir := e.project(t, "code", files)
	p := e.open(t, dir)
	openInEditor(p, "app.js", "const greet")
	p.waitFor("const in the keyword colour", `[...document.querySelectorAll("#codeEditor .cm-line span")].some((s) =>
		s.textContent === "const" && getComputedStyle(s).color === "rgb(86, 156, 214)")`)

	p.eval(`SpinEditor.select(0, 0, { focus: true })`)
	pressShortcut(p, "/", "Slash", 191)
	waitForEditor(p, "Ctrl/Cmd+/ to comment the first line", `SpinEditor.getValue().startsWith("// const greet = (name)")`)
	waitForFile(t, filepath.Join(dir, "app.js"), "// const greet = (name)")

	selectText(p, "greet", 0)
	pressShortcut(p, "d", "KeyD", 68)
	pressShortcut(p, "d", "KeyD", 68)
	p.waitFor("three cursors", `document.querySelectorAll("#codeEditor .cm-cursor").length === 3`)
	p.insertText("hi")
	waitForFile(t, filepath.Join(dir, "app.js"), "// const hi = (name) => `Hello, ${name}`;\nconsole.log(hi(\"x\"), hi(\"y\"));\n")
}

// Ctrl/Cmd+H opens the find bar with Replace; it counts and marks the
// matches, and Replace All changes every one and saves it.
func TestEditorFindAndReplace(t *testing.T) {
	e := start(t)
	files := site("Find")
	files["styles.css"] = "a { color: red; }\nb { color: red; }\n"
	dir := e.project(t, "find", files)
	p := e.open(t, dir)
	openInEditor(p, "styles.css", "color: red")

	p.eval(`SpinEditor.focus()`)
	pressShortcut(p, "h", "KeyH", 72)
	p.waitFor("the find bar with Replace", visible("#editorFindBar")+" && "+visible("#editorReplaceRow"))
	p.typeInto("#editorFindInput", "red")
	p.waitFor("two matches, counted and marked", `document.querySelector("#editorFindCount").textContent === "1 / 2" &&
		document.querySelectorAll("#codeEditor .cm-spin-match").length === 1 &&
		document.querySelectorAll("#codeEditor .cm-spin-match-active").length === 1`)
	p.typeInto("#editorReplaceInput", "teal")
	p.click("#editorReplaceAllBtn")
	waitForFile(t, filepath.Join(dir, "styles.css"), "a { color: teal; }\nb { color: teal; }\n")
	p.waitFor("no matches left", `document.querySelector("#editorFindCount").textContent === "No matches"`)
}

// Selecting code shows Add to Chat under the selection, and Ctrl/Cmd+L adds
// the selection to the chat with its lines. The IDE opening the same file
// again, unchanged, keeps the selection.
func TestEditorSelectionGoesToChat(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "selection", site("Selection")))
	openInEditor(p, "index.html", "<h1>Selection</h1>")

	selectText(p, "<h1>Selection</h1>\n  <p>A page", 0)
	p.eval(`openFile("index.html", true)`)
	if got := p.text(`SpinEditor.selection().text`); got != "<h1>Selection</h1>\n  <p>A page" {
		t.Fatalf("opening index.html again changed the selection to %q", got)
	}
	p.waitFor("the toolbar just under the selection", visible("#editorSelectionToolbar")+` && (() => {
  const end = SpinEditor.coordsAt(SpinEditor.selection().end);
  const bar = document.querySelector("#editorSelectionToolbar").getBoundingClientRect();
  return Math.abs(bar.top - (end.bottom + 6)) < 2 && Math.abs(bar.left - end.left) < 2;
})()`)
	pressShortcut(p, "l", "KeyL", 76)
	p.waitFor("the selection in the chat", `attachedContext.some((c) =>
		c.type === "selection" && c.path === "index.html" && c.startLine === 10 && c.endLine === 11 &&
		c.text.startsWith("<h1>Selection</h1>"))`)
}

// A Problem in the open file is underlined on its line, and clicking it in
// Problems puts the cursor there.
func TestEditorShowsProblems(t *testing.T) {
	e := start(t)
	files := site("Problems")
	files["app.js"] = "let a = 1;\nlet b = 2;\nlet c = 3;\nconsole.log(missing);\n"
	p := e.open(t, e.project(t, "problems", files))
	openInEditor(p, "app.js", "missing")

	p.eval(`addProblem({ severity: "error", message: "app.js:4:13 ReferenceError: missing is not defined", source: "Smoke" })`)
	p.waitFor("the squiggle under missing on line 4", `(() => {
  const mark = document.querySelector("#codeEditor .cm-lintRange-error");
  if (!mark) return false;
  const lines = [...document.querySelectorAll("#codeEditor .cm-line")];
  return lines.indexOf(mark.closest(".cm-line")) === 3 && mark.textContent.startsWith("missing");
})()`)

	p.eval(`SpinEditor.select(0)`)
	p.click("#terminalTabButton")
	p.click(`#panelTabs [data-panel="problems"]`)
	p.waitFor("the problem in Problems", visible("#panelProblems .problem-row"))
	p.click("#panelProblems .problem-row")
	p.waitFor("the cursor on line 4, column 13", `SpinEditor.hasFocus() &&
		SpinEditor.lineAt(SpinEditor.selection().start).line === 4 &&
		SpinEditor.lineAt(SpinEditor.selection().start).col === 12`)
}

// When the agent edits the open file, the editor shows the new text and
// keeps the selection on the same code, moved past the edit.
func TestEditorKeepsItsPlaceWhenTheAgentEdits(t *testing.T) {
	e := start(t)
	files := site("Agent Edit")
	files["app.js"] = "let a = 1;\nlet b = 2;\nlet c = 3;\n"
	dir := e.project(t, "agent-edit", files)
	e.model.script("edit-open-file", script{
		steps: []step{{text: "I'll add a comment.", tool: "write_file",
			args: map[string]any{"path": "agent-edit/app.js", "content": "// added by the agent\nlet a = 1;\nlet b = 2;\nlet c = 3;\n"}}},
		reply: "Added a comment at the top.",
	})
	p := e.open(t, dir)
	openInEditor(p, "app.js", "let c")
	selectText(p, "let c", 0)

	p.send("[smoke:edit-open-file] Add a comment")
	p.waitFor("the agent's line in the editor", `SpinEditor.getValue().startsWith("// added by the agent\n")`)
	want := `{"line":4,"text":"let c"}`
	if got := p.text(`JSON.stringify({ line: SpinEditor.lineAt(SpinEditor.selection().start).line, text: SpinEditor.selection().text })`); got != want {
		t.Errorf("after the agent's edit the selection is %s, want %s", got, want)
	}
}
