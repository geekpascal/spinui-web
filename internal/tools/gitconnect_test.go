package tools

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The preflight is the thing standing between a user and a push into somebody
// else's history, so it is exercised against real repositories on disk rather
// than a mocked git. authenticatedURL leaves a non-GitHub remote alone, which
// is what lets a bare repo in a temp dir stand in for GitHub.

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

// newProject makes a working repository with one commit on master.
func newProject(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "--initial-branch=master")
	gitIdentity(t, dir)
	commitFile(t, dir, "file.txt", content)
	return dir
}

// seedOrigin returns a bare repository holding source's master branch.
func seedOrigin(t *testing.T, source string) string {
	t.Helper()
	origin := newBareOrigin(t)
	git(t, source, "push", origin, "master")
	return origin
}

// cloneOf gives a second working copy of a bare repository, so a test can move
// the two sides apart.
func cloneOf(t *testing.T, origin string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "clone", origin, dir)
	gitIdentity(t, dir)
	return dir
}

func planConnect(t *testing.T, project, origin, branch string, localEmpty bool) ConnectPlan {
	t.Helper()
	g := NewGitService(t.TempDir())
	got, err := g.PlanConnect(ConnectRequest{
		ProjectPath:   project,
		RemoteURL:     origin,
		Branch:        branch,
		DefaultBranch: "master",
		LocalEmpty:    localEmpty,
	})
	if err != nil {
		t.Fatalf("PlanConnect failed: %v", err)
	}
	return got
}

// An empty repository is the only case where pushing blind was ever safe.
func TestPlanConnectEmptyRemote(t *testing.T) {
	requireGit(t)
	got := planConnect(t, newProject(t, "mine"), newBareOrigin(t), "master", false)
	if got.Verdict != ConnectPush || !got.RemoteEmpty {
		t.Fatalf("got %+v, want a push into an empty remote", got)
	}
}

// The case that used to reach git and come back as "fetch first": a repository
// the user already owns, holding a project that has nothing to do with this one.
func TestPlanConnectUnrelatedHistories(t *testing.T) {
	requireGit(t)
	origin := seedOrigin(t, newProject(t, "someone else's work"))

	got := planConnect(t, newProject(t, "my work"), origin, "master", false)
	if got.Verdict != ConnectUnrelated {
		t.Fatalf("got %s (%s), want %s", got.Verdict, got.Message, ConnectUnrelated)
	}
}

// A branch new to a repository this project does share a history with is an
// ordinary feature branch, not a collision.
func TestPlanConnectNewBranchOnRelatedHistory(t *testing.T) {
	requireGit(t)
	project := newProject(t, "shared")
	origin := seedOrigin(t, project)
	git(t, project, "checkout", "-b", "feature")
	commitFile(t, project, "feature.txt", "new")

	got := planConnect(t, project, origin, "feature", false)
	if got.Verdict != ConnectPush {
		t.Fatalf("got %s (%s), want %s", got.Verdict, got.Message, ConnectPush)
	}
}

// A branch new to a repository that shares nothing would push a second,
// disconnected tree into someone's repository — quietly, and successfully.
func TestPlanConnectNewBranchOnUnrelatedHistory(t *testing.T) {
	requireGit(t)
	origin := seedOrigin(t, newProject(t, "theirs"))

	mine := newProject(t, "mine")
	git(t, mine, "checkout", "-b", "feature")

	got := planConnect(t, mine, origin, "feature", false)
	if got.Verdict != ConnectUnrelated {
		t.Fatalf("got %s (%s), want %s", got.Verdict, got.Message, ConnectUnrelated)
	}
}

func TestPlanConnectAheadBehindAndSplit(t *testing.T) {
	requireGit(t)

	t.Run("ahead", func(t *testing.T) {
		project := newProject(t, "shared")
		origin := seedOrigin(t, project)
		commitFile(t, project, "extra.txt", "more")

		got := planConnect(t, project, origin, "master", false)
		if got.Verdict != ConnectPush || got.Ahead != 1 {
			t.Fatalf("got %+v, want a 1-commit push", got)
		}
	})

	t.Run("up to date", func(t *testing.T) {
		project := newProject(t, "shared")
		got := planConnect(t, project, seedOrigin(t, project), "master", false)
		if got.Verdict != ConnectUpToDate {
			t.Fatalf("got %s (%s), want %s", got.Verdict, got.Message, ConnectUpToDate)
		}
	})

	t.Run("behind", func(t *testing.T) {
		upstream := newProject(t, "shared")
		origin := seedOrigin(t, upstream)
		project := cloneOf(t, origin)

		commitFile(t, upstream, "later.txt", "newer")
		git(t, upstream, "push", origin, "master")

		got := planConnect(t, project, origin, "master", false)
		if got.Verdict != ConnectFastForward || got.Behind != 1 {
			t.Fatalf("got %+v, want a 1-commit fast-forward", got)
		}
	})

	t.Run("diverged", func(t *testing.T) {
		upstream := newProject(t, "shared")
		origin := seedOrigin(t, upstream)
		project := cloneOf(t, origin)

		commitFile(t, upstream, "theirs.txt", "theirs")
		git(t, upstream, "push", origin, "master")
		commitFile(t, project, "mine.txt", "mine")

		got := planConnect(t, project, origin, "master", false)
		if got.Verdict != ConnectDiverged || got.Ahead != 1 || got.Behind != 1 {
			t.Fatalf("got %+v, want a 1/1 divergence", got)
		}
	})
}

