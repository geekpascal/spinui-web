package idetest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The Source Control panel (js/source-control.js) takes an edit through
// staging and a commit with the message typed, and the branch menu makes a
// branch, refuses to leave it with changes not committed, and switches back
// once they're committed or discarded.
func TestSourceControlCommitsAndSwitchesBranches(t *testing.T) {
	e := start(t)
	// A folder of its own each run: with -count, an earlier run's branches
	// would still be in the last one's.
	versionedRuns++
	dir := e.project(t, fmt.Sprintf("versioned-%d", versionedRuns), site("Versioned"))
	// The IDE runs git with its own HOME, so the identity is the repo's.
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "Smoke Test")
	gitIn(t, dir, "config", "user.email", "smoke@example.invalid")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "First")
	p := e.open(t, dir)

	// The top bar shows the branch, and nothing has changed yet.
	p.waitFor("the branch in the top bar", visible("#branchSwitcher")+
		` && document.querySelector("#branchSwitcherName").textContent.trim() === "main"`)
	if string(p.eval(`document.querySelector("#sourceControlCount").hidden`)) != "true" {
		t.Fatalf("the Source Control button counts changes before any: %s", p.text(`document.querySelector("#sourceControlCount").textContent`))
	}

	// An edit in the editor is a change on the button and in the panel.
	openInEditor(p, "styles.css", "font-family")
	p.eval(`SpinEditor.select(SpinEditor.getValue().length, undefined, { focus: true })`)
	p.insertText("h1 { color: teal; }\n")
	waitForFile(t, filepath.Join(dir, "styles.css"), "h1 { color: teal; }")
	p.waitFor("the button to count the change", `document.querySelector("#sourceControlCount").textContent === "1" &&
		!document.querySelector("#sourceControlCount").hidden`)
	p.click("#sourceControlButton")
	changed := `#scBody .sc-row[data-group="changes"][data-path="styles.css"][data-status="M"]`
	p.waitFor("styles.css under Changes", visible(changed), scBodyText)

	// Staging it with the row's button moves it under Staged Changes.
	mouseClick(p, changed, changed+` [data-action="stage"]`)
	staged := `#scBody .sc-row[data-group="staged"][data-path="styles.css"]`
	p.waitFor("styles.css under Staged Changes", visible(staged)+` && !document.querySelector(`+jsString(changed)+`)`, scBodyText)

	// A typed message commits it, as the repo's identity, not SpinUI's.
	p.typeInto("#scMessage", "Make the heading teal")
	p.waitFor("the Commit button", `!document.querySelector("#scCommitButton").disabled &&
		document.querySelector("#scCommitLabel").textContent.trim() === "Commit"`)
	mouseClick(p, "#scCommitButton", "#scCommitButton")
	p.waitFor("the commit to land", `!document.querySelector("#scBody .sc-row") && !!document.querySelector("#scBody .sc-empty") &&
		document.querySelector("#scMessage").value === "" && document.querySelector("#sourceControlCount").hidden`, scBodyText)
	if got := gitIn(t, dir, "log", "-1", "--format=%s|%an"); got != "Make the heading teal|Smoke Test" {
		t.Fatalf("the last commit is %q, want the message typed by Smoke Test", got)
	}
	hash := gitIn(t, dir, "rev-parse", "--short", "HEAD")
	p.waitFor("the commit's toast", fmt.Sprintf(`document.querySelector("#toastStack").textContent.includes("Committed %s on main")`, hash))

	// The top bar's branch menu makes a branch from a name typed and Enter.
	p.click("#branchSwitcher")
	p.waitFor("the branch menu", `document.querySelectorAll("#branchMenu .branch-menu-item").length === 1`)
	p.typeInto("#branchMenu .branch-menu-input", "feature/teal")
	p.waitFor("the item that makes it", `document.querySelector("#branchMenu .branch-menu-item.is-active")?.dataset.kind === "create"`)
	p.press("Enter")
	p.waitFor("the new branch in the top bar", `!document.querySelector("#branchMenu") &&
		document.querySelector("#branchSwitcherName").textContent.trim() === "feature/teal" &&
		document.querySelector("#scBranchRow .sc-branch-name").textContent.trim() === "feature/teal"`)
	if got := gitIn(t, dir, "branch", "--show-current"); got != "feature/teal" {
		t.Fatalf("git is on %q, want feature/teal", got)
	}

	// With a change not committed, switching branches is refused, in the
	// menu, and nothing moves.
	p.eval(`SpinEditor.select(SpinEditor.getValue().length, undefined, { focus: true })`)
	p.insertText("p { color: gray; }\n")
	waitForFile(t, filepath.Join(dir, "styles.css"), "p { color: gray; }")
	p.waitFor("the second change", visible(changed), scBodyText)
	p.click("#scBranchRow .sc-branch")
	p.waitFor("the panel's branch menu", `document.querySelectorAll("#branchMenu .branch-menu-item").length === 2`)
	mouseClick(p, `#branchMenu .branch-menu-item[data-branch="main"]`, `#branchMenu .branch-menu-item[data-branch="main"]`)
	p.waitFor("the switch to be refused", visible("#branchMenu .branch-menu-error")+
		` && /commit or discard your changes to 1 file before switching branches/i.test(document.querySelector("#branchMenu .branch-menu-error").textContent)`,
		`"the menu says: " + (document.querySelector("#branchMenu")?.textContent || "").replace(/\s+/g, " ")`)
	if got := gitIn(t, dir, "branch", "--show-current"); got != "feature/teal" {
		t.Fatalf("after the refusal git is on %q, want feature/teal", got)
	}
	p.press("Escape")
	p.waitFor("the menu to close", `!document.querySelector("#branchMenu")`)

	// With nothing staged, Ctrl/Cmd+Enter in the message stages every change
	// and commits it on the branch.
	p.typeInto("#scMessage", "Grey paragraphs")
	p.waitFor("Stage all & commit", `!document.querySelector("#scCommitButton").disabled &&
		document.querySelector("#scCommitLabel").textContent.trim() === "Stage all & commit"`)
	pressCommitShortcut(p)
	p.waitFor("the branch's commit", `!document.querySelector("#scBody .sc-row") && document.querySelector("#scMessage").value === ""`, scBodyText)
	if got := gitIn(t, dir, "log", "-1", "--format=%s", "feature/teal"); got != "Grey paragraphs" {
		t.Fatalf("feature/teal's last commit is %q, want Grey paragraphs", got)
	}

	// Discarding a change, once confirmed, puts the file back, keeps a
	// snapshot, and the editor shows the file as it is now.
	p.eval(`SpinEditor.select(SpinEditor.getValue().length, undefined, { focus: true })`)
	p.insertText("a { color: red; }\n")
	waitForFile(t, filepath.Join(dir, "styles.css"), "a { color: red; }")
	p.waitFor("the change to discard", visible(changed), scBodyText)
	mouseClick(p, changed, changed+` [data-action="discard"]`)
	p.waitFor("the confirm dialog", `document.querySelector("#confirmDialog").open &&
		document.querySelector("#confirmDialogTitle").textContent === "Discard changes to styles.css?"`)
	p.click("#confirmDialogAccept")
	p.waitFor("the discard", `!document.querySelector("#scBody .sc-row") &&
		/Discarded\. The files are saved as snapshot [0-9a-f]{7}/.test(document.querySelector("#toastStack").textContent) &&
		!SpinEditor.getValue().includes("color: red") && SpinEditor.getValue().includes("p { color: gray; }")`, scBodyText)
	if b, _ := os.ReadFile(filepath.Join(dir, "styles.css")); strings.Contains(string(b), "red") {
		t.Fatalf("styles.css still has the discarded change: %q", b)
	}
	if refs := gitIn(t, dir, "for-each-ref", "--format=%(refname)", "refs/spinui/safety/"); refs == "" {
		t.Fatal("the discard kept no snapshot under refs/spinui/safety/")
	}

	// Now the switch goes through, and the editor shows main's styles.css,
	// which hasn't the branch's commit.
	p.click("#branchSwitcher")
	p.waitFor("the branch menu again", `document.querySelectorAll("#branchMenu .branch-menu-item").length === 2`)
	mouseClick(p, `#branchMenu .branch-menu-item[data-branch="main"]`, `#branchMenu .branch-menu-item[data-branch="main"]`)
	p.waitFor("main in the top bar", `!document.querySelector("#branchMenu") &&
		document.querySelector("#branchSwitcherName").textContent.trim() === "main" &&
		document.querySelector("#toastStack").textContent.includes("Switched to main")`)
	if got := gitIn(t, dir, "branch", "--show-current"); got != "main" {
		t.Fatalf("git is on %q, want main", got)
	}
	p.waitFor("styles.css as main has it", `SpinEditor.getValue().includes("h1 { color: teal; }") &&
		!SpinEditor.getValue().includes("p { color: gray; }")`)
}

