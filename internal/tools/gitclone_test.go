package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseRepoRefAccepts(t *testing.T) {
	cases := []struct {
		in    string
		owner string
		name  string
		host  string
	}{
		{"owner/repo", "owner", "repo", "github.com"},
		{"github.com/owner/repo", "owner", "repo", "github.com"},
		{"https://github.com/owner/repo", "owner", "repo", "github.com"},
		{"https://github.com/owner/repo.git", "owner", "repo", "github.com"},
		{"https://github.com/owner/repo/", "owner", "repo", "github.com"},
		{"https://github.com/owner/repo/tree/main", "owner", "repo", "github.com"},
		{"git@github.com:owner/repo.git", "owner", "repo", "github.com"},
		{"ssh://git@github.com/owner/repo.git", "owner", "repo", "github.com"},
		{"https://GitHub.com/Owner/My.Repo-1_x", "Owner", "My.Repo-1_x", "github.com"},
		{"https://gitlab.com/group/repo.git", "group", "repo", "gitlab.com"},
		{"  https://github.com/owner/repo  ", "owner", "repo", "github.com"},
	}

	for _, tc := range cases {
		ref, err := ParseRepoRef(tc.in)
		if err != nil {
			t.Fatalf("ParseRepoRef(%q) returned error: %v", tc.in, err)
		}
		if ref.Owner != tc.owner || ref.Name != tc.name || ref.Host != tc.host {
			t.Errorf("ParseRepoRef(%q) = %s/%s on %s, want %s/%s on %s",
				tc.in, ref.Owner, ref.Name, ref.Host, tc.owner, tc.name, tc.host)
		}
		want := "https://" + tc.host + "/" + tc.owner + "/" + tc.name + ".git"
		if ref.CloneURL != want {
			t.Errorf("ParseRepoRef(%q).CloneURL = %q, want %q", tc.in, ref.CloneURL, want)
		}
	}
}

// Anything that could make git touch the local disk, or read the leading token
// as a flag, has to be refused before it reaches the command line.
func TestParseRepoRefRejects(t *testing.T) {
	for _, in := range []string{
		"",
		"   ",
		"repo",
		"https://github.com/owner",
		"file:///etc/passwd",
		"file://C:/Users/someone/secrets",
		"ext::sh -c whoami",
		"--upload-pack=touch /tmp/pwned",
		"-oProxyCommand=whoami",
		"https://github.com/../../etc/passwd",
		"https://github.com/owner/repo with spaces",
		"/absolute/local/path",
		"C:\\Users\\someone\\repo",
	} {
		if ref, err := ParseRepoRef(in); err == nil {
			t.Errorf("ParseRepoRef(%q) accepted it as %q, want an error", in, ref.CloneURL)
		}
	}
}

// Credentials pasted into a URL must not survive into the clone URL — they
// would otherwise be written into .git/config by the clone.
func TestParseRepoRefDropsCredentials(t *testing.T) {
	ref, err := ParseRepoRef("https://ghp_secrettoken@github.com/owner/repo.git")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(ref.CloneURL, "ghp_secrettoken") || strings.Contains(ref.CloneURL, "@") {
		t.Errorf("CloneURL kept credentials: %q", ref.CloneURL)
	}
}

func TestAuthenticatedURLOnlyTouchesGitHub(t *testing.T) {
	SetGitHubToken("test-token")
	t.Cleanup(func() { SetGitHubToken("") })

	got := authenticatedURL("https://github.com/owner/repo.git")
	if !strings.Contains(got, "x-access-token:test-token@github.com") {
		t.Errorf("GitHub URL was not authenticated: %q", got)
	}

	other := "https://gitlab.com/group/repo.git"
	if got := authenticatedURL(other); got != other {
		t.Errorf("non-GitHub URL was rewritten: %q", got)
	}

	// The redactor is what keeps the token out of any message we surface.
	if red := redactRemote(authenticatedURL("https://github.com/owner/repo.git")); strings.Contains(red, "test-token") {
		t.Errorf("redactRemote left the token in: %q", red)
	}
}

