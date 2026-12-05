package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const pagePlan = "# Plan: Landing page\n\n## Overview\nA page.\n\n## Steps\n- [ ] Write the hero\n"

// planPageServer is an IDE server with a project, myapp, in session.
func planPageServer(t *testing.T) (srv *Server, session, projDir string) {
	t.Helper()
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	srv = New("0")
	t.Cleanup(srv.planPages.Close)
	session = "plan-page-test-" + t.Name()
	reg, err := srv.getRegistry(session)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(reg.WorkspaceRoot()) })
	projDir, err = reg.ProjectAbsPath("myapp")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return srv, session, projDir
}

// pageURL asks the IDE where an agent's plan page is.
func pageURL(t *testing.T, srv *Server, query string) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	srv.handlePlanPage(w, httptest.NewRequest(http.MethodGet, "/api/plan/page?"+query, nil))
	var out struct{ URL, Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out.URL
}

// onPage sends a request to a plan page, as the IDE's own page would.
func onPage(t *testing.T, srv *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://localhost:8080")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	req.Host = "localhost:8080"
	if !srv.planPages.Serves(req.URL.Path) {
		t.Fatalf("%s isn't a plan page's", req.URL.Path)
	}
	w := httptest.NewRecorder()
	srv.planPages.ServeHTTP(w, req)
	return w
}

func pageState(t *testing.T, srv *Server, page string) (status, markdown, version string) {
	t.Helper()
	w := onPage(t, srv, http.MethodGet, page+"api/plan", "")
	if w.Code != http.StatusOK {
		t.Fatalf("the page's plan: %d %s", w.Code, w.Body)
	}
	var st struct{ Status, Markdown, Version string }
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	return st.Status, st.Markdown, st.Version
}

// Each agent's plan has a page of its own on the IDE's server.
func TestPlanPageAddress(t *testing.T) {
	srv, session, _ := planPageServer(t)

	if code, _ := pageURL(t, srv, "session="+session); code != http.StatusBadRequest {
		t.Errorf("without a project: %d, want 400", code)
	}
	code, url := pageURL(t, srv, "session="+session+"&project=myapp&agent=a1")
	if code != http.StatusOK || !strings.HasPrefix(url, "/p/") || !strings.HasSuffix(url, "/") {
		t.Fatalf("the page's address: %d %q", code, url)
	}
	if _, again := pageURL(t, srv, "session="+session+"&project=myapp&agent=a1"); again != url {
		t.Errorf("the same agent's plan moved from %s to %s", url, again)
	}
	if _, other := pageURL(t, srv, "session="+session+"&project=myapp&agent=a2"); other == url {
		t.Errorf("two agents share a plan page")
	}

	w := onPage(t, srv, http.MethodGet, url, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<html") {
		t.Fatalf("the page itself: %d", w.Code)
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Errorf("the Plan tab can't frame the page: CSP %q", csp)
	}
}

