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
	token := GitHubToken()
	if token == "" || !strings.HasPrefix(remote, "https://github.com/") {
		return remote
	}
	return strings.Replace(remote, "https://", "https://x-access-token:"+token+"@", 1)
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
// --ff-only is deliberate: a merge commit or a conflicted tree produced behind
// the user's back in an agent workspace is far worse than a refusal they can
// read. When the branch has diverged, the error says so.
func (g *GitService) Pull(projectPath string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", fmt.Errorf("git is not installed")
	}

	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return "", fmt.Errorf("this project has no GitHub remote yet")
	}
	branch := g.CurrentBranch(projectPath)

	g.mu.Lock()
	defer g.mu.Unlock()

	cmd := exec.Command("git", "pull", "--ff-only", "--", authenticatedURL(remote), branch)
	cmd.Dir = projectPath
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	clean := redactRemote(strings.TrimSpace(string(out)))
	if err != nil {
		if strings.Contains(strings.ToLower(clean), "not possible to fast-forward") ||
			strings.Contains(strings.ToLower(clean), "diverging") {
			return "", fmt.Errorf("%s has diverged from GitHub — resolve it in a terminal, SpinUI will not merge for you", branch)
		}
		return "", fmt.Errorf("pull failed: %s", clean)
	}
	return clean, nil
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
		return fmt.Errorf("fetch failed: %s", redactRemote(strings.TrimSpace(string(out))))
	}
	return nil
}
