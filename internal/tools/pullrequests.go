package tools

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Pull requests on GitHub for a project's origin: the branch's own, the
// repository's open ones with their checks, reviews and comments, and
// opening, merging and checking them out. The Pull requests view
// (js/pull-requests.js) and the Source Control panel's card reach them
// through server/pullrequests.go.

// ErrNoGitHubRemote is a project whose origin isn't set.
var ErrNoGitHubRemote = errors.New("this project isn't on GitHub yet: publish it first")

// ErrPullRequestMoved refuses a merge because the pull request has commits
// that weren't there when it was looked at.
var ErrPullRequestMoved = errors.New("the pull request has new commits since you opened it: look at them, then merge")

// RepoSlug is a GitHub repository's owner and name.
type RepoSlug struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
}

func (r RepoSlug) String() string { return r.Owner + "/" + r.Name }

func (r RepoSlug) apiPath() string {
	return "/repos/" + url.PathEscape(r.Owner) + "/" + url.PathEscape(r.Name)
}

// GitHubRepoOf is the GitHub repository the project's origin points at.
func (g *GitService) GitHubRepoOf(projectPath string) (RepoSlug, error) {
	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return RepoSlug{}, ErrNoGitHubRemote
	}
	https := normalizeGitHubHTTPS(remote)
	path := strings.TrimSuffix(strings.TrimPrefix(https, "https://github.com/"), ".git")
	owner, name, ok := strings.Cut(path, "/")
	if https == "" || !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return RepoSlug{}, fmt.Errorf("origin isn't a repository on github.com")
	}
	return RepoSlug{Owner: owner, Name: name}, nil
}

// PullRequest is one pull request, as the IDE shows it.
type PullRequest struct {
	Number       int    `json:"number"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	State        string `json:"state"` // open, closed or merged
	Draft        bool   `json:"draft"`
	URL          string `json:"url"`
	Author       string `json:"author"`
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	Head         string `json:"head"`
	HeadSHA      string `json:"headSha"`
	// HeadRepo is where the branch is, owner/name: another repository's
	// for a pull request from a fork.
	HeadRepo  string `json:"headRepo"`
	Base      string `json:"base"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	MergedAt  string `json:"mergedAt,omitempty"`

	// Only a single pull request's own answer has these.
	Mergeable      *bool  `json:"mergeable,omitempty"`
	MergeableState string `json:"mergeableState,omitempty"`
	Commits        int    `json:"commits,omitempty"`
	Additions      int    `json:"additions,omitempty"`
	Deletions      int    `json:"deletions,omitempty"`
	ChangedFiles   int    `json:"changedFiles,omitempty"`
	CommentCount   int    `json:"commentCount,omitempty"`
}

type ghUser struct {
	Login     string `json:"login"`
	AvatarURL string `json:"avatar_url"`
}

type ghPull struct {
	Number  int     `json:"number"`
	Title   string  `json:"title"`
	Body    *string `json:"body"`
	State   string  `json:"state"`
	Draft   bool    `json:"draft"`
	HTMLURL string  `json:"html_url"`
	User    ghUser  `json:"user"`
	Head    struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo *struct {
			FullName string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
	MergedAt       *string `json:"merged_at"`
	Merged         bool    `json:"merged"`
	Mergeable      *bool   `json:"mergeable"`
	MergeableState string  `json:"mergeable_state"`
	Commits        int     `json:"commits"`
	Additions      int     `json:"additions"`
	Deletions      int     `json:"deletions"`
	ChangedFiles   int     `json:"changed_files"`
	Comments       int     `json:"comments"`
	ReviewComments int     `json:"review_comments"`
}

func (p ghPull) pull() PullRequest {
	out := PullRequest{
		Number: p.Number, Title: p.Title, State: p.State, Draft: p.Draft, URL: p.HTMLURL,
		Author: p.User.Login, AuthorAvatar: p.User.AvatarURL,
		Head: p.Head.Ref, HeadSHA: p.Head.SHA, Base: p.Base.Ref,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		Mergeable: p.Mergeable, MergeableState: p.MergeableState,
		Commits: p.Commits, Additions: p.Additions, Deletions: p.Deletions, ChangedFiles: p.ChangedFiles,
		CommentCount: p.Comments + p.ReviewComments,
	}
	if p.Body != nil {
		out.Body = *p.Body
	}
	if p.Head.Repo != nil {
		out.HeadRepo = p.Head.Repo.FullName
	}
	if p.Merged || (p.MergedAt != nil && *p.MergedAt != "") {
		out.State = "merged"
		if p.MergedAt != nil {
			out.MergedAt = *p.MergedAt
		}
	}
	return out
}

// ListPullRequests lists the repository's open pull requests, the most
// recently updated first.
func ListPullRequests(repo RepoSlug) ([]PullRequest, error) {
	var raw []ghPull
	if err := githubRequest(http.MethodGet, repo.apiPath()+"/pulls?state=open&sort=updated&direction=desc&per_page=50", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]PullRequest, 0, len(raw))
	for _, p := range raw {
		out = append(out, p.pull())
	}
	return out, nil
}

