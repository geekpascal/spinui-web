package idetest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Every test also fails if the IDE throws a script error or one of its own
// files fails to load (see open), which is what a broken app.js looks like.

// The IDE opens a project, lists its files and shows index.html in the
// editor, with the stand-in model picked.
func TestIDEOpensAProject(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "opens", site("Opens")))
	for _, f := range []string{"index.html", "styles.css"} {
		p.waitFor(f+" in the explorer", visible(fmt.Sprintf(`#explorerTree [data-path=%q]`, f)))
	}
	p.waitFor("index.html in the editor", `document.querySelector("#openFileLabel").textContent.trim() === "index.html" &&
		SpinEditor.getValue().includes("<h1>Opens</h1>")`)
	if got := p.text(`document.querySelector("#composerModelLabel").textContent.trim()`); got != fakeModelName {
		t.Errorf("the composer's model is %q, want %q", got, fakeModelName)
	}
}

// Opening a file from the explorer and typing in it saves it to disk.
func TestEditorSavesWhatYouType(t *testing.T) {
	e := start(t)
	dir := e.project(t, "editing", site("Editing"))
	p := e.open(t, dir)
	p.click(`#explorerTree [data-path="styles.css"]`)
	p.waitFor("styles.css in the editor", `document.querySelector("#openFileLabel").textContent.trim() === "styles.css" &&
		SpinEditor.getValue().includes("font-family")`)
	p.eval(`SpinEditor.select(SpinEditor.getValue().length, undefined, { focus: true })`)
	p.insertText("h1 { color: teal; }\n")
	waitForFile(t, filepath.Join(dir, "styles.css"), "h1 { color: teal; }")
}

// A chat run that writes a file shows the file's card and the reply, and
// the file is on disk.
func TestChatRunWritesAFile(t *testing.T) {
	e := start(t)
	dir := e.project(t, "chatting", site("Chatting"))
	e.model.script("chat-file", script{
		steps: []step{{text: "I'll add the file.", tool: "write_file",
			args: map[string]any{"path": "chatting/hello.txt", "content": "hello from the smoke test\n"}}},
		reply: "Added hello.txt for the smoke test.",
	})
	p := e.open(t, dir)
	p.send("[smoke:chat-file] Add hello.txt")
	p.waitFor("hello.txt's card", `[...document.querySelectorAll("#messages .file-change-card.created .file-change-path")]
		.some(el => el.offsetParent && el.textContent.trim() === "chatting/hello.txt")`)
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("Added hello.txt for the smoke test.")`)
	waitForFile(t, filepath.Join(dir, "hello.txt"), "hello from the smoke test")
}

// Cancelling a command, or denying a tool that asks first, settles its card:
// the buttons go (an MCP card's once stayed on screen, #33), and nothing runs.
// A cancelled command's card keeps saying Cancelled once the run replies,
// and when the chat is shown again from its saved events; it used to turn
// into "Failed".
func TestApprovalCardsSettleWhenAnswered(t *testing.T) {
	e := start(t)
	dir := e.project(t, "approvals", site("Approvals"))
	e.model.script("approvals", script{
		steps: []step{
			{tool: "run_command", args: map[string]any{"command": "touch made-by-agent.txt"}},
			{tool: "spinui_skills", args: map[string]any{"action": "remove", "name": "smoke-skill"}},
		},
		reply: "OK, I left the file and the skill alone.",
	})
	p := e.open(t, dir)
	p.send("[smoke:approvals] Make a file, then remove a skill")

	p.waitFor("the command's Cancel button", visible("#messages .command-card .cmd-inline.cancel"))
	p.click("#messages .command-card .cmd-inline.cancel")
	p.waitFor("the command card to settle", cancelledCommandCard+
		` && [...document.querySelectorAll("#messages .cmd-inline")].every(b => !b.offsetParent)`)

	p.waitFor("the tool's Deny button", visible("#messages .tool-approval-card .tool-approval-btn.deny"))
	p.click("#messages .tool-approval-card .tool-approval-btn.deny")
	p.waitFor("the tool card to settle", visible("#messages .tool-approval-settled.is-deny")+
		` && [...document.querySelectorAll("#messages .tool-approval-btn")].every(b => !b.offsetParent)`)

	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("OK, I left the file and the skill alone.")`)
	if _, err := os.Stat(filepath.Join(dir, "made-by-agent.txt")); err == nil {
		t.Error("the cancelled command ran: made-by-agent.txt exists")
	}
	// By now the run's result for the command has come in.
	if p.text(`String(`+cancelledCommandCard+`)`) != "true" {
		t.Errorf("once the run replied, the command card no longer says Cancelled: %s", p.text(commandCards))
	}

	saved := reopenChat(p)
	p.waitFor("the reopened chat's reply", `document.querySelector("#messages").textContent.includes("OK, I left the file and the skill alone.")`)
	if p.text(`String(`+cancelledCommandCard+`)`) != "true" {
		t.Errorf("in the reopened chat, the command card doesn't say Cancelled: %s\nthe saved events: %s", p.text(commandCards), saved)
	}
}

