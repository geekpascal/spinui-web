package tools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	Login string `json:"login"`
	Name  string `json:"name"`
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
}

const githubAPI = "https://api.github.com"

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

	req, err := http.NewRequest(method, githubAPI+path, reader)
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
		return fmt.Errorf("GitHub rejected the token — check GITHUB_TOKEN has the 'repo' scope")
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
			return fmt.Errorf("GitHub: %s", payload.Errors[0].Message)
		}
		if payload.Message != "" {
			return fmt.Errorf("GitHub: %s", payload.Message)
		}
		return fmt.Errorf("GitHub returned HTTP %d", res.StatusCode)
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

// Push publishes branch to origin, setting upstream. The token is injected into
// the push URL for this one command rather than being written to .git/config,
// so it never lands on disk.
func (g *GitService) Push(projectPath, branch string, force bool) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return "", fmt.Errorf("this project has no GitHub remote yet")
	}

	args := []string{"push", "--set-upstream", authenticatedURL(remote), branch}
	if force {
		args = append(args, "--force-with-lease")
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = projectPath
	// Never let git stop on an interactive credential prompt.
	cmd.Env = gitEnv()

	out, err := cmd.CombinedOutput()
	clean := redactRemote(strings.TrimSpace(string(out)))
	if err != nil {
		return "", fmt.Errorf("push failed: %s", clean)
	}
	return clean, nil
}

// RemoteStatus describes how the project relates to its GitHub remote.
func (g *GitService) RemoteStatus(projectPath string) RemoteState {
	state := RemoteState{Branch: g.CurrentBranch(projectPath)}

	remote := g.RemoteURL(projectPath)
	if remote == "" {
		return state
	}
	state.HasRemote = true
	state.RemoteURL = redactRemote(remote)
	state.HTMLURL = strings.TrimSuffix(state.RemoteURL, ".git")

	upstream := state.Branch + "@{upstream}"
	if _, err := gitOut(projectPath, "rev-parse", "--verify", upstream); err != nil {
		// Never pushed: everything on this branch is ahead.
		if count, err := gitOut(projectPath, "rev-list", "--count", "HEAD"); err == nil {
			fmt.Sscanf(count, "%d", &state.Ahead)
		}
		return state
	}
	state.HasUpstre = true
	// One rev-list gives both sides of the comparison: "<behind>\t<ahead>".
	if counts, err := gitOut(projectPath, "rev-list", "--left-right", "--count", upstream+"...HEAD"); err == nil {
		fmt.Sscanf(counts, "%d %d", &state.Behind, &state.Ahead)
	}
	return state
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
