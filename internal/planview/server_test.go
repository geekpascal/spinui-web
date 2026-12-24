package planview

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"spinui/internal/plan"
)

const testPlan = "# Ship the pricing page\n\n" +
	"## Overview\nA pricing page for small teams.\n\n" +
	"## Design direction\nCalm and bright. Ink #0F172A · Accent #6366F1\nType: Inter for UI, Fraunces for headings\n\n" +
	"```mermaid\nflowchart LR\n  A[Visit] --> B{Plan?}\n  B -->|Team| C[Checkout]\n```\n\n" +
	"## Mockups\n```html title=\"Hero\"\n<section><h1>Simple pricing</h1><script>document.title='x'</script></section>\n```\n\n" +
	"![The old page](plan/old-page.jpg)\n\n" +
	"## Steps\n### Build\n- [x] Lay out the tiers\n- [ ] Wire **checkout**\n\n" +
	"## Risks\n- Tax rules <script>alert(1)</script>\n"

// testHost is a program showing a plan, recording what the page asks of it.
type testHost struct {
	mu        sync.Mutex
	dir       string
	pending   string
	waiting   bool
	revised   []string
	decisions []Decision
	saved     []string
}

func (h *testHost) host() Host {
	return Host{
		Dir: func() string { return h.dir },
		Pending: func() (string, bool) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.pending, h.waiting
		},
		Revise: func(md string) {
			h.mu.Lock()
			h.pending = md
			h.revised = append(h.revised, md)
			h.mu.Unlock()
		},
		Decide: func(d Decision) {
			h.mu.Lock()
			h.decisions = append(h.decisions, d)
			h.mu.Unlock()
		},
		Save: func(dir, md string) error {
			h.mu.Lock()
			h.saved = append(h.saved, md)
			h.mu.Unlock()
			return os.WriteFile(filepath.Join(dir, ".spinui", "plan.md"), []byte(md), 0o644)
		},
	}
}

func newTestServer(t *testing.T, waiting bool) (*Server, *testHost) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".spinui", "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	h := &testHost{dir: dir, pending: testPlan, waiting: waiting}
	if !waiting {
		h.pending = ""
		if err := os.WriteFile(filepath.Join(dir, ".spinui", "plan.md"), []byte(testPlan), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return New(h.host()), h
}

// do sends a request to the page as the browser on this computer would.
func do(s *Server, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	req.Host = "127.0.0.1:4321"
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:4321")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i] == "Host" {
			req.Host = headers[i+1]
		} else if headers[i+1] == "" {
			req.Header.Del(headers[i])
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	return w
}

func (s *Server) at(rest string) string { return "/p/" + s.token + "/" + rest }

func TestPageNeedsItsTokenAndThisComputer(t *testing.T) {
	s, _ := newTestServer(t, true)

	if w := do(s, "GET", "/p/0123456789abcdef01234567/", ""); w.Code != http.StatusNotFound {
		t.Fatalf("a wrong token got %d, want 404", w.Code)
	}
	if w := do(s, "GET", "/", ""); w.Code != http.StatusNotFound {
		t.Fatalf("the root got %d, want 404", w.Code)
	}
	if w := do(s, "GET", s.at("api/plan"), "", "Host", "evil.example"); w.Code != http.StatusForbidden {
		t.Fatalf("a request naming another host got %d, want 403", w.Code)
	}

	w := do(s, "GET", s.at(""), "")
	if w.Code != http.StatusOK {
		t.Fatalf("the page got %d", w.Code)
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-eval") {
		t.Fatalf("the page's CSP is %q", csp)
	}
	if !strings.Contains(w.Body.String(), "plan.js") {
		t.Fatal("the page doesn't load its script")
	}
	if w := do(s, "GET", "/p/"+s.token, ""); w.Code != http.StatusFound {
		t.Fatalf("the address without its slash got %d, want a redirect", w.Code)
	}
	for _, a := range []string{"assets/plan.js", "assets/plan.css", "assets/vendor/mermaid.min.js"} {
		if w := do(s, "GET", s.at(a), ""); w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Fatalf("%s got %d", a, w.Code)
		}
	}
	if w := do(s, "GET", s.at("assets/../server.go"), ""); w.Code == http.StatusOK {
		t.Fatal("an asset path reached outside the page's files")
	}
}

