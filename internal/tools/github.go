package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// runtimeToken holds a token supplied through the UI. It lives in memory only:
// never written to disk, never logged, and never returned to the browser. A
// token in the environment is the way to make it survive a restart.
var (
	runtimeTokenMu sync.RWMutex
	runtimeToken   string
)

// SetGitHubToken stores a token for this process. Passing "" clears it.
func SetGitHubToken(token string) {
	runtimeTokenMu.Lock()
	defer runtimeTokenMu.Unlock()
	runtimeToken = strings.TrimSpace(token)
}

// GitHubToken returns the personal access token SpinUI should use, or "" when
// none is configured. A token entered in the UI wins over the environment so
// the user can correct an expired .env value without editing files.
func GitHubToken() string {
	runtimeTokenMu.RLock()
	t := runtimeToken
	runtimeTokenMu.RUnlock()
	if t != "" {
		return t
	}
	for _, key := range []string{"GITHUB_TOKEN", "GH_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

// GitHubTokenSource reports where the active token came from, for the UI.
// It never reveals the token itself.
func GitHubTokenSource() string {
	runtimeTokenMu.RLock()
	t := runtimeToken
	runtimeTokenMu.RUnlock()
	if t != "" {
		return "session"
	}
	if GitHubToken() != "" {
		return "env"
	}
	return ""
}

// GitHubConfigured reports whether publishing to GitHub is available.
func GitHubConfigured() bool { return GitHubToken() != "" }

// GitHubUser is the authenticated account.
type GitHubUser struct {
	Login     string `json:"login"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
}

// GitHubRepo is a repository as returned by the GitHub API.
type GitHubRepo struct {
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	Description   string `json:"description"`
	HTMLURL       string `json:"html_url"`
	CloneURL      string `json:"clone_url"`
	Private       bool   `json:"private"`
	Fork          bool   `json:"fork"`
	Language      string `json:"language"`
	DefaultBranch string `json:"default_branch"`
	PushedAt      string `json:"pushed_at"`
}

// RemoteState describes a project's connection to GitHub.
type RemoteState struct {
	HasRemote bool   `json:"hasRemote"`
	RemoteURL string `json:"remoteURL,omitempty"`
	HTMLURL   string `json:"htmlURL,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Ahead     int    `json:"ahead"`
	Behind    int    `json:"behind"`
	HasUpstre bool   `json:"hasUpstream"`
	// Diverged means both sides have commits the other does not. It is derived
	// from Ahead and Behind, but it is carried explicitly because it is a
	// different situation from either of them and the UI kept reading it as
	// "behind" — offering a fast-forward pull that could only ever fail.
	Diverged bool `json:"diverged"`
}

const defaultGitHubAPI = "https://api.github.com"

// githubAPIBase is GitHub's API address: GITHUB_API_URL when set (the same
// variable GitHub Actions uses), else api.github.com. The token goes there,
// so anything but https is refused unless it's this machine (tests).
func githubAPIBase() (string, error) {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("GITHUB_API_URL")), "/")
	if base == "" {
		return defaultGitHubAPI, nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("GITHUB_API_URL isn't a URL: %q", base)
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", fmt.Errorf("GITHUB_API_URL must use https, so the token isn't sent in the clear")
	}
	return base, nil
}

// GitHubAPIError is an answer from GitHub that wasn't a success. Its message
// is the one GitHub gave, made readable; Status lets a caller tell a merge
// refused because the branch moved (409) from one that can't merge (405).
type GitHubAPIError struct {
	Status  int
	Message string
}

func (e *GitHubAPIError) Error() string { return e.Message }

