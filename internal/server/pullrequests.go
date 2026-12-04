package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"spinui/internal/summarize"
	"spinui/internal/tools"
)

// The pull request endpoints: the Pull requests view (js/pull-requests.js)
// and the Source Control panel's card for the branch's own pull request.
// Each works on a project of the asking session only, through projectGit;
// the GitHub calls are in tools/pullrequests.go. ("/api/github/pull" is
// git pull, in github.go.)

type prRequest struct {
	SessionID    string `json:"sessionId"`
	Project      string `json:"project"`
	Number       int    `json:"number"`
	Branch       string `json:"branch"`
	Base         string `json:"base"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	Draft        bool   `json:"draft"`
	Method       string `json:"method"`
	SHA          string `json:"sha"`
	DeleteBranch bool   `json:"deleteBranch"`
	// Quick asks Suggest for the text built from the commits, without the
	// model: the create dialog's first fill, which costs nothing.
	Quick bool `json:"quick"`
}

func (s *Server) initPullRequestRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/github/prs", s.handlePullRequests)
	mux.HandleFunc("/api/github/pr", s.handlePullRequest)
	mux.HandleFunc("/api/github/pr/branch", s.handleBranchPullRequest)
	mux.HandleFunc("/api/github/pr/suggest", s.handlePullRequestSuggest)
	mux.HandleFunc("/api/github/pr/create", s.handlePullRequestCreate)
	mux.HandleFunc("/api/github/pr/push", s.handlePullRequestPush)
	mux.HandleFunc("/api/github/pr/merge", s.handlePullRequestMerge)
	mux.HandleFunc("/api/github/pr/checkout", s.handlePullRequestCheckout)
}

// prProject finds a project of the session's and its GitHub repository.
// When either is missing it answers 200 with why (no token, not on
// GitHub), which the IDE shows in place of the list, and ok is false.
func (s *Server) prProject(w http.ResponseWriter, sessionID, project string) (string, *tools.GitService, tools.RepoSlug, bool) {
	absPath, gitSvc, ok := s.panelProject(w, sessionID, project)
	if !ok {
		return "", nil, tools.RepoSlug{}, false
	}
	repo, err := gitSvc.GitHubRepoOf(absPath)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"configured": tools.GitHubConfigured(), "notOnGitHub": err.Error()})
		return "", nil, tools.RepoSlug{}, false
	}
	if !tools.GitHubConfigured() {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "repo": repo.String()})
		return "", nil, tools.RepoSlug{}, false
	}
	return absPath, gitSvc, repo, true
}

// prPost reads a POST to one of the endpoints and finds its project and
// repository, answering the error itself when it can't.
func (s *Server) prPost(w http.ResponseWriter, r *http.Request) (prRequest, string, *tools.GitService, tools.RepoSlug, bool) {
	var req prRequest
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return req, "", nil, tools.RepoSlug{}, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return req, "", nil, tools.RepoSlug{}, false
	}
	req.SessionID = firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, repo, ok := s.prProject(w, req.SessionID, req.Project)
	return req, absPath, gitSvc, repo, ok
}

// prError answers a failed GitHub or git step with a status that says what
// kind of failure it was.
func prError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	var apiErr *tools.GitHubAPIError
	var uncommitted *tools.UncommittedError
	switch {
	case errors.Is(err, tools.ErrPullRequestMoved), errors.As(err, &uncommitted):
		status = http.StatusConflict
	case errors.As(err, &apiErr):
		switch apiErr.Status {
		case http.StatusUnauthorized, http.StatusNotFound, http.StatusConflict:
			status = apiErr.Status
		case http.StatusMethodNotAllowed:
			status = http.StatusConflict // GitHub's "not mergeable"
		case http.StatusUnprocessableEntity:
			status = http.StatusBadRequest
		default:
			status = http.StatusBadGateway
		}
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// handlePullRequests lists the repository's open pull requests.
func (s *Server) handlePullRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	absPath, gitSvc, repo, ok := s.prProject(w, r.URL.Query().Get("session"), r.URL.Query().Get("project"))
	if !ok {
		return
	}
	pulls, err := tools.ListPullRequests(repo)
	if err != nil {
		prError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": true, "repo": repo.String(), "repoUrl": "https://github.com/" + repo.String(),
		"branch": gitSvc.CurrentBranch(absPath), "pulls": pulls,
	})
}

// handlePullRequest is one pull request with its checks, reviews and
// comments.
func (s *Server) handlePullRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	number, err := strconv.Atoi(r.URL.Query().Get("number"))
	if err != nil || number <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "which pull request? number is required"})
		return
	}
	absPath, gitSvc, repo, ok := s.prProject(w, r.URL.Query().Get("session"), r.URL.Query().Get("project"))
	if !ok {
		return
	}
	detail, err := tools.GetPullRequestDetail(repo, number)
	if err != nil {
		prError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": true, "repo": repo.String(), "branch": gitSvc.CurrentBranch(absPath), "pull": detail,
	})
}

// handleBranchPullRequest is the card for the current branch: its pull
// request, or what opening one needs (the base, the commits to push).
func (s *Server) handleBranchPullRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	absPath, gitSvc, repo, ok := s.prProject(w, r.URL.Query().Get("session"), r.URL.Query().Get("project"))
	if !ok {
		return
	}
	remote := gitSvc.RemoteStatus(absPath)
	settings, err := tools.GetRepoSettings(repo)
	if err != nil {
		prError(w, err)
		return
	}
	found, err := tools.PullRequestOfBranch(repo, remote.Branch)
	if err != nil {
		prError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": true, "repo": repo.String(), "branch": remote.Branch,
		"defaultBranch": settings.DefaultBranch, "remote": remote, "toPush": gitSvc.CommitsToPush(absPath),
		"pull": found.Pull, "checks": found.Checks, "reviewState": found.ReviewState,
	})
}

// handlePullRequestSuggest suggests a title and description from what the
// branch adds to base: the model's, or one built from the commits.
func (s *Server) handlePullRequestSuggest(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, _, ok := s.prPost(w, r)
	if !ok {
		return
	}
	branch := gitSvc.CurrentBranch(absPath)
	changes, err := gitSvc.BranchChangesSince(absPath, strings.TrimSpace(req.Base))
	if err != nil {
		prError(w, err)
		return
	}
	if len(changes.Commits) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": branch + " has no commits that " + req.Base + " hasn't: commit something first"})
		return
	}
	var title, body string
	if req.Quick {
		title, body = summarize.HeuristicPullRequestText(branch, changes.Commits)
	} else {
		title, body = summarize.PullRequestText(r.Context(), s.quickClient(), strings.TrimSpace(req.Project), branch, changes.Commits, changes.Stat)
	}
	writeJSON(w, http.StatusOK, map[string]any{"title": title, "body": body, "commits": len(changes.Commits)})
}

// handlePullRequestPush pushes the current branch as it is: the card's Push.
// Unlike Publish's push it commits nothing first; what isn't committed stays
// in Source Control.
func (s *Server) handlePullRequestPush(w http.ResponseWriter, r *http.Request) {
	_, absPath, gitSvc, _, ok := s.prPost(w, r)
	if !ok {
		return
	}
	branch := gitSvc.CurrentBranch(absPath)
	if branch == "" || !gitSvc.HasHEAD(absPath) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "there's no branch with commits to push"})
		return
	}
	pushed := gitSvc.CommitsToPush(absPath)
	if _, err := gitSvc.Push(absPath, branch, false, nil); err != nil {
		prError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"branch": branch, "pushed": pushed, "remote": gitSvc.RemoteStatus(absPath), "toPush": gitSvc.CommitsToPush(absPath),
	})
}

// handlePullRequestCreate pushes the branch when GitHub hasn't all of it,
// then opens a pull request from it into base.
func (s *Server) handlePullRequestCreate(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, repo, ok := s.prPost(w, r)
	if !ok {
		return
	}
	branch := gitSvc.CurrentBranch(absPath)
	base := strings.TrimSpace(req.Base)
	if strings.TrimSpace(req.Title) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "give the pull request a title"})
		return
	}
	if branch == base {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": branch + " can't be merged into itself: make a branch for the change first"})
		return
	}
	remote := gitSvc.RemoteStatus(absPath)
	pushed := false
	if !remote.HasUpstre || remote.Ahead > 0 || gitSvc.CommitsToPush(absPath) > 0 {
		if _, err := gitSvc.Push(absPath, branch, false, nil); err != nil {
			prError(w, err)
			return
		}
		pushed = true
	}
	pr, err := tools.CreatePullRequest(repo, req.Title, req.Body, branch, base, req.Draft)
	if err != nil {
		prError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pull": pr, "pushed": pushed})
}

// handlePullRequestMerge merges a pull request, only if its head is still
// the commit the IDE showed, and deletes its branch on GitHub when asked.
func (s *Server) handlePullRequestMerge(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, repo, ok := s.prPost(w, r)
	if !ok {
		return
	}
	pr, err := tools.GetPullRequest(repo, req.Number)
	if err != nil {
		prError(w, err)
		return
	}
	result, err := tools.MergePullRequest(repo, req.Number, strings.TrimSpace(req.Method), strings.TrimSpace(req.SHA))
	if err != nil {
		prError(w, err)
		return
	}
	out := map[string]any{"merged": true, "sha": result.SHA, "base": pr.Base, "head": pr.Head,
		"onHead": gitSvc.CurrentBranch(absPath) == pr.Head}
	if req.DeleteBranch {
		if !strings.EqualFold(pr.HeadRepo, repo.String()) {
			out["deleteError"] = "the branch is in " + pr.HeadRepo + ", so it was left there"
		} else if err := tools.DeleteGitHubBranch(repo, pr.Head); err != nil {
			out["deleteError"] = err.Error()
		} else {
			out["deleted"] = true
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handlePullRequestCheckout switches to a pull request's branch (number),
// or to a branch as GitHub has it (branch: the base, after a merge). Like
// any switch it waits for the agent and is refused with changes not
// committed.
func (s *Server) handlePullRequestCheckout(w http.ResponseWriter, r *http.Request) {
	req, absPath, gitSvc, repo, ok := s.prPost(w, r)
	if !ok || !s.agentIdle(w, req.SessionID, "changing branches", absPath) {
		return
	}
	var branch, note string
	var err error
	switch {
	case req.Number > 0:
		var pr *tools.PullRequest
		if pr, err = tools.GetPullRequest(repo, req.Number); err == nil {
			if strings.EqualFold(pr.HeadRepo, repo.String()) {
				branch = pr.Head
				note, err = gitSvc.CheckoutFromGitHub(absPath, branch)
			} else {
				branch, err = gitSvc.CheckoutPullRequestHead(absPath, req.Number)
			}
		}
	case strings.TrimSpace(req.Branch) != "":
		branch = strings.TrimSpace(req.Branch)
		note, err = gitSvc.CheckoutFromGitHub(absPath, branch)
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "say which pull request or branch"})
		return
	}
	if err != nil {
		prError(w, err)
		return
	}
	changes, _ := gitSvc.Changes(absPath)
	writeJSON(w, http.StatusOK, map[string]any{"branch": branch, "note": note, "changes": changes, "count": changes.Count()})
}
