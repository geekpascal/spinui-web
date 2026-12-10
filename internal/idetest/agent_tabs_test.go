package idetest

import "testing"

// tabIDs lists the agent tabs in the bar, in order.
const tabIDs = `[...document.querySelectorAll(".session-tab[data-agent-id]")].map((t) => t.dataset.agentId).join(",")`

// Each project's tab bar shows its own agents only: another project's chats
// don't show while this one is open, so clicking a tab never opens another
// project. Opening that project shows them again, with its last chat open,
// and closing a tab opens the project's next one.
func TestEachProjectShowsItsOwnAgents(t *testing.T) {
	e := start(t)
	repo := func(name string) string {
		dir := e.project(t, name, site(name))
		for _, args := range [][]string{
			{"init", "-q", "-b", "main"},
			{"config", "user.name", "Smoke Test"},
			{"config", "user.email", "smoke@example.invalid"},
			{"add", "-A"},
			{"commit", "-q", "-m", "First"},
		} {
			gitIn(t, dir, args...)
		}
		return dir
	}
	alpha := repo("tabs-alpha")
	beta := repo("tabs-beta")
	e.model.script("tabs-alpha-hi", script{reply: "Hello from alpha."})
	e.model.script("tabs-alpha-again", script{reply: "Alpha again."})
	e.model.script("tabs-beta-hi", script{reply: "Hello from beta."})
	said := func(reply string) string {
		return `!isRunning && document.querySelector("#messages").textContent.includes(` + jsString(reply) + `)`
	}
	shows := func(ids ...string) string {
		want := ""
		for i, id := range ids {
			if i > 0 {
				want += ","
			}
			want += id
		}
		return tabIDs + ` === ` + jsString(want)
	}
	state := `"the open project is " + currentProject + ", the open tab " + currentAgentId + ", the bar " + ` + tabIDs

	p := e.open(t, alpha)
	p.send("Hi [smoke:tabs-alpha-hi]")
	p.waitFor("alpha's reply", said("Hello from alpha."))
	alphaFirst := p.text(`currentAgentId`)

	// A second project opens with a tab of its own, and alpha's isn't there.
	p.eval(`Start.openFolderPath(` + jsString(beta) + `)`)
	p.waitFor("beta open in a new tab", `currentProject === "tabs-beta" && currentAgentId !== `+jsString(alphaFirst), state)
	p.send("Hi [smoke:tabs-beta-hi]")
	p.waitFor("beta's reply", said("Hello from beta."))
	betaAgent := p.text(`currentAgentId`)
	p.waitFor("only beta's tab", shows(betaAgent), state)

	// Back to alpha from the project menu: its chat, and only its tab.
	p.click("#projectSwitcher")
	p.waitFor("alpha in the project menu", `[...document.querySelectorAll("#projectMenu [role=menuitem]")].some((b) => b.textContent.trim() === "tabs-alpha")`)
	p.eval(`[...document.querySelectorAll("#projectMenu [role=menuitem]")].find((b) => b.textContent.trim() === "tabs-alpha").click(), true`)
	p.waitFor("alpha's chat in alpha", `currentProject === "tabs-alpha" && currentAgentId === `+jsString(alphaFirst)+` && `+said("Hello from alpha.")+` && `+shows(alphaFirst), state)

	// A second chat in alpha. Switching between alpha's tabs stays in alpha.
	p.click(".session-tab-new")
	p.waitFor("a new tab in alpha", `currentAgentId !== `+jsString(alphaFirst)+` && currentProject === "tabs-alpha"`, state)
	p.send("Again [smoke:tabs-alpha-again]")
	p.waitFor("alpha's second reply", said("Alpha again."))
	alphaSecond := p.text(`currentAgentId`)
	p.click(tabSel(alphaFirst))
	p.waitFor("alpha's first chat", `currentAgentId === `+jsString(alphaFirst)+` && currentProject === "tabs-alpha" && `+said("Hello from alpha."), state)
	p.waitFor("alpha's two tabs, and not beta's", `(`+shows(alphaFirst, alphaSecond)+` || `+shows(alphaSecond, alphaFirst)+`)`, state)

	// Closing the open tab opens alpha's other one, never beta's. The
	// server deletes the closed agent slowly here, as on a slow machine,
	// and the list of agents is read again meanwhile (another tab's run
	// ending does that): the closed tab mustn't come back.
	p.eval(`(() => {
		window.smokeRealFetch = window.fetch;
		window.fetch = async (url, opts) => {
			if (String(url).startsWith("/api/agent?") && opts?.method === "DELETE") {
				await new Promise((r) => setTimeout(r, 1500));
				const res = await window.smokeRealFetch(url, opts);
				window.smokeDeleted = res.ok;
				return res;
			}
			return window.smokeRealFetch(url, opts);
		};
		return true;
	})()`)
	p.click(`.session-tab[data-agent-id=` + jsString(alphaFirst) + `] .session-tab-close`)
	p.eval(`refreshAgents(), true`)
	p.waitFor("alpha's second chat", `currentAgentId === `+jsString(alphaSecond)+` && currentProject === "tabs-alpha" && `+said("Alpha again.")+` && `+shows(alphaSecond), state)

	p.waitFor("the server to delete the closed agent", `window.smokeDeleted === true`)
	p.eval(`window.fetch = window.smokeRealFetch; true`)

	// After a reload, still alpha's tab only.
	p.eval(`window.smokeBeforeReload = true; setTimeout(() => location.reload(), 0)`)
	p.waitFor("the IDE to start again", `!window.smokeBeforeReload && document.readyState === "complete" &&
		typeof followedRun !== "undefined" && !!document.querySelector("#explorerTree [data-path='index.html']")`)
	p.waitFor("alpha after the reload", `currentProject === "tabs-alpha" && currentAgentId === `+jsString(alphaSecond)+` && `+said("Alpha again.")+` && `+shows(alphaSecond), state)
}
