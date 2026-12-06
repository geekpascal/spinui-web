package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const checkPlan = "# Saved searches\n\n" +
	"```html title=\"Sidebar\"\n<aside>- [ ] not a step, inside a mockup</aside>\n```\n\n" +
	"## Steps\n### Phase 1: Data\n- [x] Add the `saved` flag\n- [ ] Write its migration.\n" +
	"### Phase 2: Sidebar\n- [ ] List saved searches\n* [ ] Show an empty state\n"

// manage_plan's check ticks finished steps in place, so the agent doesn't
// have to resend the whole plan (mockups and all) to tick a box.
func TestManagePlanCheckTicksSteps(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := NewRegistry("plan-check-test-" + t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(reg.WorkspaceRoot())
	projDir, err := reg.ProjectAbsPath("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(projDir, ".spinui"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg.SetActiveProject("demo")
	planPath := filepath.Join(projDir, ".spinui", "plan.md")
	if err := os.WriteFile(planPath, []byte(checkPlan), 0o644); err != nil {
		t.Fatal(err)
	}

	// By text, leaving out case, markdown and a closing full stop.
	res := reg.managePlan(context.Background(), map[string]any{"action": "check",
		"steps": []any{"write its MIGRATION", "list `saved` searches"}})
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	want := strings.NewReplacer("- [ ] Write its migration.", "- [x] Write its migration.",
		"- [ ] List saved searches", "- [x] List saved searches").Replace(checkPlan)
	if res.Output != want {
		t.Fatalf("the plan after check:\n%s\nwant:\n%s", res.Output, want)
	}
	if data, _ := os.ReadFile(planPath); string(data) != want {
		t.Fatalf("plan.md after check:\n%s", data)
	}

	// A name that matches no step changes nothing, and the error lists the
	// steps still open so the next call can name them.
	res = reg.managePlan(context.Background(), map[string]any{"action": "check",
		"steps": []any{"Show an empty state", "Deploy it"}})
	if !strings.Contains(res.Error, `"Deploy it"`) || !strings.Contains(res.Error, "- Show an empty state") {
		t.Fatalf("a step that isn't in the plan: %+v", res)
	}
	if data, _ := os.ReadFile(planPath); string(data) != want {
		t.Fatalf("a failed check changed plan.md:\n%s", data)
	}

	// By number, counting the checklist from 1; the mockup's box isn't a step.
	res = reg.managePlan(context.Background(), map[string]any{"action": "check", "steps": []any{"4"}})
	if res.Error != "" || !strings.Contains(res.Output, "* [x] Show an empty state") ||
		!strings.Contains(res.Output, "- [ ] not a step, inside a mockup") {
		t.Fatalf("checking step 4: %+v", res)
	}

	if res := reg.managePlan(context.Background(), map[string]any{"action": "check"}); res.Error == "" {
		t.Fatal("check with no steps should say what it needs")
	}
}