// A command that asks first and then fails shows what it printed, not only
// "exit status 1", live and when the chat is reopened.
func TestFailedCommandShowsItsOutput(t *testing.T) {
	e := start(t)
	dir := e.project(t, "failing", site("Failing"))
	e.model.script("fails", script{
		steps: []step{{tool: "run_command", args: map[string]any{"command": "touch missing-dir/made.txt"}}},
		reply: "The folder isn't there.",
	})
	p := e.open(t, dir)
	p.send("[smoke:fails] Make a file in missing-dir")
	p.waitFor("the command's Run button", visible("#messages .command-card .cmd-inline.run"))
	p.click("#messages .command-card .cmd-inline.run")
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("The folder isn't there.")`)
	if p.text(`String(`+failedCommandCardWithOutput+`)`) != "true" {
		t.Errorf(`the failed command's card isn't "Ran touch …", Failed, with its output: %s`, p.text(commandCards))
	}

	saved := reopenChat(p)
	p.waitFor("the reopened chat's reply", `document.querySelector("#messages").textContent.includes("The folder isn't there.")`)
	if p.text(`String(`+failedCommandCardWithOutput+`)`) != "true" {
		t.Errorf(`in the reopened chat, the failed command's card isn't "Ran touch …", Failed, with its output: %s`+"\nthe saved events: %s", p.text(commandCards), saved)
	}
}

// Switching YOLO mode on in Settings while a command waits for its Run
// button runs it, and the next command doesn't ask. A run used to read YOLO
// once, from its message, so it kept asking until the next one.
func TestYOLOSwitchedOnMidRunAppliesAtOnce(t *testing.T) {
	e := start(t)
	dir := e.project(t, "yolo", site("YOLO"))
	e.model.script("yolo", script{
		steps: []step{
			{tool: "run_command", args: map[string]any{"command": "touch first.txt"}},
			{tool: "run_command", args: map[string]any{"command": "touch second.txt"}},
		},
		reply: "Both files are made.",
	})
	p := e.open(t, dir)
	p.send("[smoke:yolo] Make two files")
	p.waitFor("the first command's Run button", visible(runButton))

	// As the switch on the Settings dialog's Approvals tab does.
	p.eval(`els.autoApproveInput.checked = true; els.autoApproveInput.dispatchEvent(new Event("change")); true`)
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("Both files are made.")`,
		`"pending cards: " + document.querySelectorAll("#messages .command-card.state-pending").length`)
	waitForFile(t, filepath.Join(dir, "first.txt"), "")
	waitForFile(t, filepath.Join(dir, "second.txt"), "")
	if n := p.text(`String(document.querySelectorAll("#messages .command-card.state-pending").length)`); n != "0" {
		t.Errorf("%s command cards still wait for a Run click after YOLO was switched on", n)
	}
}

