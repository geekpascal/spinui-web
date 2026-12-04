package tools

import (
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"spinui/internal/githubtest"
)

// fakeGitHub starts a stand-in GitHub for acme/shop and points SpinUI at it.
func fakeGitHub(t *testing.T) *githubtest.Server {
	t.Helper()
	gh := githubtest.New("acme", "shop")
	t.Cleanup(gh.Close)
	t.Setenv("GITHUB_API_URL", gh.URL)
	t.Setenv("GITHUB_TOKEN", gh.Token)
	SetGitHubToken("")
	return gh
}

// shopOnGitHub is a project whose origin is https://github.com/acme/shop,
// which git reaches as a local bare repository (also returned), on main
// with one commit.
func shopOnGitHub(t *testing.T, gh *githubtest.Server) (dir, bare string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	bare = filepath.Join(root, "shop.git")
	git(t, root, "init", "-q", "--bare", "--initial-branch=main", bare)
	dir = filepath.Join(root, "shop")
	git(t, root, "init", "-q", "--initial-branch=main", dir)
	gitIdentity(t, dir)
	pointAtBare(t, dir, bare, gh.Token)
	git(t, dir, "remote", "add", "origin", "https://github.com/acme/shop.git")
	writeFile(t, dir, "index.html", "<h1>Shop</h1>\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "First")
	git(t, dir, "push", "-q", bare, "main")
	git(t, dir, "fetch", "-q", bare, "+refs/heads/main:refs/remotes/origin/main")
	git(t, dir, "branch", "-q", "--set-upstream-to=origin/main", "main")
	gh.BranchSHA = func(branch string) string {
		out, err := exec.Command("git", "-C", bare, "rev-parse", "--verify", "-q", "refs/heads/"+branch).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	return dir, bare
}

// pointAtBare makes git in dir reach github.com/acme/shop at the bare
// repository instead, through the URL with the token that SpinUI fetches
// and pushes with. The plain URL is left alone: git remote get-url applies
// insteadOf, and SpinUI reads the repository's name from it.
func pointAtBare(t *testing.T, dir, bare, token string) {
	t.Helper()
	git(t, dir, "config", "url."+bare+".insteadOf", "https://x-access-token:"+token+"@github.com/acme/shop.git")
}

func TestGitHubRepoOfReadsOrigin(t *testing.T) {
	g := NewGitService(t.TempDir())
	dir := newPanelRepo(t)
	if _, err := g.GitHubRepoOf(dir); !errors.Is(err, ErrNoGitHubRemote) {
		t.Fatalf("no origin: got %v, want ErrNoGitHubRemote", err)
	}
	for remote, want := range map[string]string{
		"https://github.com/acme/shop.git":   "acme/shop",
		"https://github.com/acme/shop":       "acme/shop",
		"git@github.com:acme/shop.git":       "acme/shop",
		"ssh://git@github.com/acme/shop.git": "acme/shop",
	} {
		git(t, dir, "remote", "add", "origin", remote)
		got, err := g.GitHubRepoOf(dir)
		if err != nil || got.String() != want {
			t.Errorf("%s: got %v %v, want %s", remote, got, err, want)
		}
		git(t, dir, "remote", "remove", "origin")
	}
	git(t, dir, "remote", "add", "origin", "https://example.com/x.git")
	if _, err := g.GitHubRepoOf(dir); err == nil || !strings.Contains(err.Error(), "github.com") {
		t.Fatalf("a remote elsewhere: got %v, want it refused", err)
	}
}

func TestGitHubAPIURLMustBeHTTPS(t *testing.T) {
	for value, ok := range map[string]bool{
		"":                               true,
		"https://ghe.example.com/api/v3": true,
		"http://127.0.0.1:9999":          true,
		"http://localhost:9999/":         true,
		"http://ghe.example.com/api/v3":  false,
		"ftp://x":                        false,
	} {
		t.Setenv("GITHUB_API_URL", value)
		base, err := githubAPIBase()
		if (err == nil) != ok {
			t.Errorf("GITHUB_API_URL=%q: got %q %v, want ok=%v", value, base, err, ok)
		}
		if ok && strings.HasSuffix(base, "/") {
			t.Errorf("GITHUB_API_URL=%q: %q keeps its trailing slash", value, base)
		}
	}
}

func TestCommitChecksSumsUp(t *testing.T) {
	gh := fakeGitHub(t)
	repo := RepoSlug{"acme", "shop"}
	gh.Checks["abc"] = []githubtest.CheckRun{
		{ID: 1, Name: "Linux", Status: "completed", Conclusion: "failure"},
		{ID: 5, Name: "Linux", Status: "completed", Conclusion: "success"}, // the re-run
		{ID: 2, Name: "macOS", Status: "in_progress"},
		{ID: 3, Name: "Windows", Status: "completed", Conclusion: "timed_out"},
		{ID: 4, Name: "Docs", Status: "completed", Conclusion: "skipped"},
	}
	gh.Statuses["abc"] = []githubtest.Status{{Context: "deploy", State: "pending", Description: "Waiting"}}
	checks, err := CommitChecks(repo, "abc")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range checks.Runs {
		got = append(got, c.Name+" "+c.State+" "+c.Detail)
	}
	want := []string{"Windows failed timed out", "deploy running Waiting", "macOS running ", "Linux passed ", "Docs skipped "}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runs:\n got %q\nwant %q", got, want)
	}
	if checks.State != "failed" || checks.Failed != 1 || checks.Running != 2 || checks.Passed != 1 || checks.Skipped != 1 {
		t.Fatalf("summary: %+v", checks)
	}
	if none, _ := CommitChecks(repo, "nothing-ran"); none.State != "none" || none.Runs == nil {
		t.Fatalf("no checks: %+v", none)
	}
}

func TestPullRequestDetailGathersEverything(t *testing.T) {
	gh := fakeGitHub(t)
	gh.AllowRebase = false
	repo := RepoSlug{"acme", "shop"}
	pr := gh.AddPull(githubtest.Pull{Title: "Teal heading", Body: "Makes it teal.", Head: "feature/teal", HeadSHA: "abc", Base: "main", Author: "ana"})
	gh.Checks["abc"] = []githubtest.CheckRun{{ID: 1, Name: "Linux", Status: "completed", Conclusion: "success"}}
	gh.Reviews[pr.Number] = []githubtest.Review{
		{Author: "bo", State: "CHANGES_REQUESTED", Body: "Darker, please."},
		{Author: "cy", State: "APPROVED"},
		{Author: "bo", State: "DISMISSED"},
		{Author: "dee", State: "COMMENTED"},          // the wrapper of line comments
		{Author: "dee", State: "PENDING", Body: "x"}, // a draft
	}
	gh.LineComments[pr.Number] = []githubtest.LineComment{
		{ID: 11, Author: "bo", Body: "Use #0f766e here.", Path: "styles.css", Line: 2, Hunk: "@@ -1,2 +1,2 @@\n body {}\n-h1 { color: blue; }\n+h1 { color: teal; }"},
		{ID: 12, Author: "cy", Body: "Old note.", Path: "index.html", OriginalLine: 4},
	}
	gh.Conversation[pr.Number] = []githubtest.Comment{{ID: 21, Author: "cy", Body: "Looks good overall."}}

	d, err := GetPullRequestDetail(repo, pr.Number)
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Teal heading" || d.Head != "feature/teal" || !d.SameRepo || d.State != "open" || d.CommentCount != 3 {
		t.Fatalf("the pull request: %+v", d.PullRequest)
	}
	if d.Checks.State != "passed" {
		t.Fatalf("checks: %+v", d.Checks)
	}
	// bo's request for changes was dismissed, so cy's approval stands.
	if d.ReviewState != "approved" {
		t.Fatalf("review state %q, want approved", d.ReviewState)
	}
	var reviews []string
	for _, r := range d.Reviews {
		reviews = append(reviews, r.Author+" "+r.State)
	}
	if want := []string{"bo changes_requested", "cy approved", "bo dismissed"}; !reflect.DeepEqual(reviews, want) {
		t.Fatalf("reviews %q, want %q", reviews, want)
	}
	var comments []string
	for _, c := range d.Comments {
		s := c.Kind + " " + c.Author
		if c.Path != "" {
			s += " " + c.Path + ":" + strconv.Itoa(c.Line)
		}
		if c.Outdated {
			s += " outdated"
		}
		comments = append(comments, s)
	}
	if want := []string{"conversation cy", "review bo styles.css:2", "review cy index.html:4 outdated"}; !reflect.DeepEqual(comments, want) {
		t.Fatalf("comments %q, want %q", comments, want)
	}
	if strings.Count(d.Comments[1].Hunk, "\n") != 3 {
		t.Fatalf("the hunk keeps its last 4 lines: %q", d.Comments[1].Hunk)
	}
	if !reflect.DeepEqual(d.MergeMethods, []string{"squash", "merge"}) || d.DefaultBranch != "main" {
		t.Fatalf("settings: %+v", d.RepoSettings)
	}
}