// PullRequestForBranch is the latest pull request from branch, in the
// repository itself, open or not; nil when there's none.
func PullRequestForBranch(repo RepoSlug, branch string) (*PullRequest, error) {
	var raw []ghPull
	q := url.Values{"state": {"all"}, "head": {repo.Owner + ":" + branch}, "sort": {"created"}, "direction": {"desc"}, "per_page": {"5"}}
	if err := githubRequest(http.MethodGet, repo.apiPath()+"/pulls?"+q.Encode(), nil, &raw); err != nil {
		return nil, err
	}
	for _, p := range raw {
		if p.Head.Ref == branch {
			pr := p.pull()
			return &pr, nil
		}
	}
	return nil, nil
}

// GetPullRequest is one pull request, with its counts and whether it can
// merge.
func GetPullRequest(repo RepoSlug, number int) (*PullRequest, error) {
	var raw ghPull
	if err := githubRequest(http.MethodGet, fmt.Sprintf("%s/pulls/%d", repo.apiPath(), number), nil, &raw); err != nil {
		return nil, err
	}
	pr := raw.pull()
	return &pr, nil
}

// ── Checks ───────────────────────────────────────────────────────

// Check is one CI job or status on a commit.
type Check struct {
	Name  string `json:"name"`
	State string `json:"state"` // passed, failed, running or skipped
	// Detail is GitHub's own word when it says more than State: "timed
	// out", "cancelled", a status's description.
	Detail string `json:"detail,omitempty"`
	URL    string `json:"url,omitempty"`
}

// Checks are a commit's CI results.
type Checks struct {
	State   string  `json:"state"` // failed, running, passed or none
	Passed  int     `json:"passed"`
	Failed  int     `json:"failed"`
	Running int     `json:"running"`
	Skipped int     `json:"skipped"`
	Runs    []Check `json:"runs"`
}

