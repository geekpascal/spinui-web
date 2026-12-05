package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/browser"
)

func TestPlanSnapshotSavesAPictureAndItsLine(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := NewRegistry("plan-snapshot-test-" + t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(reg.WorkspaceRoot())
	projDir, err := reg.ProjectAbsPath("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg.SetActiveProject("demo")

	type shot struct {
		site, page, pageURL string
		mobile              bool
	}
	var shots []shot
	saved := planShot
	defer func() { planShot = saved }()
	planShot = func(_ context.Context, _ *Registry, site, page, pageURL string, vp browser.Viewport) ([]byte, string, error) {
		shots = append(shots, shot{site, page, pageURL, vp.Mobile})
		if site == "https://down.example" {
			return nil, "", errors.New("no answer")
		}
		return []byte("\xff\xd8jpeg"), "Linear — Plan and build", nil
	}

	// A website, named by its title.
	res := reg.Run("manage_plan", `{"action":"snapshot","url":"linear.app"}`)
	if res.Error != "" {
		t.Fatalf("snapshot: %s", res.Error)
	}
	if len(shots) != 1 || shots[0].site != "https://linear.app" || shots[0].mobile {
		t.Fatalf("shots %+v", shots)
	}
	line := "![Linear — Plan and build](plan/linear-plan-and-build.jpg)"
	if !strings.Contains(res.Output, line) {
		t.Fatalf("the output doesn't give the line for the plan:\n%s", res.Output)
	}
	if len(res.Images) != 1 || !strings.HasPrefix(res.Images[0].DataURL, "data:image/jpeg;base64,") {
		t.Fatalf("images %+v", res.Images)
	}
	if data, err := os.ReadFile(filepath.Join(projDir, ".spinui", "plan", "linear-plan-and-build.jpg")); err != nil || string(data) != "\xff\xd8jpeg" {
		t.Fatalf("the picture wasn't saved: %v", err)
	}

	// The same caption again gets a name of its own.
	res = reg.Run("manage_plan", `{"action":"snapshot","url":"https://linear.app","caption":"Linear — Plan and build"}`)
	if !strings.Contains(res.Output, "(plan/linear-plan-and-build-2.jpg)") {
		t.Fatalf("a second snapshot overwrote the first:\n%s", res.Output)
	}

	// A page served on this computer is the project's, at phone size.
	res = reg.Run("manage_plan", `{"action":"snapshot","url":"http://localhost:5173/pricing","size":"phone","caption":"Pricing"}`)
	if res.Error != "" {
		t.Fatalf("local snapshot: %s", res.Error)
	}
	last := shots[len(shots)-1]
	if last.site != "" || last.pageURL != "http://localhost:5173/pricing" || !last.mobile {
		t.Fatalf("a localhost url was taken as %+v", last)
	}
	if !strings.Contains(res.Output, "![Pricing](plan/pricing.jpg)") {
		t.Fatalf("output:\n%s", res.Output)
	}

	// A page of the project, named by its caption (phone) when it has none.
	res = reg.Run("manage_plan", `{"action":"snapshot","page":"index.html","size":"mobile"}`)
	if last := shots[len(shots)-1]; last.page != "index.html" || !last.mobile {
		t.Fatalf("page snapshot taken as %+v", last)
	}
	if !strings.Contains(res.Output, "(phone)](plan/linear-plan-and-build-phone.jpg)") {
		t.Fatalf("output:\n%s", res.Output)
	}

	// A failure says so, and saves nothing.
	res = reg.Run("manage_plan", `{"action":"snapshot","url":"https://down.example"}`)
	if !strings.Contains(res.Error, "no answer") {
		t.Fatalf("a failed snapshot gave %+v", res)
	}
	entries, _ := os.ReadDir(filepath.Join(projDir, ".spinui", "plan"))
	if len(entries) != 4 {
		t.Fatalf("%d files in .spinui/plan, want 4", len(entries))
	}
}

func TestSnapshotNames(t *testing.T) {
	dir := t.TempDir()
	for label, want := range map[string]string{
		"Stripe | Pricing":      "stripe-pricing.jpg",
		"   ":                   "snapshot.jpg",
		"Ünïcode only ✨":        "n-code-only.jpg",
		strings.Repeat("a", 80): strings.Repeat("a", 48) + ".jpg",
	} {
		if got := snapshotName(dir, label); got != want {
			t.Errorf("snapshotName(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestWritePlanKeepsThePlanAndItsProgress(t *testing.T) {
	dir := t.TempDir()
	if err := WritePlan(dir, "# P\n- [x] one\n- [ ] two\n"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".spinui", "plan.md"))
	if err != nil || !strings.Contains(string(data), "- [ ] two") {
		t.Fatalf("plan.md: %v %q", err, data)
	}
	if _, err := os.Stat(filepath.Join(dir, ".spinui", "plan.json")); err != nil {
		t.Fatalf("plan.json: %v", err)
	}
}
