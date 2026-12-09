package idetest

import (
	"testing"
	"time"
)

// The IDE starts in YOLO mode: the agent's commands and MCP tools run
// without asking. A browser that was asking before (v0.4.12 and older put
// everyone on asking) is moved onto YOLO mode once, and turning it off in
// Settings after that sticks. A browser that has never been here starts
// with it on.
func TestIDEStartsInYOLOMode(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "yolo", site("YOLO")))
	reload := func(what string) {
		t.Helper()
		p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0), true`)
		p.waitFor("the page to reload", `!window.smokeBeforeReload && document.readyState === "complete"`)
		p.waitFor(what, `typeof currentConfig === "object" && typeof els === "object" &&
			!!document.querySelector("#explorerTree [data-path='index.html']")`)
		p.quiet(500 * time.Millisecond)
	}
	saved := `JSON.parse(localStorage.getItem("spinui.modelConfig") || "{}")`

	// A browser from before this release: its saved settings ask before
	// commands, and it hasn't been moved onto YOLO mode yet.
	p.eval(`sessionStorage.setItem("idetest.ownStorage", "1");
		localStorage.removeItem("spinui.approvalDefault.v3"); true`)
	reload("the IDE to start again")
	p.waitFor("YOLO mode on, and saved", `currentConfig.autoApprove === true && `+saved+`.autoApprove === true &&
		localStorage.getItem("spinui.approvalDefault.v3") === "1"`)

	settings := func(what string, on bool) {
		t.Helper()
		p.click("#settingsButton")
		p.waitFor("the Settings dialog", `document.querySelector("#settingsDialog").open`)
		p.click("#settingsTab-general")
		want := "!els.autoApproveInput.checked && document.querySelector('#settingsBadge-general').hidden"
		if on {
			want = "els.autoApproveInput.checked && !document.querySelector('#settingsBadge-general').hidden"
		}
		p.waitFor(what, want)
	}
	settings("the YOLO switch on", true)

	// Turned off, it stays off: the move onto YOLO mode doesn't run again.
	p.eval(`els.autoApproveInput.checked = false; els.autoApproveInput.dispatchEvent(new Event("change")); true`)
	p.waitFor("YOLO mode off, and saved", `currentConfig.autoApprove === false && `+saved+`.autoApprove === false`)
	p.click("#settingsDoneButton")
	reload("the IDE to start again")
	p.waitFor("YOLO mode still off after a reload", `currentConfig.autoApprove === false && `+saved+`.autoApprove === false`)
	settings("the YOLO switch still off", false)
	p.click("#settingsDoneButton")

	// A browser that has never opened the IDE.
	p.eval(`localStorage.removeItem("spinui.modelConfig");
		localStorage.removeItem("spinui.approvalDefault.v3"); true`)
	reload("the IDE to start in a new browser")
	p.waitFor("YOLO mode on in a new browser", `currentConfig.autoApprove === true`)
	settings("the YOLO switch on in a new browser", true)
}
