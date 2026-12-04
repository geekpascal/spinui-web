package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/llm"
)

// newPanelServer is a server whose session "sess" has a project "site" in
// git on main, with index.html and style.css committed. No model is ever
// called: Suggest message falls back to its guess.
func newPanelServer(t *testing.T) (*Server, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	s := New("0")
	s.commitMessageClient = func() (*llm.Client, error) { return nil, errors.New("no model in tests") }
	reg, err := s.getRegistry("sess")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := reg.ProjectAbsPath("site")
	if err != nil {
		t.Fatal(err)
	}
	writeProjectFile(t, dir, "index.html", "<h1>Hi</h1>\n")
	writeProjectFile(t, dir, "style.css", "h1 { color: red; }\n")
	for _, args := range [][]string{
		{"init", "-q", "--initial-branch=main"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"add", "-A"},
		{"commit", "-q", "-m", "first"},
	} {
		runGitIn(t, dir, args...)
	}
	return s, dir
}

// panelCall sends a request to the panel's endpoints through the server's
// own routes and decodes the answer.
func panelCall(t *testing.T, s *Server, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if raw, ok := body.(string); ok {
		reader = bytes.NewReader([]byte(raw))
	} else {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	mux := http.NewServeMux()
	s.initSourceControlRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, target, reader))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// files lists a changes answer's group as "S path" strings.
func files(answer map[string]any, group string) []string {
	changes, _ := answer["changes"].(map[string]any)
	list, _ := changes[group].([]any)
	out := []string{}
	for _, item := range list {
		f := item.(map[string]any)
		out = append(out, f["status"].(string)+" "+f["path"].(string))
	}
	return out
}