func TestPullRequestOfBranch(t *testing.T) {
	gh := fakeGitHub(t)
	repo := RepoSlug{"acme", "shop"}
	got, err := PullRequestOfBranch(repo, "feature/teal")
	if err != nil || got.Pull != nil {
		t.Fatalf("no pull request yet: got %+v %v", got, err)
	}
	pr := gh.AddPull(githubtest.Pull{Title: "Teal", Head: "feature/teal", HeadSHA: "abc", Base: "main"})
	gh.AddPull(githubtest.Pull{Title: "Other", Head: "fix/other", HeadSHA: "def", Base: "main"})
	gh.Checks["abc"] = []githubtest.CheckRun{{ID: 1, Name: "Linux", Status: "in_progress"}}
	gh.Reviews[pr.Number] = []githubtest.Review{{Author: "bo", State: "CHANGES_REQUESTED"}}
	got, err = PullRequestOfBranch(repo, "feature/teal")
	if err != nil {
		t.Fatal(err)
	}
	if got.Pull == nil || got.Pull.Number != pr.Number || got.Checks.State != "running" || got.ReviewState != "changes_requested" {
		t.Fatalf("got %+v", got)
	}
	if !gh.Seen("GET /repos/acme/shop/pulls?direction=desc&head=acme%3Afeature%2Fteal") {
		t.Fatalf("it didn't ask for the branch's pull requests: %q", gh.Requests)
	}
	// A merged one is shown as merged, without asking for its checks.
	gh.Pull(pr.Number).Merged = true
	got, _ = PullRequestOfBranch(repo, "feature/teal")
	if got.Pull.State != "merged" || got.Checks != nil {
		t.Fatalf("merged: %+v", got)
	}
}

