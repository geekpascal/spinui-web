package idetest

import "testing"

// API keys are typed into text fields shown as dots, not password fields.
// Chrome offers to save a password field to its password manager when
// Settings closes, and ignores autocomplete="off" on one: the key would end
// up in the user's Google account and be offered to other apps served from
// the same localhost port. Password managers' own ignore flags are set too.
func TestAPIKeyFieldsAreNotPasswordFields(t *testing.T) {
	e := start(t)
	p := e.open(t, e.project(t, "keys", site("Keys")))

	p.click("#settingsButton")
	p.waitFor("the Settings dialog", `document.querySelector("#settingsDialog").open`)
	p.waitFor("no password fields, and both key fields shown as dots", `document.querySelectorAll('input[type="password"]').length === 0 &&
		["#apiKeyInput", "#tavilyKeyInput"].every((sel) => {
			const input = document.querySelector(sel);
			return !!input && input.type === "text" && input.autocomplete === "off" &&
				getComputedStyle(input).getPropertyValue("-webkit-text-security") === "disc" &&
				input.hasAttribute("data-1p-ignore") && input.dataset.lpignore === "true" && input.hasAttribute("data-bwignore");
		})`)
}