func TestSourceControlAPIRefusesBadRequests(t *testing.T) {
	s, dir := newPanelServer(t)
	writeProjectFile(t, dir, "index.html", "<h1>Changed</h1>\n")

	for _, c := range []struct {
		method, target string
		body           any
		want           int
	}{
		{http.MethodPost, "/api/git/changes?session=sess&project=site", nil, http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/git/stage", nil, http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/git/branch", nil, http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/git/changes?session=sess", nil, http.StatusBadRequest},
		{http.MethodPost, "/api/git/stage", "{not json", http.StatusBadRequest},
		{http.MethodPost, "/api/git/stage", map[string]any{"sessionId": "sess", "project": "site", "paths": []string{"../../etc/passwd"}}, http.StatusBadRequest},
		{http.MethodPost, "/api/git/stage", map[string]any{"sessionId": "sess", "project": "../sess/site"}, http.StatusBadRequest},
		{http.MethodPost, "/api/git/stage", map[string]any{"sessionId": "sess", "project": "site", "paths": make([]string, maxPanelPaths+1)}, http.StatusBadRequest},
		{http.MethodPost, "/api/git/discard", map[string]any{"sessionId": "sess", "project": "site"}, http.StatusBadRequest},
		{http.MethodPost, "/api/git/commit", map[string]any{"sessionId": "sess", "project": "site", "message": "Nothing staged"}, http.StatusBadRequest},
		{http.MethodPost, "/api/git/commit-message", map[string]any{"sessionId": "sess", "project": "site"}, http.StatusBadRequest},
		{http.MethodPost, "/api/git/branch", map[string]any{"sessionId": "sess", "project": "site", "action": "delete", "name": "main"}, http.StatusBadRequest},
		{http.MethodPost, "/api/git/branch", map[string]any{"sessionId": "sess", "project": "site", "action": "create", "name": "bad name"}, http.StatusBadRequest},
	} {
		if code, out := panelCall(t, s, c.method, c.target, c.body); code != c.want {
			t.Errorf("%s %s %v: %d %v, want %d", c.method, c.target, c.body, code, out, c.want)
		}
	}

	// Another session has no project "site": it sees nothing of this one's,
	// and can't stage in it.
	code, out := panelCall(t, s, http.MethodGet, "/api/git/changes?session=other&project=site", nil)
	if changes, _ := out["changes"].(map[string]any); code == http.StatusOK && (changes["repo"] == true || len(files(out, "changes")) > 0) {
		t.Errorf("another session sees the project: %v", out)
	}
	panelCall(t, s, http.MethodPost, "/api/git/stage", map[string]any{"sessionId": "other", "project": "site"})
	if staged := runGitIn(t, dir, "diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("another session's stage staged %q here", staged)
	}
}

func TestSourceControlAPIStagesAndCommits(t *testing.T) {
	s, dir := newPanelServer(t)
	writeProjectFile(t, dir, "index.html", "<h1>Hello</h1>\n")
	writeProjectFile(t, dir, "about.html", "<p>About</p>\n")
	writeProjectFile(t, dir, ".env", "KEY=secret\n")

	code, out := panelCall(t, s, http.MethodGet, "/api/git/changes?session=sess&project=site", nil)
	if code != http.StatusOK || out["count"] != float64(3) || strings.Join(files(out, "changes"), ", ") != "U .env, U about.html, M index.html" {
		t.Fatalf("changes: %d %v", code, out)
	}
	if changes := out["changes"].(map[string]any); changes["branch"] != "main" || changes["repo"] != true {
		t.Errorf("branch %v, repo %v", changes["branch"], changes["repo"])
	}

	// Stage all leaves .env out; then one file comes back out.
	_, out = panelCall(t, s, http.MethodPost, "/api/git/stage", map[string]any{"sessionId": "sess", "project": "site"})
	if got := strings.Join(files(out, "staged"), ", "); got != "A about.html, M index.html" {
		t.Errorf("staging everything staged %q", got)
	}
	_, out = panelCall(t, s, http.MethodPost, "/api/git/unstage", map[string]any{"sessionId": "sess", "project": "site", "paths": []string{"about.html"}})
	if got := strings.Join(files(out, "staged"), ", "); got != "M index.html" {
		t.Errorf("after unstaging about.html, staged %q", got)
	}

	code, out = panelCall(t, s, http.MethodPost, "/api/git/commit-message", map[string]any{"sessionId": "sess", "project": "site"})
	msg, _ := out["message"].(string)
	if code != http.StatusOK || msg == "" || strings.HasPrefix(msg, "#HS") {
		t.Errorf("the suggested message is %d %q; want one, without SpinUI's #HS: mark", code, msg)
	}

	code, out = panelCall(t, s, http.MethodPost, "/api/git/commit", map[string]any{"sessionId": "sess", "project": "site", "message": "Say hello"})
	if code != http.StatusOK || out["hash"] != runGitIn(t, dir, "rev-parse", "--short", "HEAD") {
		t.Fatalf("commit: %d %v", code, out)
	}
	if got := runGitIn(t, dir, "log", "-1", "--format=%s"); got != "Say hello" {
		t.Errorf("the commit is %q", got)
	}
	if got := strings.Join(files(out, "changes"), ", "); got != "U .env, U about.html" {
		t.Errorf("left to commit %q", got)
	}

	// Discard is saved first.
	code, out = panelCall(t, s, http.MethodPost, "/api/git/discard", map[string]any{"sessionId": "sess", "project": "site", "paths": []string{"about.html"}})
	if code != http.StatusOK || out["saved"] == "" {
		t.Fatalf("discard: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "about.html")); !os.IsNotExist(err) {
		t.Error("about.html is still there")
	}
	if got := runGitIn(t, dir, "show", out["saved"].(string)+":about.html"); got != "<p>About</p>" {
		t.Errorf("the saved about.html is %q", got)
	}
}

func TestSourceControlAPIBranches(t *testing.T) {
	s, dir := newPanelServer(t)
	code, out := panelCall(t, s, http.MethodPost, "/api/git/branch", map[string]any{"sessionId": "sess", "project": "site", "action": "create", "name": "feature/menu"})
	if code != http.StatusOK || out["changes"].(map[string]any)["branch"] != "feature/menu" {
		t.Fatalf("create: %d %v", code, out)
	}
	code, out = panelCall(t, s, http.MethodGet, "/api/git/branches?session=sess&project=site", nil)
	var names []string
	for _, b := range out["branches"].([]any) {
		names = append(names, b.(map[string]any)["name"].(string))
	}
	if code != http.StatusOK || out["current"] != "feature/menu" || strings.Join(names, ",") != "feature/menu,main" {
		t.Errorf("branches: %d %v", code, out)
	}

	writeProjectFile(t, dir, "style.css", "h1 { color: blue; }\n")
	code, out = panelCall(t, s, http.MethodPost, "/api/git/branch", map[string]any{"sessionId": "sess", "project": "site", "action": "switch", "name": "main"})
	if code != http.StatusConflict || !strings.Contains(out["error"].(string), "commit or discard your changes to 1 file") {
		t.Errorf("switching with style.css changed: %d %v", code, out)
	}
	runGitIn(t, dir, "checkout", "-q", "--", "style.css")
	code, out = panelCall(t, s, http.MethodPost, "/api/git/branch", map[string]any{"sessionId": "sess", "project": "site", "action": "switch", "name": "main"})
	if code != http.StatusOK || out["changes"].(map[string]any)["branch"] != "main" {
		t.Errorf("switch: %d %v", code, out)
	}
}

// While the agent works in the session, nothing changes files under it.
func TestSourceControlAPIWaitsForTheAgent(t *testing.T) {
	s, dir := newPanelServer(t)
	writeProjectFile(t, dir, "index.html", "<h1>Agent at work</h1>\n")
	s.getSession("sess").running.Store(true)
	for _, c := range []struct {
		target string
		body   map[string]any
	}{
		{"/api/git/discard", map[string]any{"paths": []string{"index.html"}}},
		{"/api/git/commit", map[string]any{"message": "Mid-turn"}},
		{"/api/git/branch", map[string]any{"action": "create", "name": "mid-turn"}},
	} {
		c.body["sessionId"], c.body["project"] = "sess", "site"
		if code, out := panelCall(t, s, http.MethodPost, c.target, c.body); code != http.StatusConflict {
			t.Errorf("%s while the agent works: %d %v", c.target, code, out)
		}
	}
	if code, _ := panelCall(t, s, http.MethodPost, "/api/git/stage", map[string]any{"sessionId": "sess", "project": "site"}); code != http.StatusOK {
		t.Errorf("staging while the agent works: %d; staging changes no file", code)
	}
	s.getSession("sess").running.Store(false)
}

// A folder git doesn't track can be started as a repository.
func TestSourceControlAPIStartsARepository(t *testing.T) {
	s, _ := newPanelServer(t)
	reg, _ := s.getRegistry("sess")
	dir, _ := reg.ProjectAbsPath("notes")
	writeProjectFile(t, dir, "todo.md", "- [ ] write\n")
	if _, out := panelCall(t, s, http.MethodGet, "/api/git/changes?session=sess&project=notes", nil); out["changes"].(map[string]any)["repo"] != false {
		t.Fatalf("a folder outside git: %v", out)
	}
	code, out := panelCall(t, s, http.MethodPost, "/api/git/init", map[string]any{"sessionId": "sess", "project": "notes"})
	if code != http.StatusOK || out["changes"].(map[string]any)["repo"] != true {
		t.Errorf("init: %d %v", code, out)
	}
}
