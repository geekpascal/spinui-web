package idetest

import (
	"fmt"
	"testing"
)

// When a run ends, the IDE reloads the project, then the file that was open
// as it ended, for the agent's changes to it. A file opened while that
// reload runs stays open, whether it's opened while the project reloads or
// while the old file is asked for again. On the macOS CI runner the reload
// took long enough that the Preview test's worktree file was swapped back
// for index.html, and the Preview's bar about that file went with it.
func TestAFileOpenedAsARunEndsStaysOpen(t *testing.T) {
	e := start(t)
	for i, held := range []struct{ name, url string }{
		{"the project list", `^\/api\/projects\?`},
		{"index.html asked for again", `^\/api\/project\/file\?.*path=index\.html`},
	} {
		t.Run(held.name, func(t *testing.T) {
			files := site("Notes")
			files["notes.txt"] = "Shopping list\n"
			dir := e.project(t, fmt.Sprintf("run-end-open-%d", i), files)
			name := fmt.Sprintf("run-end-hi-%d", i)
			e.model.script(name, script{reply: "Hello there."})
			p := e.open(t, dir)

			// Hold the answer back until notes.txt is open, and note when
			// the end of the run's reload is over.
			p.eval(`(() => {
				const real = window.fetch;
				let release;
				const held = new Promise((resolve) => { release = resolve; });
				window.__release = () => { window.__released = true; release(); };
				window.fetch = (url, options) => {
					if (!/` + held.url + `/.test(String(url)) || window.__released) return real(url, options);
					window.__heldOne = true;
					return held.then(() => real(url, options));
				};
				const agents = window.refreshAgents;
				window.refreshAgents = (...args) => {
					if (window.__released) window.__reloaded = true;
					return agents(...args);
				};
			})()`)
			p.send("Hi [smoke:" + name + "]")
			p.waitFor("the run to end", `!isRunning && document.querySelector("#messages").textContent.includes("Hello there.")`)
			p.waitFor(held.name+" held back", `window.__heldOne === true`)
			p.eval(`openFile("notes.txt", true)`)
			p.eval(`window.__release()`)
			p.waitFor("the reload at the end of the run", `window.__reloaded === true`)
			if got := p.text(`currentFilePath + " " + document.querySelector("#openFileLabel").textContent.trim()`); got != "notes.txt notes.txt" {
				t.Errorf("after the run's reload, the open file and its label are %q, want notes.txt, opened while it ran", got)
			}
		})
	}
}