// TestCloneWiring drives the real Clone path against a repository on disk. It
// checks the parts that are ours rather than git's: origin ends up clean, the
// exclude file is written, and a failed clone leaves nothing behind.
func TestCloneWiring(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	origin := filepath.Join(t.TempDir(), "origin")
	if err := os.MkdirAll(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"commit", "--allow-empty", "-m", "initial"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = origin
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v — %s", args, err, out)
		}
	}

	// Constructed directly: ParseRepoRef refuses non-https on purpose, and this
	// test needs a source that does not require the network.
	ref := RepoRef{Host: "example.test", Owner: "test", Name: "repo", CloneURL: origin}
	g := NewGitService(t.TempDir())
	dest := filepath.Join(t.TempDir(), "cloned")

	if err := g.Clone(context.Background(), ref, dest, ""); err != nil {
		t.Fatalf("Clone failed: %v", err)
	}

	if got := g.RemoteURL(dest); got != origin {
		t.Errorf("origin = %q, want %q", got, origin)
	}
	excluded, err := os.ReadFile(filepath.Join(dest, ".git", "info", "exclude"))
	if err != nil || !strings.Contains(string(excluded), ".spinui") {
		t.Errorf("clone did not exclude .spinui locally: %v", err)
	}

	// Cloning onto an existing directory must refuse rather than merge.
	if err := g.Clone(context.Background(), ref, dest, ""); err == nil {
		t.Error("Clone overwrote an existing directory")
	}

	// A clone that fails leaves no half-written project in the workspace.
	missing := filepath.Join(t.TempDir(), "nope")
	bad := RepoRef{Host: "example.test", Owner: "test", Name: "repo", CloneURL: filepath.Join(t.TempDir(), "does-not-exist")}
	if err := g.Clone(context.Background(), bad, missing, ""); err == nil {
		t.Fatal("Clone of a missing source succeeded")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("a failed clone left its directory behind")
	}
}

// A repository SpinUI did not create must come back from a commit cycle with
// no files SpinUI added. Writing .gitignore into a cloned repo produced a
// commit the user never made, which the next push sent to their remote.
func TestCommitDoesNotAddGitignoreToExistingRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	repo := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"add", "-A"},
		{"commit", "--allow-empty", "-m", "theirs"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v — %s", args, err, out)
		}
	}

	g := NewGitService(t.TempDir())
	if _, _, err := g.PrepareCommit(repo); err != nil {
		t.Fatalf("PrepareCommit failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(repo, ".gitignore")); !os.IsNotExist(err) {
		t.Error("PrepareCommit wrote a .gitignore into a repository SpinUI did not create")
	}

	status := exec.Command("git", "status", "--porcelain")
	status.Dir = repo
	out, err := status.Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("PrepareCommit dirtied a clean repository:\n%s", out)
	}

	// .spinui still has to be invisible to git — through the local exclude.
	if err := os.MkdirAll(filepath.Join(repo, ".spinui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".spinui", "scratch"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	status = exec.Command("git", "status", "--porcelain")
	status.Dir = repo
	if out, err := status.Output(); err != nil || strings.Contains(string(out), ".spinui") {
		t.Errorf(".spinui is not ignored in an existing repo: %s (%v)", out, err)
	}
}

// A project SpinUI creates from scratch is ours, so it still gets a .gitignore.
func TestFreshProjectStillGetsGitignore(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}

	project := t.TempDir()
	g := NewGitService(t.TempDir())
	if err := g.EnsureInit(project); err != nil {
		t.Fatalf("EnsureInit failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(project, ".gitignore"))
	if err != nil {
		t.Fatalf("fresh project has no .gitignore: %v", err)
	}
	if !strings.Contains(string(data), ".spinui") {
		t.Errorf(".gitignore is missing .spinui: %q", data)
	}
}

func TestExcludeSpinUILocallyIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	info := filepath.Join(dir, ".git", "info")
	if err := os.MkdirAll(info, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(info, "exclude"), []byte("# existing\n*.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	excludeSpinUILocally(dir)
	excludeSpinUILocally(dir)

	data, err := os.ReadFile(filepath.Join(info, "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if n := strings.Count(got, ".spinui"); n != 1 {
		t.Errorf("expected .spinui exactly once, got %d in %q", n, got)
	}
	if !strings.Contains(got, "*.log") {
		t.Errorf("existing exclude rules were lost: %q", got)
	}

	// A clone's .gitignore belongs to whoever wrote it — we must not add to it.
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); !os.IsNotExist(err) {
		t.Error("excludeSpinUILocally created a .gitignore")
	}
}
