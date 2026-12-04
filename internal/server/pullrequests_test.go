package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/githubtest"
	"spinui/internal/tools"
)

// prServer is newPanelServer's "site" project with origin
// https://github.com/acme/shop, which git reaches as a local bare
// repository, and a stand-in GitHub for the API.
func prServer(t *testing.T) (*Server, string, *githubtest.Server) {
	t.Helper()
	s, dir := newPanelServer(t)
	gh := githubtest.New("acme", "shop")
	t.Cleanup(gh.Close)
	t.Setenv("GITHUB_API_URL", gh.URL)
	t.Setenv("GITHUB_TOKEN", gh.Token)
	tools.SetGitHubToken("")
	bare := filepath.Join(t.TempDir(), "shop.git")
	runGitIn(t, filepath.Dir(bare), "init", "-q", "--bare", "--initial-branch=main", bare)
	// SpinUI fetches and pushes through the URL with the token in it; git
	// sends that to the bare repository. (Redirecting the plain URL too would
	// hide it: git remote get-url applies insteadOf.)
	runGitIn(t, dir, "config", "url."+bare+".insteadOf", "https://x-access-token:"+gh.Token+"@github.com/acme/shop.git")
	runGitIn(t, dir, "remote", "add", "origin", "https://github.com/acme/shop.git")
	runGitIn(t, dir, "push", "-q", bare, "main")
	runGitIn(t, dir, "fetch", "-q", bare, "+refs/heads/main:refs/remotes/origin/main")
	runGitIn(t, dir, "branch", "-q", "--set-upstream-to=origin/main", "main")
	gh.BranchSHA = func(branch string) string {
		out, err := exec.Command("git", "-C", bare, "rev-parse", "--verify", "-q", "refs/heads/"+branch).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	return s, dir, gh
}

// prCall sends a request to the pull request endpoints through the
// server's own routes and decodes the answer.
func prCall(t *testing.T, s *Server, method, target string, body any) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(body)
	mux := http.NewServeMux()
	s.initPullRequestRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, target, bytes.NewReader(raw)))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func gitOutIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestPullRequestEndpointsRefuseWhatTheyShould(t *testing.T) {
	s, dir := newPanelServer(t)
	gh := githubtest.New("acme", "shop")
	t.Cleanup(gh.Close)
	t.Setenv("GITHUB_API_URL", gh.URL)
	t.Setenv("GITHUB_TOKEN", gh.Token)
	tools.SetGitHubToken("")

	// Not on GitHub: said, not an error.
	code, out := prCall(t, s, "GET", "/api/github/prs?session=sess&project=site", nil)
	if code != 200 || !strings.Contains(out["notOnGitHub"].(string), "isn't on GitHub") {
		t.Fatalf("no origin: %d %v", code, out)
	}
	runGitIn(t, dir, "remote", "add", "origin", "https://github.com/acme/shop.git")

	// A project outside the session's folder, or none.
	for _, target := range []string{
		"/api/github/prs?session=sess&project=../sess/site",
		"/api/github/prs?session=sess",
	} {
		if code, out := prCall(t, s, "GET", target, nil); code != 400 {
			t.Errorf("%s: %d %v, want 400", target, code, out)
		}
	}
	// Another session's "site" is its own, empty folder: it never reaches
	// this one's repository, or GitHub.
	for _, call := range []struct {
		method, target string
		body           any
	}{
		{"GET", "/api/github/prs?session=other&project=site", nil},
		{"POST", "/api/github/pr/merge", map[string]any{"sessionId": "other", "project": "site", "number": 1, "method": "squash", "sha": "x"}},
	} {
		if code, out := prCall(t, s, call.method, call.target, call.body); code == 200 && out["notOnGitHub"] == nil {
			t.Errorf("%s %s from another session: %d %v", call.method, call.target, code, out)
		}
	}
	if len(gh.Requests) != 0 {
		t.Fatalf("GitHub was asked for another session's project: %q", gh.Requests)
	}

	// The wrong method, and a pull request with no number.
	if code, _ := prCall(t, s, "POST", "/api/github/prs", nil); code != 405 {
		t.Errorf("POST /prs: %d", code)
	}
	if code, _ := prCall(t, s, "GET", "/api/github/pr/merge", nil); code != 405 {
		t.Errorf("GET /pr/merge: %d", code)
	}
	if code, _ := prCall(t, s, "GET", "/api/github/pr?session=sess&project=site", nil); code != 400 {
		t.Errorf("no number: %d", code)
	}

	// No token: said, and GitHub isn't asked.
	t.Setenv("GITHUB_TOKEN", "")
	code, out = prCall(t, s, "GET", "/api/github/prs?session=sess&project=site", nil)
	if code != 200 || out["configured"] != false || out["repo"] != "acme/shop" {
		t.Fatalf("no token: %d %v", code, out)
	}
	if len(gh.Requests) != 0 {
		t.Fatalf("GitHub was asked without a token: %q", gh.Requests)
	}
}