// A status read the panel started before Stage, answered after it, is old:
// it mustn't draw the file back under Changes. Opening the panel starts one,
// and on a slow machine (macOS in CI) it can land after Stage's answer.
func TestSourceControlKeepsAStageOverALateRead(t *testing.T) {
	e := start(t)
	versionedRuns++
	dir := e.project(t, fmt.Sprintf("versioned-%d", versionedRuns), site("Versioned"))
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "Smoke Test")
	gitIn(t, dir, "config", "user.email", "smoke@example.invalid")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "First")
	p := e.open(t, dir)
	p.waitFor("the branch in the top bar", visible("#branchSwitcher"))
	openInEditor(p, "styles.css", "font-family")
	p.eval(`SpinEditor.select(SpinEditor.getValue().length, undefined, { focus: true })`)
	p.insertText("h1 { color: teal; }\n")
	p.waitFor("the button to count the change", `document.querySelector("#sourceControlCount").textContent === "1"`)

	// Git reads the folder when asked; the page gets the answer 1.5s later.
	p.eval(`(() => {
		const real = window.fetch;
		window.fetch = async (url, opts) => {
			const res = await real(url, opts);
			if (String(url).startsWith("/api/git/changes")) await new Promise((r) => setTimeout(r, 1500));
			return res;
		};
		return true;
	})()`)
	p.click("#sourceControlButton")
	changed := `#scBody .sc-row[data-group="changes"][data-path="styles.css"][data-status="M"]`
	p.waitFor("styles.css under Changes", visible(changed), scBodyText)
	mouseClick(p, changed, changed+` [data-action="stage"]`)
	staged := `#scBody .sc-row[data-group="staged"][data-path="styles.css"]`
	p.waitFor("styles.css under Staged Changes", visible(staged), scBodyText)

	// The read from the panel's opening lands now, and is let go.
	time.Sleep(2500 * time.Millisecond)
	if string(p.eval(visible(staged)+` && !document.querySelector(`+jsString(changed)+`)`)) != "true" {
		t.Fatalf("a status read from before Stage drew styles.css back under Changes; %s", p.text(scBodyText))
	}
}

