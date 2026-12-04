package tools

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// numbered is n lines, "line 1" to "line n".
func numbered(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// newTask makes a repository with a 30-line big.txt and starts a task in it.
func newTask(t *testing.T) (*GitService, string, Worktree) {
	t.Helper()
	withDataDir(t)
	dir := newPanelRepo(t)
	writeFile(t, dir, "big.txt", numbered(30))
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "big")
	g := NewGitService(t.TempDir())
	w, err := g.AddWorktree(dir, "Teal heading", "main")
	if err != nil {
		t.Fatal(err)
	}
	return g, dir, w
}

func fileOf(d TaskDiff, path string) *DiffFile {
	for i := range d.Files {
		if d.Files[i].Path == path {
			return &d.Files[i]
		}
	}
	return nil
}

func diffList(d TaskDiff) string {
	var out []string
	for _, f := range d.Files {
		out = append(out, fmt.Sprintf("%s %s (%d)", f.Status, f.Path, len(f.Hunks)))
	}
	return strings.Join(out, ", ")
}

func TestTaskDiffAndUndo(t *testing.T) {
	g, dir, w := newTask(t)
	writeFile(t, w.Path, "a.txt", "a v2\n")
	git(t, w.Path, "commit", "-q", "-am", "a v2")
	big := strings.Replace(strings.Replace(numbered(30), "line 2\n", "line two\n", 1), "line 28\n", "line twenty-eight\n", 1)
	writeFile(t, w.Path, "big.txt", big)
	writeFile(t, w.Path, "new.txt", "new\n")
	writeFile(t, w.Path, ".env", "SECRET=1\n")
	if err := os.Remove(filepath.Join(w.Path, "gone.txt")); err != nil {
		t.Fatal(err)
	}

	task, d, err := g.TaskDiff(w.Path)
	if err != nil {
		t.Fatal(err)
	}
	if task.Branch != "teal-heading" || task.Base != "main" || task.BaseGuessed || task.Name != "Teal heading" ||
		task.Ahead != 1 || task.Behind != 0 || !task.Uncommitted || task.Landed {
		t.Fatalf("task %+v", task)
	}
	if task.Squash.OK || !strings.Contains(task.Squash.Why, "commit the task's changes first") {
		t.Errorf("squash %+v", task.Squash)
	}
	if got, want := diffList(d), "modified a.txt (1), modified big.txt (2), deleted gone.txt (1), added new.txt (1)"; got != want {
		t.Fatalf("diff lists %s, want %s", got, want)
	}
	if d.Added != 4 || d.Deleted != 4 {
		t.Errorf("+%d -%d, want +4 -4", d.Added, d.Deleted)
	}
	first := fileOf(d, "big.txt").Hunks[0]
	if first.OldStart != 1 || first.Lines[1].Kind != "-" || first.Lines[1].Text != "line 2" || first.Lines[1].Old != 2 ||
		first.Lines[2].Kind != "+" || first.Lines[2].Text != "line two" || first.Lines[2].New != 2 {
		t.Errorf("big.txt's first hunk is %+v", first)
	}

	// A file that changed since the review showed it isn't touched.
	if _, err := g.UndoTaskChange(w.Path, "big.txt", "stale", ""); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("undoing a stale file: %v", err)
	}
	// One hunk: line 2 comes back, line 28 stays.
	saved, err := g.UndoTaskChange(w.Path, "big.txt", fileOf(d, "big.txt").ID, first.ID)
	if err != nil || saved == "" {
		t.Fatalf("undoing a hunk: %q %v", saved, err)
	}
	if got := readFile(t, w.Path, "big.txt"); !strings.Contains(got, "line 2\n") || !strings.Contains(got, "line twenty-eight\n") {
		t.Errorf("big.txt after undoing its first hunk:\n%s", got)
	}
	if !strings.Contains(git(t, dir, "show", saved+":big.txt"), "line two") {
		t.Error("the snapshot doesn't have big.txt as it was")
	}
	// Whole files: committed on the branch, new, and deleted.
	for _, path := range []string{"a.txt", "new.txt", "gone.txt"} {
		_, d, _ = g.TaskDiff(w.Path)
		if _, err := g.UndoTaskChange(w.Path, path, fileOf(d, path).ID, ""); err != nil {
			t.Fatalf("undoing %s: %v", path, err)
		}
	}
	if got := readFile(t, w.Path, "a.txt"); got != "a.txt v1\n" {
		t.Errorf("a.txt is %q", got)
	}
	if got := readFile(t, w.Path, "gone.txt"); got != "gone.txt v1\n" {
		t.Errorf("gone.txt is %q", got)
	}
	if _, err := os.Stat(filepath.Join(w.Path, "new.txt")); !os.IsNotExist(err) {
		t.Errorf("new.txt is still there: %v", err)
	}
	if _, d, _ = g.TaskDiff(w.Path); diffList(d) != "modified big.txt (1)" {
		t.Errorf("after the undos the diff lists %s", diffList(d))
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Errorf("the main checkout changed: %q", status)
	}
}

