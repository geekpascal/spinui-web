package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// standInModel is a chat-completions server that answers from a script, so
// the whole agent loop runs without a real model. turn gets the number of
// the request (1-based) and the text of its last message.
type standInModel struct {
	mu   sync.Mutex
	last []string // last message of each request
	turn func(n int, last string) (text, tool, args string)
}

func (s *standInModel) serve(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Stream   bool `json:"stream"`
			Messages []struct {
				Content any `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(body, &req)
		last := ""
		if n := len(req.Messages); n > 0 {
			switch c := req.Messages[n-1].Content.(type) {
			case string:
				last = c
			default:
				b, _ := json.Marshal(c)
				last = string(b)
			}
		}
		s.mu.Lock()
		s.last = append(s.last, last)
		n := len(s.last)
		s.mu.Unlock()

		text, tool, args := s.turn(n, last)
		msg := map[string]any{"role": "assistant", "content": text}
		finish := "stop"
		if tool != "" {
			msg["tool_calls"] = []map[string]any{{
				"index": 0, "id": fmt.Sprintf("call_%d", n), "type": "function",
				"function": map[string]any{"name": tool, "arguments": args},
			}}
			finish = "tool_calls"
		}
		if !req.Stream {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": msg, "finish_reason": finish}},
			})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk := func(v any) {
			b, _ := json.Marshal(v)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		chunk(map[string]any{"choices": []map[string]any{{"delta": msg}}})
		chunk(map[string]any{"choices": []map[string]any{{"delta": map[string]any{}, "finish_reason": finish}}})
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (s *standInModel) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.last...)
}

func writeCall(path, content string) (string, string, string) {
	b, _ := json.Marshal(map[string]string{"path": path, "content": content})
	return "", "write_file", string(b)
}

const (
	pageTop = `<!doctype html><html><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1"><title>Blood-Tracker</title>` +
		`<style>body{font-family:sans-serif;margin:0;padding:24px}.toggle{width:40px;height:40px;border-radius:50%;background:#eef6f4;border:0}</style></head><body>` +
		`<h1>Blood-Tracker</h1>`
	pageEmptyIcon = pageTop + `<button class="toggle" aria-label="Toggle dark mode"><i data-lucide="moon"></i></button><a href="#">Launch Clinic Portal</a></body></html>`
	pageFixedIcon = pageTop + `<button class="toggle" aria-label="Toggle dark mode"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="#0f766e" stroke-width="2"><path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/></svg></button><a href="#">Launch Clinic Portal</a></body></html>`
)

func needCheckBrowser(t *testing.T) {
	t.Helper()
	if !tools.CheckPageAvailable() {
		t.Skip("no Chromium-based browser installed")
	}
	if testing.Short() {
		t.Skip("starts a real browser")
	}
}

func runStandIn(t *testing.T, cfg llm.Config, reg *tools.Registry, task string) (string, []Event) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	var mu sync.Mutex
	var events []Event
	answer, err := New(llm.NewClientFromConfig(cfg), reg).RunWithEvents(ctx, task, func(e Event) bool {
		mu.Lock()
		events = append(events, e)
		mu.Unlock()
		return true
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return answer, events
}

func checkResults(events []Event) []Event {
	var out []Event
	for _, e := range events {
		if e.Type == "tool_result" && e.Name == "check_page" {
			out = append(out, e)
		}
	}
	return out
}

// The agent builds a page with an icon that never draws and says it's done.
// SpinUI checks the page, sends the problem back with screenshots, the agent
// fixes it, and the second check is clean.
func TestAutoCheckSendsTheEmptyIconBackUntilFixed(t *testing.T) {
	needCheckBrowser(t)
	t.Setenv("SPINUI_AUTO_CHECK", "")
	reg, _ := newTestRegistry(t, "site")
	model := &standInModel{turn: func(n int, last string) (string, string, string) {
		switch {
		case n == 1:
			return writeCall("site/index.html", pageEmptyIcon)
		case strings.Contains(last, "[auto-check]"):
			return writeCall("site/index.html", pageFixedIcon)
		case n == 2:
			return "Built the Blood-Tracker landing page in site/index.html.", "", ""
		default:
			return "Fixed the dark-mode icon: it is now an inline SVG.", "", ""
		}
	}}
	srv := model.serve(t)
	answer, events := runStandIn(t, llm.Config{Provider: "openai", BaseURL: srv.URL, Model: "gpt-4o", APIKey: "test"}, reg, "Build a landing page for Blood-Tracker")

	checks := checkResults(events)
	if len(checks) != 2 {
		t.Fatalf("want 2 page checks (problem, then clean), got %d", len(checks))
	}
	if !strings.Contains(checks[0].Output, `Lucide icon "moon" was never drawn`) {
		t.Errorf("first check missed the empty icon:\n%s", checks[0].Output)
	}
	if len(checks[0].Shots) != 2 || checks[0].Shots[0].Label != "desktop" || checks[0].Shots[1].Label != "phone" {
		t.Errorf("want desktop and phone screenshots for the IDE, got %+v", checks[0].Shots)
	}
	if !strings.Contains(checks[1].Output, "No problems found") {
		t.Errorf("second check should be clean:\n%s", checks[1].Output)
	}

	var feedback string
	for _, last := range model.requests() {
		if strings.Contains(last, "[auto-check]") {
			feedback = last
		}
	}
	if !strings.Contains(feedback, `Lucide icon \"moon\" was never drawn`) && !strings.Contains(feedback, `Lucide icon "moon" was never drawn`) {
		t.Errorf("the problem never reached the model:\n%s", feedback)
	}
	if !strings.Contains(feedback, "image_url") {
		t.Errorf("a model that sees images should get the screenshots:\n%.300s", feedback)
	}
	if strings.Contains(answer, "still open") {
		t.Errorf("answer should not report open problems after the fix:\n%s", answer)
	}
}

// A small local model in lean mode gets the problem in words. When it
// finishes again without changing anything, the run ends and the answer
// tells the user what is still wrong.
func TestAutoCheckInLeanModeEndsWithWhatIsStillOpen(t *testing.T) {
	needCheckBrowser(t)
	t.Setenv("SPINUI_AUTO_CHECK", "")
	t.Setenv("SPINUI_LOCAL_FULL", "")
	reg, _ := newTestRegistry(t, "site")
	model := &standInModel{turn: func(n int, last string) (string, string, string) {
		if n == 1 {
			return writeCall("site/index.html", pageEmptyIcon)
		}
		return "Done. The page is in site/index.html.", "", ""
	}}
	srv := model.serve(t)
	answer, events := runStandIn(t, llm.Config{Provider: llm.LocalProviderID, BaseURL: srv.URL + "/v1", Model: "stand-in:3b"}, reg, "Build a landing page for Blood-Tracker")

	if got := len(checkResults(events)); got != 1 {
		t.Fatalf("nothing changed after the first check, so want 1 check, got %d", got)
	}
	reqs := model.requests()
	sent := 0
	for _, last := range reqs {
		if strings.Contains(last, "[auto-check]") {
			sent++
			if strings.Contains(last, "image_url") {
				t.Errorf("a model that can't see images got screenshots")
			}
		}
	}
	if sent != 1 {
		t.Errorf("want the problem sent to the model once, got %d (requests: %d)", sent, len(reqs))
	}
	if !strings.Contains(answer, "**Checked in a browser:** 1 problem is still open") || !strings.Contains(answer, "moon") {
		t.Errorf("answer should name the open problem:\n%s", answer)
	}
}

func TestAutoCheckCanBeTurnedOff(t *testing.T) {
	t.Setenv("SPINUI_AUTO_CHECK", "0")
	reg, _ := newTestRegistry(t, "site")
	model := &standInModel{turn: func(n int, last string) (string, string, string) {
		if n == 1 {
			return writeCall("site/index.html", pageEmptyIcon)
		}
		return "Built the page.", "", ""
	}}
	srv := model.serve(t)
	answer, events := runStandIn(t, llm.Config{Provider: "openai", BaseURL: srv.URL, Model: "gpt-4o", APIKey: "test"}, reg, "Build a page")
	if got := len(checkResults(events)); got != 0 {
		t.Errorf("SPINUI_AUTO_CHECK=0 should skip the check, got %d", got)
	}
	for _, last := range model.requests() {
		if strings.Contains(last, "[auto-check]") {
			t.Errorf("SPINUI_AUTO_CHECK=0 should send nothing to the model, got %q", last)
		}
	}
	if strings.Contains(answer, "Checked in a browser") {
		t.Errorf("answer should not mention a check: %q", answer)
	}
}

func TestPageWatchFollowsPageFiles(t *testing.T) {
	reg, _ := newTestRegistry(t, "site")
	var w pageWatch
	for _, p := range []string{"site/README.md", "site/server.go", "site/node_modules/x/index.js"} {
		w.noteChange(reg, p)
	}
	if len(w.order) != 0 {
		t.Fatalf("non-page files should not need a check: %v", w.order)
	}
	w.noteChange(reg, "site/css/style.css")
	w.noteChange(reg, "site/about.html")
	w.noteChange(reg, "site/about.html")
	if len(w.order) != 1 || w.order[0] != "site" || len(w.pages["site"]) != 1 {
		t.Fatalf("want one project with one changed page, got %v %v", w.order, w.pages)
	}

	w.noteOwnCheck(reg, `{"path":"site/about.html"}`, tools.Result{Output: "Opened about.html…\n\n2 problems:\n1. [icon] …"})
	if len(w.order) != 1 {
		t.Errorf("a check with problems must not clear the project")
	}
	w.noteOwnCheck(reg, `{"path":"site/about.html"}`, tools.Result{Output: "Opened about.html…\n\nNo problems found: …"})
	if len(w.order) != 0 {
		t.Errorf("the agent's own clean check should clear the project")
	}
}

func TestPageWatchNote(t *testing.T) {
	w := pageWatch{open: []string{"index.html: a", "index.html: b", "index.html: c", "index.html: d"}}
	if got, want := w.note(), "\n\n**Checked in a browser:** 4 problems are still open: index.html: a; index.html: b; index.html: c; and 1 more."; got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	w.checkErr = "Google Chrome did not start in time"
	if got := w.note(); !strings.Contains(got, "the last check couldn't run (Google Chrome did not start in time). The one before it found: index.html: a") {
		t.Errorf("a failed check must keep the earlier problems: %q", got)
	}
	if got := (&pageWatch{}).note(); got != "" {
		t.Errorf("a clean check needs no note, got %q", got)
	}
}

// The mistake a small model made live: it put the fix in a new script.js at
// the project root, which no page loads (the page loads js/script.js).
func TestAutoCheckFlagsAFileNoPageLoads(t *testing.T) {
	needCheckBrowser(t)
	t.Setenv("SPINUI_AUTO_CHECK", "")
	reg, proj := newTestRegistry(t, "site")
	writeManifest(t, proj, "index.html", pageTop+`<p id="msg">Hi</p><script src="js/script.js"></script></body></html>`)
	if err := os.MkdirAll(filepath.Join(proj, "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, proj, "js/script.js", `document.getElementById("msg").textContent = "Hello";`)
	model := &standInModel{turn: func(n int, last string) (string, string, string) {
		if n == 1 {
			return writeCall("site/script.js", `document.body.classList.add("ready");`)
		}
		return "Done.", "", ""
	}}
	srv := model.serve(t)
	answer, _ := runStandIn(t, llm.Config{Provider: "openai", BaseURL: srv.URL, Model: "gpt-4o", APIKey: "test"}, reg, "Add a ready class to the body")

	var feedback string
	for _, last := range model.requests() {
		if strings.Contains(last, "[auto-check]") {
			feedback = last
		}
	}
	if !strings.Contains(feedback, "[not loaded] You changed script.js, but the page loads js/script.js instead") ||
		!strings.Contains(feedback, "then delete_file site/script.js") {
		t.Errorf("the model should hear that script.js is never loaded:\n%s", feedback)
	}
	if !strings.Contains(answer, "script.js is never loaded by a page") {
		t.Errorf("the answer should say so too:\n%s", answer)
	}
}

// Live run 5: the model answered the first check by changing only the page,
// and the next check forgot the script it had written that no page loads.
func TestAutoCheckKeepsAFileNoPageLoadsOpen(t *testing.T) {
	needCheckBrowser(t)
	t.Setenv("SPINUI_AUTO_CHECK", "")
	reg, proj := newTestRegistry(t, "site")
	writeManifest(t, proj, "index.html", pageTop+`<p id="msg">Hi</p><script src="js/script.js"></script></body></html>`)
	if err := os.MkdirAll(filepath.Join(proj, "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, proj, "js/script.js", `document.getElementById("msg").textContent = "Hello";`)
	model := &standInModel{turn: func(n int, last string) (string, string, string) {
		switch n {
		case 1:
			return writeCall("site/script.js", `document.body.classList.add("ready");`)
		case 2:
			return "Done.", "", ""
		case 3:
			return writeCall("site/index.html", pageTop+`<p id="msg">Hello there</p><script src="js/script.js"></script></body></html>`)
		}
		return "Done.", "", ""
	}}
	srv := model.serve(t)
	answer, _ := runStandIn(t, llm.Config{Provider: "openai", BaseURL: srv.URL, Model: "gpt-4o", APIKey: "test"}, reg, "Add a ready class to the body")

	var feedback []string
	for _, last := range model.requests() {
		if strings.Contains(last, "[auto-check]") {
			feedback = append(feedback, last)
		}
	}
	if len(feedback) != 2 {
		t.Fatalf("want the stray script sent back twice, got %d auto-check messages", len(feedback))
	}
	if !strings.Contains(feedback[1], "[not loaded] You changed script.js") {
		t.Errorf("the second check should still name script.js:\n%s", feedback[1])
	}
	if !strings.Contains(answer, "script.js is never loaded by a page") {
		t.Errorf("the answer should say script.js is never loaded:\n%s", answer)
	}
}
