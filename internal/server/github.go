package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"spinui/internal/tools"
)

// ── Streamed progress ───────────────────────────────────────────
//
// Publish, push and pull are multi-second, multi-stage operations. They stream
// NDJSON — the same wire format the agent uses — so the dialog can show the
// stage git is actually in. The alternative the UI used to rely on, advancing a
// checklist on a timer, reports work as finished that has not started.

// ghStep is one stage of a streamed operation, named up front so the client can
// draw the whole checklist before any of it has run.
type ghStep struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type ghProgress struct {
	mu       sync.Mutex
	enc      *json.Encoder
	flusher  http.Flusher
	lastFine time.Time
}

// beginGHStream switches the response to NDJSON and announces the plan. It must
// be called after every check that could still produce an HTTP error status:
// once the 200 is written, failures can only be reported as events.
func beginGHStream(w http.ResponseWriter, steps []ghStep) (*ghProgress, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "streaming unsupported"})
		return nil, false
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	p := &ghProgress{enc: json.NewEncoder(w), flusher: flusher}
	p.send(map[string]any{"type": "plan", "steps": steps})
	return p, true
}

func (p *ghProgress) send(event map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = p.enc.Encode(event)
	p.flusher.Flush()
}

// begin marks a step as the one now running. label, when non-empty, replaces
// the one announced in the plan — useful once a name is known.
func (p *ghProgress) begin(id, label string) {
	event := map[string]any{"type": "step", "id": id, "status": "active"}
	if label != "" {
		event["label"] = label
	}
	p.send(event)
}

func (p *ghProgress) finish(id, detail string) {
	event := map[string]any{"type": "step", "id": id, "status": "done"}
	if detail != "" {
		event["detail"] = detail
	}
	p.send(event)
}

// detail forwards a line of git's own output. git redraws its progress meter
// many times a second; anything faster than the eye can read is dropped rather
// than turned into network traffic.
func (p *ghProgress) detail(id, text string) {
	if text == "" {
		return
	}
	p.mu.Lock()
	if time.Since(p.lastFine) < 120*time.Millisecond {
		p.mu.Unlock()
		return
	}
	p.lastFine = time.Now()
	p.mu.Unlock()
	p.send(map[string]any{"type": "detail", "id": id, "text": text})
}

// fail ends the stream on the step that broke.
func (p *ghProgress) fail(id string, err error, extra map[string]any) {
	event := map[string]any{"type": "error", "id": id, "error": err.Error()}
	for k, v := range extra {
		event[k] = v
	}
	p.send(event)
}

func (p *ghProgress) done(result map[string]any) {
	event := map[string]any{"type": "done"}
	for k, v := range result {
		event[k] = v
	}
	p.send(event)
}

// commitOutstanding stages and commits whatever is uncommitted, describing what
// it did for the progress stream.
func commitOutstanding(gitSvc *tools.GitService, absPath, message string) (string, error) {
	summary, hasChanges, err := gitSvc.PrepareCommit(absPath)
	if err != nil {
		return "", err
	}
	if !hasChanges {
		return "Nothing new to commit", nil
	}
	if _, err := gitSvc.CommitStaged(absPath, message); err != nil {
		return "", err
	}
	if summary = strings.TrimSpace(summary); summary != "" {
		if line, _, _ := strings.Cut(summary, "\n"); line != "" {
			return "Committed " + line, nil
		}
	}
	return "Committed local changes", nil
}

