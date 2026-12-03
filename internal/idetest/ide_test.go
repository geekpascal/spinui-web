package idetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
		t.Errorf(`the failed command's card isn't "Run touch", Failed, with its output: %s`, p.text(commandCards))
	}

	saved := reopenChat(p)
	p.waitFor("the reopened chat's reply", `document.querySelector("#messages").textContent.includes("The folder isn't there.")`)
	if p.text(`String(`+failedCommandCardWithOutput+`)`) != "true" {
		t.Errorf(`in the reopened chat, the failed command's card isn't "Run touch", Failed, with its output: %s`+"\nthe saved events: %s", p.text(commandCards), saved)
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
// titled "Run touch", and it says Cancelled. failedCommandCardWithOutput is
// true when the chat has exactly one command card, titled "Run touch", it
// says Failed, and its output, shown, has the shell's "No such file or
// directory". A settled card once kept its running title, "Running Touch".
// commandCards describes the command cards, for a failure.
const (
	failedCommandCardWithOutput = `(() => {
  const cards = [...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")];
  const panel = cards[0]?.querySelector(".command-output-panel");
  return cards.length === 1 && cards[0].classList.contains("is-error") &&
    cards[0].querySelector(".command-card-title")?.textContent.trim() === "Run touch" &&
    cards[0].querySelector(".change-badge")?.textContent.trim() === "Failed" &&
    !!panel && !!panel.offsetParent && panel.textContent.includes("No such file or directory");
})()`
	cancelledCommandCard = `(() => {
  const cards = [...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")];
  return cards.length === 1 && cards[0].classList.contains("state-cancelled") &&
    cards[0].querySelector(".command-card-title")?.textContent.trim() === "Run touch" &&
    cards[0].querySelector(".change-badge")?.textContent.trim() === "Cancelled";
})()`
	commandCards = `[...document.querySelectorAll("#messages .command-card:not(.tool-approval-card)")]
  .map(c => c.className + ": " + c.textContent.replace(/\s+/g, " ").trim()).join(" | ") || "none"`
)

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

	p.eval(`document.querySelector("#previewAddressInput").value = ""`)
	p.typeInto("#previewAddressInput", "/about.html")
	p.press("Enter")
	p.waitFor("the about page", `document.querySelector("#previewFrame").src.endsWith("/about.html")`)
	about := p.text(`document.querySelector("#previewFrame").src`)
	if title := waitForFrameTitle(p, about, "About Page"); title != "About Page" {
		t.Fatalf("after going to /about.html, the preview's title is %q", title)
	}

	// A link the page follows itself moves the address too.
	p.frameText(about, `(document.querySelector("#home").click(), "clicked")`)
	p.waitFor("the address to follow the page", `document.querySelector("#previewAddressInput").value === "/index.html"`)

	// Reload shows the page's new content, on the same page.
	p.eval(`document.querySelector("#previewAddressInput").value = ""`)
	p.typeInto("#previewAddressInput", "/about.html")
	p.press("Enter")
	if title := waitForFrameTitle(p, about, "About Page"); title != "About Page" {
		t.Fatalf("back on /about.html, the preview's title is %q", title)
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

	// Mobile is 375 pixels wide, under the toolbar; at 50% it shows half
	// size; Desktop at 50% still fills the pane.
	frame := `document.querySelector("#previewFrame")`
	p.click(`[data-preview-device="mobile"]`)
	p.waitFor("a 375-pixel frame under the toolbar", `(() => {
  const f = `+frame+`, r = f.getBoundingClientRect();
  const bar = document.querySelector("#previewToolbar").getBoundingClientRect();
  return f.offsetWidth === 375 && Math.round(r.width) === 375 && Math.abs(r.top - bar.bottom) < 1;
})()`)
	p.eval(`(() => {
  const zoom = document.querySelector("#previewZoomSelect");
  zoom.value = "0.5";
  zoom.dispatchEvent(new Event("change"));
})()`)
	p.waitFor("the frame at half size", frame+`.offsetWidth === 375 && Math.round(`+frame+`.getBoundingClientRect().width) === 188`)
	p.click(`[data-preview-device="desktop"]`)
	p.waitFor("the frame filling the pane", `(() => {
  const f = `+frame+`.getBoundingClientRect(), pane = document.querySelector("#editorShell").getBoundingClientRect();
  return Math.abs(f.width - pane.width) < 1 && Math.abs(f.left - pane.left) < 1 && Math.abs(f.bottom - pane.bottom) < 1;
})()`)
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
