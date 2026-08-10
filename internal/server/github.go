package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"spinui/internal/tools"
)

// initGitHubRoutes registers the publish-to-GitHub endpoints.
func (s *Server) initGitHubRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/github/status", s.handleGitHubStatus)
	mux.HandleFunc("/api/github/token", s.handleGitHubToken)
	mux.HandleFunc("/api/github/publish", s.handleGitHubPublish)
	mux.HandleFunc("/api/github/push", s.handleGitHubPush)
	mux.HandleFunc("/api/github/pull", s.handleGitHubPull)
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

	repoName := tools.SanitizeProjectName(firstNonEmpty(req.Name, project))
	if repoName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "repository name is required"})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	user, err := tools.GitHubWhoAmI()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	// Reuse a repo of the same name rather than failing on the create call, so
	// re-publishing after a partial run works.
	repo, err := tools.FindGitHubRepo(user.Login, repoName)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	created := false
	if repo == nil {
		repo, err = tools.CreateGitHubRepo(repoName, req.Description, req.Private)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		created = true
	}

	if err := gitSvc.EnsureInit(absPath); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// Commit anything outstanding so the push is not silently empty.
	if _, hasChanges, err := gitSvc.PrepareCommit(absPath); err == nil && hasChanges {
		_, _ = gitSvc.CommitStaged(absPath, "#HS: chore: publish to GitHub")
	}

	if err := gitSvc.SetRemote(absPath, repo.CloneURL); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	branch := gitSvc.CurrentBranch(absPath)
	if _, err := gitSvc.Push(absPath, branch, false); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":   err.Error(),
			"repoURL": repo.HTMLURL,
			"created": created,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"created":  created,
		"repoURL":  repo.HTMLURL,
		"fullName": repo.FullName,
		"branch":   branch,
		"private":  repo.Private,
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

	sessionID := firstNonEmpty(req.SessionID, "default")
	absPath, gitSvc, err := s.projectGit(sessionID, project)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if _, hasChanges, err := gitSvc.PrepareCommit(absPath); err == nil && hasChanges {
		_, _ = gitSvc.CommitStaged(absPath, "#HS: chore: save before push")
	}

	branch := gitSvc.CurrentBranch(absPath)
	out, err := gitSvc.Push(absPath, branch, false)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	state := gitSvc.RemoteStatus(absPath)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"branch":  branch,
		"output":  out,
		"repoURL": state.HTMLURL,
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

	if _, hasChanges, err := gitSvc.PrepareCommit(absPath); err == nil && hasChanges {
		_, _ = gitSvc.CommitStaged(absPath, "#HS: chore: save before pull")
	}

	out, err := gitSvc.Pull(absPath)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"output": out,
		"remote": gitSvc.RemoteStatus(absPath),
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