// syncSummary describes where the branch stands once an operation has finished.
func syncSummary(state tools.RemoteState) string {
	switch {
	case state.Ahead > 0 && state.Behind > 0:
		return fmt.Sprintf("%s: %d ahead, %d behind", state.Branch, state.Ahead, state.Behind)
	case state.Ahead > 0:
		return fmt.Sprintf("%s: %d commit%s still to push", state.Branch, state.Ahead, plural(state.Ahead))
	case state.Behind > 0:
		return fmt.Sprintf("%s: %d commit%s to pull", state.Branch, state.Behind, plural(state.Behind))
	default:
		return state.Branch + " is in sync with GitHub"
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// initGitHubRoutes registers the publish-to-GitHub endpoints.
func (s *Server) initGitHubRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/github/status", s.handleGitHubStatus)
	mux.HandleFunc("/api/github/token", s.handleGitHubToken)
	mux.HandleFunc("/api/github/check-name", s.handleGitHubCheckName)
	mux.HandleFunc("/api/github/publish", s.handleGitHubPublish)
	mux.HandleFunc("/api/github/push", s.handleGitHubPush)
	mux.HandleFunc("/api/github/pull", s.handleGitHubPull)
	mux.HandleFunc("/api/github/rebase", s.handleGitHubRebase)
	mux.HandleFunc("/api/github/repos", s.handleGitHubRepos)
	mux.HandleFunc("/api/github/clone", s.handleGitHubClone)
}

type githubTokenRequest struct {
	Token string `json:"token"`
}

// handleGitHubToken accepts a token typed into the UI and keeps it in memory
// for this process. It is validated against GitHub before being accepted, and
// is never written to disk, logged, or returned in any response.
func (s *Server) handleGitHubToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req githubTokenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	token := strings.TrimSpace(req.Token)
	if token == "" {
		// An empty submit clears a previously entered token.
		tools.SetGitHubToken("")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "configured": tools.GitHubConfigured()})
		return
	}

	// Verify before storing so a typo does not sit around failing later.
	previous := tools.GitHubTokenSource()
	tools.SetGitHubToken(token)
	user, err := tools.GitHubWhoAmI()
	if err != nil {
		tools.SetGitHubToken("")
		if previous == "session" {
			slog.Info("github: replacement token rejected, cleared")
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"configured": true,
		"login":      user.Login,
		"avatarUrl":  user.AvatarURL,
		"source":     "session",
	})
}

// handleGitHubStatus reports whether GitHub is configured, who the token belongs
// to, and how the current project relates to its remote.
func (s *Server) handleGitHubStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	out := map[string]any{
		"configured": tools.GitHubConfigured(),
		"source":     tools.GitHubTokenSource(),
	}

	if tools.GitHubConfigured() {
		// A bad token should surface here, not on the first push.
		if user, err := tools.GitHubWhoAmI(); err == nil {
			out["login"] = user.Login
			out["name"] = user.Name
			out["avatarUrl"] = user.AvatarURL
		} else {
			out["configured"] = false
			out["error"] = err.Error()
		}
	} else {
		out["hint"] = "Set GITHUB_TOKEN in your .env to publish projects to GitHub."
	}

	// Remote state is reported either way: a cloned public repository has a
	// remote worth showing even when no token is configured.
	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	project := strings.TrimSpace(r.URL.Query().Get("project"))
	if project != "" {
		if absPath, gitSvc, err := s.projectGit(sessionID, project); err == nil {
			// A fetch costs a network round trip, so it is opt-in: the dialog
			// asks for it, the background status poll does not.
			if r.URL.Query().Get("refresh") == "1" {
				if err := gitSvc.Fetch(absPath); err != nil {
					out["fetchError"] = err.Error()
				}
			}
			out["remote"] = gitSvc.RemoteStatus(absPath)
		}
	}

	writeJSON(w, http.StatusOK, out)
}

// handleGitHubCheckName reports whether a repository name is free under the
// authenticated account. Used by the publish dialog for live availability UI.
func (s *Server) handleGitHubCheckName(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	if !tools.GitHubConfigured() {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "no GitHub token configured",
		})
		return
	}

	name := strings.TrimSpace(r.URL.Query().Get("name"))
	check, err := tools.CheckGitHubRepoName(name)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, check)
}

