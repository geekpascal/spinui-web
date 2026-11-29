package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// git runs a git command in dir and fails the test if it does not succeed.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v — %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func gitIdentity(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "config", "user.email", "test@example.com")
	git(t, dir, "config", "user.name", "Test")
}

// newBareOrigin returns a bare repository usable as a stand-in for GitHub.
func newBareOrigin(t *testing.T) string {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "origin.git")
	// Pin HEAD to master: the tests push master, and a machine whose git
	// defaults to "main" would otherwise hand clones a HEAD with no branch.
	git(t, t.TempDir(), "init", "--bare", "--initial-branch=master", origin)
	return origin
}

func commitFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "add "+name)
}

// A branch whose upstream was recorded as a URL — what `git push --set-upstream
// <url>` leaves behind — must be rewritten to track origin. The old form both
// wrote the access token into .git/config and made @{upstream} unresolvable,
// which is why a fully pushed project kept reporting its whole history as
// unpushed.
func TestRepairUpstreamRewritesURLRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	origin := newBareOrigin(t)
	work := t.TempDir()
	git(t, work, "init")
	gitIdentity(t, work)
	commitFile(t, work, "a.txt", "one")
	git(t, work, "remote", "add", "origin", origin)

	branch := NewGitService(t.TempDir()).CurrentBranch(work)
	const leaked = "https://x-access-token:s3cr3t-token@github.com/owner/repo.git"
	git(t, work, "config", "branch."+branch+".remote", leaked)
	git(t, work, "config", "branch."+branch+".merge", "refs/heads/"+branch)

	g := NewGitService(t.TempDir())
	if !g.RepairUpstream(work, branch) {
		t.Fatal("RepairUpstream reported no change on a URL-valued upstream")
	}

	if got := git(t, work, "config", "--get", "branch."+branch+".remote"); got != "origin" {
		t.Errorf("branch.%s.remote = %q, want \"origin\"", branch, got)
	}
	config, err := os.ReadFile(filepath.Join(work, ".git", "config"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(config), "s3cr3t-token") {
		t.Error("the access token is still in .git/config after the repair")
	}

	// A branch that already tracks a real remote must be left alone.
	if g.RepairUpstream(work, branch) {
		t.Error("RepairUpstream changed an already-correct upstream")
	}
}

// Ahead/behind has to be measured against what is actually on the remote. A
// pushed branch with no upstream configured used to report every commit it had
// as outstanding, so the dialog showed the same backlog after every push.
func TestRemoteStatusCountsAgainstTrackingRef(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	origin := newBareOrigin(t)
	work := t.TempDir()
	git(t, work, "init")
	gitIdentity(t, work)
	commitFile(t, work, "a.txt", "one")
	commitFile(t, work, "b.txt", "two")
	git(t, work, "remote", "add", "origin", origin)

	g := NewGitService(t.TempDir())
	branch := g.CurrentBranch(work)

	// Pushed without --set-upstream: the tracking ref exists, the upstream
	// config does not. Everything is on the remote, so nothing is outstanding.
	git(t, work, "push", "origin", branch)
	if state := g.RemoteStatus(work); state.Ahead != 0 || state.Behind != 0 {
		t.Errorf("after a full push: ahead=%d behind=%d, want 0/0", state.Ahead, state.Behind)
	}

	commitFile(t, work, "c.txt", "three")
	state := g.RemoteStatus(work)
	if state.Ahead != 1 || state.Behind != 0 {
		t.Errorf("after one local commit: ahead=%d behind=%d, want 1/0", state.Ahead, state.Behind)
	}
	if !state.HasRemote {
		t.Error("HasRemote is false for a project with an origin")
	}

	unpushed := g.UnpushedHashes(work)
	if len(unpushed) != 1 {
		t.Fatalf("UnpushedHashes after one local commit: got %d, want 1", len(unpushed))
	}
	head, err := gitOut(work, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !unpushed[head] {
		t.Errorf("HEAD %s missing from UnpushedHashes", head)
	}
}

// A project with no remote at all is the one case where counting the whole
// branch as unpushed is the right answer.
func TestRemoteStatusWithoutRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	work := t.TempDir()
	git(t, work, "init")
	gitIdentity(t, work)
	commitFile(t, work, "a.txt", "one")

	state := NewGitService(t.TempDir()).RemoteStatus(work)
	if state.HasRemote || state.Ahead != 0 {
		t.Errorf("no-remote project reported HasRemote=%v ahead=%d", state.HasRemote, state.Ahead)
	}
}

// Pull must leave the remote-tracking ref where the pull put the branch.
// Merging FETCH_HEAD instead — which is what `git pull <url>` does — fetches
// the commits but leaves refs/remotes/origin/* behind, so the dialog goes on
// offering to pull commits that are already in the working tree.
func TestPullFastForwardsAndUpdatesTracking(t *testing.T) {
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

	// The other side moves on.
	commitFile(t, author, "b.txt", "two")
	git(t, author, "push", "origin", branch)

	g := NewGitService(t.TempDir())
	if err := g.Fetch(work); err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if state := g.RemoteStatus(work); state.Behind != 1 {
		t.Fatalf("behind = %d after the remote moved, want 1", state.Behind)
	}

	if _, err := g.Pull(work); err != nil {
		t.Fatalf("Pull failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(work, "b.txt")); err != nil {
		t.Errorf("the pulled file is not in the working tree: %v", err)
	}
	state := g.RemoteStatus(work)
	if state.Ahead != 0 || state.Behind != 0 {
		t.Errorf("after the pull: ahead=%d behind=%d, want 0/0", state.Ahead, state.Behind)
	}
}

// Diverged history is a refusal, not a merge commit made behind the user's back.
func TestPullRefusesDivergedBranch(t *testing.T) {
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

	commitFile(t, author, "remote-only.txt", "theirs")
	git(t, author, "push", "origin", branch)
	commitFile(t, work, "local-only.txt", "ours")

	g := NewGitService(t.TempDir())
	_, err := g.Pull(work)
	if err == nil {
		t.Fatal("Pull merged a diverged branch instead of refusing")
	}
	if !strings.Contains(err.Error(), "diverged") {
		t.Errorf("error does not name the problem: %v", err)
	}
}