// YOLO mode runs every command without asking, as Claude Code's bypass mode
// does, including one SpinUI's checker can't read (inline PowerShell). It
// used to ask about that one "even in YOLO mode", which stopped the run. A
// command the checker blocks still never runs.
func TestYOLORunsCommandsTheCheckerCantRead(t *testing.T) {
	e := start(t)
	dir := e.project(t, "yolo", site("YOLO"))
	e.model.script("yolo-all", script{
		steps: []step{
			{tool: "run_command", args: map[string]any{"command": `powershell -NoProfile -Command "Get-Content index.html"`}},
			{tool: "run_command", args: map[string]any{"command": "touch made.txt"}},
			{tool: "run_command", args: map[string]any{"command": "sudo touch blocked.txt"}},
		},
		reply: "Ran all three.",
	})
	p := e.open(t, dir)
	// As the switch on the Settings dialog's Approvals tab does.
	p.eval(`els.autoApproveInput.checked = true; els.autoApproveInput.dispatchEvent(new Event("change")); true`)
	p.send("[smoke:yolo-all] Read the page, then make a file")
	p.waitFor("the reply, with no command waiting for a Run click", `document.querySelector("#messages").textContent.includes("Ran all three.")`,
		`"pending cards: " + document.querySelectorAll("#messages .command-card.state-pending").length + ", notes: " + [...document.querySelectorAll("#messages .command-card-note")].map((n) => n.textContent).join(" | ")`)
	waitForFile(t, filepath.Join(dir, "made.txt"), "")
	if _, err := os.Stat(filepath.Join(dir, "blocked.txt")); err == nil {
		t.Error("YOLO ran a command the checker blocks (sudo)")
	}
}

// reopenChat shows the chat again from its saved events, as when it is
// reopened, and returns the saved events' types, for a failure. The server
// saves a run's events as it ends, which can be after the reply shows, so it
// waits until a command's result is among them.
func reopenChat(p *page) string {
	return p.text(`(async () => {
  const url = "/api/agent?session=" + encodeURIComponent(currentSessionId) + "&agent=" + encodeURIComponent(currentAgentId);
  let types = "";
  for (let i = 0; i < 100; i++) {
    const turns = (await (await fetch(url)).json()).events || [];
    types = turns.map((evs) => (evs || []).map((e) => e.type + ":" + (e.name || "")).join(",")).join(" / ");
    if (turns.some((evs) => (evs || []).some((e) => e.type === "tool_result" && e.name === "run_command"))) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  clearChatUI();
  await restoreChatFromAgent(currentAgentId, { adoptProject: false });
  return types;
})()`)
}

// cancelledCommandCard is true when the chat has exactly one command card,
// titled "Didn't run touch …", and it says Cancelled.
// failedCommandCardWithOutput is true when the chat has exactly one command
// card, titled "Ran touch …", it says Failed, and its output, shown once the
// turn's folded steps are opened, has the shell's "No such file or
// directory". A settled card once kept its running title, "Running Touch".
// commandCards describes the command cards, for a failure.
const (
	failedCommandCardWithOutput = `(() => {
  document.querySelectorAll("#messages .trace-fold:not(.open) > .trace-toggle").forEach((b) => b.click());
  const cards = [...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")];
  const panel = cards[0]?.querySelector(".command-output-panel");
  return cards.length === 1 && cards[0].classList.contains("is-error") &&
    /^Ran touch /.test(cards[0].querySelector(".command-card-title")?.textContent.trim()) &&
    cards[0].querySelector(".change-badge")?.textContent.trim() === "Failed" &&
    !!panel && !!panel.offsetParent && panel.textContent.includes("No such file or directory");
})()`
	cancelledCommandCard = `(() => {
  const cards = [...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")];
  return cards.length === 1 && cards[0].classList.contains("state-cancelled") &&
    /^Didn't run touch /.test(cards[0].querySelector(".command-card-title")?.textContent.trim()) &&
    cards[0].querySelector(".change-badge")?.textContent.trim() === "Cancelled";
})()`
	commandCards = `[...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")]
  .map(c => c.className + ": " + c.textContent.replace(/\s+/g, " ").trim()).join(" | ") || "none"`
)