// A plan the agent is waiting on shows on its page; an edit there is the
// plan the agent gets, and Approve & build or Request changes answer it.
func TestPlanPageAnswersTheAgent(t *testing.T) {
	for _, tc := range []struct {
		name, decide string
		approved     bool
		feedback     string
	}{
		{"approve", `"action":"approve"`, true, ""},
		{"changes", `"action":"changes","notes":"Make it darker."`, false, "Make it darker."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv, session, projDir := planPageServer(t)
			_, page := pageURL(t, srv, "session="+session+"&project=myapp&agent=a1")
			if status, _, _ := pageState(t, srv, page); status != "none" {
				t.Fatalf("before the agent asks, the page says %q", status)
			}

			const id = "approval-1"
			answer := srv.planApprovals.register(id)
			srv.waitingPlan(session, "myapp", "a1", id, pagePlan)
			status, md, version := pageState(t, srv, page)
			if status != "waiting" || md != pagePlan {
				t.Fatalf("while the agent waits, the page says %q with %q", status, md)
			}

			edited := strings.Replace(pagePlan, "- [ ] Write the hero", "- [ ] Write the hero\n- [ ] Add a form", 1)
			body, _ := json.Marshal(map[string]string{"markdown": edited, "base": version})
			if w := onPage(t, srv, http.MethodPost, page+"api/plan", string(body)); w.Code != http.StatusOK {
				t.Fatalf("saving an edit: %d %s", w.Code, w.Body)
			}
			if _, md, _ := pageState(t, srv, page); md != edited {
				t.Errorf("after the edit, the page shows %q", md)
			}
			if data, _ := os.ReadFile(filepath.Join(projDir, ".spinui", "plan.md")); string(data) != edited {
				t.Errorf("plan.md after the edit: %q", data)
			}

			mdJSON, _ := json.Marshal(edited)
			if w := onPage(t, srv, http.MethodPost, page+"api/decide", `{`+tc.decide+`,"markdown":`+string(mdJSON)+`}`); w.Code != http.StatusOK {
				t.Fatalf("deciding: %d %s", w.Code, w.Body)
			}
			select {
			case res := <-answer:
				if res.Approved != tc.approved || res.Content != strings.TrimSpace(edited) || res.Feedback != tc.feedback {
					t.Errorf("the agent got %+v", res)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the agent never got an answer")
			}

			srv.answeredPlan(session, "myapp", "a1", id)
			if status, _, _ := pageState(t, srv, page); status != "saved" {
				t.Errorf("once answered, the page says %q", status)
			}
			if w := onPage(t, srv, http.MethodPost, page+"api/decide", `{"action":"approve"}`); w.Code != http.StatusConflict {
				t.Errorf("deciding again: %d, want 409", w.Code)
			}
		})
	}
}

// An answer to an older question leaves the plan waiting now alone.
// An agent with no project open still gets a page for the plan it's waiting
// on, so the Plan tab shows the plan's page rather than the old view, and
// an edit and an OK made there reach the agent.
func TestPlanPageWithoutAProject(t *testing.T) {
	srv, session, _ := planPageServer(t)
	if code, _ := pageURL(t, srv, "session="+session+"&project=&agent=a1"); code != http.StatusBadRequest {
		t.Fatalf("with no project and no plan waiting: %d, want 400", code)
	}

	const id = "approval-1"
	answer := srv.planApprovals.register(id)
	srv.waitingPlan(session, "", "a1", id, pagePlan)
	code, page := pageURL(t, srv, "session="+session+"&project=&agent=a1")
	if code != http.StatusOK || page == "" {
		t.Fatalf("with a plan waiting: %d %q", code, page)
	}
	status, md, version := pageState(t, srv, page)
	if status != "waiting" || md != pagePlan {
		t.Fatalf("the page says %q with %q", status, md)
	}

	edited := strings.Replace(pagePlan, "- [ ] Write the hero", "- [ ] Write the hero\n- [ ] Add a form", 1)
	body, _ := json.Marshal(map[string]string{"markdown": edited, "base": version})
	if w := onPage(t, srv, http.MethodPost, page+"api/plan", string(body)); w.Code != http.StatusOK {
		t.Fatalf("saving an edit: %d %s", w.Code, w.Body)
	}
	if w := onPage(t, srv, http.MethodPost, page+"api/decide", `{"action":"approve"}`); w.Code != http.StatusOK {
		t.Fatalf("approving: %d %s", w.Code, w.Body)
	}
	select {
	case res := <-answer:
		if !res.Approved || res.Content != strings.TrimSpace(edited) {
			t.Errorf("the agent got %+v", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the agent never got an answer")
	}
}

func TestAnsweredPlanKeepsANewerOne(t *testing.T) {
	srv, session, _ := planPageServer(t)
	srv.waitingPlan(session, "myapp", "a1", "old", pagePlan)
	srv.waitingPlan(session, "myapp", "a1", "new", pagePlan+"\n- [ ] More\n")
	srv.answeredPlan(session, "myapp", "a1", "old")
	p, ok := srv.plans.get(planKey(session, "myapp", "a1"))
	if !ok || p.approvalID != "new" {
		t.Fatalf("the newer plan went: %+v %v", p, ok)
	}
}
