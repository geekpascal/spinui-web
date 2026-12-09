package idetest

import (
	"testing"
	"time"
)

// SpinUI asks before it updates itself in its own dialog. The browser's
// confirm() it used read "localhost:8080 says" and stopped the page. Cancel
// leaves the program alone; Update asks the server for the new release.
func TestUpdateAsksInSpinUIsOwnDialog(t *testing.T) {
	e := start(t)
	dir := e.project(t, "updating", site("Updating"))
	p := e.open(t, dir)
	// A newer release, and no real download: the update request is only
	// recorded, and the server's own update status is kept out.
	p.eval(`(() => {
		window.askedNatively = [];
		window.confirm = (m) => { window.askedNatively.push(m); return false; };
		window.updateRequests = [];
		const status = { current: "v0.0.1", latest: "v9.9.9", notify: true, url: "https://example.invalid/notes" };
		const answer = (body) => Promise.resolve(new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } }));
		const realFetch = window.fetch;
		window.fetch = (url, opts = {}) => {
			if (String(url) !== "/api/update") return realFetch(url, opts);
			if (opts.method !== "POST") return answer(status);
			window.updateRequests.push(opts.body);
			return answer({ current: "v0.0.1", latest: "v9.9.9", restartNeeded: "v9.9.9" });
		};
		localStorage.removeItem(updateDismissedKey);
		updateState = status;
		renderUpdates();
		return true;
	})()`)
	p.waitFor("the update card", visible(`#updateCardInstall`))
	asked := `(() => { const d = document.querySelector("#confirmDialog");
  return JSON.stringify({ open: d.open, title: d.querySelector("#confirmDialogTitle").textContent,
    accept: d.querySelector("#confirmDialogAccept").textContent,
    native: window.askedNatively.length, sent: window.updateRequests.length }); })()`

	p.click(`#updateCardInstall`)
	p.waitFor("SpinUI's own dialog", `document.querySelector("#confirmDialog").open`, asked)
	if got, want := p.text(asked), `{"open":true,"title":"Update to SpinUI v9.9.9?","accept":"Update","native":0,"sent":0}`; got != want {
		t.Fatalf("asked to update: %s, want %s", got, want)
	}

	p.click(`#confirmDialogCancel`)
	p.waitFor("the dialog closed", `!document.querySelector("#confirmDialog").open`, asked)
	time.Sleep(300 * time.Millisecond)
	if got := p.text(`String(window.updateRequests.length)`); got != "0" {
		t.Fatalf("Cancel still asked for the update (%s requests)", got)
	}

	p.click(`#updateCardInstall`)
	p.waitFor("SpinUI's own dialog again", `document.querySelector("#confirmDialog").open`, asked)
	p.click(`#confirmDialogAccept`)
	p.waitFor("the update asked for", `window.updateRequests.length === 1`, asked)
	if got := p.text(`window.updateRequests[0]`); got != `{"version":"v9.9.9"}` {
		t.Errorf("the update request was %s", got)
	}
	p.waitFor("Restart now offered", `document.querySelector("#updateCardInstall").textContent === "Restart now"`,
		`document.querySelector("#updateCard").textContent`)
}