func TestPullRequestFromBranchToMerge(t *testing.T) {
	s, dir, gh := prServer(t)
	runGitIn(t, dir, "checkout", "-q", "-b", "feature/teal")
	writeProjectFile(t, dir, "style.css", "h1 { color: teal; }\n")
	runGitIn(t, dir, "commit", "-q", "-am", "feat(css): make the heading teal")

	// The card before: no pull request, main the base, one commit to push.
	code, out := prCall(t, s, "GET", "/api/github/pr/branch?session=sess&project=site", nil)
	if code != 200 || out["pull"] != nil || out["defaultBranch"] != "main" || out["branch"] != "feature/teal" {
		t.Fatalf("card before: %d %v", code, out)
	}
	if out["toPush"].(float64) != 1 || out["remote"].(map[string]any)["hasUpstream"] != false {
		t.Fatalf("to push before: %v", out)
	}

	// Suggest, from the one commit, without a model.
	code, out = prCall(t, s, "POST", "/api/github/pr/suggest", map[string]any{"sessionId": "sess", "project": "site", "base": "main"})
	if code != 200 || out["title"] != "Make the heading teal" {
		t.Fatalf("suggest: %d %v", code, out)
	}
	code, out = prCall(t, s, "POST", "/api/github/pr/suggest", map[string]any{"sessionId": "sess", "project": "site", "base": "main", "quick": true})
	if code != 200 || out["title"] != "Make the heading teal" || out["commits"].(float64) != 1 {
		t.Fatalf("quick suggest: %d %v", code, out)
	}

	// Create: pushes the branch, then opens it.
	if code, out := prCall(t, s, "POST", "/api/github/pr/create", map[string]any{"sessionId": "sess", "project": "site", "base": "main", "title": " "}); code != 400 {
		t.Fatalf("a blank title: %d %v", code, out)
	}
	code, out = prCall(t, s, "POST", "/api/github/pr/create", map[string]any{
		"sessionId": "sess", "project": "site", "base": "main", "title": "Make the heading teal", "body": "Teal reads better.",
	})
	if code != 200 || out["pushed"] != true {
		t.Fatalf("create: %d %v", code, out)
	}
	number := int(out["pull"].(map[string]any)["number"].(float64))
	head := gitOutIn(t, dir, "rev-parse", "HEAD")
	if made := gh.Pull(number); made == nil || made.Head != "feature/teal" || made.Base != "main" || made.HeadSHA != head || made.Body != "Teal reads better." {
		t.Fatalf("GitHub got %+v", made)
	}

	// The card after, the list and the page.
	gh.Lock()
	gh.Checks[head] = []githubtest.CheckRun{{ID: 1, Name: "Linux", Status: "completed", Conclusion: "failure"}}
	gh.Reviews[number] = []githubtest.Review{{Author: "bo", State: "APPROVED"}}
	gh.Unlock()
	code, out = prCall(t, s, "GET", "/api/github/pr/branch?session=sess&project=site", nil)
	if code != 200 || out["pull"].(map[string]any)["number"].(float64) != float64(number) ||
		out["checks"].(map[string]any)["state"] != "failed" || out["reviewState"] != "approved" {
		t.Fatalf("card after: %d %v", code, out)
	}
	code, out = prCall(t, s, "GET", "/api/github/prs?session=sess&project=site", nil)
	if code != 200 || len(out["pulls"].([]any)) != 1 || out["repo"] != "acme/shop" {
		t.Fatalf("list: %d %v", code, out)
	}
	code, out = prCall(t, s, "GET", "/api/github/pr?session=sess&project=site&number=1", nil)
	if code != 200 || out["pull"].(map[string]any)["headSha"] != head || out["branch"] != "feature/teal" {
		t.Fatalf("page: %d %v", code, out)
	}

	// A merge of a commit other than the one shown is refused.
	merge := map[string]any{"sessionId": "sess", "project": "site", "number": number, "method": "squash", "sha": "0000000", "deleteBranch": true}
	if code, out := prCall(t, s, "POST", "/api/github/pr/merge", merge); code != 409 || !strings.Contains(out["error"].(string), "new commits") {
		t.Fatalf("a stale merge: %d %v", code, out)
	}
	merge["sha"] = head
	code, out = prCall(t, s, "POST", "/api/github/pr/merge", merge)
	if code != 200 || out["merged"] != true || out["deleted"] != true || out["onHead"] != true || out["base"] != "main" {
		t.Fatalf("merge: %d %v", code, out)
	}
	if got := gh.MergesDone(); len(got) != 1 || got[0].Method != "squash" || got[0].SHA != head {
		t.Fatalf("GitHub merged %+v", got)
	}
	gh.Lock()
	deleted := append([]string(nil), gh.Deleted...)
	gh.Unlock()
	if len(deleted) != 1 || deleted[0] != "feature/teal" {
		t.Fatalf("deleted %q", deleted)
	}

	// Push sends what's committed and nothing else.
	writeProjectFile(t, dir, "style.css", "h1 { color: navy; }\n")
	runGitIn(t, dir, "commit", "-q", "-am", "Navy after all")
	writeProjectFile(t, dir, "notes.txt", "not committed\n")
	code, out = prCall(t, s, "POST", "/api/github/pr/push", map[string]any{"sessionId": "sess", "project": "site"})
	if code != 200 || out["pushed"].(float64) != 1 || out["toPush"].(float64) != 0 {
		t.Fatalf("push: %d %v", code, out)
	}
	if status := gitOutIn(t, dir, "status", "--porcelain"); status != "?? notes.txt" {
		t.Fatalf("push committed something: %q", status)
	}
	if err := os.Remove(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}

	// Then back to main, as GitHub has it.
	code, out = prCall(t, s, "POST", "/api/github/pr/checkout", map[string]any{"sessionId": "sess", "project": "site", "branch": "main"})
	if code != 200 || out["branch"] != "main" || gitOutIn(t, dir, "branch", "--show-current") != "main" {
		t.Fatalf("back to main: %d %v", code, out)
	}
}

