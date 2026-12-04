// Package githubtest is a stand-in for GitHub's REST API, for tests: one
// repository with its pull requests, checks, reviews and comments, kept in
// memory. Point SpinUI at it with GITHUB_API_URL=<Server.URL> and
// GITHUB_TOKEN=<Server.Token>. Only tests import it.
package githubtest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pull is a pull request.
type Pull struct {
	Number   int
	Title    string
	Body     string
	Head     string
	HeadSHA  string
	HeadRepo string // owner/name; the repository's own when ""
	Base     string
	Draft    bool
	State    string // open or closed
	Merged   bool
	Author   string
	Created  time.Time
}

// CheckRun is a check on a commit.
type CheckRun struct {
	ID         int64
	Name       string
	Status     string // queued, in_progress or completed
	Conclusion string // success, failure, …, when completed
}

// Status is a commit status from an older CI service.
type Status struct {
	Context, State, Description string
}

// Review is a reviewer's verdict.
type Review struct {
	Author, State, Body string // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED
}

// LineComment is a review comment on a line; Line 0 is an outdated one,
// whose OriginalLine is where it was.
type LineComment struct {
	ID                 int64
	Author, Body, Path string
	Line, OriginalLine int
	Hunk               string
}

// Comment is a comment on the pull request as a whole.
type Comment struct {
	ID           int64
	Author, Body string
}

// Merge is a merge the API was asked for and did.
type Merge struct {
	Number      int
	Method, SHA string
}

// Server is the stand-in.
type Server struct {
	URL   string
	Token string
	Owner string
	Name  string

	DefaultBranch                        string
	AllowSquash, AllowMerge, AllowRebase bool
	Login                                string
	// BranchSHA gives a pushed branch's commit: a pull request's head, when
	// opened through the API and after each push. Nil leaves HeadSHA as set.
	BranchSHA func(branch string) string

	mu           sync.Mutex
	Pulls        []*Pull
	Checks       map[string][]CheckRun
	Statuses     map[string][]Status
	Reviews      map[int][]Review
	LineComments map[int][]LineComment
	Conversation map[int][]Comment
	Merges       []Merge
	Deleted      []string
	Requests     []string
	// FailMerge, when set, is the status and message a merge answers.
	FailMerge *struct {
		Status  int
		Message string
	}

	srv *httptest.Server
}

// New starts a stand-in for owner/name, default branch main, every merge
// method allowed.
func New(owner, name string) *Server {
	s := &Server{
		Token: "test-token", Owner: owner, Name: name, DefaultBranch: "main",
		AllowSquash: true, AllowMerge: true, AllowRebase: true, Login: "octo",
		Checks: map[string][]CheckRun{}, Statuses: map[string][]Status{},
		Reviews: map[int][]Review{}, LineComments: map[int][]LineComment{}, Conversation: map[int][]Comment{},
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL
	return s
}

// Close stops it.
func (s *Server) Close() { s.srv.Close() }

// Lock and Unlock guard the fields a test changes while the IDE reads them.
func (s *Server) Lock()   { s.mu.Lock() }
func (s *Server) Unlock() { s.mu.Unlock() }

// AddPull adds a pull request and returns it.
func (s *Server) AddPull(p Pull) *Pull {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addPullLocked(p)
}

func (s *Server) addPullLocked(p Pull) *Pull {
	if p.Number == 0 {
		p.Number = len(s.Pulls) + 1
	}
	if p.State == "" {
		p.State = "open"
	}
	if p.Author == "" {
		p.Author = s.Login
	}
	if p.Created.IsZero() {
		p.Created = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC).Add(time.Duration(p.Number) * time.Hour)
	}
	pp := p
	s.Pulls = append(s.Pulls, &pp)
	return &pp
}

// Pull is the pull request with that number, or nil.
func (s *Server) Pull(number int) *Pull {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pullLocked(number)
}

func (s *Server) pullLocked(number int) *Pull {
	for _, p := range s.Pulls {
		if p.Number == number {
			return p
		}
	}
	return nil
}

// MergesDone are the merges done so far.
func (s *Server) MergesDone() []Merge {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Merge(nil), s.Merges...)
}