// CommitChecks gathers a commit's check runs (GitHub Actions and apps) and
// its statuses (older CI services).
func CommitChecks(repo RepoSlug, sha string) (Checks, error) {
	if sha == "" {
		return Checks{State: "none", Runs: []Check{}}, nil
	}
	var runs struct {
		CheckRuns []struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			Status      string `json:"status"`
			Conclusion  string `json:"conclusion"`
			HTMLURL     string `json:"html_url"`
			DetailsURL  string `json:"details_url"`
			CompletedAt string `json:"completed_at"`
		} `json:"check_runs"`
	}
	var statuses struct {
		Statuses []struct {
			Context     string `json:"context"`
			State       string `json:"state"`
			Description string `json:"description"`
			TargetURL   string `json:"target_url"`
		} `json:"statuses"`
	}
	base := repo.apiPath() + "/commits/" + url.PathEscape(sha)
	var runsErr, statusErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		runsErr = githubRequest(http.MethodGet, base+"/check-runs?per_page=100", nil, &runs)
	}()
	go func() {
		defer wg.Done()
		statusErr = githubRequest(http.MethodGet, base+"/status?per_page=100", nil, &statuses)
	}()
	wg.Wait()
	if runsErr != nil {
		return Checks{}, runsErr
	}
	if statusErr != nil {
		return Checks{}, statusErr
	}

	// A re-run leaves the earlier run there too: the newest of a name wins.
	newest := map[string]int{}
	var list []Check
	var ids []int64
	for _, r := range runs.CheckRuns {
		c := Check{Name: r.Name, URL: firstNonBlank(r.HTMLURL, r.DetailsURL)}
		switch {
		case r.Status != "completed":
			c.State = "running"
		case r.Conclusion == "success":
			c.State = "passed"
		case r.Conclusion == "neutral" || r.Conclusion == "skipped" || r.Conclusion == "stale":
			c.State = "skipped"
		default:
			c.State = "failed"
			if r.Conclusion != "failure" {
				c.Detail = strings.ReplaceAll(r.Conclusion, "_", " ")
			}
		}
		if i, ok := newest[r.Name]; ok {
			if r.ID > ids[i] {
				list[i], ids[i] = c, r.ID
			}
			continue
		}
		newest[r.Name] = len(list)
		list = append(list, c)
		ids = append(ids, r.ID)
	}
	for _, st := range statuses.Statuses {
		c := Check{Name: st.Context, URL: st.TargetURL, Detail: st.Description}
		switch st.State {
		case "success":
			c.State = "passed"
		case "pending":
			c.State = "running"
		default:
			c.State = "failed"
		}
		list = append(list, c)
	}

	order := map[string]int{"failed": 0, "running": 1, "passed": 2, "skipped": 3}
	sort.SliceStable(list, func(i, j int) bool {
		if order[list[i].State] != order[list[j].State] {
			return order[list[i].State] < order[list[j].State]
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	out := Checks{Runs: list}
	for _, c := range list {
		switch c.State {
		case "passed":
			out.Passed++
		case "failed":
			out.Failed++
		case "running":
			out.Running++
		default:
			out.Skipped++
		}
	}
	switch {
	case out.Failed > 0:
		out.State = "failed"
	case out.Running > 0:
		out.State = "running"
	case out.Passed > 0:
		out.State = "passed"
	default:
		out.State = "none"
	}
	if out.Runs == nil {
		out.Runs = []Check{}
	}
	return out, nil
}

// ── Reviews and comments ─────────────────────────────────────────

// Review is a reviewer's verdict.
type Review struct {
	Author       string `json:"author"`
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	State        string `json:"state"` // approved, changes_requested, commented or dismissed
	Body         string `json:"body,omitempty"`
	SubmittedAt  string `json:"submittedAt"`
	URL          string `json:"url,omitempty"`
}

// PullComment is a comment on a line of the change ("review") or on the
// pull request as a whole ("conversation").
type PullComment struct {
	ID           int64  `json:"id"`
	Kind         string `json:"kind"`
	Author       string `json:"author"`
	AuthorAvatar string `json:"authorAvatar,omitempty"`
	Body         string `json:"body"`
	CreatedAt    string `json:"createdAt"`
	URL          string `json:"url,omitempty"`
	Path         string `json:"path,omitempty"`
	Line         int    `json:"line,omitempty"`
	// Outdated is a comment on a line the branch has changed since.
	Outdated bool   `json:"outdated,omitempty"`
	ReplyTo  int64  `json:"replyTo,omitempty"`
	Hunk     string `json:"hunk,omitempty"`
}

// PullRequestDetail is everything the pull request's page in the IDE shows.
type PullRequestDetail struct {
	PullRequest
	Checks      Checks        `json:"checks"`
	Reviews     []Review      `json:"reviews"`
	ReviewState string        `json:"reviewState"` // approved, changes_requested or ""
	Comments    []PullComment `json:"comments"`
	// SameRepo is a pull request from a branch of this repository, not a
	// fork: its branch can be checked out by name and deleted after.
	SameRepo bool `json:"sameRepo"`
	RepoSettings
}

// RepoSettings is what the repository allows a merge to do.
type RepoSettings struct {
	DefaultBranch string `json:"defaultBranch"`
	// MergeMethods are the ways it may merge (squash, merge, rebase), the
	// one to offer first first.
	MergeMethods        []string `json:"mergeMethods"`
	DeleteBranchOnMerge bool     `json:"deleteBranchOnMerge"`
	CanPush             bool     `json:"canPush"`
}

// GetRepoSettings reads the repository's default branch and merge rules.
func GetRepoSettings(repo RepoSlug) (*RepoSettings, error) {
	var raw struct {
		DefaultBranch       string `json:"default_branch"`
		AllowSquashMerge    *bool  `json:"allow_squash_merge"`
		AllowMergeCommit    *bool  `json:"allow_merge_commit"`
		AllowRebaseMerge    *bool  `json:"allow_rebase_merge"`
		DeleteBranchOnMerge bool   `json:"delete_branch_on_merge"`
		Permissions         *struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	if err := githubRequest(http.MethodGet, repo.apiPath(), nil, &raw); err != nil {
		return nil, err
	}
	// GitHub leaves the allow_* fields out for those who can't change them;
	// left out means allowed.
	allowed := func(b *bool) bool { return b == nil || *b }
	out := &RepoSettings{DefaultBranch: raw.DefaultBranch, DeleteBranchOnMerge: raw.DeleteBranchOnMerge, CanPush: raw.Permissions == nil || raw.Permissions.Push}
	for _, m := range []struct {
		name string
		ok   bool
	}{{"squash", allowed(raw.AllowSquashMerge)}, {"merge", allowed(raw.AllowMergeCommit)}, {"rebase", allowed(raw.AllowRebaseMerge)}} {
		if m.ok {
			out.MergeMethods = append(out.MergeMethods, m.name)
		}
	}
	return out, nil
}

// GetPullRequestDetail reads a pull request with its checks, reviews,
// comments and the repository's merge rules.
func GetPullRequestDetail(repo RepoSlug, number int) (*PullRequestDetail, error) {
	pr, err := GetPullRequest(repo, number)
	if err != nil {
		return nil, err
	}
	detail := &PullRequestDetail{PullRequest: *pr, SameRepo: strings.EqualFold(pr.HeadRepo, repo.String())}

	var rawReviews []ghReview
	var rawLine []struct {
		ID           int64  `json:"id"`
		User         ghUser `json:"user"`
		Body         string `json:"body"`
		Path         string `json:"path"`
		Line         *int   `json:"line"`
		OriginalLine *int   `json:"original_line"`
		DiffHunk     string `json:"diff_hunk"`
		InReplyTo    int64  `json:"in_reply_to_id"`
		HTMLURL      string `json:"html_url"`
		CreatedAt    string `json:"created_at"`
	}
	var rawConversation []struct {
		ID        int64  `json:"id"`
		User      ghUser `json:"user"`
		Body      string `json:"body"`
		HTMLURL   string `json:"html_url"`
		CreatedAt string `json:"created_at"`
	}
	var settings *RepoSettings
	path := fmt.Sprintf("%s/pulls/%d", repo.apiPath(), number)
	errs := make([]error, 5)
	var wg sync.WaitGroup
	run := func(i int, f func() error) {
		wg.Add(1)
		go func() { defer wg.Done(); errs[i] = f() }()
	}
	run(0, func() (err error) { detail.Checks, err = CommitChecks(repo, pr.HeadSHA); return })
	run(1, func() error { return githubRequest(http.MethodGet, path+"/reviews?per_page=100", nil, &rawReviews) })
	run(2, func() error { return githubRequest(http.MethodGet, path+"/comments?per_page=100", nil, &rawLine) })
	run(3, func() error {
		return githubRequest(http.MethodGet, fmt.Sprintf("%s/issues/%d/comments?per_page=100", repo.apiPath(), number), nil, &rawConversation)
	})
	run(4, func() (err error) { settings, err = GetRepoSettings(repo); return })
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	detail.RepoSettings = *settings

	detail.Reviews = []Review{}
	for _, r := range rawReviews {
		state := strings.ToLower(r.State)
		if state == "pending" {
			continue // a draft review only its author sees
		}
		// A bare "commented" review is the wrapper of line comments, which
		// are listed on their own.
		if state == "commented" && strings.TrimSpace(r.Body) == "" {
			continue
		}
		detail.Reviews = append(detail.Reviews, Review{Author: r.User.Login, AuthorAvatar: r.User.AvatarURL,
			State: state, Body: r.Body, SubmittedAt: r.SubmittedAt, URL: r.HTMLURL})
	}
	detail.ReviewState = reviewState(verdicts(rawReviews))

	detail.Comments = []PullComment{}
	for _, c := range rawConversation {
		detail.Comments = append(detail.Comments, PullComment{ID: c.ID, Kind: "conversation", Author: c.User.Login,
			AuthorAvatar: c.User.AvatarURL, Body: c.Body, CreatedAt: c.CreatedAt, URL: c.HTMLURL})
	}
	for _, c := range rawLine {
		pc := PullComment{ID: c.ID, Kind: "review", Author: c.User.Login, AuthorAvatar: c.User.AvatarURL,
			Body: c.Body, CreatedAt: c.CreatedAt, URL: c.HTMLURL, Path: c.Path, ReplyTo: c.InReplyTo, Hunk: lastLines(c.DiffHunk, 4)}
		switch {
		case c.Line != nil:
			pc.Line = *c.Line
		case c.OriginalLine != nil:
			pc.Line, pc.Outdated = *c.OriginalLine, true
		}
		detail.Comments = append(detail.Comments, pc)
	}
	sort.SliceStable(detail.Comments, func(i, j int) bool { return detail.Comments[i].CreatedAt < detail.Comments[j].CreatedAt })
	return detail, nil
}

type ghReview struct {
	User        ghUser `json:"user"`
	State       string `json:"state"`
	Body        string `json:"body"`
	SubmittedAt string `json:"submitted_at"`
	HTMLURL     string `json:"html_url"`
}

type reviewVerdict struct{ author, state string }

func verdicts(reviews []ghReview) []reviewVerdict {
	out := make([]reviewVerdict, 0, len(reviews))
	for _, r := range reviews {
		out = append(out, reviewVerdict{author: r.User.Login, state: strings.ToLower(r.State)})
	}
	return out
}

// reviewState is where the reviews leave the pull request: each reviewer's
// latest approval or request for changes counts (a dismissal clears it), and
// one request for changes outweighs any approval.
func reviewState(reviews []reviewVerdict) string {
	latest := map[string]string{}
	for _, r := range reviews {
		switch r.state {
		case "approved", "changes_requested":
			latest[r.author] = r.state
		case "dismissed":
			delete(latest, r.author)
		}
	}
	state := ""
	for _, s := range latest {
		if s == "changes_requested" {
			return s
		}
		state = s
	}
	return state
}

// lastLines keeps the last n lines of s.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// BranchPullRequest is the card the Source Control panel shows for the
// branch's own pull request.
type BranchPullRequest struct {
	Pull        *PullRequest `json:"pull"`
	Checks      *Checks      `json:"checks,omitempty"`
	ReviewState string       `json:"reviewState,omitempty"`
}

// PullRequestOfBranch finds branch's pull request and, while it's open, its
// checks and review state.
func PullRequestOfBranch(repo RepoSlug, branch string) (*BranchPullRequest, error) {
	found, err := PullRequestForBranch(repo, branch)
	if err != nil || found == nil {
		return &BranchPullRequest{}, err
	}
	out := &BranchPullRequest{Pull: found}
	if found.State != "open" {
		return out, nil
	}
	var pr *PullRequest
	var checks Checks
	var reviews []ghReview
	errs := make([]error, 3)
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); pr, errs[0] = GetPullRequest(repo, found.Number) }()
	go func() { defer wg.Done(); checks, errs[1] = CommitChecks(repo, found.HeadSHA) }()
	go func() {
		defer wg.Done()
		errs[2] = githubRequest(http.MethodGet, fmt.Sprintf("%s/pulls/%d/reviews?per_page=100", repo.apiPath(), found.Number), nil, &reviews)
	}()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	out.Pull, out.Checks, out.ReviewState = pr, &checks, reviewState(verdicts(reviews))
	return out, nil
}

// ── Opening and merging ──────────────────────────────────────────

// CreatePullRequest opens a pull request from head into base. The branch
// must already be on GitHub.
func CreatePullRequest(repo RepoSlug, title, body, head, base string, draft bool) (*PullRequest, error) {
	title, head, base = strings.TrimSpace(title), strings.TrimSpace(head), strings.TrimSpace(base)
	switch {
	case title == "":
		return nil, fmt.Errorf("give the pull request a title")
	case head == "" || base == "":
		return nil, fmt.Errorf("a pull request needs a branch and a base")
	case head == base:
		return nil, fmt.Errorf("%s can't be merged into itself: switch to another branch first", head)
	}
	var raw ghPull
	payload := map[string]any{"title": title, "body": body, "head": head, "base": base, "draft": draft}
	if err := githubRequest(http.MethodPost, repo.apiPath()+"/pulls", payload, &raw); err != nil {
		return nil, err
	}
	pr := raw.pull()
	return &pr, nil
}

// MergeMethods are the ways GitHub can merge a pull request.
var MergeMethods = []string{"squash", "merge", "rebase"}

// MergeResult is a merged pull request's commit on the base.
type MergeResult struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
}

