package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"spinui/internal/agent"
	"spinui/internal/tools"
)

// Undoing turns finds, per project, the commits they made (SpinUI's own
// repositories) and each turn's start and end checkpoints, and a turn that
// stopped before its end still counts from its start. A project a turn
// committed to without checkpoints of its own (it wasn't the open one) is
// marked, since only going back to before the commits undoes that turn.
func TestUndoTargetsReadCommitsAndCheckpoints(t *testing.T) {
	rounds := [][]agent.Event{
		{
			{Type: "git_checkpoint", Name: "site", Content: "start", Output: "s1"},
			{Type: "git_commit", Name: "site", Output: "c1"},
			{Type: "git_checkpoint", Name: "site", Content: "end", Output: "e1"},
			{Type: "git_checkpoint", Name: "project-report", Content: "start", Output: "p1"},
			{Type: "git_checkpoint", Name: "project-report", Content: "end", Output: "q1"},
		},
		{
			{Type: "git_checkpoint", Name: "site", Content: "start", Output: "s2"},
			{Type: "git_commit", Name: "site", Output: "c2"},
			{Type: "git_checkpoint", Name: "site", Content: "end", Output: "e2"},
			{Type: "git_commit", Name: "blog", Output: "b1"},
			{Type: "git_checkpoint", Name: "project-report", Content: "start", Output: "p2"},
			// Stopped before its end was recorded.
		},
	}
	targets := undoTargets(rounds)
	want := map[string]*undoTarget{
		"site":           {commits: []string{"c1", "c2"}, spans: []tools.TurnSpan{{Start: "s1", End: "e1"}, {Start: "s2", End: "e2"}}},
		"project-report": {spans: []tools.TurnSpan{{Start: "p1", End: "q1"}, {Start: "p2"}}},
		"blog":           {commits: []string{"b1"}, unspanned: true},
	}
	if len(targets) != len(want) {
		t.Fatalf("targets for %v, want %v", sortedKeys(targets), sortedKeys(want))
	}
	for project, w := range want {
		if got := targets[project]; got == nil || !reflect.DeepEqual(*got, *w) {
			t.Errorf("%s: %+v, want %+v", project, got, *w)
		}
	}
}

func runGitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v — %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeIn(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Undoing the files never stops at a project or file that can't be put back:
// a git repository the turn cloned stays and is reported, the rest of the
// turn is undone, and a project whose checkpoints have gone is skipped. The
// handler then reverts the chat anyway, so revert is never blocked for good.
func TestUndoProjectFilesReportsInsteadOfBlocking(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	site := filepath.Join(root, "site")
	runGitIn(t, root, "init", "-q", site)
	runGitIn(t, site, "config", "user.email", "test@example.com")
	runGitIn(t, site, "config", "user.name", "Test")
	writeIn(t, site, "app.go", "v1\n")
	runGitIn(t, site, "add", "-A")
	runGitIn(t, site, "commit", "-q", "-m", "the user's")

	g := tools.NewGitService(root)
	if _, err := g.BeginTurn(site); err != nil {
		t.Fatal(err)
	}
	span := tools.TurnSpan{Start: g.TurnStart(site)}
	writeIn(t, site, "app.go", "v2 by the agent\n")
	vendor := filepath.Join(site, "vendor-lib")
	runGitIn(t, root, "init", "-q", vendor)
	runGitIn(t, vendor, "config", "user.email", "test@example.com")
	runGitIn(t, vendor, "config", "user.name", "Test")
	writeIn(t, vendor, "x.go", "x\n")
	runGitIn(t, vendor, "add", "-A")
	runGitIn(t, vendor, "commit", "-q", "-m", "x")
	end, err := g.FinishTurn(site)
	if err != nil {
		t.Fatal(err)
	}
	span.End = end

	resolve := func(project string) (string, error) { return filepath.Join(root, project), nil }
	targets := map[string]*undoTarget{
		"site": {spans: []tools.TurnSpan{span}},
		"gone": {spans: []tools.TurnSpan{{Start: "0123456789abcdef0123456789abcdef01234567"}}},
	}
	if err := os.MkdirAll(filepath.Join(root, "gone"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, root, "init", "-q", filepath.Join(root, "gone"))

	skipped, problems := undoProjectFiles(g, resolve, targets)
	if !reflect.DeepEqual(skipped, []string{"gone"}) {
		t.Errorf("skipped = %v, want [gone]", skipped)
	}
	if len(problems) != 1 || !strings.HasPrefix(problems[0], "site/vendor-lib: ") {
		t.Errorf("problems = %q, want the cloned repository reported", problems)
	}
	if data, _ := os.ReadFile(filepath.Join(site, "app.go")); string(data) != "v1\n" {
		t.Errorf("app.go = %q, want it put back", data)
	}
	if _, err := os.Stat(filepath.Join(vendor, "x.go")); err != nil {
		t.Error("the cloned repository should be left alone")
	}
}

// agentTurn plays one agent turn in a project SpinUI created, the way a run
// does: checkpoint, the agent's change, its commit, checkpoint. It returns
// the turn's events.
func agentTurn(t *testing.T, g *tools.GitService, project, dir string, change func()) []agent.Event {
	t.Helper()
	if _, err := g.BeginTurn(dir); err != nil {
		t.Fatal(err)
	}
	round := []agent.Event{{Type: "git_checkpoint", Name: project, Content: "start", Output: g.TurnStart(dir)}}
	change()
	hash, err := g.Commit(dir, "the agent's turn")
	if err != nil || hash == "" {
		t.Fatalf("committing the turn: %q, %v", hash, err)
	}
	round = append(round, agent.Event{Type: "git_commit", Name: project, Output: hash})
	end, err := g.FinishTurn(dir)
	if err != nil {
		t.Fatal(err)
	}
	return append(round, agent.Event{Type: "git_checkpoint", Name: project, Content: "end", Output: end})
}

// In a project SpinUI created, undoing turns takes out only what the agent
// did: its files go, its commits leave the branch, and the user's own edits
// and files, made between the turns or since, stay. When the user committed
// on top of the agent's commits, the branch keeps everything and the undo
// shows as uncommitted changes.
func TestUndoInSpinUIsRepoKeepsTheUsersOwnWork(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, userCommits := range []bool{false, true} {
		root := t.TempDir()
		site := filepath.Join(root, "site")
		writeIn(t, site, "index.html", "<h1>Site</h1>\n")
		writeIn(t, site, "styles.css", "body {}\n")
		g := tools.NewGitService(root)
		if err := g.EnsureInit(site); err != nil || !g.OwnsRepo(site) {
			t.Fatalf("SpinUI's repository: %v, owned %v", err, g.OwnsRepo(site))
		}
		runGitIn(t, site, "config", "user.email", "test@example.com")
		runGitIn(t, site, "config", "user.name", "Test")
		before := runGitIn(t, site, "rev-parse", "HEAD")

		first := agentTurn(t, g, "site", site, func() { writeIn(t, site, "a.txt", "a\n") })
		writeIn(t, site, "styles.css", "body { color: red; } /* mine */\n")
		writeIn(t, site, "notes.md", "my notes\n")
		second := agentTurn(t, g, "site", site, func() { writeIn(t, site, "b.txt", "b\n") })
		writeIn(t, site, "later.md", "written after\n")
		if userCommits {
			runGitIn(t, site, "add", "later.md")
			runGitIn(t, site, "commit", "-q", "-m", "mine")
		}
		head := runGitIn(t, site, "rev-parse", "HEAD")

		resolve := func(project string) (string, error) { return filepath.Join(root, project), nil }
		skipped, problems := undoProjectFiles(g, resolve, undoTargets([][]agent.Event{first, second}))
		if len(skipped) > 0 || len(problems) > 0 {
			t.Fatalf("user commits %v: skipped %v, problems %q", userCommits, skipped, problems)
		}
		for _, gone := range []string{"a.txt", "b.txt"} {
			if _, err := os.Stat(filepath.Join(site, gone)); err == nil {
				t.Errorf("user commits %v: the agent's %s is still there", userCommits, gone)
			}
		}
		for rel, want := range map[string]string{
			"styles.css": "body { color: red; } /* mine */\n",
			"notes.md":   "my notes\n",
			"later.md":   "written after\n",
			"index.html": "<h1>Site</h1>\n",
		} {
			if got, _ := os.ReadFile(filepath.Join(site, rel)); string(got) != want {
				t.Errorf("user commits %v: %s = %q, want the user's %q", userCommits, rel, got, want)
			}
		}
		now := runGitIn(t, site, "rev-parse", "HEAD")
		if userCommits && now != head {
			t.Errorf("the branch moved from the user's commit %s to %s", head, now)
		}
		if !userCommits && now != before {
			t.Errorf("the branch is at %s, want it back at %s, before the agent's commits", now, before)
		}
	}
}