func githubRequest(method, path string, body any, dest any) error {
	token := GitHubToken()
	if token == "" {
		return fmt.Errorf("no GitHub token configured — set GITHUB_TOKEN in your .env")
	}

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}

	base, err := githubAPIBase()
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}

	if res.StatusCode == http.StatusUnauthorized {
		return &GitHubAPIError{Status: res.StatusCode, Message: "GitHub rejected the token — check GITHUB_TOKEN has the 'repo' scope"}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var payload struct {
			Message string `json:"message"`
			Errors  []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(raw, &payload)
		if len(payload.Errors) > 0 && payload.Errors[0].Message != "" {
			return &GitHubAPIError{Status: res.StatusCode, Message: "GitHub: " + payload.Errors[0].Message}
		}
		if payload.Message != "" {
			return &GitHubAPIError{Status: res.StatusCode, Message: "GitHub: " + payload.Message}
		}
		return &GitHubAPIError{Status: res.StatusCode, Message: fmt.Sprintf("GitHub returned HTTP %d", res.StatusCode)}
	}

	if dest == nil {
		return nil
	}
	return json.Unmarshal(raw, dest)
}

// GitHubWhoAmI returns the account the configured token belongs to.
func GitHubWhoAmI() (*GitHubUser, error) {
	var user GitHubUser
	if err := githubRequest(http.MethodGet, "/user", nil, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

// CreateGitHubRepo creates a repository on the authenticated account.
func CreateGitHubRepo(name, description string, private bool) (*GitHubRepo, error) {
	var repo GitHubRepo
	body := map[string]any{
		"name":        name,
		"description": description,
		"private":     private,
	}
	if err := githubRequest(http.MethodPost, "/user/repos", body, &repo); err != nil {
		return nil, err
	}
	return &repo, nil
}

// FindGitHubRepo looks up owner/name, returning nil when it does not exist.
func FindGitHubRepo(owner, name string) (*GitHubRepo, error) {
	var repo GitHubRepo
	err := githubRequest(http.MethodGet, "/repos/"+owner+"/"+name, nil, &repo)
	if err != nil {
		if strings.Contains(err.Error(), "Not Found") {
			return nil, nil
		}
		return nil, err
	}
	return &repo, nil
}

// RepoNameCheck is the result of checking whether a repository name can be used.
//
// "Taken" here means taken *on this account*, which is the only scope that can
// block the name. GitHub scopes repository names per owner: geekpascal/uio and
// someone-else/uio are two different repositories and always could be. There is
// no global namespace to check against, so the status a user sees is about
// their own account and the message says whose account it is.
type RepoNameCheck struct {
	Name      string `json:"name"`
	Owner     string `json:"owner,omitempty"`
	Valid     bool   `json:"valid"`
	Available bool   `json:"available"`
	Exists    bool   `json:"exists"`
	Status    string `json:"status"` // available | taken | invalid | empty
	Message   string `json:"message"`
	HTMLURL   string `json:"htmlURL,omitempty"`
	FullName  string `json:"fullName,omitempty"`

	// The rest describe an existing repository, so the dialog can say what
	// connecting to it would do before the user commits to it.
	Private       bool   `json:"private,omitempty"`
	RepoEmpty     bool   `json:"repoEmpty,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
	// Detail is the consequence of connecting, in a sentence. Empty for a name
	// that is free — there is nothing to warn about.
	Detail string `json:"detail,omitempty"`
}

var githubRepoNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// ValidateGitHubRepoName checks GitHub's repository naming rules without a network call.
func ValidateGitHubRepoName(name string) error {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return fmt.Errorf("repository name is required")
	case len(name) > 100:
		return fmt.Errorf("must be 100 characters or fewer")
	case name == "." || name == "..":
		return fmt.Errorf("that name is not allowed")
	case strings.HasPrefix(name, ".") || strings.HasPrefix(name, "-"):
		return fmt.Errorf("cannot start with a period or hyphen")
	case strings.HasSuffix(name, ".git"):
		return fmt.Errorf("cannot end with .git")
	case !githubRepoNamePattern.MatchString(name):
		return fmt.Errorf("only letters, numbers, hyphens, underscores, and periods")
	}
	return nil
}

// CheckGitHubRepoName reports whether name is free under the authenticated account.
func CheckGitHubRepoName(name string) (*RepoNameCheck, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return &RepoNameCheck{
			Name:    "",
			Valid:   false,
			Status:  "empty",
			Message: "Enter a repository name",
		}, nil
	}
	if err := ValidateGitHubRepoName(name); err != nil {
		return &RepoNameCheck{
			Name:    name,
			Valid:   false,
			Status:  "invalid",
			Message: err.Error(),
		}, nil
	}

	user, err := GitHubWhoAmI()
	if err != nil {
		return nil, err
	}
	repo, err := FindGitHubRepo(user.Login, name)
	if err != nil {
		return nil, err
	}
	if repo != nil {
		// GitHub resolves repository lookups case-insensitively, so the name
		// that came back is the one that exists — report that, not what was
		// typed, or "UIO already exists" reads as a repository the user cannot
		// find on their own account.
		empty, err := GitHubRepoIsEmpty(user.Login, repo.Name)
		if err != nil {
			return nil, err
		}
		detail := "It already has commits. SpinUI will compare the two histories before pushing anything."
		if empty {
			detail = "It is empty, so this project will become its first commit."
		}
		return &RepoNameCheck{
			Name:          repo.Name,
			Owner:         user.Login,
			Valid:         true,
			Exists:        true,
			Status:        "taken",
			Message:       fmt.Sprintf("You already own %s — connecting will push to it", repo.FullName),
			Detail:        detail,
			HTMLURL:       repo.HTMLURL,
			FullName:      repo.FullName,
			Private:       repo.Private,
			RepoEmpty:     empty,
			DefaultBranch: repo.DefaultBranch,
		}, nil
	}
	return &RepoNameCheck{
		Name:      name,
		Owner:     user.Login,
		Valid:     true,
		Available: true,
		Status:    "available",
		Message:   fmt.Sprintf("%s/%s is available", user.Login, name),
		FullName:  user.Login + "/" + name,
	}, nil
}

// GitHubRepoIsEmpty reports whether a repository has no commits at all.
//
// The repository object is no help here: GitHub reports a default_branch on an
// empty repository too — the name a first push would land on, not a branch that
// exists. The branch list is the definitive answer, and asking for one entry
// makes it cheap.
func GitHubRepoIsEmpty(owner, name string) (bool, error) {
	var branches []struct {
		Name string `json:"name"`
	}
	err := githubRequest(http.MethodGet, "/repos/"+owner+"/"+name+"/branches?per_page=1", nil, &branches)
	if err != nil {
		return false, err
	}
	return len(branches) == 0, nil
}

// HasHEAD reports whether the project has at least one commit.
func (g *GitService) HasHEAD(projectPath string) bool {
	_, err := gitOut(projectPath, "rev-parse", "--verify", "HEAD")
	return err == nil
}

// ── Local remote plumbing ───────────────────────────────────────

func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// CurrentBranch returns the checked-out branch, defaulting to main when the
// branch is unborn.
func (g *GitService) CurrentBranch(projectPath string) string {
	if branch, err := gitOut(projectPath, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && branch != "HEAD" {
		return branch
	}
	// Unborn branch: symbolic-ref still knows the intended name.
	if ref, err := gitOut(projectPath, "symbolic-ref", "--short", "HEAD"); err == nil && ref != "" {
		return ref
	}
	return "main"
}

// RemoteURL returns the origin URL, or "" when there is no origin.
func (g *GitService) RemoteURL(projectPath string) string {
	url, err := gitOut(projectPath, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return url
}

// SetRemote points origin at url, adding it when absent.
func (g *GitService) SetRemote(projectPath, url string) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	action := "add"
	if g.RemoteURL(projectPath) != "" {
		action = "set-url"
	}
	cmd := exec.Command("git", "remote", action, "origin", url)
	cmd.Dir = projectPath
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("could not set remote: %v — %s", err, string(out))
	}
	return nil
}

// tokenRedactor strips credentials from git output before it reaches a user or
// a log. Push URLs carry the token inline.
var tokenRedactor = regexp.MustCompile(`https://[^@\s/]+@`)

func redactRemote(s string) string {
	return tokenRedactor.ReplaceAllString(s, "https://")
}

// PushTimeout bounds a single push so a hung credential prompt or stalled
// network cannot leave the UI stuck on "Pushing…" forever. It is generous — a
// first push of a long-lived project is megabytes of history — but stays under
// the HTTP server's write timeout so the browser gets an error, not a hang.
const PushTimeout = 10 * time.Minute

// Push publishes branch to origin, setting upstream, and reports git's own
// progress lines to onProgress as they arrive (nil is fine).
//
// The push goes through the *named* remote with the credential supplied as a
// one-shot `remote.origin.pushurl` override, which keeps the token out of
// .git/config while still letting git record what the push achieved. Pushing
// straight to the authenticated URL — which is what this used to do — looks
// equivalent but is not: with --set-upstream git then writes that URL, token
// and all, into .git/config as branch.<name>.remote, and because a URL is not a
// remote it can map nothing into refs/remotes/origin/*. @{upstream} stays
// unresolvable, so RemoteStatus falls back to "every commit is unpushed" and
// the dialog reports the same backlog no matter how many times you push.
func (g *GitService) Push(projectPath, branch string, force bool, onProgress func(string)) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if branch == "" {
		return "", fmt.Errorf("no branch to push")
	}
	if _, err := gitOut(projectPath, "rev-parse", "--verify", "HEAD"); err != nil {
		return "", fmt.Errorf("nothing to push — create a commit first")
	}

	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return "", fmt.Errorf("this project has no GitHub remote yet")
	}

	pushURL, err := authenticatedPushURL(remote)
	if err != nil {
		return "", err
	}

	// remote.*.pushurl is a list, and a value passed with -c joins the one on
	// disk rather than replacing it — git would push to both destinations. A
	// project configured that way is somebody's deliberate setup, so say so
	// rather than quietly sending their code somewhere they did not choose.
	if existing, err := gitOut(projectPath, "config", "--get-all", "remote.origin.pushurl"); err == nil &&
		strings.TrimSpace(existing) != "" {
		return "", fmt.Errorf(
			"origin has a custom push URL configured — push it from a terminal, SpinUI will not override that")
	}

	// Without a fetch refspec origin has nowhere to record the push, and the
	// upstream git sets up would point at a tracking ref that never updates.
	ensureOriginFetchRefspec(projectPath)

	ctx, cancel := context.WithTimeout(context.Background(), PushTimeout)
	defer cancel()

	args := []string{
		"-c", "credential.helper=",
		"-c", "remote.origin.pushurl=" + pushURL,
		"push", "--progress", "--set-upstream", "origin",
	}
	if force {
		args = append(args, "--force-with-lease")
	}
	args = append(args, branch)

	tap := &progressTap{emit: onProgress}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = projectPath
	cmd.Stdout = tap
	cmd.Stderr = tap
	// Never let git stop on an interactive credential prompt.
	cmd.Env = gitEnv()

	err = cmd.Run()
	tap.close()
	clean := tap.text()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("push timed out after %s — check your network or GitHub token", PushTimeout)
	}
	if err != nil {
		if clean == "" {
			clean = err.Error()
		}
		return "", fmt.Errorf("%s", pushErrorMessage(branch, clean))
	}
	return clean, nil
}