func TestStateShowsEveryPartOfThePlan(t *testing.T) {
	s, h := newTestServer(t, true)
	if err := os.WriteFile(filepath.Join(h.dir, ".spinui", "design.md"), []byte("# Design\n\n## Palette\nPaper #FAFAF9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := do(s, "GET", s.at("api/plan"), "")
	var st stateJSON
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Status != "waiting" || st.Title != "Ship the pricing page" || st.Version != plan.Version(testPlan) {
		t.Fatalf("status %q, title %q, version %q", st.Status, st.Title, st.Version)
	}
	if st.Project != filepath.Base(h.dir) {
		t.Fatalf("project %q", st.Project)
	}
	if len(st.Palette) != 2 || st.Palette[1].Hex != "#6366f1" || st.Palette[0].Name != "Ink" || st.Palette[1].Name != "Accent" {
		t.Fatalf("palette %+v", st.Palette)
	}
	if len(st.Fonts) != 2 {
		t.Fatalf("fonts %v", st.Fonts)
	}
	if st.Design == nil || len(st.Design.Palette) != 1 || st.Design.Palette[0].Hex != "#fafaf9" {
		t.Fatalf("design.md extras %+v", st.Design)
	}
	if c := st.Counts; c.Steps != 2 || c.Done != 1 || c.Diagrams != 1 || c.Mockups != 1 || c.Snapshots != 1 {
		t.Fatalf("counts %+v", c)
	}
	// The page reads the counts by these names.
	if !strings.Contains(w.Body.String(), `"counts":{"steps":2,"done":1,"phases":1,"diagrams":1,"mockups":1,"snapshots":1}`) {
		t.Fatalf("the counts aren't named as the page reads them: %s", w.Body)
	}

	kinds := map[string]blockJSON{}
	for _, sec := range st.Sections {
		for _, b := range sec.Blocks {
			kinds[b.Kind] = b
		}
	}
	if b := kinds["mockup"]; b.Mockup != 0 || b.Title != "Hero" {
		t.Fatalf("mockup block %+v", b)
	}
	if b := kinds["snapshot"]; b.Src != "file?path=plan/old-page.jpg" {
		t.Fatalf("snapshot block %+v", b)
	}
	if b := kinds["diagram"]; !strings.Contains(b.Text, "flowchart LR") {
		t.Fatalf("diagram block %+v", b)
	}
	steps := kinds["steps"]
	if len(steps.Phases) != 1 || steps.Phases[0].Title != "Build" || steps.Phases[0].Steps[1].HTML != "Wire <strong>checkout</strong>" {
		t.Fatalf("steps block %+v", steps)
	}
	// The plan's text is the agent's: no HTML of its own reaches the page.
	if body := w.Body.String(); strings.Contains(body, "<script>alert") || strings.Contains(body, `<script>alert`) {
		t.Fatal("raw HTML in the plan's text reached the page")
	}
}

func TestPostsComeOnlyFromThePage(t *testing.T) {
	s, h := newTestServer(t, true)
	body := `{"markdown":"# New\n- [ ] one","base":"` + plan.Version(testPlan) + `"}`
	cases := []struct {
		name    string
		headers []string
	}{
		{"a form post", []string{"Content-Type", "application/x-www-form-urlencoded"}},
		{"plain text", []string{"Content-Type", "text/plain"}},
		{"another site", []string{"Sec-Fetch-Site", "cross-site"}},
		{"another origin", []string{"Origin", "http://evil.example"}},
		{"a sandboxed mockup", []string{"Origin", "null"}},
	}
	for _, c := range cases {
		if w := do(s, "POST", s.at("api/plan"), body, c.headers...); w.Code != http.StatusForbidden {
			t.Errorf("%s got %d, want 403", c.name, w.Code)
		}
	}
	if len(h.revised) != 0 {
		t.Fatalf("a refused post changed the plan: %v", h.revised)
	}
}

func TestEditingAPlanWaitingForItsOK(t *testing.T) {
	s, h := newTestServer(t, true)

	stale := `{"markdown":"# Mine\n- [ ] a","base":"000000000000"}`
	w := do(s, "POST", s.at("api/plan"), stale)
	if w.Code != http.StatusConflict {
		t.Fatalf("an edit of an old version got %d, want 409", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"state"`) {
		t.Fatal("a conflict doesn't send the plan as it is now")
	}

	edit := "# Mine\n- [ ] a\n- [ ] b"
	body, _ := json.Marshal(map[string]string{"markdown": edit, "base": plan.Version(testPlan)})
	w = do(s, "POST", s.at("api/plan"), string(body))
	if w.Code != http.StatusOK {
		t.Fatalf("the edit got %d: %s", w.Code, w.Body)
	}
	if len(h.revised) != 1 || h.revised[0] != edit {
		t.Fatalf("revised %q", h.revised)
	}
	if len(h.saved) != 0 {
		t.Fatal("an edit of a plan waiting for its OK was written to plan.md")
	}

	if w := do(s, "POST", s.at("api/plan"), `{"markdown":"  "}`); w.Code != http.StatusBadRequest {
		t.Fatalf("an empty plan got %d, want 400", w.Code)
	}
}

func TestEditingASavedPlanWritesIt(t *testing.T) {
	s, h := newTestServer(t, false)
	md := strings.Replace(testPlan, "- [ ] Wire", "- [x] Wire", 1)
	body, _ := json.Marshal(map[string]string{"markdown": md, "base": plan.Version(testPlan)})
	if w := do(s, "POST", s.at("api/plan"), string(body)); w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body)
	}
	data, _ := os.ReadFile(filepath.Join(h.dir, ".spinui", "plan.md"))
	if string(data) != md {
		t.Fatalf("plan.md is %q", data)
	}
	if w := do(s, "POST", s.at("api/decide"), `{"action":"approve"}`); w.Code != http.StatusConflict {
		t.Fatalf("approving a plan nobody waits on got %d, want 409", w.Code)
	}
}

func TestApproveAndRequestChanges(t *testing.T) {
	s, h := newTestServer(t, true)

	if w := do(s, "POST", s.at("api/decide"), `{"action":"approve"}`); w.Code != http.StatusOK {
		t.Fatalf("approve got %d", w.Code)
	}
	if w := do(s, "POST", s.at("api/decide"), `{"action":"changes","markdown":"# Edited","notes":"  Use a darker accent  "}`); w.Code != http.StatusOK {
		t.Fatalf("changes got %d", w.Code)
	}
	if w := do(s, "POST", s.at("api/decide"), `{"action":"ship it"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("an unknown action got %d, want 400", w.Code)
	}
	if len(h.decisions) != 2 {
		t.Fatalf("decisions %+v", h.decisions)
	}
	if d := h.decisions[0]; !d.Approve || d.Plan != testPlan {
		t.Fatalf("approve sent %+v; with no edit it's the plan as shown", d)
	}
	if d := h.decisions[1]; d.Approve || d.Plan != "# Edited" || d.Notes != "Use a darker accent" {
		t.Fatalf("changes sent %+v", d)
	}
}

func TestFilesAreTheProjectsImagesOnly(t *testing.T) {
	s, h := newTestServer(t, true)
	jpg := []byte("\xff\xd8\xff\xe0 not really a jpeg")
	write := func(rel string, data []byte) {
		t.Helper()
		p := filepath.Join(h.dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".spinui/plan/old-page.jpg", jpg)
	write("public/logo.png", []byte("png"))
	write(".env", []byte("SECRET=1"))
	outside := filepath.Join(t.TempDir(), "outside.png")
	if err := os.WriteFile(outside, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(h.dir, "public", "link.png")
	_ = os.Symlink(outside, link)

	if w := do(s, "GET", s.at("file?path=plan/old-page.jpg"), ""); w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("the snapshot got %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if w := do(s, "GET", s.at("file?path=public/logo.png"), ""); w.Code != http.StatusOK {
		t.Fatalf("a project image got %d", w.Code)
	}
	for _, p := range []string{".env", "../.env", "../../../../etc/hosts", outside, "public/link.png", "https://example.com/a.png", "//example.com/a.png", ""} {
		if w := do(s, "GET", s.at("file?path="+urlQueryEscape(p)), ""); w.Code != http.StatusNotFound {
			t.Errorf("file %q got %d, want 404", p, w.Code)
		}
	}
}

func TestMockupsRunSandboxed(t *testing.T) {
	s, _ := newTestServer(t, true)
	w := do(s, "GET", s.at("mockup/0"), "")
	if w.Code != http.StatusOK {
		t.Fatalf("the mockup got %d", w.Code)
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") {
		t.Fatalf("the mockup's CSP is %q", csp)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "<!doctype html>") || !strings.Contains(body, "<h1>Simple pricing</h1>") {
		t.Fatalf("the mockup isn't a whole page with its HTML: %q", body)
	}
	for _, p := range []string{"mockup/1", "mockup/-1", "mockup/x"} {
		if w := do(s, "GET", s.at(p), ""); w.Code != http.StatusNotFound {
			t.Errorf("%s got %d, want 404", p, w.Code)
		}
	}

	// The editor's live view shows a mockup that isn't saved yet.
	draft := "# D\n```html title=\"Card\"\n<div>draft card</div>\n```\n"
	body2, _ := json.Marshal(map[string]string{"markdown": draft})
	w = do(s, "POST", s.at("api/preview"), string(body2))
	var st stateJSON
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.Draft == "" {
		t.Fatalf("preview: %v %+v", err, st)
	}
	if w := do(s, "GET", s.at("mockup/0?draft="+st.Draft), ""); !strings.Contains(w.Body.String(), "draft card") {
		t.Fatalf("the draft mockup got %d %q", w.Code, w.Body)
	}
	if w := do(s, "GET", s.at("mockup/0?draft=nope"), ""); w.Code != http.StatusNotFound {
		t.Fatalf("an unknown draft got %d, want 404", w.Code)
	}
}

// A mockup names the product's logo as the page does, from the project's
// root, and the plan shows it; still the project's images and nothing else.
func TestMockupsShowTheProjectsImages(t *testing.T) {
	s, h := newTestServer(t, true)
	for rel, data := range map[string]string{"images/logo.svg": "<svg xmlns='http://www.w3.org/2000/svg'/>", ".env": "SECRET=1"} {
		p := filepath.Join(h.dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := do(s, "GET", s.at("mockup/images/logo.svg"), "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("the logo got %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Fatalf("an SVG is served without its sandbox: %q", csp)
	}
	for _, p := range []string{"mockup/.env", "mockup/images/missing.png", "mockup/x"} {
		if w := do(s, "GET", s.at(p), ""); w.Code != http.StatusNotFound {
			t.Errorf("%s got %d, want 404", p, w.Code)
		}
	}
}

func TestServesOnThisComputerAndTellsPagesOfChanges(t *testing.T) {
	_, h := newTestServer(t, true)
	s, err := Start(h.host())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	url := s.URL()
	if !strings.HasPrefix(url, "http://127.0.0.1:") || !strings.Contains(url, "/p/"+s.token+"/") {
		t.Fatalf("URL %q", url)
	}
	resp, err := http.Get(url + "api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("events are %q", ct)
	}
	buf := make([]byte, 64)
	n, _ := resp.Body.Read(buf) // the retry line
	if !strings.HasPrefix(string(buf[:n]), "retry:") {
		t.Fatalf("first event %q", buf[:n])
	}
	s.Notify()
	n, _ = resp.Body.Read(buf)
	if !strings.Contains(string(buf[:n]), "event: plan") {
		t.Fatalf("after Notify the page got %q", buf[:n])
	}
}

func TestMockupDocumentKeepsWholePages(t *testing.T) {
	whole := "<!DOCTYPE html><html><body>x</body></html>"
	if got := mockupDocument(whole); got != whole {
		t.Fatalf("a whole page was wrapped: %q", got)
	}
	if got := mockupDocument("<div>x</div>"); !strings.Contains(got, "<meta name=viewport") || !strings.HasSuffix(got, "<div>x</div></body></html>") {
		t.Fatalf("a fragment became %q", got)
	}
}

// The page wears SpinUI's own mark: the same files the IDE and README use,
// so the two can't drift apart.
func TestPageShowsSpinUIsOwnLogo(t *testing.T) {
	s, _ := newTestServer(t, true)
	page := do(s, "GET", s.at(""), "").Body.String()
	for _, c := range []struct{ asset, ide string }{
		{"logo.svg", "../server/web/images/spinui_logo.svg"},
		{"favicon.svg", "../server/web/images/favicon/favicon.svg"},
	} {
		if !strings.Contains(page, `"assets/`+c.asset+`"`) {
			t.Errorf("the page doesn't use %s", c.asset)
		}
		want, err := os.ReadFile(c.ide)
		if err != nil {
			t.Fatal(err)
		}
		w := do(s, "GET", s.at("assets/"+c.asset), "")
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/svg+xml" {
			t.Fatalf("%s got %d %q", c.asset, w.Code, w.Header().Get("Content-Type"))
		}
		if w.Body.String() != string(want) {
			t.Errorf("%s differs from the IDE's %s; copy it again", c.asset, c.ide)
		}
	}
}

// A plan without a palette, type or steps still gives the page lists, not
// nulls: one null blanked the whole page.
func TestStateListsAreNeverNull(t *testing.T) {
	s, h := newTestServer(t, true)
	h.pending = "# Small fix\n\nJust a typo."
	if err := os.WriteFile(filepath.Join(h.dir, ".spinui", "design.md"), []byte("Ink #111111\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body := do(s, "GET", s.at("api/plan"), "").Body.String()
	if strings.Contains(body, "null") {
		t.Fatalf("the state has a null: %s", body)
	}
	for _, want := range []string{`"fonts":[]`, `"palette":[]`, `"sections":[`} {
		if !strings.Contains(body, want) {
			t.Errorf("the state lacks %s: %s", want, body)
		}
	}
}

// A design section with only colours has no text once its swatches are taken
// out. Its block still carries that text, as "": left out, it blanked the
// whole page.
func TestStateTextIsNeverLeftOut(t *testing.T) {
	s, h := newTestServer(t, true)
	h.pending = "# Recolour\n\n## Design direction\n- Violet `#7C3AED`\n- Ink `#111827`\n\n## Flow\n```mermaid\n```\n\n## Steps\n- [ ] Change the tokens\n"
	var state struct {
		Sections []struct {
			Title  string
			Blocks []map[string]any
		}
	}
	if err := json.Unmarshal(do(s, "GET", s.at("api/plan"), "").Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Sections) != 3 {
		t.Fatalf("the plan has %d sections, want 3: %v", len(state.Sections), state.Sections)
	}
	for _, sec := range state.Sections {
		for _, b := range sec.Blocks {
			for _, k := range []string{"html", "text"} {
				if _, ok := b[k].(string); !ok {
					t.Errorf("%s: its %s block has no %q: %v", sec.Title, b["kind"], k, b)
				}
			}
		}
	}
}

// The page says when the plan last changed: a saved plan by its file, a
// plan waiting for an OK by when that version was first shown.
func TestStateSaysWhenThePlanChanged(t *testing.T) {
	updated := func(s *Server) time.Time {
		t.Helper()
		var st stateJSON
		if err := json.Unmarshal(do(s, "GET", s.at("api/plan"), "").Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		u, err := time.Parse(time.RFC3339, st.Updated)
		if err != nil {
			t.Fatalf("updated = %q: %v", st.Updated, err)
		}
		return u
	}

	s, h := newTestServer(t, false)
	when := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(h.dir, ".spinui", "plan.md"), when, when); err != nil {
		t.Fatal(err)
	}
	if got := updated(s); !got.Equal(when) {
		t.Errorf("a saved plan's updated = %v, want its file's time %v", got, when)
	}

	s, h = newTestServer(t, true)
	first := updated(s)
	if time.Since(first) > time.Minute {
		t.Errorf("a waiting plan's updated = %v, want about now", first)
	}
	if again := updated(s); !again.Equal(first) {
		t.Errorf("updated moved from %v to %v with no change to the plan", first, again)
	}
	time.Sleep(1100 * time.Millisecond) // RFC 3339 keeps whole seconds
	h.mu.Lock()
	h.pending = strings.Replace(testPlan, "- [ ] Wire", "- [ ] Wire it all", 1)
	h.mu.Unlock()
	if revised := updated(s); !revised.After(first) {
		t.Errorf("after a revision updated = %v, want later than %v", revised, first)
	}
}

// An approved plan with steps left reads as building only while the agent
// is at work. Once it stops, the page says the plan is paused. A host that
// can't tell leaves it as building, and a plan waiting for an OK is never
// paused.
func TestStateSaysWhenTheBuildIsPaused(t *testing.T) {
	paused := func(s *Server) bool {
		t.Helper()
		var st stateJSON
		if err := json.Unmarshal(do(s, "GET", s.at("api/plan"), "").Body.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		if st.Counts.Steps == 0 || st.Counts.Done == st.Counts.Steps {
			t.Fatalf("the test plan needs steps left, has %d of %d done", st.Counts.Done, st.Counts.Steps)
		}
		return st.Paused
	}
	building := false
	withBuilding := func(waiting bool) *Server {
		_, h := newTestServer(t, waiting)
		host := h.host()
		host.Building = func() bool { return building }
		return New(host)
	}

	s := withBuilding(false)
	if !paused(s) {
		t.Errorf("with the agent stopped, the approved plan isn't paused")
	}
	before := s.fingerprint()
	building = true
	if paused(s) {
		t.Errorf("with the agent at work, the approved plan reads as paused")
	}
	if s.fingerprint() == before {
		t.Errorf("the agent starting didn't change what open pages are told")
	}

	building = false
	if paused(withBuilding(true)) {
		t.Errorf("a plan waiting for its OK reads as paused")
	}
	if s, _ := newTestServer(t, false); paused(s) {
		t.Errorf("with no way to tell, the approved plan reads as paused")
	}
}

// A page that loads just before the agent stops, and before the watcher's
// first look, still hears of it: the watcher tells open pages on its first
// look too.
func TestPagesHearOfAChangeBeforeTheWatchersFirstLook(t *testing.T) {
	_, h := newTestServer(t, false)
	var mu sync.Mutex
	building := true
	host := h.host()
	host.Building = func() bool {
		mu.Lock()
		defer mu.Unlock()
		return building
	}
	s, err := Start(host)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	resp, err := http.Get(s.URL() + "api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := make([]byte, 64)
	_, _ = resp.Body.Read(buf) // the retry line

	mu.Lock()
	building = false // the agent stops before the watcher first looks
	mu.Unlock()
	got := make(chan string, 1)
	go func() {
		n, _ := resp.Body.Read(buf)
		got <- string(buf[:n])
	}()
	select {
	case ev := <-got:
		if !strings.Contains(ev, "event: plan") {
			t.Fatalf("the page got %q", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the page never heard that the agent stopped")
	}
}
