package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/tools"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v — %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func put(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newTurn is the git side of one agent turn over the projects in root, as the
// agent loop drives it, with every event it emits recorded.
func newTurn(t *testing.T, root string, perStep bool) (*turnGit, *[]Event) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, kv := range [][2]string{
		{"GIT_AUTHOR_NAME", "Test"}, {"GIT_AUTHOR_EMAIL", "test@example.com"},
		{"GIT_COMMITTER_NAME", "Test"}, {"GIT_COMMITTER_EMAIL", "test@example.com"},
	} {
		t.Setenv(kv[0], kv[1])
	}
	g := tools.NewGitService(root)
	var events []Event
	tg := &turnGit{
		git:     g,
		emit:    func(e Event) bool { events = append(events, e); return true },
		abs:     func(p string) (string, error) { return filepath.Join(root, p), nil },
		commit:  func(_, abs string) (string, error) { return g.Commit(abs, "#HS: feat: the whole task") },
		perStep: perStep,
		changed: map[string]bool{},
	}
	return tg, &events
}

func eventsOf(events []Event, typ string) []Event {
	var out []Event
	for _, e := range events {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

// Three steps of one task in a project SpinUI created make one commit, when
// the turn ends, however many times it is asked to finish.
func TestATaskInSpinUIsOwnProjectIsOneCommit(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	os.MkdirAll(app, 0o755)
	tg, events := newTurn(t, root, false)
	if err := tg.git.EnsureInit(app); err != nil {
		t.Fatal(err)
	}
	before := gitOut(t, app, "rev-list", "--count", "HEAD")

	tg.start("app")
	for i, file := range []string{"index.html", "style.css", "app.js"} {
		put(t, app, file, "step\n")
		tg.stepChanged(map[string]bool{"app": true})
		if got := gitOut(t, app, "rev-list", "--count", "HEAD"); got != before {
			t.Fatalf("step %d committed already", i+1)
		}
	}
	tg.finish()
	tg.finish()

	if got := gitOut(t, app, "rev-list", "--count", "HEAD"); got != "2" || before != "1" {
		t.Fatalf("commits: %s before, %s after; want one commit for the task", before, got)
	}
	if n := len(eventsOf(*events, "git_commit")); n != 1 {
		t.Fatalf("%d git_commit events, want 1", n)
	}
	if gitOut(t, app, "status", "--porcelain") != "" {
		t.Fatalf("the task's changes should all be in its commit:\n%s", gitOut(t, app, "status", "--porcelain"))
	}
}

// With auto-rollback on, a failed test goes back to the last commit, so each
// step is committed as it happens.
func TestAutoRollbackKeepsACommitPerStep(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	os.MkdirAll(app, 0o755)
	tg, _ := newTurn(t, root, true)
	if err := tg.git.EnsureInit(app); err != nil {
		t.Fatal(err)
	}
	tg.start("app")
	for _, file := range []string{"a.js", "b.js"} {
		put(t, app, file, "step\n")
		tg.stepChanged(map[string]bool{"app": true})
	}
	tg.finish()
	if got := gitOut(t, app, "rev-list", "--count", "HEAD"); got != "3" {
		t.Fatalf("%s commits, want the anchor and one per step", got)
	}
}

// In the user's own repository a task commits nothing: the changes wait in
// git status, the installed packages stay out of anything SpinUI recorded, and
// the turn's start and end are recorded for undo.
func TestATaskInTheUsersRepoCommitsNothing(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "project-report")
	os.MkdirAll(repo, 0o755)
	tg, events := newTurn(t, root, false)
	gitOut(t, repo, "init")
	put(t, repo, "app.py", "print('hi')\n")
	gitOut(t, repo, "add", "-A")
	gitOut(t, repo, "commit", "-m", "user work")
	head := gitOut(t, repo, "rev-parse", "HEAD")

	tg.start("project-report")
	put(t, repo, "marketing/pitch/build-deck.js", "build()\n")
	tg.stepChanged(map[string]bool{"project-report": true})
	put(t, repo, "marketing/pitch/node_modules/pptxgenjs/index.js", "x\n")
	put(t, repo, ".spinui/memory.json", "{}\n")
	tg.stepChanged(map[string]bool{"project-report": true})
	tg.finish()

	if got := gitOut(t, repo, "rev-parse", "HEAD"); got != head {
		t.Fatal("SpinUI committed in the user's repository")
	}
	if n := len(eventsOf(*events, "git_commit")); n != 0 {
		t.Fatalf("%d git_commit events in the user's repository", n)
	}
	status := gitOut(t, repo, "status", "--porcelain", "--untracked-files=all")
	if !strings.Contains(status, "marketing/pitch/build-deck.js") || strings.Contains(status, ".spinui") {
		t.Fatalf("the work should wait in git status, .spinui ignored:\n%s", status)
	}
	if !strings.Contains(readOr(repo, ".gitignore"), ".spinui/") {
		t.Fatal(".spinui/ should be in the project's .gitignore")
	}
	checkpoints := eventsOf(*events, "git_checkpoint")
	if len(checkpoints) != 2 || checkpoints[0].Content != "start" || checkpoints[1].Content != "end" {
		t.Fatalf("want start and end checkpoints, got %+v", checkpoints)
	}
	end := checkpoints[1].Output
	if files := gitOut(t, repo, "ls-tree", "-r", "--name-only", end); strings.Contains(files, "node_modules") {
		t.Fatalf("the checkpoint recorded installed packages:\n%s", files)
	}
}

func readOr(dir, name string) string {
	data, _ := os.ReadFile(filepath.Join(dir, name))
	return string(data)
}

// A project the agent creates in a turn that began with no project open has
// no repository yet. Like every project SpinUI makes, it gets one, becomes
// SpinUI's, and the task is committed there, so undo can take it back.
func TestANewProjectInATurnWithNoneOpenIsCommitted(t *testing.T) {
	root := t.TempDir()
	tg, events := newTurn(t, root, false)
	tg.start("")
	app := filepath.Join(root, "todo")
	put(t, app, "index.html", "<h1>todo</h1>\n")
	tg.stepChanged(map[string]bool{"todo": true})
	tg.finish()

	if !tg.git.OwnsRepo(app) {
		t.Fatal("the new project should have a repository of SpinUI's")
	}
	if n := len(eventsOf(*events, "git_commit")); n != 1 {
		t.Fatalf("%d git_commit events, want 1", n)
	}
	if files := gitOut(t, app, "show", "--name-only", "--format=", "HEAD"); !strings.Contains(files, "index.html") {
		t.Fatalf("the task's commit holds:\n%s", files)
	}
}
