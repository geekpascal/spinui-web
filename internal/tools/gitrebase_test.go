package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// divergedPair sets up a bare origin with a work clone that has one commit of
// its own and one it has never seen, which is the state the Publish dialog kept
// offering an impossible pull for.
func divergedPair(t *testing.T, localFile, remoteFile, localBody, remoteBody string) (work, branch string) {
	t.Helper()

	origin := newBareOrigin(t)

	author := filepath.Join(t.TempDir(), "author")
	git(t, t.TempDir(), "clone", origin, author)
	gitIdentity(t, author)
	commitFile(t, author, "shared.txt", "base")
	branch = NewGitService(t.TempDir()).CurrentBranch(author)
	git(t, author, "push", "origin", branch)

	work = filepath.Join(t.TempDir(), "work")
	git(t, t.TempDir(), "clone", origin, work)
	gitIdentity(t, work)

	commitFile(t, author, remoteFile, remoteBody)
	git(t, author, "push", "origin", branch)
	commitFile(t, work, localFile, localBody)

	return work, branch
}

// The happy path: local work lands on top of the remote commits, both files
// survive, and the branch is left purely ahead so a plain push finishes it.
func TestRebaseReplaysLocalCommitsOntoRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	work, _ := divergedPair(t, "local-only.txt", "remote-only.txt", "ours", "theirs")
	g := NewGitService(t.TempDir())

	// The clone's tracking ref predates the remote commit; the counts only mean
	// anything once it has been updated, which is what the dialog's opening
	// refresh does.
	if err := g.Fetch(work); err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if state := g.RemoteStatus(work); !state.Diverged {
		t.Fatalf("setup is not diverged: ahead=%d behind=%d", state.Ahead, state.Behind)
	}

	res, err := g.Rebase(work)
	if err != nil {
		t.Fatalf("Rebase failed: %v", err)
	}
	if res.Replayed != 1 || res.Onto != 1 {
		t.Errorf("replayed=%d onto=%d, want 1/1", res.Replayed, res.Onto)
	}
	if res.BackupRef == "" {
		t.Error("no backup ref was recorded")
	}

	for _, name := range []string{"local-only.txt", "remote-only.txt"} {
		if _, err := os.Stat(filepath.Join(work, name)); err != nil {
			t.Errorf("%s is missing from the working tree after the rebase: %v", name, err)
		}
	}

	state := g.RemoteStatus(work)
	if state.Behind != 0 || state.Ahead != 1 || state.Diverged {
		t.Errorf("after the rebase: ahead=%d behind=%d diverged=%v, want 1/0/false",
			state.Ahead, state.Behind, state.Diverged)
	}
}

// A conflict must leave nothing behind: no parked rebase, no altered files, and
// a commit graph identical to the one the operation started from.
func TestRebaseRestoresEverythingOnConflict(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	// Both sides change the same file, which git cannot replay cleanly.
	work, _ := divergedPair(t, "contested.txt", "contested.txt", "ours", "theirs")
	g := NewGitService(t.TempDir())

	headBefore := git(t, work, "rev-parse", "HEAD")

	res, err := g.Rebase(work)
	if err == nil {
		t.Fatal("Rebase reported success on a conflicting history")
	}
	if len(res.Conflicts) == 0 || res.Conflicts[0] != "contested.txt" {
		t.Errorf("conflicts = %v, want the contested file named", res.Conflicts)
	}
	if !strings.Contains(err.Error(), "contested.txt") {
		t.Errorf("the error does not name the conflicted file: %v", err)
	}

	if got := git(t, work, "rev-parse", "HEAD"); got != headBefore {
		t.Errorf("HEAD moved to %s after a failed rebase, want %s", got, headBefore)
	}
	if rebaseInProgress(work) {
		t.Error("a half-finished rebase was left in the project")
	}
	if body, err := os.ReadFile(filepath.Join(work, "contested.txt")); err != nil {
		t.Errorf("the contested file is gone: %v", err)
	} else if strings.Contains(string(body), "<<<<<<<") {
		t.Error("conflict markers were left in the working tree")
	}
	if status := git(t, work, "status", "--porcelain"); status != "" {
		t.Errorf("the working tree is not clean after the restore:\n%s", status)
	}
	// The backup ref exists either way — it is the user's undo.
	if res.BackupRef != "" {
		if got := git(t, work, "rev-parse", res.BackupRef); got != headBefore {
			t.Errorf("backup ref points at %s, want %s", got, headBefore)
		}
	}
}

// Rebase is for a split history only. A branch with nothing of its own should
// be told to pull, not have its commits rewritten for no reason.
func TestRebaseRefusesWhenNothingToReplay(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	origin := newBareOrigin(t)

	author := filepath.Join(t.TempDir(), "author")
	git(t, t.TempDir(), "clone", origin, author)
	gitIdentity(t, author)
	commitFile(t, author, "a.txt", "one")
	branch := NewGitService(t.TempDir()).CurrentBranch(author)
	git(t, author, "push", "origin", branch)

	work := filepath.Join(t.TempDir(), "work")
	git(t, t.TempDir(), "clone", origin, work)
	gitIdentity(t, work)

	commitFile(t, author, "b.txt", "two")
	git(t, author, "push", "origin", branch)

	g := NewGitService(t.TempDir())
	if _, err := g.Rebase(work); err == nil {
		t.Fatal("Rebase rewrote a branch that was only behind")
	} else if !strings.Contains(err.Error(), "pull instead") {
		t.Errorf("the error does not point at the right operation: %v", err)
	}
}

// A rebase someone is resolving by hand in a terminal must not be trampled.
func TestRebaseRefusesWhileAnotherIsInProgress(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	work, branch := divergedPair(t, "contested.txt", "contested.txt", "ours", "theirs")

	g := NewGitService(t.TempDir())
	if err := g.Fetch(work); err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	// Start a conflicting rebase by hand and leave it parked, exactly as a user
	// resolving it in a terminal would.
	cmd := exec.Command("git", "rebase", "refs/remotes/origin/"+branch)
	cmd.Dir = work
	_ = cmd.Run()
	if !rebaseInProgress(work) {
		t.Fatal("could not park a rebase to test against")
	}

	if _, err := g.Rebase(work); err == nil {
		t.Fatal("Rebase started on top of a rebase already in progress")
	} else if !strings.Contains(err.Error(), "already in progress") {
		t.Errorf("the error does not explain the refusal: %v", err)
	}
}

// Diverged is its own state, not a flavour of behind. The dialog reads this
// field to decide whether a pull is even possible.
func TestRemoteStatusReportsDiverged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	work, _ := divergedPair(t, "local-only.txt", "remote-only.txt", "ours", "theirs")
	g := NewGitService(t.TempDir())
	if err := g.Fetch(work); err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}

	state := g.RemoteStatus(work)
	if !state.Diverged || state.Ahead != 1 || state.Behind != 1 {
		t.Errorf("ahead=%d behind=%d diverged=%v, want 1/1/true", state.Ahead, state.Behind, state.Diverged)
	}
}