type githubPublishRequest struct {
	SessionID   string `json:"sessionId"`
	Project     string `json:"project"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Private     bool   `json:"private"`
}

// handleGitHubPublish creates the repository (or reuses an existing one of the
// same name), wires it up as origin, and pushes the project.
func (s *Server) handleGitHubPublish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req githubPublishRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	project := strings.TrimSpace(req.Project)
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	if !tools.GitHubConfigured() {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "no GitHub token configured — set GITHUB_TOKEN in your .env and restart",
		})
		return
	}

	repoName := strings.TrimSpace(firstNonEmpty(req.Name, project))
	if err := tools.ValidateGitHubRepoName(repoName); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Measured before anything is initialized: EnsureInit leaves a commit and a
	// .gitignore behind, and after that no test can tell an empty folder from a
	// project whose only file SpinUI wrote itself.
	hadFiles := tools.ProjectHasFiles(absPath)

	progress, ok := beginGHStream(w, []ghStep{
		{ID: "account", Label: "Checking your GitHub account"},
		{ID: "repo", Label: "Preparing the repository"},
		{ID: "commit", Label: "Committing project files"},
		{ID: "inspect", Label: "Checking what is already on GitHub"},
		{ID: "remote", Label: "Linking this project to origin"},
		{ID: "push", Label: "Pushing to GitHub"},
		{ID: "verify", Label: "Confirming remote state"},
	})
	if !ok {
		return
	}

	progress.begin("account", "")
	user, err := tools.GitHubWhoAmI()
	if err != nil {
		progress.fail("account", err, nil)
		return
	}
	progress.finish("account", "Signed in as "+user.Login)

	// Reuse a repo of the same name rather than failing on the create call, so
	// re-publishing after a partial run works.
	progress.begin("repo", "")
	repo, err := tools.FindGitHubRepo(user.Login, repoName)
	if err != nil {
		progress.fail("repo", err, nil)
		return
	}
	created := false
	if repo == nil {
		progress.begin("repo", "Creating "+user.Login+"/"+repoName)
		repo, err = tools.CreateGitHubRepo(repoName, req.Description, req.Private)
		if err != nil {
			progress.fail("repo", err, nil)
			return
		}
		created = true
		progress.finish("repo", "Created "+repo.FullName)
	} else {
		progress.begin("repo", "Connecting to "+repo.FullName)
		progress.finish("repo", "Connecting to the existing "+repo.FullName)
	}

	progress.begin("commit", "")
	if err := gitSvc.EnsureInit(absPath); err != nil {
		progress.fail("commit", err, nil)
		return
	}
	// Commit anything outstanding so the push is not silently empty.
	detail, err := commitOutstanding(gitSvc, absPath, "#HS: chore: publish to GitHub")
	if err != nil {
		progress.fail("commit", err, nil)
		return
	}
	if hadFiles && !gitSvc.HasHEAD(absPath) {
		progress.fail("commit", fmt.Errorf("nothing to push — the project has no commits yet"), nil)
		return
	}
	if !hadFiles {
		detail = "This project has no files of its own yet"
	}
	progress.finish("commit", detail)

	branch := gitSvc.CurrentBranch(absPath)

	// The preflight. A repository SpinUI just created is known to be empty and
	// needs none; anything the user already owned gets read before this project
	// is wired to it, because the answer decides whether wiring it up is even
	// the right thing to do.
	plan := tools.ConnectPlan{
		Verdict:     tools.ConnectPush,
		Branch:      branch,
		RemoteEmpty: true,
		Message:     "Brand new repository — nothing on GitHub to check against.",
	}
	if !created {
		progress.begin("inspect", "Reading "+repo.FullName)
		plan, err = gitSvc.PlanConnect(tools.ConnectRequest{
			ProjectPath:   absPath,
			RemoteURL:     repo.CloneURL,
			Branch:        branch,
			DefaultBranch: repo.DefaultBranch,
			LocalEmpty:    !hadFiles,
		})
		if err != nil {
			progress.fail("inspect", err, map[string]any{"repoURL": repo.HTMLURL})
			return
		}
	}

	// Unrelated histories are the one verdict where connecting is itself the
	// mistake, so origin is never set: leaving it behind would point the project
	// at a repository it has just been told it must not push to, and every
	// later push would fail the same way with no explanation left on screen.
	if plan.Verdict == tools.ConnectUnrelated {
		progress.fail("inspect", fmt.Errorf("%s", plan.Message), map[string]any{
			"repoURL":  repo.HTMLURL,
			"fullName": repo.FullName,
			"verdict":  string(plan.Verdict),
			"hint":     "Clone " + repo.FullName + " as its own project if you meant to work on it.",
		})
		slog.Info("github: refused to connect unrelated histories",
			"repo", repo.FullName, "project", project, "branch", branch)
		return
	}
	progress.finish("inspect", plan.Message)

	progress.begin("remote", "")
	if err := gitSvc.SetRemote(absPath, repo.CloneURL); err != nil {
		progress.fail("remote", err, nil)
		return
	}
	progress.finish("remote", "origin → "+repo.FullName)

	// A split history is not something to push through. Origin stays: the project
	// really does belong to this repository, and being connected is what lets the
	// dialog show the split and offer the rebase that resolves it.
	if plan.Verdict == tools.ConnectDiverged {
		state := gitSvc.RemoteStatus(absPath)
		progress.fail("push", fmt.Errorf("%s", plan.Message), map[string]any{
			"repoURL":  repo.HTMLURL,
			"fullName": repo.FullName,
			"verdict":  string(plan.Verdict),
			"remote":   state,
			"hint":     "Connected anyway. Reopen Publish to replay your commits on top of GitHub's.",
		})
		return
	}

	switch plan.Verdict {
	case tools.ConnectAdopt:
		// An empty folder pointed at a repository with history: take the
		// repository. Pushing an empty tree over it is the one outcome nobody
		// asks for.
		progress.begin("push", "Bringing "+plan.RemoteBranch+" down from "+repo.FullName)
		if err := gitSvc.AdoptRemoteBranch(absPath, plan.RemoteBranch); err != nil {
			progress.fail("push", err, map[string]any{"repoURL": repo.HTMLURL})
			return
		}
		branch = plan.RemoteBranch
		progress.finish("push", "Checked out "+branch+" from GitHub")

	case tools.ConnectFastForward:
		progress.begin("push", "Pulling "+branch+" from "+repo.FullName)
		if _, err := gitSvc.Pull(absPath); err != nil {
			progress.fail("push", err, map[string]any{"repoURL": repo.HTMLURL})
			return
		}
		progress.finish("push", fmt.Sprintf("Pulled %d commit%s", plan.Behind, plural(plan.Behind)))

	default:
		progress.begin("push", "Pushing "+branch+" to "+repo.FullName)
		if _, err := gitSvc.Push(absPath, branch, false, func(line string) {
			progress.detail("push", line)
		}); err != nil {
			state := gitSvc.RemoteStatus(absPath)
			progress.fail("push", err, map[string]any{
				"repoURL": repo.HTMLURL, "created": created, "remote": state,
			})
			return
		}
		progress.finish("push", "Pushed "+branch)
	}

	progress.begin("verify", "")
	state := gitSvc.RemoteStatus(absPath)
	progress.finish("verify", syncSummary(state))

	slog.Info("github: published project",
		"repo", repo.FullName, "project", project, "created", created, "verdict", plan.Verdict)
	progress.done(map[string]any{
		"ok":       true,
		"created":  created,
		"verdict":  string(plan.Verdict),
		"repoURL":  repo.HTMLURL,
		"fullName": repo.FullName,
		"branch":   branch,
		"private":  repo.Private,
		"remote":   state,
	})
}

type githubPushRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
}

// handleGitHubPush pushes an already-connected project.
func (s *Server) handleGitHubPush(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req githubPushRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	project := strings.TrimSpace(req.Project)
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	if !tools.GitHubConfigured() {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "no GitHub token configured — set GITHUB_TOKEN or paste one in Publish",
		})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if gitSvc.RemoteURL(absPath) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "this project is not connected to GitHub yet — publish it first",
		})
		return
	}

	progress, ok := beginGHStream(w, []ghStep{
		{ID: "commit", Label: "Saving local changes"},
		{ID: "push", Label: "Pushing commits to GitHub"},
		{ID: "verify", Label: "Confirming remote state"},
	})
	if !ok {
		return
	}

	progress.begin("commit", "")
	detail, err := commitOutstanding(gitSvc, absPath, "#HS: chore: save before push")
	if err != nil {
		progress.fail("commit", err, nil)
		return
	}
	if !gitSvc.HasHEAD(absPath) {
		progress.fail("commit", fmt.Errorf("nothing to push — the project has no commits yet"), nil)
		return
	}
	progress.finish("commit", detail)

	branch := gitSvc.CurrentBranch(absPath)
	before := gitSvc.RemoteStatus(absPath)
	progress.begin("push", fmt.Sprintf("Pushing %s to GitHub", branch))
	out, err := gitSvc.Push(absPath, branch, false, func(line string) {
		progress.detail("push", line)
	})
	if err != nil {
		progress.fail("push", err, map[string]any{"repoURL": before.HTMLURL, "behind": before.Behind})
		return
	}
	pushed := "Already up to date"
	if before.Ahead > 0 {
		pushed = fmt.Sprintf("Pushed %d commit%s", before.Ahead, plural(before.Ahead))
	}
	progress.finish("push", pushed)

	progress.begin("verify", "")
	state := gitSvc.RemoteStatus(absPath)
	progress.finish("verify", syncSummary(state))

	progress.done(map[string]any{
		"ok":      true,
		"branch":  branch,
		"output":  out,
		"repoURL": state.HTMLURL,
		"remote":  state,
	})
}

// handleGitHubPull fast-forwards a connected project from its remote. Local
// work is committed first so a pull can never eat uncommitted changes.
func (s *Server) handleGitHubPull(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req githubPushRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	project := strings.TrimSpace(req.Project)
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if gitSvc.RemoteURL(absPath) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "this project is not connected to GitHub yet",
		})
		return
	}

	progress, ok := beginGHStream(w, []ghStep{
		{ID: "commit", Label: "Saving local changes"},
		{ID: "pull", Label: "Pulling from GitHub"},
		{ID: "verify", Label: "Confirming remote state"},
	})
	if !ok {
		return
	}

	progress.begin("commit", "")
	detail, err := commitOutstanding(gitSvc, absPath, "#HS: chore: save before pull")
	if err != nil {
		progress.fail("commit", err, nil)
		return
	}
	progress.finish("commit", detail)

	progress.begin("pull", "")
	before := gitSvc.RemoteStatus(absPath)
	// A diverged branch cannot fast-forward, and letting it reach Pull produces a
	// refusal that reads like a bug. Name the situation and the way out instead.
	if before.Diverged {
		progress.fail("pull", fmt.Errorf(
			"%s has commits GitHub does not, and GitHub has commits this project does not — a pull cannot combine them",
			before.Branch), map[string]any{
			"remote":   before,
			"diverged": true,
			"hint":     "Rebase instead: SpinUI will replay your commits on top of GitHub's.",
		})
		return
	}
	out, err := gitSvc.Pull(absPath)
	if err != nil {
		progress.fail("pull", err, nil)
		return
	}
	pulled := "Already up to date"
	if before.Behind > 0 {
		pulled = fmt.Sprintf("Pulled %d commit%s", before.Behind, plural(before.Behind))
	}
	progress.finish("pull", pulled)

	progress.begin("verify", "")
	state := gitSvc.RemoteStatus(absPath)
	progress.finish("verify", syncSummary(state))

	progress.done(map[string]any{
		"ok":     true,
		"output": out,
		"remote": state,
	})
}

// handleGitHubRebase resolves a diverged branch by replaying the project's own
// commits on top of GitHub's.
//
// This is the only operation SpinUI performs that rewrites existing commits, so
// it is deliberately the narrowest one: it refuses anything that is not a plain
// divergence, it commits outstanding work first so nothing unsaved rides along,
// and the git layer restores the branch on any failure. The response carries the
// backup ref so the dialog can tell the user how to undo it.
func (s *Server) handleGitHubRebase(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req githubPushRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	project := strings.TrimSpace(req.Project)
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if gitSvc.RemoteURL(absPath) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "this project is not connected to GitHub yet",
		})
		return
	}

	progress, ok := beginGHStream(w, []ghStep{
		{ID: "commit", Label: "Saving local changes"},
		{ID: "rebase", Label: "Replaying your commits on top of GitHub"},
		{ID: "push", Label: "Pushing the result"},
		{ID: "verify", Label: "Confirming remote state"},
	})
	if !ok {
		return
	}

	progress.begin("commit", "")
	detail, err := commitOutstanding(gitSvc, absPath, "#HS: chore: save before rebase")
	if err != nil {
		progress.fail("commit", err, nil)
		return
	}
	progress.finish("commit", detail)

	progress.begin("rebase", "")
	result, err := gitSvc.Rebase(absPath)
	if err != nil {
		progress.fail("rebase", err, map[string]any{
			"remote": gitSvc.RemoteStatus(absPath),
			"hint":   "Nothing was changed — the project is exactly as it was before.",
		})
		slog.Info("github: rebase refused or reverted", "project", project, "error", err)
		return
	}
	progress.finish("rebase", fmt.Sprintf("Replayed %d commit%s on top of %d from GitHub",
		result.Replayed, plural(result.Replayed), result.Onto))

	// The rebase rewrote local commits, so the branch is now ahead of a remote
	// it no longer shares a tip with. Pushing is what makes the resolution real;
	// stopping here would leave the dialog reporting an unpushed branch that a
	// plain push can still handle, which is true but is not what was asked for.
	branch := gitSvc.CurrentBranch(absPath)
	progress.begin("push", fmt.Sprintf("Pushing %s to GitHub", branch))
	out, err := gitSvc.Push(absPath, branch, false, func(line string) {
		progress.detail("push", line)
	})
	if err != nil {
		state := gitSvc.RemoteStatus(absPath)
		progress.fail("push", err, map[string]any{
			"remote":    state,
			"backupRef": result.BackupRef,
			"hint":      "The rebase itself worked — your commits are on top of GitHub's. Only the push failed, so it is safe to try again.",
		})
		return
	}
	progress.finish("push", fmt.Sprintf("Pushed %d commit%s", result.Replayed, plural(result.Replayed)))

	progress.begin("verify", "")
	state := gitSvc.RemoteStatus(absPath)
	progress.finish("verify", syncSummary(state))

	slog.Info("github: rebased diverged branch",
		"project", project, "branch", result.Branch,
		"replayed", result.Replayed, "onto", result.Onto, "backup", result.BackupRef)

	progress.done(map[string]any{
		"ok":        true,
		"branch":    result.Branch,
		"replayed":  result.Replayed,
		"onto":      result.Onto,
		"backupRef": result.BackupRef,
		"output":    out,
		"repoURL":   state.HTMLURL,
		"remote":    state,
	})
}

// handleGitHubRepos lists repositories the token can reach, for the clone picker.
func (s *Server) handleGitHubRepos(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	if !tools.GitHubConfigured() {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "repos": []any{}})
		return
	}

	repos, err := tools.ListGitHubRepos(100)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": true,
		"source":     tools.GitHubTokenSource(),
		"repos":      repos,
	})
}

type githubCloneRequest struct {
	SessionID string `json:"sessionId"`
	URL       string `json:"url"`
	Name      string `json:"name"`
	Branch    string `json:"branch"`
}

// handleGitHubClone clones a repository into the session workspace as a new
// project. Public repositories work with no token at all; a token is only
// needed for private ones.
func (s *Server) handleGitHubClone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req githubCloneRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	ref, err := tools.ParseRepoRef(req.URL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// The repository name is the natural project name; -2, -3 … when a project
	// of that name is already in the workspace.
	name := tools.SanitizeProjectName(firstNonEmpty(req.Name, ref.Name))
	if name == "" {
		name = "repo"
	}
	name = ws.UniqueProjectName(name)

	target, err := ws.Resolve(name)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	reg, err := s.getRegistry(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if err := reg.Git().Clone(r.Context(), ref, target, req.Branch); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	slog.Info("github: cloned repository", "repo", ref.FullName(), "project", name)

	count, _ := projectStats(target)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"name":     name,
		"fullName": ref.FullName(),
		"repoURL":  ref.HTMLURL,
		"project":  projectInfo{Name: name, FileCount: count},
	})
}