// Seen reports whether a request starting with prefix ("PUT /repos/…") came.
func (s *Server) Seen(prefix string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.Requests {
		if strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.RequestURI())
	if r.Header.Get("Authorization") != "Bearer "+s.Token {
		reply(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
		return
	}
	// A push to an open pull request's branch moves its head, as on GitHub.
	if s.BranchSHA != nil {
		for _, p := range s.Pulls {
			if p.State != "closed" && !p.Merged && (p.HeadRepo == "" || p.HeadRepo == s.Owner+"/"+s.Name) {
				if sha := s.BranchSHA(p.Head); sha != "" {
					p.HeadSHA = sha
				}
			}
		}
	}
	if r.URL.Path == "/user" {
		reply(w, http.StatusOK, map[string]string{"login": s.Login, "name": "Octo Cat", "avatar_url": ""})
		return
	}
	repo := "/repos/" + s.Owner + "/" + s.Name
	path := r.URL.Path
	if path != repo && !strings.HasPrefix(path, repo+"/") {
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		return
	}
	rest := strings.TrimPrefix(path, repo)
	parts := strings.Split(strings.Trim(rest, "/"), "/")

	switch {
	case rest == "" && r.Method == http.MethodGet:
		reply(w, http.StatusOK, map[string]any{
			"full_name": s.Owner + "/" + s.Name, "default_branch": s.DefaultBranch,
			"allow_squash_merge": s.AllowSquash, "allow_merge_commit": s.AllowMerge, "allow_rebase_merge": s.AllowRebase,
			"delete_branch_on_merge": false, "permissions": map[string]bool{"push": true},
		})
	case rest == "/pulls" && r.Method == http.MethodGet:
		s.listPulls(w, r)
	case rest == "/pulls" && r.Method == http.MethodPost:
		s.createPull(w, r)
	case len(parts) >= 2 && parts[0] == "pulls":
		n, _ := strconv.Atoi(parts[1])
		p := s.pullLocked(n)
		if p == nil {
			reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		switch {
		case len(parts) == 2:
			reply(w, http.StatusOK, s.pullJSON(p, true))
		case parts[2] == "merge" && r.Method == http.MethodPut:
			s.merge(w, r, p)
		case parts[2] == "reviews":
			var out []any
			for _, rv := range s.Reviews[n] {
				out = append(out, map[string]any{"user": user(rv.Author), "state": rv.State, "body": rv.Body,
					"submitted_at": "2026-12-02T10:00:00Z", "html_url": fmt.Sprintf("https://github.com/%s/%s/pull/%d#review", s.Owner, s.Name, n)})
			}
			reply(w, http.StatusOK, orEmpty(out))
		case parts[2] == "comments":
			var out []any
			for i, c := range s.LineComments[n] {
				m := map[string]any{"id": c.ID, "user": user(c.Author), "body": c.Body, "path": c.Path, "diff_hunk": c.Hunk,
					"html_url":   fmt.Sprintf("https://github.com/%s/%s/pull/%d#discussion_r%d", s.Owner, s.Name, n, c.ID),
					"created_at": fmt.Sprintf("2026-12-02T11:%02d:00Z", i), "line": nil, "original_line": c.OriginalLine}
				if c.Line > 0 {
					m["line"] = c.Line
				}
				out = append(out, m)
			}
			reply(w, http.StatusOK, orEmpty(out))
		default:
			reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
		}
	case len(parts) == 3 && parts[0] == "issues" && parts[2] == "comments":
		n, _ := strconv.Atoi(parts[1])
		var out []any
		for i, c := range s.Conversation[n] {
			out = append(out, map[string]any{"id": c.ID, "user": user(c.Author), "body": c.Body,
				"html_url":   fmt.Sprintf("https://github.com/%s/%s/pull/%d#issuecomment-%d", s.Owner, s.Name, n, c.ID),
				"created_at": fmt.Sprintf("2026-12-02T09:%02d:00Z", i)})
		}
		reply(w, http.StatusOK, orEmpty(out))
	case len(parts) == 3 && parts[0] == "commits" && parts[2] == "check-runs":
		var out []any
		for _, c := range s.Checks[parts[1]] {
			out = append(out, map[string]any{"id": c.ID, "name": c.Name, "status": c.Status, "conclusion": nilIfEmpty(c.Conclusion),
				"html_url": fmt.Sprintf("https://github.com/%s/%s/runs/%d", s.Owner, s.Name, c.ID)})
		}
		reply(w, http.StatusOK, map[string]any{"total_count": len(out), "check_runs": orEmpty(out)})
	case len(parts) == 3 && parts[0] == "commits" && parts[2] == "status":
		var out []any
		for _, st := range s.Statuses[parts[1]] {
			out = append(out, map[string]any{"context": st.Context, "state": st.State, "description": st.Description,
				"target_url": "https://ci.example.invalid/" + st.Context})
		}
		reply(w, http.StatusOK, map[string]any{"state": "pending", "statuses": orEmpty(out)})
	case len(parts) >= 4 && parts[0] == "git" && parts[1] == "refs" && parts[2] == "heads" && r.Method == http.MethodDelete:
		s.Deleted = append(s.Deleted, strings.Join(parts[3:], "/"))
		w.WriteHeader(http.StatusNoContent)
	default:
		reply(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
	}
}

func (s *Server) listPulls(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	state := q.Get("state")
	head := q.Get("head") // owner:branch
	var out []any
	for i := len(s.Pulls) - 1; i >= 0; i-- { // newest first
		p := s.Pulls[i]
		if state == "open" && (p.State != "open" || p.Merged) {
			continue
		}
		if head != "" {
			owner, branch, _ := strings.Cut(head, ":")
			if p.Head != branch || (p.HeadRepo != "" && !strings.HasPrefix(p.HeadRepo, owner+"/")) {
				continue
			}
		}
		out = append(out, s.pullJSON(p, false))
	}
	reply(w, http.StatusOK, orEmpty(out))
}

func (s *Server) createPull(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title, Body, Head, Base string
		Draft                   bool
	}
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &req)
	if req.Title == "" || req.Head == "" || req.Base == "" {
		reply(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed", "errors": []map[string]string{{"message": "title, head and base are required"}}})
		return
	}
	for _, p := range s.Pulls {
		if p.Head == req.Head && p.State == "open" && !p.Merged {
			reply(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed",
				"errors": []map[string]string{{"message": "A pull request already exists for " + s.Owner + ":" + req.Head + "."}}})
			return
		}
	}
	sha := ""
	if s.BranchSHA != nil {
		sha = s.BranchSHA(req.Head)
		if sha == "" {
			reply(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed",
				"errors": []map[string]string{{"message": "head " + req.Head + " isn't on GitHub"}}})
			return
		}
	}
	p := s.addPullLocked(Pull{Title: req.Title, Body: req.Body, Head: req.Head, HeadSHA: sha, Base: req.Base, Draft: req.Draft})
	reply(w, http.StatusCreated, s.pullJSON(p, true))
}

