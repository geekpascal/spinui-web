package idetest

import (
	"testing"
	"time"
)

// A colour theme picked in Settings → Appearance colours the editor, the
// terminal and the chat at once, and is still on after a reload. The
// palette's Color Theme shows each theme as the selection moves and puts
// the saved one back on Escape.
func TestColorThemeAppliesAndStays(t *testing.T) {
	e := start(t)
	files := site("Themes")
	files["app.js"] = "const greet = (name) => `Hello, ${name}`;\n"
	p := e.open(t, e.project(t, "themes", files))
	// Tabs share localStorage, so the next test starts on SpinUI Dark again.
	t.Cleanup(func() { _, _ = p.tryEval(`setColorTheme("spinui-dark"), true`) })

	openInEditor(p, "app.js", "const greet")
	p.click("#settingsButton")
	p.waitFor("the Settings dialog", `document.querySelector("#settingsDialog").open`)
	p.click("#settingsTab-appearance")
	p.waitFor("the theme cards", visible(`#colorThemeGrid [data-theme-id="night-owl"]`))
	p.click(`#colorThemeGrid [data-theme-id="night-owl"]`)

	nightOwl := `document.documentElement.dataset.colorTheme === "night-owl" &&
		document.querySelector('#colorThemeGrid [data-theme-id="night-owl"]').getAttribute("aria-checked") === "true" &&
		getComputedStyle(document.querySelector("#codeEditor .cm-editor")).backgroundColor === "rgb(1, 22, 39)" &&
		[...document.querySelectorAll("#codeEditor .cm-line span")].some((s) =>
			s.textContent === "const" && getComputedStyle(s).color === "rgb(199, 146, 234)") &&
		terminalTheme().background === "#011627"`
	p.waitFor("Night Owl's colours in the editor and the terminal", nightOwl)
	p.click("#settingsDoneButton")

	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the page to reload", `!window.smokeBeforeReload && document.readyState === "complete"`)
	p.waitFor("Night Owl after the reload", `document.documentElement.dataset.colorTheme === "night-owl" &&
		getComputedStyle(document.documentElement).getPropertyValue("--editor-bg").trim() === "#011627"`)
	// Start-up ends by putting the cursor in the chat box; open the list after
	// that, or the chat box takes the keys meant for the list.
	p.waitFor("the IDE to start again", `typeof getActiveTerminal === "function" &&
		!!document.querySelector("#explorerTree [data-path='index.html']") &&
		document.activeElement?.id === "taskInput"`)
	p.quiet(500 * time.Millisecond)

	p.eval(`pickColorTheme(), true`)
	p.waitFor("the Color Theme list on Night Owl", `!document.querySelector("#commandPaletteOverlay").classList.contains("hidden") &&
		document.querySelector(".palette-item.active")?.textContent.includes("Night Owl") &&
		document.activeElement?.id === "commandPaletteInput"`)
	p.eval(`document.querySelector("#commandPaletteInput").dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true })), true`)
	p.waitFor("the next theme shown but not kept", `document.documentElement.dataset.colorTheme === "one-dark-pro" && getColorTheme() === "night-owl"`)
	p.press("Escape")
	p.waitFor("Night Owl back after Escape", `document.documentElement.dataset.colorTheme === "night-owl" &&
		document.querySelector("#commandPaletteOverlay").classList.contains("hidden")`)
}
