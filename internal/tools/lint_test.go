package tools

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLintHTMLEmptyTagDoesNotPanic(t *testing.T) {
	cases := []string{
		"<>",
		"< >",
		"<></>",
		"<div><></div>",
		"<>\n<div></div>",
		"<img src=x>",
		"<!DOCTYPE html><html><body></body></html>",
		"<div class=\"x\"></div>",
	}
	for _, content := range cases {
		result := lintHTML(content, "index.html")
		if strings.Contains(content, "<>") || strings.Contains(content, "< >") {
			if result.Error == "" && !strings.Contains(result.Output, "empty") {
				t.Errorf("lintHTML(%q) should report an empty tag, got %q", content, result.Output)
			}
		}
	}
}

// The file tools take a path inside the open project without its folder
// ("styles.css"). The lint that runs after each edit gets that same path, so
// it has to find the same file.
func TestLintFindsABarePathInTheOpenProject(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	r.tools = map[string]Tool{}
	r.register(r.lintCodeTool())
	writeSeed(t, dir, "kitebird/styles.css", "body { color: red; }\n")
	r.SetActiveProject("kitebird")

	if res := r.EditFile("styles.css", "color: red", "color: blue", false); res.Error != "" {
		t.Fatalf("edit failed: %s", res.Error)
	}
	tracker := NewLintTracker()
	tracker.RecordMutation("styles.css")
	results := RunLintOnMutations(r, tracker)
	if len(results) != 1 || !results[0].Clean {
		t.Fatalf("the lint after the edit should find kitebird/styles.css: %+v", results)
	}

	lint, _ := r.Get("lint_code")
	if res := lint.Execute(map[string]any{"path": "styles.css"}); res.Error != "" {
		t.Fatalf("lint_code styles.css: %s", res.Error)
	}
	if res := lint.Execute(map[string]any{"path": "kitebird/styles.css"}); res.Error != "" {
		t.Fatalf("lint_code kitebird/styles.css: %s", res.Error)
	}
}

func TestLintRefusesPathsOutsideTheWorkspace(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	r.tools = map[string]Tool{}
	r.register(r.lintCodeTool())
	writeSeed(t, dir, "kitebird/styles.css", "body { color: red; }\n")
	outside := t.TempDir()
	writeSeed(t, outside, "secret.css", "body { color: red; }\n")
	rel, err := filepath.Rel(dir, filepath.Join(outside, "secret.css"))
	if err != nil {
		t.Fatal(err)
	}
	lint, _ := r.Get("lint_code")
	for _, active := range []string{"", "kitebird"} {
		r.SetActiveProject(active)
		for _, p := range []string{rel, filepath.Join(outside, "secret.css")} {
			if res := lint.Execute(map[string]any{"path": p}); res.Error == "" {
				t.Errorf("with project %q open, lint_code %s should be refused, got %q", active, p, res.Output)
			}
		}
	}
}