// pushErrorMessage turns git's push output into something a user can act on.
func pushErrorMessage(branch, out string) string {
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "non-fast-forward"),
		strings.Contains(lower, "fetch first"),
		strings.Contains(lower, "behind its remote counterpart"):
		return fmt.Sprintf(
			"GitHub has commits that %s does not — pull them first, then push again.", branch)
	case strings.Contains(lower, "stale info"):
		return "GitHub moved while this push was running — pull, then try again."
	case strings.Contains(lower, "could not read username"),
		strings.Contains(lower, "authentication failed"),
		strings.Contains(lower, "terminal prompts disabled"),
		strings.Contains(lower, "403"):
		return "GitHub rejected the token — check it has the 'repo' scope and has not expired."
	case strings.Contains(lower, "repository not found"):
		return "That repository no longer exists, or the token cannot reach it."
	case strings.Contains(lower, "could not resolve host"):
		return "Could not reach github.com — check your network connection."
	case strings.Contains(lower, "shallow update not allowed"):
		return "This project is a shallow clone — GitHub will not accept a push from it."
	case out == "":
		return "push failed"
	}
	return "push failed: " + out
}

// progressTap accumulates everything a git command prints while forwarding each
// finished line to a callback. git redraws progress in place with a carriage
// return, so both \r and \n end a line here. Writes arrive from the stdout and
// stderr copiers on separate goroutines, hence the lock.
type progressTap struct {
	mu   sync.Mutex
	all  strings.Builder
	line strings.Builder
	emit func(string)
}