// An empty folder pointed at a repository with history: the user asked to
// connect the two, and pushing an empty tree over the repository is the one
// outcome nobody wants.
func TestPlanConnectAdoptsIntoEmptyProject(t *testing.T) {
	requireGit(t)
	origin := seedOrigin(t, newProject(t, "theirs"))

	project := t.TempDir()
	git(t, project, "init", "--initial-branch=master")

	got := planConnect(t, project, origin, "master", true)
	if got.Verdict != ConnectAdopt || got.RemoteBranch != "master" {
		t.Fatalf("got %+v, want an adopt of master", got)
	}
}

// Two empty sides is a user mistake, not a connection.
func TestPlanConnectEmptyBothSides(t *testing.T) {
	requireGit(t)
	project := t.TempDir()
	git(t, project, "init", "--initial-branch=master")

	got := planConnect(t, project, newBareOrigin(t), "master", true)
	if got.Verdict != ConnectUnrelated {
		t.Fatalf("got %s (%s), want a refusal", got.Verdict, got.Message)
	}
}

// The preflight must leave no trace: a check that concludes "do not connect"
// cannot be the reason a stray ref, or a live origin, shows up in the project.
func TestPlanConnectLeavesNothingBehind(t *testing.T) {
	requireGit(t)
	project := newProject(t, "shared")
	origin := seedOrigin(t, project)
	commitFile(t, project, "extra.txt", "more")

	planConnect(t, project, origin, "master", false)

	if refs := git(t, project, "for-each-ref", "--format=%(refname)", "refs/spinui"); refs != "" {
		t.Fatalf("preflight left refs behind: %q", refs)
	}
	if url := NewGitService(t.TempDir()).RemoteURL(project); url != "" {
		t.Fatalf("preflight set origin to %q — it must decide before connecting", url)
	}
}

// AdoptRemoteBranch is what an empty project gets instead of a push.
func TestAdoptRemoteBranch(t *testing.T) {
	requireGit(t)
	origin := seedOrigin(t, newProject(t, "theirs"))

	project := t.TempDir()
	git(t, project, "init", "--initial-branch=master")
	gitIdentity(t, project)

	g := NewGitService(t.TempDir())
	if err := g.SetRemote(project, origin); err != nil {
		t.Fatal(err)
	}
	if err := g.AdoptRemoteBranch(project, "master"); err != nil {
		t.Fatalf("AdoptRemoteBranch failed: %v", err)
	}

	body, err := os.ReadFile(filepath.Join(project, "file.txt"))
	if err != nil || string(body) != "theirs" {
		t.Fatalf("adopted tree = %q (%v), want the remote's contents", body, err)
	}
	// Upstream matters: without it the dialog reports the whole history as
	// unpushed the moment it reopens.
	if state := g.RemoteStatus(project); !state.HasUpstre || state.Ahead != 0 || state.Behind != 0 {
		t.Fatalf("remote state after adopt = %+v, want an in-sync tracked branch", state)
	}
}

func TestProjectHasFiles(t *testing.T) {
	requireGit(t)

	if ProjectHasFiles(t.TempDir()) {
		t.Error("an empty folder reported files")
	}

	// EnsureInit leaves .git, a .gitignore and a commit behind. None of that is
	// the user's, so the folder is still empty as far as this question goes.
	initialized := t.TempDir()
	g := NewGitService(t.TempDir())
	if err := g.EnsureInit(initialized); err != nil {
		t.Fatal(err)
	}
	if ProjectHasFiles(initialized) {
		t.Error("a folder holding only SpinUI's own scaffolding reported files")
	}

	if err := os.WriteFile(filepath.Join(initialized, "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ProjectHasFiles(initialized) {
		t.Error("a folder with a source file reported empty")
	}

	// A .gitignore the user wrote is theirs, and adopting over it would lose it.
	own := t.TempDir()
	if err := os.WriteFile(filepath.Join(own, ".gitignore"), []byte("dist/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ProjectHasFiles(own) {
		t.Error("a user's own .gitignore was treated as SpinUI's")
	}
}

func TestPickRemoteBranch(t *testing.T) {
	heads := map[string]string{"main": "a", "dev": "b"}
	if got := pickRemoteBranch(heads, "main", "master"); got != "main" {
		t.Errorf("preferred branch = %q, want main", got)
	}
	if got := pickRemoteBranch(heads, "missing", "dev"); got != "dev" {
		t.Errorf("fallback branch = %q, want dev", got)
	}
	// No preference and no fallback still has to be the same answer twice.
	if got := pickRemoteBranch(heads, "", ""); got != "main" {
		t.Errorf("default branch = %q, want main", got)
	}
	if got := pickRemoteBranch(map[string]string{}, "main", ""); got != "" {
		t.Errorf("empty remote = %q, want an empty string", got)
	}
}