func TestCreatePullRequest(t *testing.T) {
	gh := fakeGitHub(t)
	repo := RepoSlug{"acme", "shop"}
	for _, bad := range []struct{ title, head, base, want string }{
		{"", "feature/teal", "main", "title"},
		{"Teal", "main", "main", "into itself"},
		{"Teal", "", "main", "branch"},
	} {
		if _, err := CreatePullRequest(repo, bad.title, "", bad.head, bad.base, false); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%+v: got %v, want an error about %s", bad, err, bad.want)
		}
	}
	pr, err := CreatePullRequest(repo, " Teal heading ", "Body text", "feature/teal", "main", true)
	if err != nil {
		t.Fatal(err)
	}
	made := gh.Pull(pr.Number)
	if made.Title != "Teal heading" || made.Body != "Body text" || made.Head != "feature/teal" || made.Base != "main" || !made.Draft {
		t.Fatalf("GitHub got %+v", made)
	}
	if _, err := CreatePullRequest(repo, "Again", "", "feature/teal", "main", false); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("a second one for the branch: got %v", err)
	}
}

func TestMergePullRequestOnlyWhatWasSeen(t *testing.T) {
	gh := fakeGitHub(t)
	repo := RepoSlug{"acme", "shop"}
	pr := gh.AddPull(githubtest.Pull{Title: "Teal", Head: "feature/teal", HeadSHA: "new", Base: "main"})
	if _, err := MergePullRequest(repo, pr.Number, "octopus", "new"); err == nil {
		t.Fatal("an unknown method was sent")
	}
	if _, err := MergePullRequest(repo, pr.Number, "squash", ""); err == nil {
		t.Fatal("a merge without the commit seen was sent")
	}
	if _, err := MergePullRequest(repo, pr.Number, "squash", "old"); !errors.Is(err, ErrPullRequestMoved) {
		t.Fatalf("head moved: got %v, want ErrPullRequestMoved", err)
	}
	if len(gh.MergesDone()) != 0 {
		t.Fatal("it merged anyway")
	}
	res, err := MergePullRequest(repo, pr.Number, "squash", "new")
	if err != nil || res.SHA == "" {
		t.Fatalf("merge: %+v %v", res, err)
	}
	if got := gh.MergesDone(); len(got) != 1 || got[0] != (githubtest.Merge{Number: pr.Number, Method: "squash", SHA: "new"}) {
		t.Fatalf("GitHub got %+v", got)
	}
	if _, err := MergePullRequest(repo, pr.Number, "squash", "new"); err == nil || !strings.Contains(err.Error(), "not mergeable") {
		t.Fatalf("merging twice: got %v", err)
	}
}