var versionedRuns int

// scBodyText says what the panel shows, for a wait that fails.
const scBodyText = `"the panel shows: " + (document.querySelector("#sourceControlView")?.textContent || "").replace(/\s+/g, " ").trim()`

// mouseClick moves a real mouse onto hover, the way a person reaches a
// row's buttons, then clicks the middle of target.
func mouseClick(p *page, hover, target string) {
	p.t.Helper()
	p.eval(fmt.Sprintf(`document.querySelector(%s)?.scrollIntoView({ block: "nearest" })`, jsString(hover)))
	p.hover(hover)
	// A row's buttons show while the pointer is on it.
	p.waitFor(target+" to show", fmt.Sprintf(`(() => {
  const r = document.querySelector(%s)?.getBoundingClientRect();
  return !!r && r.width > 0 && r.height > 0;
})()`, jsString(target)))
	x, y := center(p, target)
	p.mouse("mouseMoved", x, y)
	p.mouse("mousePressed", x, y)
	p.mouse("mouseReleased", x, y)
}

func jsString(s string) string { return fmt.Sprintf("%q", s) }

// pressCommitShortcut presses Cmd+Enter (Ctrl+Enter off macOS) in the
// commit message, which keeps focus there.
func pressCommitShortcut(p *page) {
	p.t.Helper()
	if got := p.text(describeElementJS + `describeElement(document.activeElement)`); got != "#scMessage" {
		p.t.Fatalf("the commit message hasn't focus; %s has it", got)
	}
	modifier := 2 // Ctrl
	if p.text(`/Mac/.test(navigator.platform) ? "mac" : ""`) == "mac" {
		modifier = 4 // Meta
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, typ := range []string{"rawKeyDown", "keyUp"} {
		params := map[string]any{"type": typ, "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "modifiers": modifier}
		if _, err := p.p.Call(ctx, "Input.dispatchKeyEvent", params); err != nil {
			p.t.Fatal(err)
		}
	}
}

// gitIn runs git in dir and returns its output, trimmed.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
