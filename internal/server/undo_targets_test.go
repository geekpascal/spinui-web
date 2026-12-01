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

// Undoing turns finds, per project, the earliest commit they made (SpinUI's own
// repositories) and each turn's start and end checkpoints (the user's), and a
// turn that stopped before its end still counts from its start.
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
			{Type: "git_commit", Name: "site", Output: "c2"},
			{Type: "git_checkpoint", Name: "project-report", Content: "start", Output: "p2"},
			// Stopped before its end was recorded.
		},
	}
	commits, turns := undoTargets(rounds)
	if want := map[string]string{"site": "c1"}; !reflect.DeepEqual(commits, want) {
		t.Fatalf("commits = %v, want %v", commits, want)
	}
	want := []tools.TurnSpan{{Start: "p1", End: "q1"}, {Start: "p2"}}
	if got := turns["project-report"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("project-report turns = %+v, want %+v", got, want)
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
	turns := map[string][]tools.TurnSpan{
		"site": {span},
		"gone": {{Start: "0123456789abcdef0123456789abcdef01234567"}},
	}
	if err := os.MkdirAll(filepath.Join(root, "gone"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, root, "init", "-q", filepath.Join(root, "gone"))

	skipped, problems := undoProjectFiles(g, resolve, map[string]string{}, turns)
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