func (s *Server) merge(w http.ResponseWriter, r *http.Request, p *Pull) {
	var req struct {
		MergeMethod string `json:"merge_method"`
		SHA         string `json:"sha"`
	}
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &req)
	switch {
	case s.FailMerge != nil:
		reply(w, s.FailMerge.Status, map[string]string{"message": s.FailMerge.Message})
	case p.Merged || p.State != "open":
		reply(w, http.StatusMethodNotAllowed, map[string]string{"message": "Pull Request is not mergeable"})
	case req.SHA != "" && req.SHA != p.HeadSHA:
		reply(w, http.StatusConflict, map[string]string{"message": "Head branch was modified. Review and try merging again."})
	default:
		p.Merged, p.State = true, "closed"
		s.Merges = append(s.Merges, Merge{Number: p.Number, Method: req.MergeMethod, SHA: req.SHA})
		reply(w, http.StatusOK, map[string]any{"sha": "m3rg3d" + strconv.Itoa(p.Number), "merged": true, "message": "Pull Request successfully merged"})
	}
}

func (s *Server) pullJSON(p *Pull, full bool) map[string]any {
	headRepo := p.HeadRepo
	if headRepo == "" {
		headRepo = s.Owner + "/" + s.Name
	}
	m := map[string]any{
		"number": p.Number, "title": p.Title, "body": p.Body, "state": p.State, "draft": p.Draft,
		"html_url":   fmt.Sprintf("https://github.com/%s/%s/pull/%d", s.Owner, s.Name, p.Number),
		"user":       user(p.Author),
		"head":       map[string]any{"ref": p.Head, "sha": p.HeadSHA, "repo": map[string]string{"full_name": headRepo}},
		"base":       map[string]any{"ref": p.Base},
		"created_at": p.Created.Format(time.RFC3339), "updated_at": p.Created.Add(time.Hour).Format(time.RFC3339),
		"merged_at": nil,
	}
	if p.Merged {
		m["merged_at"] = "2026-12-03T12:00:00Z"
	}
	if full {
		m["merged"] = p.Merged
		m["mergeable"] = !p.Merged
		m["mergeable_state"] = "clean"
		m["commits"], m["additions"], m["deletions"], m["changed_files"] = 1, 3, 1, 1
		m["comments"] = len(s.Conversation[p.Number])
		m["review_comments"] = len(s.LineComments[p.Number])
	}
	return m
}

func user(login string) map[string]string {
	return map[string]string{"login": login, "avatar_url": ""}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func orEmpty(v []any) []any {
	if v == nil {
		return []any{}
	}
	return v
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
