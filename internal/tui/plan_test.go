package tui

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"spinui/internal/localrun"
	"spinui/internal/planview"
)

const richPlan = "# Pricing page\n\n" +
	"## Overview\nA pricing page for small teams.\n\n" +
	"## Design direction\nCalm and bright. Ink #0F172A · Accent #6366F1\nType: Inter, Fraunces\n\n" +
	"```mermaid\nflowchart LR\n  A[Visit] --> B{Pick a plan}\n  B --> C[Checkout]\n```\n\n" +
	"## Mockups\n```html title=\"Hero\"\n<section><h1>Simple pricing</h1></section>\n```\n\n" +
	"![Stripe's page](plan/stripe.jpg)\n\n" +
	"## Steps\n### Build\n- [x] Lay out the tiers\n- [ ] Wire checkout\n### Ship\n- [ ] Test on a phone\n"

// waitPlan shows a plan waiting for the user's OK, as the agent asks for it.
func waitPlan(t *testing.T, m *model, md string) *approvalRequest {
	t.Helper()
	t.Cleanup(m.closePlanPage)
	req := &approvalRequest{kind: approvePlan, plan: md, resp: make(chan approvalResponse, 1)}
	m.Update(approvalMsg{req: req})
	return req
}

func answer(t *testing.T, req *approvalRequest) approvalResponse {
	t.Helper()
	select {
	case r := <-req.resp:
		return r
	case <-time.After(2 * time.Second):
		t.Fatal("the plan wasn't answered")
	}
	return approvalResponse{}
}

