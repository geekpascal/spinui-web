package tools

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RepoRef is a parsed reference to a remote repository.
type RepoRef struct {
	Host     string `json:"host"`
	Owner    string `json:"owner"`
	Name     string `json:"name"`
	CloneURL string `json:"cloneURL"`
	HTMLURL  string `json:"htmlURL"`
}

// FullName is owner/name, the form GitHub displays.
func (r RepoRef) FullName() string { return r.Owner + "/" + r.Name }

// IsGitHub reports whether the ref points at github.com.
func (r RepoRef) IsGitHub() bool { return r.Host == "github.com" }

// ParseRepoRef normalizes the many ways people refer to a repository into an
// https clone URL. It accepts:
//
//	owner/repo
//	github.com/owner/repo
//	https://github.com/owner/repo(.git)(/tree/branch)
//	git@github.com:owner/repo.git
//	https://gitlab.com/group/repo.git
//
// SSH refs are rewritten to https because SpinUI authenticates with a token,
// not a key. Anything that does not resolve to an https repository is rejected:
// file://, ext::, and bare local paths would let a pasted URL reach the disk of
// whoever is running the server, and a leading "-" would be read by git as a
// flag rather than a URL.
func ParseRepoRef(input string) (RepoRef, error) {
	raw := strings.TrimSpace(input)
	raw = strings.Trim(raw, "\"'")
	raw = strings.TrimSuffix(raw, "/")
	if raw == "" {
		return RepoRef{}, fmt.Errorf("repository URL is required")
	}
	if strings.ContainsAny(raw, " \t\n\r") {
		return RepoRef{}, fmt.Errorf("that does not look like a repository URL")
	}
	if strings.HasPrefix(raw, "-") {
		return RepoRef{}, fmt.Errorf("that does not look like a repository URL")
	}
	// A local path is a folder to open, not a repository to clone. Left alone it
	// would be read as "owner/repo" and silently clone something else entirely.
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, `\`) || localDrivePath(raw) {
		return RepoRef{}, fmt.Errorf("that is a local path — use Open folder instead")
	}

	// scp-style: git@github.com:owner/repo.git
	if !strings.Contains(raw, "://") && strings.Contains(raw, "@") && strings.Contains(raw, ":") {
		at := strings.LastIndex(raw, "@")
		rest := raw[at+1:]
		host, path, ok := strings.Cut(rest, ":")
		if !ok || host == "" {
			return RepoRef{}, fmt.Errorf("that does not look like a repository URL")
		}
		raw = "https://" + host + "/" + strings.TrimPrefix(path, "/")
	}

	// Bare forms: "owner/repo" or "github.com/owner/repo".
	if !strings.Contains(raw, "://") {
		first, _, _ := strings.Cut(raw, "/")
		if strings.Contains(first, ".") {
			raw = "https://" + raw
		} else {
			raw = "https://github.com/" + raw
		}
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return RepoRef{}, fmt.Errorf("that does not look like a repository URL")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "ssh", "git":
		// ssh:// and git:// are accepted as an address and cloned over https.
	default:
		return RepoRef{}, fmt.Errorf("only https repository URLs are supported")
	}

	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return RepoRef{}, fmt.Errorf("that URL has no host")
	}

	segments := []string{}
	for _, seg := range strings.Split(parsed.Path, "/") {
		if seg != "" {
			segments = append(segments, seg)
		}
	}
	if len(segments) < 2 {
		return RepoRef{}, fmt.Errorf("that URL is missing the owner or repository name — try https://github.com/owner/repo")
	}

	owner := segments[0]
	name := strings.TrimSuffix(segments[1], ".git")
	if !validRepoSegment(owner) || !validRepoSegment(name) {
		return RepoRef{}, fmt.Errorf("that does not look like a repository URL")
	}

	// Credentials pasted into the URL are dropped: SpinUI authenticates with the
	// configured token, and a token in .git/config is a token on disk.
	base := "https://" + host + "/" + owner + "/" + name
	return RepoRef{
		Host:     host,
		Owner:    owner,
		Name:     name,
		CloneURL: base + ".git",
		HTMLURL:  base,
	}, nil
}

// localDrivePath reports whether s starts with a Windows drive letter, as in
// C:\projects\app or D:/work/app.
func localDrivePath(s string) bool {
	if len(s) < 3 || s[1] != ':' {
		return false
	}
	c := s[0]
	if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
		return false
	}
	return s[2] == '\\' || s[2] == '/'
}

func validRepoSegment(s string) bool {
	if s == "" || s == "." || s == ".." || strings.HasPrefix(s, "-") {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

// authenticatedURL injects the configured token into a GitHub https URL so a
// single git command can authenticate. The result is passed on the command line
// and never written to .git/config, so the credential stays out of the project.
func authenticatedURL(remote string) string {
	httpsRemote := normalizeGitHubHTTPS(remote)
	if httpsRemote == "" {
		return remote
	}
	token := GitHubToken()
	if token == "" {
		return httpsRemote
	}
	return strings.Replace(httpsRemote, "https://", "https://x-access-token:"+token+"@", 1)
}

// gitEnv returns an environment in which git can never block on a credential
// prompt — a prompt on a server has nobody to answer it and would hang forever.
func gitEnv() []string {
	return append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=echo", "GCM_INTERACTIVE=never")
}

// CloneTimeout bounds a single clone. It is generous because large repositories
// on slow links are the normal case for a first clone, but stays under the HTTP
// server's write timeout so the browser gets a real error instead of a hang.
const CloneTimeout = 10 * time.Minute

// Clone copies a remote repository into dest, which must not already exist.
//
// The token, when there is one, is supplied for this one command; origin is
// rewritten to the clean URL afterwards so nothing on disk holds a credential.
// A failed clone leaves no partial directory behind.
func (g *GitService) Clone(ctx context.Context, ref RepoRef, dest, branch string) error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git is not installed on this machine")
	}
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("%s already exists", filepath.Base(dest))
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()

	args := []string{"clone"}
	if branch = strings.TrimSpace(branch); branch != "" {
		if strings.HasPrefix(branch, "-") {
			return fmt.Errorf("invalid branch name")
		}
		args = append(args, "--branch", branch)
	}
	args = append(args, "--", authenticatedURL(ref.CloneURL), dest)

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		_ = os.RemoveAll(dest)
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("clone timed out after %s — the repository may be very large", CloneTimeout)
		}
		return fmt.Errorf("%s", cloneErrorMessage(ref, redactRemote(strings.TrimSpace(string(out)))))
	}

	// Point origin at the clean URL: the clone recorded the authenticated one.
	reset := exec.Command("git", "remote", "set-url", "origin", ref.CloneURL)
	reset.Dir = dest
	reset.CombinedOutput()

	excludeSpinUILocally(dest)
	g.inited[dest] = true
	return nil
}

// cloneErrorMessage turns git's output into something a user can act on. The
// common failure by far is a private repository with no token configured.
func cloneErrorMessage(ref RepoRef, out string) string {
	lower := strings.ToLower(out)
	switch {
	case strings.Contains(lower, "could not read username"),
		strings.Contains(lower, "authentication failed"),
		strings.Contains(lower, "terminal prompts disabled"):
		if ref.IsGitHub() && !GitHubConfigured() {
			return fmt.Sprintf("%s is private or does not exist. Add a GitHub token to clone private repositories.", ref.FullName())
		}
		return fmt.Sprintf("GitHub rejected the credentials for %s — check the token has the 'repo' scope.", ref.FullName())
	case strings.Contains(lower, "repository not found"), strings.Contains(lower, "not found"):
		return fmt.Sprintf("%s was not found. Check the name, or add a token if it is private.", ref.FullName())
	case strings.Contains(lower, "could not resolve host"):
		return "Could not reach " + ref.Host + " — check your network connection."
	case out == "":
		return "clone failed"
	}
	return "clone failed: " + out
}

// excludeSpinUILocally hides SpinUI's own scratch directory from git without
// touching the project's .gitignore. A cloned repository belongs to someone
// else; a stray .gitignore edit would show up as a change they never made.
func excludeSpinUILocally(projectPath string) {
	excludePath := filepath.Join(projectPath, ".git", "info", "exclude")
	data, err := os.ReadFile(excludePath)
	if err == nil && strings.Contains(string(data), ".spinui") {
		return
	}
	if err := os.MkdirAll(filepath.Dir(excludePath), 0o755); err != nil {
		return
	}
	content := string(data)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += ".spinui\n"
	_ = os.WriteFile(excludePath, []byte(content), 0o644)
}

// Pull fast-forwards the checked-out branch from origin.
//
// It fetches first and merges the remote-tracking ref, rather than letting
// `git pull` merge FETCH_HEAD: pulling from a URL leaves refs/remotes/origin/*
// untouched, so the dialog would still be showing the commits it just pulled as
// outstanding.
//
// --ff-only is deliberate: a merge commit or a conflicted tree produced behind
// the user's back in an agent workspace is far worse than a refusal they can
// read. When the branch has diverged, the error says so.
func (g *GitService) Pull(projectPath string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", fmt.Errorf("git is not installed")
	}
	branch := g.CurrentBranch(projectPath)
	if err := g.Fetch(projectPath); err != nil {
		return "", err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	tracking := "refs/remotes/origin/" + branch
	if _, err := gitOut(projectPath, "rev-parse", "--verify", tracking); err != nil {
		return "", fmt.Errorf("GitHub has no %s branch to pull from", branch)
	}

	cmd := exec.Command("git", "merge", "--ff-only", tracking)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	clean := redactRemote(strings.TrimSpace(string(out)))
	if err != nil {
		lower := strings.ToLower(clean)
		if strings.Contains(lower, "not possible to fast-forward") ||
			strings.Contains(lower, "diverging") ||
			strings.Contains(lower, "refusing to merge unrelated histories") {
			return "", fmt.Errorf("%s has diverged from GitHub — a pull cannot fast-forward past your own commits, rebase them on top instead", branch)
		}
		if strings.Contains(lower, "local changes") || strings.Contains(lower, "would be overwritten") {
			return "", fmt.Errorf("uncommitted changes are in the way of the pull: %s", clean)
		}
		return "", fmt.Errorf("pull failed: %s", clean)
	}
	return clean, nil
}

// ── Rebase ──────────────────────────────────────────────────────
//
// A diverged branch used to be the end of the road: Pull refuses to merge, and
// the dialog had no other move to offer, so the only way out of the Publish
// screen was a terminal. That is a fair thing to ask of someone who reaches for
// git on purpose, and the wrong thing to ask of someone whose project happened
// to grow a commit on both sides.
//
// Rebase replays the local commits on top of GitHub's. It is the one resolution
// that produces no merge commit and no invented content — every commit is still
// the user's own work, just landing after the commits it did not know about.
//
// The safety is in the exits, not in the rebase: the starting commit is written
// to a backup ref before anything moves, and any failure aborts back to it. The
// workspace is either fully rebased or exactly as it was, never mid-rebase.

// RebaseResult reports what a rebase did, in terms the dialog can show.
type RebaseResult struct {
	Branch string `json:"branch"`
	// Replayed is how many local commits were moved on top of the remote.
	Replayed int `json:"replayed"`
	// Onto is how many remote commits the branch caught up with.
	Onto int `json:"onto"`
	// BackupRef names the ref holding the pre-rebase commit, so the change is
	// undoable even after the dialog is gone.
	BackupRef string `json:"backupRef,omitempty"`
	// Conflicts lists the paths git could not replay cleanly. Non-empty only
	// alongside an error, and only after the workspace has been restored.
	Conflicts []string `json:"conflicts,omitempty"`
}

// rebaseBackupNS holds pre-rebase tips. They live outside refs/heads so they
// never show up as branches, and outside refs/remotes so a fetch never prunes
// them.
const rebaseBackupNS = "refs/spinui/backup/"

// Rebase replays the branch's local commits on top of its remote counterpart.
//
// On any failure — a conflict, a missing tool, an interrupted replay — the
// branch is put back on the commit it started from and the error names what
// went wrong. The backup ref is left behind either way; it costs nothing and it
// is the difference between "undo this" and "restore from memory".
func (g *GitService) Rebase(projectPath string) (RebaseResult, error) {
	res := RebaseResult{}
	if _, err := exec.LookPath("git"); err != nil {
		return res, fmt.Errorf("git is not installed")
	}

	branch := g.CurrentBranch(projectPath)
	res.Branch = branch
	if err := g.Fetch(projectPath); err != nil {
		return res, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	// A rebase already in progress means someone is resolving this by hand in a
	// terminal. Starting a second one would destroy their work in progress.
	if rebaseInProgress(projectPath) {
		return res, fmt.Errorf("a rebase is already in progress in this project — finish it in a terminal first")
	}

	tracking := "refs/remotes/origin/" + branch
	if _, err := gitOut(projectPath, "rev-parse", "--verify", tracking); err != nil {
		return res, fmt.Errorf("GitHub has no %s branch to rebase onto", branch)
	}
	head, err := gitOut(projectPath, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return res, fmt.Errorf("this project has no commits to rebase")
	}

	// Unrelated histories cannot be rebased into one another, and trying would
	// replay every commit in the branch onto a stranger's tree.
	if !hasMergeBase(projectPath, "HEAD", tracking) {
		return res, fmt.Errorf("%s and GitHub have unrelated histories — SpinUI cannot join them", branch)
	}

	res.Replayed = countRevs(projectPath, tracking+"..HEAD")
	res.Onto = countRevs(projectPath, "HEAD.."+tracking)
	if res.Replayed == 0 {
		return res, fmt.Errorf("%s has nothing of its own to replay — pull instead", branch)
	}

	backup := rebaseBackupNS + branch + "/" + time.Now().UTC().Format("20060102-150405")
	if _, err := gitOut(projectPath, "update-ref", backup, head); err != nil {
		return res, fmt.Errorf("could not save a restore point before rebasing — nothing was changed")
	}
	res.BackupRef = backup

	// --autostash covers anything still uncommitted. The callers commit first,
	// so this is for the files git itself keeps out of a commit.
	cmd := exec.Command("git", "rebase", "--autostash", tracking)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	out, rebaseErr := cmd.CombinedOutput()
	if rebaseErr == nil {
		return res, nil
	}

	// Read the damage before undoing it — after the abort there is nothing left
	// to point at, and the conflicted paths are the only actionable part of a
	// failed rebase.
	res.Conflicts = conflictedPaths(projectPath)
	restoreErr := abortRebase(projectPath, head)

	clean := redactRemote(strings.TrimSpace(string(out)))
	if restoreErr != nil {
		return res, fmt.Errorf(
			"the rebase failed and could not be undone automatically — your work is safe at %s, restore it in a terminal with: git rebase --abort && git reset --hard %s",
			backup, backup)
	}
	if len(res.Conflicts) > 0 {
		return res, fmt.Errorf(
			"%s and GitHub changed the same lines, so SpinUI put everything back as it was. Resolve it in a terminal with: git pull --rebase",
			conflictSummary(res.Conflicts))
	}
	if clean == "" {
		clean = "rebase failed"
	}
	return res, fmt.Errorf("the rebase did not finish, so nothing was changed: %s", clean)
}

// rebaseInProgress reports whether git has a rebase parked in this repository.
func rebaseInProgress(projectPath string) bool {
	gitDir := filepath.Join(projectPath, ".git")
	if resolved, err := gitOut(projectPath, "rev-parse", "--git-dir"); err == nil && resolved != "" {
		if filepath.IsAbs(resolved) {
			gitDir = resolved
		} else {
			gitDir = filepath.Join(projectPath, resolved)
		}
	}
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(gitDir, name)); err == nil {
			return true
		}
	}
	return false
}

// conflictedPaths lists the files git stopped on.
func conflictedPaths(projectPath string) []string {
	out, err := gitOut(projectPath, "diff", "--name-only", "--diff-filter=U")
	if err != nil || out == "" {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

// conflictSummary names the conflicted files without turning the error into a
// wall of paths.
func conflictSummary(paths []string) string {
	switch len(paths) {
	case 0:
		return "This branch"
	case 1:
		return paths[0]
	case 2:
		return paths[0] + " and " + paths[1]
	default:
		return fmt.Sprintf("%s and %d other file%s", paths[0], len(paths)-1, plural(len(paths)-1))
	}
}

// abortRebase returns the branch to where it started. `git rebase --abort` is
// the correct move and restores the autostash with it; the hard reset is the
// fallback for the case where git never got far enough to consider itself
// rebasing, so --abort refuses and HEAD may still have moved.
func abortRebase(projectPath, head string) error {
	if rebaseInProgress(projectPath) {
		cmd := exec.Command("git", "rebase", "--abort")
		cmd.Dir = projectPath
		cmd.Env = gitEnv()
		if err := cmd.Run(); err != nil {
			return err
		}
	}
	if now, err := gitOut(projectPath, "rev-parse", "--verify", "HEAD"); err == nil && now == head {
		return nil
	}
	cmd := exec.Command("git", "reset", "--hard", head)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	return cmd.Run()
}

// Fetch updates the remote-tracking refs so ahead/behind counts are accurate.
func (g *GitService) Fetch(projectPath string) error {
	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return fmt.Errorf("this project has no GitHub remote yet")
	}
	branch := g.CurrentBranch(projectPath)

	g.mu.Lock()
	defer g.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Write the result into the branch's remote-tracking ref so a later
	// rev-list against @{upstream} sees it.
	refspec := fmt.Sprintf("+refs/heads/%s:refs/remotes/origin/%s", branch, branch)
	cmd := exec.CommandContext(ctx, "git", "fetch", "--", authenticatedURL(remote), refspec)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		clean := redactRemote(strings.TrimSpace(string(out)))
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("fetch timed out — check your network connection")
		}
		// A branch that exists only locally is not an error worth surfacing:
		// there is simply nothing on the other side to compare against yet.
		if strings.Contains(strings.ToLower(clean), "couldn't find remote ref") {
			return nil
		}
		return fmt.Errorf("fetch failed: %s", clean)
	}
	return nil
}