// MergePullRequest merges a pull request, only if its head is still sha:
// what was reviewed is what lands.
func MergePullRequest(repo RepoSlug, number int, method, sha string) (*MergeResult, error) {
	known := false
	for _, m := range MergeMethods {
		known = known || m == method
	}
	if !known {
		return nil, fmt.Errorf("merge with squash, merge or rebase, not %q", method)
	}
	if strings.TrimSpace(sha) == "" {
		return nil, fmt.Errorf("say which commit you looked at, so a newer one isn't merged unseen")
	}
	var out MergeResult
	err := githubRequest(http.MethodPut, fmt.Sprintf("%s/pulls/%d/merge", repo.apiPath(), number),
		map[string]any{"merge_method": method, "sha": sha}, &out)
	var apiErr *GitHubAPIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict {
		return nil, ErrPullRequestMoved
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteGitHubBranch deletes a branch on GitHub (after its pull request
// merged).
func DeleteGitHubBranch(repo RepoSlug, branch string) error {
	parts := strings.Split(branch, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return githubRequest(http.MethodDelete, repo.apiPath()+"/git/refs/heads/"+strings.Join(parts, "/"), nil, nil)
}

// ── The local side ───────────────────────────────────────────────

// BranchChanges is what a branch adds to base, for suggesting a pull
// request's title and description.
type BranchChanges struct {
	Base string `json:"base"`
	// Commits are subject, blank line, body; the oldest first.
	Commits []string `json:"commits"`
	Stat    string   `json:"stat"`
}

// BranchChangesSince lists the commits on HEAD that base hasn't, and the
// files they change. base is compared as GitHub has it when it was fetched,
// else as it is here.
func (g *GitService) BranchChangesSince(projectPath, base string) (*BranchChanges, error) {
	ref := "refs/remotes/origin/" + base
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", ref) == "" {
		ref = "refs/heads/" + base
		if gitQuiet(projectPath, "rev-parse", "--verify", "-q", ref) == "" {
			return nil, fmt.Errorf("there's no %s branch to compare with", base)
		}
	}
	raw, err := gitRaw(projectPath, "log", "--reverse", "--max-count=60", "--format=%s%n%n%b%x1e", ref+"..HEAD")
	if err != nil {
		return nil, err
	}
	out := &BranchChanges{Base: base, Commits: []string{}}
	for _, c := range strings.Split(raw, "\x1e") {
		if c = strings.TrimSpace(c); c != "" {
			out.Commits = append(out.Commits, c)
		}
	}
	stat, _ := gitExec(projectPath, nil, "diff", "--stat=100", ref+"...HEAD")
	if lines := strings.Split(stat, "\n"); len(lines) > 60 {
		stat = strings.Join(append(lines[:59], lines[len(lines)-1]), "\n")
	}
	out.Stat = stat
	return out, nil
}

// CommitsToPush counts the commits on HEAD that GitHub has on no branch, as
// last fetched. For a branch never pushed that's its own commits, not the
// ones it shares with main.
func (g *GitService) CommitsToPush(projectPath string) int {
	n, _ := strconv.Atoi(gitQuiet(projectPath, "rev-list", "--count", "HEAD", "--not", "--remotes=origin"))
	return n
}

// CheckoutFromGitHub switches to branch as GitHub has it. It fetches the
// branch, then makes a local branch that tracks it, or fast-forwards the
// local one when that can be done. It's refused, like any switch, while
// files have changes not committed. note says when the local branch has
// commits GitHub hasn't, so it was left as it is.
func (g *GitService) CheckoutFromGitHub(projectPath, branch string) (note string, err error) {
	if err := needGit(); err != nil {
		return "", err
	}
	branch = strings.TrimSpace(branch)
	if branch == "" || gitQuiet(projectPath, "check-ref-format", "--branch", branch) != branch {
		return "", fmt.Errorf("%q isn't a branch name", branch)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := switchAllowedLocked(projectPath); err != nil {
		return "", err
	}
	tracking := "refs/remotes/origin/" + branch
	if err := g.fetchLocked(projectPath, "+refs/heads/"+branch+":"+tracking); err != nil {
		return "", err
	}
	ensureOriginFetchRefspec(projectPath)
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "refs/heads/"+branch) == "" {
		if _, err := gitExec(projectPath, nil, "checkout", "-q", "-b", branch, "--track", "origin/"+branch); err != nil {
			return "", err
		}
		return "", nil
	}
	if gitQuiet(projectPath, "symbolic-ref", "-q", "--short", "HEAD") != branch {
		if _, err := gitExec(projectPath, nil, "checkout", "-q", branch, "--"); err != nil {
			return "", err
		}
	}
	if _, err := gitExec(projectPath, nil, "merge", "-q", "--ff-only", tracking); err != nil {
		return fmt.Sprintf("Your %s has commits GitHub hasn't, so it was left as it is.", branch), nil
	}
	return "", nil
}

// CheckoutPullRequestHead switches to a local branch pr-<number> holding a
// pull request's commits, for one from a fork. An existing pr-<number> is
// switched to as it is.
func (g *GitService) CheckoutPullRequestHead(projectPath string, number int) (string, error) {
	if err := needGit(); err != nil {
		return "", err
	}
	branch := "pr-" + strconv.Itoa(number)
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := switchAllowedLocked(projectPath); err != nil {
		return "", err
	}
	if gitQuiet(projectPath, "rev-parse", "--verify", "-q", "refs/heads/"+branch) == "" {
		if err := g.fetchLocked(projectPath, fmt.Sprintf("+refs/pull/%d/head:refs/heads/%s", number, branch)); err != nil {
			return "", err
		}
	}
	if _, err := gitExec(projectPath, nil, "checkout", "-q", branch, "--"); err != nil {
		return "", err
	}
	return branch, nil
}

// fetchLocked fetches refspec from origin, with the token when there is
// one. The caller holds g.mu.
func (g *GitService) fetchLocked(projectPath, refspec string) error {
	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return ErrNoGitHubRemote
	}
	ctx, cancel := context.WithTimeout(context.Background(), PreflightFetchTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "fetch", "--no-tags", "--", authenticatedURL(remote), refspec)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("fetch timed out — check your network connection")
		}
		return fmt.Errorf("fetch failed: %s", redactRemote(strings.TrimSpace(string(out))))
	}
	return nil
}
