package idetest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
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
		document.querySelector("#codeEditor").value.includes("<h1>Opens</h1>")`)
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
		document.querySelector("#codeEditor").value.includes("font-family")`)
	p.eval(`(() => {
  const ed = document.querySelector("#codeEditor");
  ed.focus();
  ed.setSelectionRange(ed.value.length, ed.value.length);
})()`)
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

	// Shown again from the saved events, as when the chat is reopened. The
	// server saves a run's events as it ends, which can be after the reply
	// shows, so wait until the command's result is among them.
	saved := p.text(`(async () => {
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
	p.waitFor("the reopened chat's reply", `document.querySelector("#messages").textContent.includes("OK, I left the file and the skill alone.")`)
	if p.text(`String(`+cancelledCommandCard+`)`) != "true" {
		t.Errorf("in the reopened chat, the command card doesn't say Cancelled: %s\nthe saved events: %s", p.text(commandCards), saved)
	}
}

// cancelledCommandCard is true when the chat has exactly one command card and
// it says Cancelled. commandCards describes the command cards, for a failure.
const (
	cancelledCommandCard = `(() => {
  const cards = [...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")];
  return cards.length === 1 && cards[0].classList.contains("state-cancelled") &&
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
	tabs := []string{"model", "general", "websearch", "mcp", "skills"}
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

// The terminal runs a command in the project and shows its output.
func TestTerminalRunsACommand(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "terminal", site("Terminal")))
	p.click("#terminalTabButton")
	p.waitFor("the terminal's input", visible("#panelTerminal .terminal-input"))
	p.typeInto("#panelTerminal .terminal-input", "echo smoke-terminal-ok")
	p.press("Enter")
	// The command line shows it once and its output once more.
	p.waitFor("the command's output", `document.querySelector("#terminalMain").textContent.split("smoke-terminal-ok").length - 1 >= 2`)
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
	var title string
	for i := 0; i < 100 && title != "Preview Smoke"; i++ {
		title = p.frameText(src, "document.title")
		if title != "Preview Smoke" {
			p.eval(`new Promise(r => setTimeout(r, 100))`)
		}
	}
	if title != "Preview Smoke" {
		t.Errorf("the preview's title is %q, want %q (preview at %s)", title, "Preview Smoke", src)
	}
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