func TestPlanCardShowsTheWholePlan(t *testing.T) {
	m := newTestModel(t)
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 120}) // tall enough for the whole card
	waitPlan(t, m, richPlan)
	v := view(m)
	for _, want := range []string{
		"PROPOSED PLAN", "Pricing page", "A pricing page for small teams.", "Calm and bright.",
		"Ink", "#0F172A", "Accent", "Inter · Fraunces", // swatches and type
		"Visit", "Pick a plan", "Checkout", "┌", // the diagram, drawn
		"Hero", "live HTML mockup", "Stripe's page", "plan/stripe.jpg",
		"Build", "1/2", "Ship", "0/1", "Lay out the tiers", "Test on a phone",
		"2 phases · 3 steps · 1 diagram · 1 mockup · 1 snapshot · 1 done",
		"Open the plan", "http://127.0.0.1:",
		"e edit", "o open in browser",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("the plan card lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "```") || strings.Contains(v, "<section>") || strings.Contains(v, "Type: Inter") {
		t.Errorf("the card shows the plan's source:\n%s", v)
	}
	// The next step to do is marked.
	if !strings.Contains(v, "▸ Wire checkout") {
		t.Errorf("the next step isn't marked:\n%s", v)
	}
}

func TestPlanCardFitsANarrowTerminal(t *testing.T) {
	m := newTestModel(t)
	r := m.r
	link := "http://127.0.0.1:51234/p/0123456789abcdef01234567/"
	for _, width := range []int{40, 60, 100} {
		card := r.drawPlan(richPlan, width, true)
		if width > len(link)+2 { // a web address is never cut, or a click wouldn't open it
			card += "\n" + planLink(link, width)
		}
		for _, line := range strings.Split(card, "\n") {
			if w := lipgloss.Width(line); w > width {
				t.Errorf("at width %d a line is %d wide: %q", width, w, ansi.Strip(line))
			}
		}
	}
}

func TestPlanApprovedInTheBrowser(t *testing.T) {
	m := newTestModel(t)
	req := waitPlan(t, m, richPlan)
	edited := strings.Replace(richPlan, "Wire checkout", "Wire Stripe checkout", 1)
	m.Update(planDecisionMsg{planview.Decision{Approve: true, Plan: edited}})
	r := answer(t, req)
	if !r.approved || localrun.PlanContent(r.args) != strings.TrimSpace(edited) {
		t.Fatalf("approving in the browser sent %+v", r)
	}
	if _, waiting := m.plans.pending(); waiting {
		t.Fatal("the page still shows the plan as waiting")
	}
	if v := view(m); !strings.Contains(v, "You approved the plan in the browser.") || !strings.Contains(v, "Wire Stripe checkout") {
		t.Fatalf("the transcript doesn't show it:\n%s", v)
	}
	// A second answer from a stale page changes nothing.
	m.Update(planDecisionMsg{planview.Decision{Approve: true, Plan: richPlan}})
}

func TestChangesRequestedInTheBrowser(t *testing.T) {
	m := newTestModel(t)
	req := waitPlan(t, m, richPlan)
	m.Update(planDecisionMsg{planview.Decision{Plan: richPlan, Notes: "Add an annual toggle"}})
	r := answer(t, req)
	if r.approved || !strings.HasSuffix(localrun.PlanContent(r.args), "## User-requested changes\nAdd an annual toggle") {
		t.Fatalf("changes sent %+v", r)
	}
	if v := view(m); !strings.Contains(v, "Add an annual toggle") {
		t.Fatalf("the request isn't in the transcript:\n%s", v)
	}
}

func TestPlanEditedInTheBrowserOrEditorIsWhatGetsBuilt(t *testing.T) {
	m := newTestModel(t)
	req := waitPlan(t, m, richPlan)

	revised := strings.Replace(richPlan, "# Pricing page", "# Pricing page, annual too", 1)
	m.plans.set(revised) // as the page's Revise does
	m.Update(planRevisedMsg{revised})
	if v := view(m); req.block == nil || !strings.Contains(req.block.text, "Pricing page, annual too") || !strings.Contains(v, "You changed the plan in the browser") {
		t.Fatalf("the card doesn't show the browser's edit:\n%s", v)
	}

	edited := revised + "- [ ] Add FAQ\n"
	m.Update(planEditedMsg{md: edited + "\n\n"})
	if v := view(m); !strings.Contains(v, "Add FAQ") || !strings.Contains(v, "Plan updated from your editor") {
		t.Fatalf("the card doesn't show the editor's edit:\n%s", v)
	}
	if md, _ := m.plans.pending(); md != strings.TrimSpace(edited) {
		t.Fatalf("the page shows %q", md)
	}
	m.Update(planEditedMsg{md: edited})
	if v := view(m); !strings.Contains(v, "The plan is unchanged.") {
		t.Fatalf("an unchanged edit isn't said:\n%s", v)
	}

	m.Update(key("y"))
	if r := answer(t, req); !r.approved || localrun.PlanContent(r.args) != strings.TrimSpace(edited) {
		t.Fatalf("y built %+v", r)
	}
}

func TestPlanKeysEditAndOpen(t *testing.T) {
	m := newTestModel(t)
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "nano -w")
	if ed := editorCommand(); len(ed) != 2 || ed[0] != "nano" {
		t.Fatalf("editor %v", ed)
	}
	var opened []string
	m.opts.OpenURL = func(u string) bool { opened = append(opened, u); return true }
	waitPlan(t, m, richPlan)

	if _, cmd := m.Update(key("e")); cmd == nil {
		t.Fatal("e doesn't open the plan in the editor")
	}
	m.Update(key("o"))
	if len(opened) != 1 || opened[0] != m.planSrv.URL() {
		t.Fatalf("o opened %v", opened)
	}
	if m.pending == nil {
		t.Fatal("e or o answered the plan")
	}
}

// The page's buttons reach the TUI: approving on the page builds the plan.
func TestThePlanPageAnswersThePlan(t *testing.T) {
	m := newTestModel(t)
	req := waitPlan(t, m, richPlan)
	url := m.planPageURL()
	if url == "" {
		t.Fatal("the plan page didn't start")
	}

	resp, err := http.Get(url + "api/plan")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), `"status":"waiting"`) || !strings.Contains(string(body), "Pricing page") {
		t.Fatalf("the page sees %s", body)
	}

	post, _ := http.NewRequest("POST", url+"api/decide", strings.NewReader(`{"action":"approve"}`))
	post.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(post)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("approve got %d", resp.StatusCode)
	}
	sender := m.out.(*fakeSender)
	select {
	case msg := <-sender.msgs:
		m.Update(msg)
	case <-time.After(2 * time.Second):
		t.Fatal("the page's answer didn't reach the TUI")
	}
	if r := answer(t, req); !r.approved || localrun.PlanContent(r.args) != strings.TrimSpace(richPlan) {
		t.Fatalf("the page's approve sent %+v", r)
	}

	// After the OK, the page shows the saved plan, not a waiting one.
	resp, err = http.Get(url + "api/plan")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(body), `"status":"waiting"`) {
		t.Fatalf("the page still waits: %s", body)
	}
}

// The page shows the snapshots manage_plan saves: in the project the agent
// works in.
func TestThePlanPageServesTheProjectsSnapshots(t *testing.T) {
	m := newTestModel(t)
	waitPlan(t, m, richPlan)
	reg := m.sess.Registry
	want, err := reg.ProjectAbsPath(reg.ActiveProjectName())
	if err != nil || m.planDir() != want {
		t.Fatalf("the page reads %q, the agent writes to %q (%v)", m.planDir(), want, err)
	}
	dir := filepath.Join(m.planDir(), ".spinui", "plan")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stripe.jpg"), []byte("\xff\xd8jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(m.planPageURL() + "file?path=plan/stripe.jpg")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the snapshot got %d", resp.StatusCode)
	}
}

// Once the agent stops with steps left, the plan page says the plan is
// paused, not still building, as the IDE's Plan tab does.
func TestThePlanPageSaysWhenTheBuildIsPaused(t *testing.T) {
	m := newTestModel(t)
	dir := filepath.Join(m.planDir(), ".spinui")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plan.md"), []byte(richPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	url := m.planPageURL()
	if url == "" {
		t.Fatal("the plan page didn't start")
	}
	paused := func() bool {
		t.Helper()
		resp, err := http.Get(url + "api/plan")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var st struct {
			Status string `json:"status"`
			Paused bool   `json:"paused"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&st); err != nil || st.Status != "saved" {
			t.Fatalf("the page sees status %q (%v), want the saved plan", st.Status, err)
		}
		return st.Paused
	}

	if !paused() {
		t.Errorf("with no agent at work, the page doesn't say the plan is paused")
	}
	m.runID, m.running = 1, true
	m.plans.setBuilding(true) // as startRun does
	if paused() {
		t.Errorf("while the agent is at work, the page says the plan is paused")
	}
	m.finishRun(runDoneMsg{run: m.runID})
	if !paused() {
		t.Errorf("after the agent stopped with steps left, the page doesn't say the plan is paused")
	}
}
