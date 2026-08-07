package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScopedDirPathDefaultsToActiveProject(t *testing.T) {
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	for _, name := range []string{"open-app", "other-app"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	r := &Registry{workspace: ws, runProjectNames: make(map[string]string)}
	r.SetActiveProject("open-app")

	got, err := r.scopedDirPath("")
	if err != nil {
		t.Fatal(err)
	}
	if got != "open-app" {
		t.Fatalf("scopedDirPath(\"\") = %q, want open-app", got)
	}
}

func TestScopedDirPathRejectsOtherProject(t *testing.T) {
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	for _, name := range []string{"open-app", "other-app"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	r := &Registry{workspace: ws, runProjectNames: make(map[string]string)}
	r.SetActiveProject("open-app")

	if _, err := r.scopedDirPath("other-app"); err == nil {
		t.Fatal("expected other-app to be rejected")
	}
	if _, err := r.scopedDirPath("other-app/src"); err == nil {
		t.Fatal("expected other-app/src to be rejected")
	}
}

func TestListDirUsesActiveProjectOnly(t *testing.T) {
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	for _, name := range []string{"open-app", "other-app"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "open-app", "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other-app", "secret.html"), []byte("no"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := &Registry{workspace: ws, runProjectNames: make(map[string]string)}
	r.SetActiveProject("open-app")

	tool := r.listDirTool()
	res := tool.Execute(map[string]any{})
	if res.Error != "" {
		t.Fatalf("list_dir failed: %s", res.Error)
	}
	if !containsAll(res.Output, "index.html") || containsAll(res.Output, "secret.html") {
		t.Fatalf("list_dir output leaked other project: %q", res.Output)
	}
}

func TestDefinitionsHideListProjectsWhenActive(t *testing.T) {
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	r := &Registry{workspace: ws, runProjectNames: make(map[string]string), tools: make(map[string]Tool)}
	r.register(r.listProjectsTool())
	r.register(r.listDirTool())
	r.SetActiveProject("quiz-app")

	defs := r.Definitions()
	for _, def := range defs {
		fn := def["function"].(map[string]any)
		if fn["name"] == "list_projects" {
			t.Fatal("list_projects should be hidden when a project is open")
		}
	}
}

func containsAll(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
