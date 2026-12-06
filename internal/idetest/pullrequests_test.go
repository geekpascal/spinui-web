package idetest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinui/internal/githubtest"
)

// A branch's pull request, from the Source Control card to the merge: the
// create dialog opens it with the title typed (pushing the branch first),
// the card and the page show its checks and review, a line comment opens
// its file and goes to the agent, the fix is committed and pushed, a merge
// is refused once someone pushes after the page was loaded, then merges
// what's shown, and the IDE goes back to main.
func TestPullRequestFromCardToMerge(t *testing.T) {
	e := start(t)
	dir, bare, gh := onGitHub(t, e)
	project := filepath.Base(dir)
	gitIn(t, dir, "checkout", "-q", "-b", "feature/teal")
	writeFile(t, filepath.Join(dir, "styles.css"), "body { font-family: system-ui, sans-serif; margin: 40px; }\nh1 { color: teal; }\n")
	gitIn(t, dir, "commit", "-q", "-am", "Make the heading teal")
	fixed := "body { font-family: system-ui, sans-serif; margin: 40px; }\nh1 { color: #0f766e; }\n"
	e.model.script("prfix", script{
		steps: []step{{text: "I'll darken it.", tool: "write_file", args: map[string]any{"path": project + "/styles.css", "content": fixed}}},
		reply: "Made the heading #0f766e.",
	})
	p := e.open(t, dir)

	// The card: no pull request yet, and the commit not on GitHub.
	p.click("#sourceControlButton")
	p.waitFor("the card offering one", visible(`#scPullCard [data-pr-action="create"]`)+
		` && [...document.querySelectorAll("#scPullCard .pr-card-branches code")].map((c) => c.textContent).join(" → ") === "feature/teal → main"`+
		` && document.querySelector("#scPullCard .pr-card-note").textContent === "Pushes 1 commit to GitHub first"`, prCardText)

	// Create: the dialog starts from the commit; the title typed wins.
	p.click(`#scPullCard [data-pr-action="create"]`)
	p.waitFor("the dialog, filled from the commit", `document.querySelector("#prCreateDialog").open &&
		document.querySelector("#prCreateTitle").value === "Make the heading teal" &&
		document.querySelector("#prCreateBase").value === "main" &&
		document.querySelector("#prCreateSubtitle").textContent === "feature/teal into main"`)
	p.eval(`document.querySelector("#prCreateTitle").value = ""`)
	p.typeInto("#prCreateTitle", "Teal heading")
	p.click("#prCreateSubmit")
	p.waitFor("the card with the pull request", `!document.querySelector("#prCreateDialog").open &&
		document.querySelector("#scPullCard .pr-card-title")?.textContent === "Teal heading" &&
		document.querySelector("#scPullCard .pr-card-number")?.textContent === "#1" &&
		document.querySelector("#scPullCard .pr-state")?.textContent === "Open"`, prCardText)
	head := gitIn(t, dir, "rev-parse", "HEAD")
	if pr := gh.Pull(1); pr == nil || pr.Title != "Teal heading" || pr.Head != "feature/teal" || pr.Base != "main" || pr.HeadSHA != head {
		t.Fatalf("GitHub got %+v; want Teal heading from feature/teal at %s into main", pr, head)
	}
	if got := gitIn(t, bare, "rev-parse", "refs/heads/feature/teal"); got != head {
		t.Fatalf("the branch on GitHub is at %s, want %s: it wasn't pushed", got, head)
	}

	// Review: a failing check, a passing one, changes requested, and a
	// comment on a line.
	gh.Lock()
	gh.Checks[head] = []githubtest.CheckRun{
		{ID: 1, Name: "Test (ubuntu)", Status: "completed", Conclusion: "failure"},
		{ID: 2, Name: "Lint", Status: "completed", Conclusion: "success"},
	}
	gh.Reviews[1] = []githubtest.Review{{Author: "bo", State: "CHANGES_REQUESTED", Body: "The teal is too light."}}
	gh.LineComments[1] = []githubtest.LineComment{{ID: 11, Author: "bo", Path: "styles.css", Line: 2,
		Body: "Use #0f766e here, teal fails contrast. [smoke:prfix]", Hunk: "@@ -1 +1,2 @@\n+h1 { color: teal; }"}}
	gh.Unlock()
	p.click("#scRefreshButton")
	p.waitFor("the card's checks and review", `(() => {
  const text = document.querySelector("#scPullCard").innerText;
  return text.includes("1 failing") && text.includes("Changes requested");
})()`, prCardText)

	// Its page: the checks with links, the review, the comment.
	p.click(`#scPullCard [data-pr-action="show"]`)
	p.waitFor("the pull request's page", visible("#pullRequestsView")+` && !!document.querySelector('#prBody .pr-comment[data-comment="11"]')`, prBodyText)
	if got := p.text(`[...document.querySelectorAll("#prBody .pr-check")].map((c) =>
  c.className.replace("pr-check ", "") + " " + c.querySelector(".pr-check-name").textContent + (c.querySelector("a.pr-check-link[href^='https://']") ? " linked" : "")).join(", ")`); got != "is-failed Test (ubuntu) linked, is-passed Lint linked" {
		t.Errorf("the checks are %q", got)
	}
	if got := p.text(`document.querySelector("#prBody").innerText`); !strings.Contains(got, "bo\nrequested changes") || !strings.Contains(got, "The teal is too light.") {
		t.Errorf("the page doesn't show bo's review: %q", got)
	}

	// The comment's file:line opens the file in the editor.
	p.click(`#prBody .pr-comment[data-comment="11"] .pr-file-link`)
	p.waitFor("styles.css in the editor at line 2", `currentFilePath === "styles.css" && SpinEditor.getValue().includes("color: teal") &&
		SpinEditor.lineAt(SpinEditor.selection().start).line === 2`)

	// Ask the agent: it gets the comment, where it is, and to leave git alone.
	// Its run tidies up after the reply shows, and on a slow machine the user
	// is typing the commit message before it's done: hold its last step
	// until then, so this happens every time.
	p.eval(`(() => {
  const refresh = refreshAgents;
  let release;
  const hold = new Promise((resolve) => (release = resolve));
  window.runEnd = { held: false, done: false, release };
  refreshAgents = async (...args) => {
    runEnd.held = true;
    await hold;
    try {
      return await refresh(...args);
    } finally {
      setTimeout(() => (runEnd.done = true));
    }
  };
})()`)
	p.click(`#prBody [data-pr-action="ask"][data-comment="11"]`)
	p.waitFor("the agent's reply", `document.querySelector("#messages").textContent.includes("Made the heading #0f766e.")`)
	waitForFile(t, filepath.Join(dir, "styles.css"), "#0f766e")
	p.waitFor("the run's last step to be held", `runEnd.held`)
	asked := e.model.lastMessage("prfix")
	for _, want := range []string{
		`Address this comment on pull request #1 "Teal heading" (feature/teal into main).`,
		"bo on styles.css line 2:\n> Use #0f766e here, teal fails contrast.",
		"Change the files only: I'll review, commit and push them myself.",
	} {
		if !strings.Contains(asked, want) {
			t.Errorf("the agent was asked %q; want it to include %q", asked, want)
		}
	}
	if got := gitIn(t, dir, "rev-parse", "HEAD"); got != head {
		t.Fatalf("the agent committed: HEAD is %s", got)
	}

	// The user commits the fix and pushes it from the card.
	p.click("#sourceControlButton")
	p.waitFor("styles.css under Changes", visible(`#scBody .sc-row[data-path="styles.css"]`), scBodyText)
	p.typeInto("#scMessage", "Darken the heading")
	// The run ends while the message is typed: the cursor stays in it, and
	// Cmd+Enter commits rather than going to the chat.
	p.eval(`runEnd.release()`)
	p.waitFor("the run's last step", `runEnd.done`)
	pressCommitShortcut(p)
	p.waitFor("the card's Push", visible(`#scPullCard [data-pr-action="push"]`)+
		` && document.querySelector("#scPullCard").innerText.includes("1 commit not on GitHub")`, prCardText)
	fix := gitIn(t, dir, "rev-parse", "HEAD")
	p.click(`#scPullCard [data-pr-action="push"]`)
	p.waitFor("the push to land", `!document.querySelector('#scPullCard [data-pr-action="push"]') &&
		document.querySelector("#toastStack").textContent.includes("Pushed 1 commit to GitHub")`, prCardText)
	if got := gitIn(t, bare, "rev-parse", "refs/heads/feature/teal"); got != fix {
		t.Fatalf("the branch on GitHub is at %s, want the fix %s", got, fix)
	}

	// Merge: the dialog says how. Someone pushes while it's open, and the
	// merge is refused rather than taking a commit nobody looked at.
	p.click(`#scPullCard [data-pr-action="show"]`)
	p.waitFor("the page at the fix", `document.querySelector("#prBody .pr-page") &&
		PullRequests.detail?.pull?.headSha === `+jsString(fix), prBodyText)
	p.click(`#prBody [data-pr-action="merge"]`)
	p.waitFor("the merge dialog", `document.querySelector("#prMergeDialog").open &&
		document.querySelector('#prMergeDialog input[name="prMergeMethod"]:checked')?.value === "squash" &&
		document.querySelector("#prMergeConfirm").textContent === "Squash and merge" &&
		!document.querySelector("#prMergeDelete").checked`)
	writeFile(t, filepath.Join(dir, "index.html"), "<h1>Shop</h1>\n")
	gitIn(t, dir, "commit", "-q", "-am", "Someone else's change")
	late := gitIn(t, dir, "rev-parse", "HEAD")
	gitIn(t, dir, "push", "-q", bare, "feature/teal")
	p.click("#prMergeDelete")
	p.click("#prMergeConfirm")
	p.waitFor("the merge refused", `!document.querySelector("#prMergeError").hidden &&
		document.querySelector("#prMergeError").textContent.includes("new commits") &&
		document.querySelector("#prMergeConfirm").disabled`)
	if done := gh.MergesDone(); len(done) != 0 {
		t.Fatalf("GitHub merged %+v", done)
	}

	// Looked at again, it merges what's shown, and deletes the branch.
	p.waitFor("the page at the new commit", `PullRequests.detail?.pull?.headSha === `+jsString(late), prBodyText)
	p.press("Escape")
	p.waitFor("the dialog closed", `!document.querySelector("#prMergeDialog").open`)
	p.click(`#prBody [data-pr-action="merge"]`)
	p.waitFor("the merge dialog again", `document.querySelector("#prMergeDialog").open && !document.querySelector("#prMergeConfirm").disabled`)
	p.click("#prMergeDelete")
	p.click("#prMergeConfirm")
	p.waitFor("the page, merged", `!document.querySelector("#prMergeDialog").open && !!document.querySelector("#prBody .pr-banner.is-merged")`, prBodyText)
	done := gh.MergesDone()
	gh.Lock()
	deleted := append([]string(nil), gh.Deleted...)
	gh.Unlock()
	if len(done) != 1 || done[0].Method != "squash" || done[0].SHA != late {
		t.Fatalf("GitHub merged %+v; want #1 squashed at %s", done, late)
	}
	if len(deleted) != 1 || deleted[0] != "feature/teal" {
		t.Fatalf("GitHub deleted %q; want feature/teal", deleted)
	}

	// Then back to main.
	p.click(`#prBody [data-pr-action="switch-base"]`)
	p.waitFor("main in the top bar", `document.querySelector("#branchSwitcherName").textContent.trim() === "main"`)
	if got := gitIn(t, dir, "branch", "--show-current"); got != "main" {
		t.Fatalf("git is on %q, want main", got)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

var githubRuns int

// onGitHub makes a project in git whose origin is
// https://github.com/acme/shop: git reaches it as the local bare repository
// bare, and the API is a stand-in GitHub, for this test only.
func onGitHub(t *testing.T, e *ide) (dir, bare string, gh *githubtest.Server) {
	t.Helper()
	githubRuns++
	dir = e.project(t, fmt.Sprintf("shop-%d", githubRuns), site("Shop"))
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "config", "user.name", "Smoke Test")
	gitIn(t, dir, "config", "user.email", "smoke@example.invalid")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "First")

	gh = githubtest.New("acme", "shop")
	t.Cleanup(gh.Close)
	// The IDE's server runs in this process, and reads both on each call.
	t.Setenv("GITHUB_API_URL", gh.URL)
	t.Setenv("GITHUB_TOKEN", gh.Token)

	bare = filepath.Join(t.TempDir(), "shop.git")
	gitIn(t, filepath.Dir(bare), "init", "-q", "--bare", "--initial-branch=main", bare)
	// SpinUI pushes and fetches through the URL with the token in it; git
	// sends that one to the bare repository.
	gitIn(t, dir, "config", "url."+bare+".insteadOf", "https://x-access-token:"+gh.Token+"@github.com/acme/shop.git")
	gitIn(t, dir, "remote", "add", "origin", "https://github.com/acme/shop.git")
	gitIn(t, dir, "push", "-q", bare, "main")
	gitIn(t, dir, "fetch", "-q", bare, "+refs/heads/main:refs/remotes/origin/main")
	gitIn(t, dir, "branch", "-q", "--set-upstream-to=origin/main", "main")
	gh.BranchSHA = func(branch string) string {
		out, err := exec.Command("git", "-C", bare, "rev-parse", "--verify", "-q", "refs/heads/"+branch).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	return dir, bare, gh
}

// A repository with no GitHub remote never shows the pull request card, not
// even a loading one: the panel's rows mustn't jump down and back up as it
// opens, under a click on their buttons. macOS CI missed Stage that way.
func TestPullRequestCardStaysAwayFromALocalRepo(t *testing.T) {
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

	// Anything asked of GitHub answers late, so a card on its way shows.
	p.eval(`(() => {
		window.smokeGitHubAsks = [];
		const real = window.fetch;
		window.fetch = async (url, opts) => {
			if (String(url).startsWith("/api/github/")) {
				window.smokeGitHubAsks.push(String(url).split("?")[0]);
				const res = await real(url, opts);
				await new Promise((r) => setTimeout(r, 1500));
				return res;
			}
			return real(url, opts);
		};
		return true;
	})()`)
	// Where the Changes row sits, every frame, from the moment it shows.
	row := `#scBody .sc-row[data-group="changes"][data-path="styles.css"]`
	p.eval(`(() => {
		window.smokeRowTops = new Set();
		window.smokeCardShown = false;
		const watch = () => {
			const el = document.querySelector(` + jsString(row) + `);
			if (el && el.offsetParent) window.smokeRowTops.add(Math.round(el.getBoundingClientRect().top));
			if (!document.querySelector("#scPullCard").hidden) window.smokeCardShown = true;
			requestAnimationFrame(watch);
		};
		watch();
		return true;
	})()`)
	p.click("#sourceControlButton")
	p.waitFor("styles.css under Changes", visible(row), scBodyText)
	time.Sleep(2500 * time.Millisecond)
	if tops := p.text(`[...window.smokeRowTops].join(", ")`); strings.Contains(tops, ",") {
		t.Errorf("the Changes row moved while the panel opened: it sat at y = %s", tops)
	}
	if p.text(`String(window.smokeCardShown)`) == "true" {
		t.Errorf("the pull request card showed for a repository with no GitHub remote")
	}
	if asks := p.text(`window.smokeGitHubAsks.join(", ")`); asks != "" {
		t.Errorf("the panel asked GitHub about a repository with no GitHub remote: %s", asks)
	}
}

// prCardText is the Source Control card's text, for a failure message.
const prCardText = `document.querySelector("#scPullCard")?.innerText ?? "(no card)"`

// prBodyText is the Pull Requests view's text, for a failure message.
const prBodyText = `document.querySelector("#prBody")?.innerText ?? "(no view)"`