func (t *progressTap) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.all.Write(p)
	for _, b := range p {
		if b == '\n' || b == '\r' {
			t.flushLocked()
			continue
		}
		t.line.WriteByte(b)
	}
	return len(p), nil
}

func (t *progressTap) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.flushLocked()
}

// text returns everything the command printed, with any credential removed.
func (t *progressTap) text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return redactRemote(strings.TrimSpace(t.all.String()))
}

func (t *progressTap) flushLocked() {
	line := strings.TrimSpace(t.line.String())
	t.line.Reset()
	if line == "" || t.emit == nil {
		return
	}
	t.emit(redactRemote(line))
}

// ensureOriginFetchRefspec gives origin the standard fetch mapping when it has
// none. Remotes added with `git remote add` always have it; one wired up by
// hand, or by an older SpinUI, may not.
func ensureOriginFetchRefspec(projectPath string) {
	if spec, err := gitOut(projectPath, "config", "--get-all", "remote.origin.fetch"); err == nil &&
		strings.TrimSpace(spec) != "" {
		return
	}
	cmd := exec.Command("git", "config", "--add", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	cmd.Dir = projectPath
	_ = cmd.Run()
}

// RepairUpstream rewrites a branch whose upstream was recorded as a bare URL so
// that it tracks origin instead, and reports whether it changed anything.
//
// Projects pushed by an older SpinUI carry `branch.<name>.remote = https://
// x-access-token:<token>@github.com/...` — a live credential sitting in
// .git/config, and an upstream git cannot resolve. Both problems go away by
// pointing the branch at the remote it should have tracked all along.
func (g *GitService) RepairUpstream(projectPath, branch string) bool {
	if branch == "" {
		return false
	}
	tracked, err := gitOut(projectPath, "config", "--get", "branch."+branch+".remote")
	if err != nil || tracked == "" || tracked == "origin" {
		return false
	}
	// A real remote name resolves to a URL; anything else is a URL itself.
	if _, err := gitOut(projectPath, "config", "--get", "remote."+tracked+".url"); err == nil {
		return false
	}
	if g.RemoteURL(projectPath) == "" {
		return false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	for _, args := range [][]string{
		{"config", "branch." + branch + ".remote", "origin"},
		{"config", "branch." + branch + ".merge", "refs/heads/" + branch},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = projectPath
		if err := cmd.Run(); err != nil {
			return false
		}
	}
	ensureOriginFetchRefspec(projectPath)
	return true
}

// authenticatedPushURL normalizes a GitHub remote to an HTTPS URL with the
// token injected for a one-shot command. SSH and http remotes are rewritten so
// the push does not hang waiting on a credential helper.
func authenticatedPushURL(remote string) (string, error) {
	remote = strings.TrimSpace(remote)
	httpsRemote := normalizeGitHubHTTPS(remote)
	if httpsRemote == "" {
		return "", fmt.Errorf("remote is not a GitHub repository URL")
	}
	token := GitHubToken()
	if token == "" {
		return "", fmt.Errorf("no GitHub token configured — set GITHUB_TOKEN or paste one in Publish")
	}
	return strings.Replace(httpsRemote, "https://", "https://x-access-token:"+token+"@", 1), nil
}

// normalizeGitHubHTTPS turns common GitHub remote forms into https://github.com/owner/repo.git.
func normalizeGitHubHTTPS(remote string) string {
	remote = strings.TrimSpace(remote)
	remote = tokenRedactor.ReplaceAllString(remote, "https://")

	switch {
	case strings.HasPrefix(remote, "git@github.com:"):
		path := strings.TrimPrefix(remote, "git@github.com:")
		path = strings.TrimSuffix(path, ".git")
		if path == "" {
			return ""
		}
		return "https://github.com/" + path + ".git"
	case strings.HasPrefix(remote, "ssh://git@github.com/"):
		path := strings.TrimPrefix(remote, "ssh://git@github.com/")
		path = strings.TrimSuffix(path, ".git")
		if path == "" {
			return ""
		}
		return "https://github.com/" + path + ".git"
	case strings.HasPrefix(remote, "http://github.com/"):
		remote = "https://" + strings.TrimPrefix(remote, "http://")
	case strings.HasPrefix(remote, "https://github.com/"):
		// already https
	default:
		return ""
	}

	if !strings.HasSuffix(remote, ".git") {
		remote += ".git"
	}
	return remote
}

// RemoteStatus describes how the project relates to its GitHub remote.
//
// It repairs a URL-valued upstream on the way past: that misconfiguration is
// what makes a fully pushed project keep claiming its entire history is
// unpushed, and the dialog opening is the moment the user is looking at the
// number, so it is the moment to make it true.
func (g *GitService) RemoteStatus(projectPath string) RemoteState {
	state := RemoteState{Branch: g.CurrentBranch(projectPath)}

	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return state
	}
	state.HasRemote = true
	state.RemoteURL = redactRemote(remote)
	state.HTMLURL = strings.TrimSuffix(state.RemoteURL, ".git")

	g.RepairUpstream(projectPath, state.Branch)

	// @{upstream} is the honest answer. When it does not resolve — the branch
	// was pushed but never had tracking wired up — the remote-tracking ref a
	// fetch leaves behind is still a real comparison, and a far better one than
	// counting every commit in the branch as unpushed.
	base := state.Branch + "@{upstream}"
	if _, err := gitOut(projectPath, "rev-parse", "--verify", base); err == nil {
		state.HasUpstre = true
	} else {
		base = "refs/remotes/origin/" + state.Branch
		if _, err := gitOut(projectPath, "rev-parse", "--verify", base); err != nil {
			// Genuinely never pushed: everything on this branch is ahead.
			if count, err := gitOut(projectPath, "rev-list", "--count", "HEAD"); err == nil {
				fmt.Sscanf(count, "%d", &state.Ahead)
			}
			return state
		}
	}

	// One rev-list gives both sides of the comparison: "<behind>\t<ahead>".
	if counts, err := gitOut(projectPath, "rev-list", "--left-right", "--count", base+"...HEAD"); err == nil {
		fmt.Sscanf(counts, "%d %d", &state.Behind, &state.Ahead)
	}
	state.Diverged = state.Ahead > 0 && state.Behind > 0
	return state
}

// UnpushedHashes returns the full hashes of commits on HEAD that are not yet
// on the GitHub remote. nil means there is no remote to compare against.
func (g *GitService) UnpushedHashes(projectPath string) map[string]bool {
	if g.RemoteURL(projectPath) == "" {
		return nil
	}

	branch := g.CurrentBranch(projectPath)
	g.RepairUpstream(projectPath, branch)

	base := branch + "@{upstream}"
	if _, err := gitOut(projectPath, "rev-parse", "--verify", base); err != nil {
		base = "refs/remotes/origin/" + branch
		if _, err := gitOut(projectPath, "rev-parse", "--verify", base); err != nil {
			// Never pushed: every commit on HEAD is still local-only.
			return revListSet(projectPath, "HEAD")
		}
	}
	return revListSet(projectPath, base+"..HEAD")
}

func revListSet(projectPath, revRange string) map[string]bool {
	out, err := gitOut(projectPath, "rev-list", revRange)
	if err != nil || out == "" {
		return map[string]bool{}
	}
	set := make(map[string]bool)
	for _, line := range strings.Split(out, "\n") {
		hash := strings.TrimSpace(line)
		if hash != "" {
			set[hash] = true
		}
	}
	return set
}

// ListGitHubRepos returns repositories the token can reach, most recently
// pushed first, so the clone dialog can offer them instead of asking the user
// to go and copy a URL.
func ListGitHubRepos(limit int) ([]GitHubRepo, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	var repos []GitHubRepo
	path := fmt.Sprintf(
		"/user/repos?sort=pushed&direction=desc&per_page=%d&affiliation=owner,collaborator,organization_member",
		limit,
	)
	if err := githubRequest(http.MethodGet, path, nil, &repos); err != nil {
		return nil, err
	}
	return repos, nil
}