// A command that runs without asking (it only reads) gets a card of its own
// with its result, and the "Waiting for command approval..." row shown while
// SpinUI decided goes; it used to stay, spinning, after the run. The command
// before it, which asked and was run, keeps its own card.
func TestCommandThatDoesNotAskLeavesNoWaitingRow(t *testing.T) {
	e := start(t)
	dir := e.project(t, "no-ask", site("No Ask"))
	e.model.script("no-ask", script{
		steps: []step{
			{tool: "run_command", args: map[string]any{"command": "touch made.txt"}},
			{tool: "run_command", args: map[string]any{"command": "cat missing-file.txt"}},
		},
		reply: "Made one file; the other isn't there.",
	})
	p := e.open(t, dir)
	p.send("[smoke:no-ask] Make made.txt, then show missing-file.txt")
	p.waitFor("the command's Run button", visible("#messages .command-card .cmd-inline.run"))
	p.click("#messages .command-card .cmd-inline.run")
	p.waitFor("the reply", `document.querySelector("#messages").textContent.includes("Made one file; the other isn't there.")`)
	waitForFile(t, filepath.Join(dir, "made.txt"), "")

	cards := `[...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")]`
	ok := p.text(`String(` + cards + `.length === 2 && ` +
		cards + `[0].classList.contains("is-success") && ` +
		cards + `[1].classList.contains("is-error") && ` + cards + `[1].textContent.includes("No such file"))`)
	if ok != "true" {
		t.Errorf("want touch's card Done and cat's own card Failed with its output, got: %s", p.text(commandCards))
	}
	waiting := `[...document.querySelectorAll("#messages .activity-item.pending")]
  .filter(el => el.textContent.includes("command approval")).length`
	if got := p.text(`String(` + waiting + `)`); got != "0" {
		t.Errorf("%s \"Waiting for command approval\" rows are left after the run", got)
	}
}

// Each Settings tab shows its own panel, and Done closes the dialog.
func TestSettingsTabsShowTheirPanels(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "settings", site("Settings")))
	p.click("#settingsButton")
	p.waitFor("the Settings dialog", `document.querySelector("#settingsDialog").open`)
	tabs := []string{"model", "general", "appearance", "websearch", "mcp", "skills"}
	for _, tab := range tabs {
		p.click("#settingsTab-" + tab)
		p.waitFor("the "+tab+" panel", visible("#settingsPanel-"+tab))
		for _, other := range tabs {
			if other != tab && p.text(fmt.Sprintf(`String(%s)`, visible("#settingsPanel-"+other))) == "true" {
				t.Errorf("with the %s tab picked, the %s panel shows too", tab, other)
			}
		}
	}
	p.click("#settingsDoneButton")
	p.waitFor("the Settings dialog to close", `!document.querySelector("#settingsDialog").open`)
}

// The terminal is a real shell in the project: a command's output shows, a
// command that asks a question gets its answer, and the chat's Run buttons
// type into it.
func TestTerminalRunsACommand(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "terminal", site("Terminal")))
	p.click("#terminalTabButton")
	p.waitFor("the terminal's shell", terminalStarted)
	typeInTerminal(p, "echo smoke-$((40+2))")
	p.waitFor("the command's output", terminalShows("smoke-42"))

	// The question is built by printf, so it can't be the typed line's echo.
	typeInTerminal(p, `read -p "$(printf 'Na%s? ' me)" name; echo "hi-$name-end"`)
	p.waitFor("the question", terminalShows("Name? "))
	typeInTerminal(p, "Ada")
	p.waitFor("the answer", terminalShows("hi-Ada-end"))

	p.eval(`runCommandInTerminal("echo run-button-$((1+2))")`)
	p.waitFor("the Run button's command", terminalShows("run-button-3"))

	// Ctrl+C stops a running command, and a stopped command isn't a problem.
	typeInTerminal(p, "sleep 30")
	p.waitFor("sleep to be running", `getActiveTerminal().busy && getActiveTerminal().command === "sleep 30"`)
	pressCtrlC(p)
	p.waitFor("sleep to stop", `!getActiveTerminal().busy`)
	if n := p.text(`String(problems.length)`); n != "0" {
		t.Errorf("%s problems after Ctrl+C, want 0: %s", n, p.text(`JSON.stringify(problems)`))
	}
}

