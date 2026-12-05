package planview

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An app serves each plan's page by its token, answers only those paths,
// and leaves the Host check to its own guard.
func TestPagesServeEachPlanByItsToken(t *testing.T) {
	pages := NewPages()
	defer pages.Close()
	hostFor := func(title string) func() Host {
		return func() Host {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, ".spinui"), 0o755); err != nil {
				t.Fatal(err)
			}
			md := "# Plan: " + title + "\n\n## Steps\n- [ ] One\n"
			if err := os.WriteFile(filepath.Join(dir, ".spinui", "plan.md"), []byte(md), 0o644); err != nil {
				t.Fatal(err)
			}
			return Host{Dir: func() string { return dir }}
		}
	}
	a := pages.Page("a", hostFor("Alpha"))
	b := pages.Page("b", hostFor("Beta"))
	if again := pages.Page("a", hostFor("Other")); again != a {
		t.Fatal("asking for a key's page again made another page")
	}
	if a.Path() == b.Path() {
		t.Fatal("two plans share a page")
	}
	if got, ok := pages.Lookup("b"); !ok || got != b {
		t.Fatal("Lookup didn't find a page that was made")
	}
	if _, ok := pages.Lookup("c"); ok {
		t.Fatal("Lookup found a page that was never made")
	}

	for _, tc := range []struct {
		path string
		want bool
	}{
		{a.Path(), true},
		{a.Path() + "api/plan", true},
		{b.Path() + "assets/plan.css", true},
		{"/p/" + strings.Repeat("0", 24) + "/", false},
		{"/p/", false},
		{"/p/products/42", false}, // a previewed app's own route
		{"/api/plan/page", false},
	} {
		if got := pages.Serves(tc.path); got != tc.want {
			t.Errorf("Serves(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}

	title := func(page *Server) string {
		req := httptest.NewRequest(http.MethodGet, page.Path()+"api/plan", nil)
		req.Host = "spinui.test:8080" // the app's guard decides which hosts
		w := httptest.NewRecorder()
		pages.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", req.URL.Path, w.Code, w.Body)
		}
		var st stateJSON
		if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		return st.Title
	}
	if got := title(a); got != "Plan: Alpha" {
		t.Errorf("page a shows %q", got)
	}
	if got := title(b); got != "Plan: Beta" {
		t.Errorf("page b shows %q", got)
	}

	w := httptest.NewRecorder()
	pages.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/p/products/42", nil))
	if w.Code != http.StatusNotFound {
		t.Errorf("a path that's no page's: %d, want 404", w.Code)
	}
}

// Past maxPages, the page used least recently closes, and stops serving.
func TestPagesCloseTheLeastRecentlyUsed(t *testing.T) {
	pages := NewPages()
	defer pages.Close()
	host := func() Host { return Host{Dir: func() string { return t.TempDir() }} }
	made := make([]*Server, maxPages)
	for i := range made {
		made[i] = pages.Page(fmt.Sprint(i), host)
	}
	pages.Page("0", host)        // asked for again
	pages.Serves(made[2].Path()) // served
	pages.Page("new", host)
	if _, ok := pages.Lookup("1"); ok {
		t.Fatal("the least recently used page stayed open")
	}
	if pages.Serves(made[1].Path()) {
		t.Error("a closed page still serves")
	}
	select {
	case <-made[1].done:
	default:
		t.Error("a closed page's watcher and streams weren't stopped")
	}
	for _, key := range []string{"0", "2", "new"} {
		if _, ok := pages.Lookup(key); !ok {
			t.Errorf("page %s closed, but was used more recently", key)
		}
	}
}