func TestDeleteGitHubBranchEscapesItsName(t *testing.T) {
	gh := fakeGitHub(t)
	if err := DeleteGitHubBranch(RepoSlug{"acme", "shop"}, "feature/teal tint"); err != nil {
		t.Fatal(err)
	}
	if !gh.Seen("DELETE /repos/acme/shop/git/refs/heads/feature/teal%20tint") || len(gh.Deleted) != 1 || gh.Deleted[0] != "feature/teal tint" {
		t.Fatalf("requests %q, deleted %q", gh.Requests, gh.Deleted)
	}
}

func TestBadTokenSaysSo(t *testing.T) {
	gh := fakeGitHub(t)
	t.Setenv("GITHUB_TOKEN", "wrong")
	_, err := ListPullRequests(RepoSlug{"acme", "shop"})
	var apiErr *GitHubAPIError
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || !strings.Contains(err.Error(), "rejected the token") {
		t.Fatalf("got %v", err)
	}
	_ = gh
}

func TestBranchChangesSince(t *testing.T) {
	gh := fakeGitHub(t)
	dir, _ := shopOnGitHub(t, gh)
	g := NewGitService(t.TempDir())
	git(t, dir, "checkout", "-q", "-b", "feature/teal")
	writeFile(t, dir, "styles.css", "h1 { color: teal; }\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "Add teal styles", "-m", "For the heading.")
	writeFile(t, dir, "index.html", "<h1 class=teal>Shop</h1>\n")
	git(t, dir, "commit", "-q", "-am", "Use the teal class")
	got, err := g.BranchChangesSince(dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"Add teal styles\n\nFor the heading.", "Use the teal class"}; !reflect.DeepEqual(got.Commits, want) {
		t.Fatalf("commits %q, want %q", got.Commits, want)
	}
	if !strings.Contains(got.Stat, "styles.css") || !strings.Contains(got.Stat, "2 files changed") {
		t.Fatalf("stat %q", got.Stat)
	}
	if _, err := g.BranchChangesSince(dir, "nope"); err == nil {
		t.Fatal("a base that isn't there was compared")
	}
}

func TestCheckoutFromGitHub(t *testing.T) {
	gh := fakeGitHub(t)
	dir, bare := shopOnGitHub(t, gh)
	g := NewGitService(t.TempDir())

	// Someone else's branch, only on GitHub.
	other := filepath.Join(t.TempDir(), "other")
	git(t, t.TempDir(), "clone", "-q", bare, other)
	gitIdentity(t, other)
	git(t, other, "checkout", "-q", "-b", "feature/teal")
	writeFile(t, other, "styles.css", "h1 { color: teal; }\n")
	git(t, other, "add", "-A")
	git(t, other, "commit", "-q", "-m", "Teal")
	git(t, other, "push", "-q", "origin", "feature/teal")

	// Not with changes left uncommitted.
	writeFile(t, dir, "index.html", "<h1>Changed</h1>\n")
	var uncommitted *UncommittedError
	if _, err := g.CheckoutFromGitHub(dir, "feature/teal"); !errors.As(err, &uncommitted) {
		t.Fatalf("with a change: got %v, want UncommittedError", err)
	}
	git(t, dir, "checkout", "-q", "--", "index.html")

	note, err := g.CheckoutFromGitHub(dir, "feature/teal")
	if err != nil || note != "" {
		t.Fatalf("checkout: %q %v", note, err)
	}
	if got := git(t, dir, "branch", "--show-current"); got != "feature/teal" {
		t.Fatalf("on %q", got)
	}
	if got := git(t, dir, "rev-parse", "--abbrev-ref", "feature/teal@{upstream}"); got != "origin/feature/teal" {
		t.Fatalf("upstream %q", got)
	}
	if readFile(t, dir, "styles.css") != "h1 { color: teal; }\n" {
		t.Fatal("the branch's file isn't there")
	}

	// Back to main, which moved on GitHub: it fast-forwards.
	git(t, other, "checkout", "-q", "main")
	writeFile(t, other, "README.md", "# Shop\n")
	git(t, other, "add", "-A")
	git(t, other, "commit", "-q", "-m", "Readme")
	git(t, other, "push", "-q", "origin", "main")
	if note, err := g.CheckoutFromGitHub(dir, "main"); err != nil || note != "" {
		t.Fatalf("main: %q %v", note, err)
	}
	if readFile(t, dir, "README.md") != "# Shop\n" {
		t.Fatal("main wasn't brought up to date")
	}

	// A local commit GitHub hasn't: kept, and said so.
	writeFile(t, dir, "local.txt", "mine\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "Mine")
	git(t, other, "commit", "-q", "--allow-empty", "-m", "Theirs")
	git(t, other, "push", "-q", "origin", "main")
	note, err = g.CheckoutFromGitHub(dir, "main")
	if err != nil || !strings.Contains(note, "left as it is") || readFile(t, dir, "local.txt") != "mine\n" {
		t.Fatalf("diverged: %q %v", note, err)
	}

	if _, err := g.CheckoutFromGitHub(dir, "bad..name"); err == nil {
		t.Fatal("a bad name was fetched")
	}
}

func TestCheckoutPullRequestHead(t *testing.T) {
	gh := fakeGitHub(t)
	dir, bare := shopOnGitHub(t, gh)
	g := NewGitService(t.TempDir())
	// A fork's pull request is only under refs/pull/7/head.
	work := filepath.Join(t.TempDir(), "fork")
	git(t, t.TempDir(), "clone", "-q", bare, work)
	gitIdentity(t, work)
	writeFile(t, work, "fork.txt", "from a fork\n")
	git(t, work, "add", "-A")
	git(t, work, "commit", "-q", "-m", "Fork change")
	git(t, work, "push", "-q", "origin", "HEAD:refs/pull/7/head")

	branch, err := g.CheckoutPullRequestHead(dir, 7)
	if err != nil || branch != "pr-7" {
		t.Fatalf("checkout: %q %v", branch, err)
	}
	if git(t, dir, "branch", "--show-current") != "pr-7" || readFile(t, dir, "fork.txt") != "from a fork\n" {
		t.Fatal("not on the pull request's commits")
	}
	git(t, dir, "checkout", "-q", "main")
	writeFile(t, dir, "index.html", "<h1>Edited</h1>\n")
	var uncommitted *UncommittedError
	if _, err := g.CheckoutPullRequestHead(dir, 7); !errors.As(err, &uncommitted) {
		t.Fatalf("with a change: got %v", err)
	}
}

// The panel's answer says whether origin is on GitHub, so the page asks
// GitHub about the branch only then.
func TestChangesSayWhetherOriginIsOnGitHub(t *testing.T) {
	dir := newPanelRepo(t)
	g := NewGitService(t.TempDir())
	for _, c := range []struct {
		origin string
		want   bool
	}{
		{"", false},
		{"https://gitlab.com/owner/repo.git", false},
		{"https://github.com/owner/repo.git", true},
		{"git@github.com:owner/repo.git", true},
	} {
		exec.Command("git", "-C", dir, "remote", "remove", "origin").Run()
		if c.origin != "" {
			git(t, dir, "remote", "add", "origin", c.origin)
		}
		got, err := g.Changes(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got.GitHub != c.want {
			t.Errorf("origin %q: github %v, want %v", c.origin, got.GitHub, c.want)
		}
	}
}