// pressCtrlC presses Ctrl+C in whatever has focus, as a keyboard does.
func pressCtrlC(p *page) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, typ := range []string{"keyDown", "keyUp"} {
		params := map[string]any{"type": typ, "key": "c", "code": "KeyC", "windowsVirtualKeyCode": 67, "modifiers": 2}
		if _, err := p.p.Call(ctx, "Input.dispatchKeyEvent", params); err != nil {
			p.t.Fatal(err)
		}
	}
}

// A command that fails in the terminal becomes a problem, and one that makes
// a file shows it in the explorer.
func TestTerminalFailedCommandIsAProblem(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "terminal-problem", site("Terminal Problem")))
	p.click("#terminalTabButton")
	p.waitFor("the terminal's shell", terminalStarted)
	typeInTerminal(p, "ls no-such-file")
	p.waitFor("the failure in Problems", `problems.some((p) =>
		p.source.startsWith("Terminal 1: ls no-such-file (exit ") && /no-such-file/.test(p.message))`)

	typeInTerminal(p, "touch made-in-terminal.txt")
	p.waitFor("the new file in the explorer", visible(`#explorerTree [data-path="made-in-terminal.txt"]`))
	if n := p.text(`String(problems.length)`); n != "1" {
		t.Errorf("%s problems, want just the failed ls: %s", n, p.text(`JSON.stringify(problems)`))
	}
}