func TestPullRequestCheckoutWaitsAndRefuses(t *testing.T) {
	s, dir, gh := prServer(t)
	// Someone's branch, pushed and in a pull request.
	runGitIn(t, dir, "checkout", "-q", "-b", "fix/header")
	writeProjectFile(t, dir, "index.html", "<h1>Header</h1>\n")
	runGitIn(t, dir, "commit", "-q", "-am", "Fix the header")
	runGitIn(t, dir, "push", "-q", "https://x-access-token:"+gh.Token+"@github.com/acme/shop.git", "fix/header")
	runGitIn(t, dir, "checkout", "-q", "main")
	runGitIn(t, dir, "branch", "-q", "-D", "fix/header")
	pr := gh.AddPull(githubtest.Pull{Title: "Fix the header", Head: "fix/header", HeadSHA: gh.BranchSHA("fix/header"), Base: "main"})
	body := map[string]any{"sessionId": "sess", "project": "site", "number": pr.Number}

	// Not under the agent.
	s.getSession("sess").running.Store(true)
	if code, out := prCall(t, s, "POST", "/api/github/pr/checkout", body); code != 409 || !strings.Contains(out["error"].(string), "agent") {
		t.Fatalf("while the agent works: %d %v", code, out)
	}
	s.getSession("sess").running.Store(false)

	// Not with changes left uncommitted.
	writeProjectFile(t, dir, "style.css", "h1 { color: blue; }\n")
	if code, out := prCall(t, s, "POST", "/api/github/pr/checkout", body); code != 409 || !strings.Contains(out["error"].(string), "commit or discard") {
		t.Fatalf("with a change: %d %v", code, out)
	}
	runGitIn(t, dir, "checkout", "-q", "--", "style.css")

	code, out := prCall(t, s, "POST", "/api/github/pr/checkout", body)
	if code != 200 || out["branch"] != "fix/header" || gitOutIn(t, dir, "branch", "--show-current") != "fix/header" {
		t.Fatalf("checkout: %d %v", code, out)
	}
}