func TestLandTask(t *testing.T) {
	g, dir, w := newTask(t)
	writeFile(t, w.Path, "a.txt", "a teal\n")
	writeFile(t, w.Path, "teal.txt", "teal\n")
	if fresh, _ := g.Task(newTaskOnly(t, g, dir)); fresh.Landed || fresh.Squash.OK || !strings.Contains(fresh.Squash.Why, "nothing to land yet") {
		t.Errorf("a task with nothing done: %+v", fresh)
	}
	task, err := g.Task(w.Path)
	if err != nil {
		t.Fatal(err)
	}
	if task.Landed || task.Ahead != 0 || !task.Uncommitted {
		t.Errorf("with changes and no commits: %+v", task)
	}
	if _, err := g.CommitTask(w.Path, task.Message); err != nil {
		t.Fatal(err)
	}
	writeFile(t, w.Path, "b.txt", "b teal\n")
	if _, err := g.CommitTask(w.Path, "b too"); err != nil {
		t.Fatal(err)
	}
	if task, _ = g.Task(w.Path); !task.Squash.OK || task.Uncommitted || task.Ahead != 2 || task.BaseFolder != dir {
		t.Fatalf("before landing: %+v", task)
	}
	if want := "Teal heading\n\n- b too"; task.Message != want {
		t.Errorf("the suggested message is %q, want %q", task.Message, want)
	}

	res, err := g.LandTask(w.Path, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Base != "main" || res.Folder != dir || res.Commit == "" {
		t.Errorf("landed %+v", res)
	}
	if got := git(t, dir, "log", "-1", "--format=%B"); strings.TrimSpace(got) != "Teal heading\n\n- b too" {
		t.Errorf("main's last commit is %q", got)
	}
	if got := git(t, dir, "rev-list", "--count", "HEAD"); got != "3" {
		t.Errorf("main has %s commits, want 3: the task lands as one", got)
	}
	if readFile(t, dir, "teal.txt") != "teal\n" || readFile(t, dir, "b.txt") != "b teal\n" {
		t.Error("the main checkout's files didn't move with main")
	}
	if status := git(t, dir, "status", "--porcelain"); status != "" {
		t.Errorf("the main checkout isn't clean after landing: %q", status)
	}
	if task, _ = g.Task(w.Path); !task.Landed || task.Squash.OK || !strings.Contains(task.Squash.Why, "already has") {
		t.Errorf("after landing: %+v", task)
	}

	// The branch goes only once it's out of its folder, and only as landed.
	if err := g.DeleteLandedBranch(dir, "teal-heading", "main"); err == nil || !strings.Contains(err.Error(), "still checked out") {
		t.Errorf("deleting a checked-out branch: %v", err)
	}
	if _, err := g.RemoveWorktree(dir, w.Path, false); err != nil {
		t.Fatal(err)
	}
	if err := g.DeleteLandedBranch(dir, "teal-heading", "main"); err != nil {
		t.Fatal(err)
	}
	if git(t, dir, "branch", "--list", "teal-heading") != "" {
		t.Error("the branch is still there")
	}
}

func TestLandTaskRefusals(t *testing.T) {
	g, dir, w := newTask(t)
	if _, err := g.Task(dir); !errors.Is(err, ErrNotATask) {
		t.Errorf("the main checkout as a task: %v", err)
	}
	writeFile(t, w.Path, "a.txt", "a teal\n")
	if _, err := g.CommitTask(w.Path, "teal"); err != nil {
		t.Fatal(err)
	}

	// The main checkout has a change: refused, with where.
	writeFile(t, dir, "b.txt", "b edited\n")
	task, _ := g.Task(w.Path)
	if task.Squash.OK || !strings.Contains(task.Squash.Why, "the "+filepath.Base(dir)+" folder, on main, has changes not committed") {
		t.Errorf("with main's folder changed: %+v", task.Squash)
	}
	if _, err := g.LandTask(w.Path, ""); err == nil {
		t.Error("landed into a folder with changes")
	}

	// main changed a.txt too: refused, naming it.
	git(t, dir, "checkout", "-q", "--", "b.txt")
	writeFile(t, dir, "a.txt", "a red\n")
	git(t, dir, "commit", "-q", "-am", "red")
	task, _ = g.Task(w.Path)
	if task.Squash.OK || task.Behind != 1 || strings.Join(task.Squash.Conflicts, ",") != "a.txt" || !strings.Contains(task.Squash.Why, "pull request") {
		t.Errorf("with a.txt changed on both: %+v", task)
	}
	before := git(t, dir, "rev-parse", "main")
	if _, err := g.LandTask(w.Path, ""); err == nil || git(t, dir, "rev-parse", "main") != before {
		t.Errorf("landed a conflict: %v", err)
	}
	if err := g.DeleteLandedBranch(dir, "teal-heading", "main"); err == nil {
		t.Error("deleted a branch that isn't landed")
	}
}

func TestLandTaskWithTheBaseCheckedOutNowhere(t *testing.T) {
	g, dir, w := newTask(t)
	git(t, dir, "switch", "-q", "-c", "elsewhere")
	writeFile(t, w.Path, "teal.txt", "teal\n")
	if _, err := g.CommitTask(w.Path, "teal"); err != nil {
		t.Fatal(err)
	}
	res, err := g.LandTask(w.Path, "Teal, landed")
	if err != nil {
		t.Fatal(err)
	}
	if res.Folder != "" {
		t.Errorf("landed in %s", res.Folder)
	}
	if got := git(t, dir, "log", "-1", "--format=%s", "main"); got != "Teal, landed" {
		t.Errorf("main's last commit is %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "teal.txt")); !os.IsNotExist(err) {
		t.Error("the folder on another branch got the task's file")
	}
}

func TestParseGitDiffNamesAndBinaries(t *testing.T) {
	out := "diff --git a/old name.txt b/new name.txt\nsimilarity index 90%\nrename from old name.txt\nrename to new name.txt\n" +
		"--- a/old name.txt\n+++ b/new name.txt\n@@ -1 +1 @@\n-a\n+b\n" +
		"diff --git a/pic.png b/pic.png\nnew file mode 100644\nBinary files /dev/null and b/pic.png differ\n" +
		"diff --git a/run.sh b/run.sh\nold mode 100644\nnew mode 100755\n"
	files := parseGitDiff(out)
	var got []string
	for _, f := range files {
		got = append(got, fmt.Sprintf("%s %s<-%s bin=%v hunks=%d", f.Status, f.Path, f.OldPath, f.Binary, len(f.Hunks)))
	}
	want := "renamed new name.txt<-old name.txt bin=false hunks=1 | added pic.png<- bin=true hunks=0 | modified run.sh<- bin=false hunks=0"
	if strings.Join(got, " | ") != want {
		t.Errorf("parsed\n%s\nwant\n%s", strings.Join(got, " | "), want)
	}
}

// newTaskOnly starts another task in dir and returns its folder.
func newTaskOnly(t *testing.T, g *GitService, dir string) string {
	t.Helper()
	w, err := g.AddWorktree(dir, "Nothing yet", "main")
	if err != nil {
		t.Fatal(err)
	}
	return w.Path
}

func TestUndoARenamedFile(t *testing.T) {
	g, _, w := newTask(t)
	git(t, w.Path, "mv", "big.txt", "huge.txt")
	writeFile(t, w.Path, "huge.txt", strings.Replace(numbered(30), "line 15\n", "line fifteen\n", 1))
	_, d, err := g.TaskDiff(w.Path)
	if err != nil {
		t.Fatal(err)
	}
	f := fileOf(d, "huge.txt")
	if f == nil || f.Status != "renamed" || f.OldPath != "big.txt" || len(f.Hunks) != 1 {
		t.Fatalf("the diff lists %s", diffList(d))
	}
	// One hunk would undo the rename too: only the whole file.
	if _, err := g.UndoTaskChange(w.Path, "huge.txt", f.ID, f.Hunks[0].ID); err == nil || !strings.Contains(err.Error(), "undo the whole file") {
		t.Errorf("undoing a renamed file's hunk: %v", err)
	}
	if _, err := g.UndoTaskChange(w.Path, "huge.txt", f.ID, ""); err != nil {
		t.Fatal(err)
	}
	if readFile(t, w.Path, "big.txt") != numbered(30) {
		t.Error("big.txt didn't come back as it was")
	}
	if _, err := os.Stat(filepath.Join(w.Path, "huge.txt")); !os.IsNotExist(err) {
		t.Errorf("huge.txt is still there: %v", err)
	}
	if _, d, _ = g.TaskDiff(w.Path); len(d.Files) != 0 {
		t.Errorf("after undoing the rename the diff lists %s", diffList(d))
	}
}

// A task whose commit the base took as it is (a fast-forward, or a squash
// that made the very same commit) has landed, though nothing is ahead.
func TestAFastForwardedTaskHasLanded(t *testing.T) {
	g, dir, w := newTask(t)
	writeFile(t, w.Path, "a.txt", "a teal\n")
	if _, err := g.CommitTask(w.Path, "Teal heading"); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "merge", "-q", "--ff-only", w.Branch)
	task, err := g.Task(w.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !task.Landed || task.Ahead != 0 || task.Squash.OK || !strings.Contains(task.Squash.Why, "already has everything") {
		t.Errorf("after main fast-forwarded to it: %+v", task)
	}
	// One with nothing done is still not landed.
	if fresh, _ := g.Task(newTaskOnly(t, g, dir)); fresh.Landed || !strings.Contains(fresh.Squash.Why, "nothing to land yet") {
		t.Errorf("a task with nothing done: %+v", fresh)
	}
}