// The shell outlives the page: after a reload the terminal is the same shell,
// with what it showed before.
func TestTerminalSurvivesAReload(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "terminal-reload", site("Terminal Reload")))
	p.click("#terminalTabButton")
	p.waitFor("the terminal's shell", terminalStarted)
	typeInTerminal(p, "export SMOKE_MARK=kept-$((20+1))")
	typeInTerminal(p, "echo before-$((40+2))")
	p.waitFor("the command's output", terminalShows("before-42"))
	id := p.text(`getActiveTerminal().id`)

	// The old page stays up until the new one replaces it, and on a slow
	// machine that's long enough for every check below to pass on it. So
	// mark it, and wait for a page without the mark.
	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the IDE to start again", `!window.smokeBeforeReload && document.readyState === "complete" &&
		typeof getActiveTerminal === "function" && !!document.querySelector("#explorerTree [data-path='index.html']")`)
	p.quiet(500 * time.Millisecond)
	p.click("#terminalTabButton")
	p.waitFor("the earlier output, replayed", terminalShows("before-42"),
		fmt.Sprintf(`"before the reload the shell was %s; " + `, id)+terminalStateJS)
	if got := p.text(`getActiveTerminal().id`); got != id {
		t.Errorf("after the reload the terminal's shell is %q, want the same one, %q", got, id)
	}
	typeInTerminal(p, "echo $SMOKE_MARK")
	p.waitFor("the shell's variable, still set", terminalShows("kept-21\n"))
}

// terminalStarted is true once the active terminal is attached to its shell.
const terminalStarted = `(() => {
  const term = getActiveTerminal();
  return !!term?.id && term.socket?.readyState === WebSocket.OPEN && !term.replaying;
})()`

// terminalStateJS describes the active terminal: its shell, its socket and
// the end of what it shows.
const terminalStateJS = `(() => {
  const term = getActiveTerminal();
  if (!term) return "there's no terminal";
  const buffer = term.xterm?.buffer.active;
  let text = "";
  if (buffer) for (let y = 0; y < buffer.length; y++) text += buffer.getLine(y).translateToString(true) + "\n";
  const socket = term.socket ? ["connecting", "open", "closing", "closed"][term.socket.readyState] : "none";
  return "now it's " + JSON.stringify(term.id) + ", its socket is " + socket +
    (term.replaying ? ", replaying" : "") + (term.ended ? ", ended" : "") + (term.taken ? ", taken" : "") +
    ", and it shows " + JSON.stringify(text.trim().slice(-300));
})()`

// terminalShows is true when the active terminal's text has s.
func terminalShows(s string) string {
	return fmt.Sprintf(`(() => {
  const buffer = getActiveTerminal()?.xterm?.buffer.active;
  if (!buffer) return false;
  let text = "";
  for (let y = 0; y < buffer.length; y++) text += buffer.getLine(y).translateToString(true) + "\n";
  return text.includes(%q);
})()`, s)
}

// typeInTerminal types line into the active terminal and presses Enter.
func typeInTerminal(p *page, line string) {
	p.t.Helper()
	p.typeInto("#terminalMain .terminal-instance:not(.hidden) .xterm-helper-textarea", line)
	p.press("Enter")
}

// The preview shows the project's page.
func TestPreviewShowsThePage(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "preview", site("Preview Smoke")))
	p.click("#previewTabButton")
	p.waitFor("the preview to load", `document.querySelector("#previewFrame").src.startsWith("http") &&
		document.querySelector("#previewLoading").classList.contains("hidden") &&
		document.querySelector("#previewError").classList.contains("hidden")`)
	src := p.text(`document.querySelector("#previewFrame").src`)
	if title := waitForFrameTitle(p, src, "Preview Smoke"); title != "Preview Smoke" {
		t.Errorf("the preview's title is %q, want %q (preview at %s)", title, "Preview Smoke", src)
	}
}

// waitForFrameTitle waits up to 10s for the frame at src to have the title
// want, and returns the title it has.
func waitForFrameTitle(p *page, src, want string) string {
	p.t.Helper()
	var title string
	for i := 0; i < 100 && title != want; i++ {
		title = p.frameText(src, "document.title")
		if title != want {
			p.eval(`new Promise(r => setTimeout(r, 100))`)
		}
	}
	return title
}

// previewShown is true when the preview frame shows a page.
const previewShown = `document.querySelector("#previewFrame").src.startsWith("http") &&
	document.querySelector("#previewLoading").classList.contains("hidden") &&
	document.querySelector("#previewError").classList.contains("hidden")`

// The preview's toolbar: the address follows the page and goes where you
// type, reload stays on the page, and the width and zoom fit the frame
// under the toolbar.
func TestPreviewToolbar(t *testing.T) {
	e := start(t)
	files := site("Toolbar Home")
	files["about.html"] = "<!doctype html>\n<html><head><title>About Page</title></head>" +
		"<body><a id=\"home\" href=\"index.html\">Home</a></body></html>\n"
	dir := e.project(t, "toolbar", files)
	p := e.open(t, dir)
	p.click("#previewTabButton")
	p.waitFor("the preview and its toolbar", visible("#previewToolbar")+" && "+previewShown)
	p.waitFor("the address to show /", `document.querySelector("#previewAddressInput").value === "/"`)

	p.retype("#previewAddressInput", "/about.html")
	p.press("Enter")
	p.waitFor("the about page", `document.querySelector("#previewFrame").src.endsWith("/about.html")`,
		`"the address is " + JSON.stringify(document.querySelector("#previewAddressInput").value) +
  " and the frame shows " + document.querySelector("#previewFrame").src`)
	about := p.text(`document.querySelector("#previewFrame").src`)
	if title := waitForFrameTitle(p, about, "About Page"); title != "About Page" {
		t.Fatalf("after going to /about.html, the preview's title is %q", title)
	}

	// A link the page follows itself moves the address too.
	p.frameText(about, `(document.querySelector("#home").click(), "clicked")`)
	p.waitFor("the address to follow the page", `document.querySelector("#previewAddressInput").value === "/index.html"`)

	// Reload shows the page's new content, on the same page. The address is
	// a path on the preview's own site, extra slashes and all: "//about.html"
	// once sent the frame to http://about.html/.
	p.retype("#previewAddressInput", "//about.html")
	p.press("Enter")
	if title := waitForFrameTitle(p, about, "About Page"); title != "About Page" {
		t.Fatalf("back on /about.html (typed //about.html), the preview's title is %q; the frame shows %s",
			title, p.text(`document.querySelector("#previewFrame").src`))
	}
	if err := os.WriteFile(filepath.Join(dir, "about.html"), []byte("<!doctype html>\n<title>About Again</title>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.click("#previewReloadButton")
	if title := waitForFrameTitle(p, about, "About Again"); title != "About Again" {
		t.Errorf("after reload, the preview's title is %q, want %q", title, "About Again")
	}
	if got := p.text(`document.querySelector("#previewAddressInput").value`); got != "/about.html" {
		t.Errorf("after reload, the address is %q, want /about.html", got)
	}

	// Mobile is 375 pixels wide, on a canvas a little under the toolbar;
	// two zoom steps out show it at half size, and no further; Desktop at
	// 50% still fills the pane; the percentage puts the zoom back.
	frame := `document.querySelector("#previewFrame")`
	p.click(`[data-preview-device="mobile"]`)
	p.waitFor("a 375-pixel frame under the toolbar", `(() => {
  const f = `+frame+`, r = f.getBoundingClientRect();
  const bar = document.querySelector("#previewToolbar").getBoundingClientRect();
  return f.offsetWidth === 375 && Math.round(r.width) === 375 && r.top - bar.bottom >= 1 && r.top - bar.bottom <= 24;
})()`)
	p.click("#previewZoomOutButton")
	p.click("#previewZoomOutButton")
	p.waitFor("the frame at half size", frame+`.offsetWidth === 375 && Math.round(`+frame+`.getBoundingClientRect().width) === 188`)
	zoomState := `[document.querySelector("#previewZoomResetButton").textContent,
  document.querySelector("#previewZoomOutButton").disabled ? "can't zoom out" : "can zoom out"].join(", ")`
	if got := p.text(zoomState); got != "50%, can't zoom out" {
		t.Errorf("at the smallest zoom the stepper shows %q", got)
	}
	p.click(`[data-preview-device="desktop"]`)
	p.waitFor("the frame filling the pane", `(() => {
  const f = `+frame+`.getBoundingClientRect(), pane = document.querySelector("#editorShell").getBoundingClientRect();
  return Math.abs(f.width - pane.width) < 1 && Math.abs(f.left - pane.left) < 1 && Math.abs(f.bottom - pane.bottom) < 1;
})()`)
	p.click("#previewZoomResetButton")
	p.waitFor("the zoom back at 100%", `getComputedStyle(document.querySelector("#editorShell")).getPropertyValue("--preview-zoom").trim() === "1"`)
	if got := p.text(zoomState); got != "100%, can zoom out" {
		t.Errorf("after the reset the stepper shows %q", got)
	}

	// Tablet in a 700-pixel pane is shrunk to fit, with 20 pixels each
	// side, and still 768 pixels wide to the page; the stepper shows the
	// size it's drawn at and won't zoom past it. It refits when the pane
	// narrows, and zooming out below the fit works as usual.
	shell := `document.querySelector("#editorShell")`
	fitsAt := func(percent int) string {
		return fmt.Sprintf(`(() => {
  const f = %s, r = f.getBoundingClientRect(), pane = %s.getBoundingClientRect();
  return f.offsetWidth === 768 && Math.abs(r.width - 768 * %d / 100) < 8 &&
    r.left >= pane.left + 19 && r.right <= pane.right - 19;
})()`, frame, shell, percent)
	}
	stepper := `[document.querySelector("#previewZoomResetButton").textContent.trim(),
  document.querySelector("#previewZoomResetButton").classList.contains("is-fitted") ? "fitted" : "not fitted",
  document.querySelector("#previewZoomInButton").disabled ? "can't zoom in" : "can zoom in"].join(", ")`
	frameSize := `(() => { const r = ` + frame + `.getBoundingClientRect(); return Math.round(r.width) + " wide at " + Math.round(r.left - ` + shell + `.getBoundingClientRect().left); })()`
	p.eval(shell + `.style.width = "700px"`)
	p.click(`[data-preview-device="tablet"]`)
	p.waitFor("the tablet shrunk to fit a 700-pixel pane", fitsAt(86), frameSize)
	if got := p.text(stepper); got != "86%, fitted, can't zoom in" {
		t.Errorf("with the tablet shrunk to fit, the stepper shows %q", got)
	}
	p.eval(shell + `.style.width = "500px"`)
	p.waitFor("the tablet refitted to a 500-pixel pane", fitsAt(60), frameSize)
	p.click("#previewZoomOutButton")
	p.waitFor("the tablet at 50%", fitsAt(50), frameSize)
	if got := p.text(stepper); got != "50%, not fitted, can zoom in" {
		t.Errorf("zoomed out below the fit, the stepper shows %q", got)
	}
	p.click("#previewZoomInButton")
	p.waitFor("the tablet back at the fit", fitsAt(60), frameSize)
	p.eval(shell + `.style.width = ""`)
	p.click(`[data-preview-device="desktop"]`)
	p.click("#previewZoomResetButton")
	p.waitFor("the frame filling the pane again", `(() => {
  const f = `+frame+`.getBoundingClientRect(), pane = `+shell+`.getBoundingClientRect();
  return Math.abs(f.width - pane.width) < 1 && Math.abs(f.left - pane.left) < 1;
})()`)

	// One open-in-a-tab button at a time: the toolbar's in the Preview
	// view, the header's elsewhere.
	newTabButtons := `[...document.querySelectorAll("#openPreviewButton, #previewOpenTabButton")].filter((b) => b.offsetParent).map((b) => "#" + b.id).join(" ")`
	if got := p.text(newTabButtons); got != "#previewOpenTabButton" {
		t.Errorf("in the Preview view the open-in-a-tab buttons showing are %q", got)
	}
	p.click("#editorTabButton")
	p.waitFor("the editor", visible("#codeEditor"))
	if got := p.text(newTabButtons); got != "#openPreviewButton" {
		t.Errorf("in the Editor view the open-in-a-tab buttons showing are %q", got)
	}
}

// A page's errors show over the preview and in Problems, and Fix with agent
// sends them to the agent, from either place.
func TestPreviewErrorsGoToTheAgent(t *testing.T) {
	e := start(t)
	files := site("Broken")
	files["index.html"] = strings.Replace(files["index.html"], "</body>",
		"  <script>console.error(\"smoke-logged\"); throw new Error(\"smoke-boom\");</script>\n</body>", 1)
	p := e.open(t, e.project(t, "broken", files))
	p.click("#previewTabButton")
	p.waitFor("the error bar", visible("#previewErrorBar")+
		` && document.querySelector("#previewErrorBarText").textContent.startsWith("2 errors")`)
	bar := p.text(`document.querySelector("#previewErrorBarText").title`)
	for _, want := range []string{"smoke-logged", "Uncaught Error: smoke-boom (index.html:"} {
		if !strings.Contains(bar, want) {
			t.Errorf("the error bar's errors don't include %q:\n%s", want, bar)
		}
	}
	if p.text(`String(problems.filter(p => p.source === "Preview" && /smoke-(logged|boom)/.test(p.message)).length)`) != "2" {
		t.Errorf("Problems doesn't have the page's 2 errors: %s", p.text(`JSON.stringify(problems)`))
	}

	p.click("#previewFixButton")
	p.waitFor("the fix request and its reply", `(() => {
  const chat = document.querySelector("#messages").textContent;
  return chat.includes("Fix these errors in the preview, on /") && chat.includes("smoke-boom") &&
    chat.includes("There's no script for this message.");
})()`)
	p.waitFor("the error bar to go", `!(`+visible("#previewErrorBar")+`)`)

	p.click("#terminalTabButton")
	p.click(`#panelTabs [data-panel="problems"]`)
	p.waitFor("Problems' Fix with agent", visible("#problemsFixButton")+` && !document.querySelector("#problemsFixButton").disabled`)
	p.click("#problemsFixButton")
	p.waitFor("the problems in the chat", `(() => {
  const chat = document.querySelector("#messages").textContent;
  return chat.includes("Fix these problems:") && chat.includes("Error from Preview: smoke-logged");
})()`)
}

// The Brain, Memory and Usage panels open and show something.
func TestBottomPanelsOpen(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "panels", site("Panels")))
	p.click("#terminalTabButton")
	for _, panel := range []string{"brain", "memory", "usage"} {
		p.click(fmt.Sprintf(`#panelTabs [data-panel=%q]`, panel))
		id := "#panel" + string(panel[0]-'a'+'A') + panel[1:]
		p.waitFor("the "+panel+" panel", visible(id)+` && document.querySelector("`+id+`").textContent.trim().length > 0`)
	}
}
