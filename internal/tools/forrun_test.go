package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Runs in two agent tabs at once each have a registry of their own: a
// project, tools and undo stack of their own, on the session's workspace
// and git service.
func TestRunRegistriesKeepTheirOwnProject(t *testing.T) {
	withDataDir(t)
	base, err := NewRegistry("sess")
	if err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"one", "two"} {
		dir, _ := base.ProjectAbsPath(project)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a, b := base.ForRun(nil), base.ForRun(nil)
	a.SetActiveProject("one")
	b.SetActiveProject("two")
	if a.ActiveProjectName() != "one" || b.ActiveProjectName() != "two" || base.ActiveProjectName() != "" {
		t.Fatalf("projects: a %q, b %q, the session's %q", a.ActiveProjectName(), b.ActiveProjectName(), base.ActiveProjectName())
	}
	if a.Git() != base.Git() || a.WorkspaceRoot() != base.WorkspaceRoot() {
		t.Error("a run's registry has a git service or workspace of its own")
	}

	// Each run's tools write into its own project.
	for _, r := range []*Registry{a, b} {
		if res := r.Run("write_file", `{"path":"notes.txt","content":"from `+r.ActiveProjectName()+`\n"}`); res.Error != "" {
			t.Fatalf("writing in %s: %s", r.ActiveProjectName(), res.Error)
		}
	}
	for _, project := range []string{"one", "two"} {
		dir, _ := base.ProjectAbsPath(project)
		got, _ := os.ReadFile(filepath.Join(dir, "notes.txt"))
		if string(got) != "from "+project+"\n" {
			t.Errorf("%s/notes.txt is %q", project, got)
		}
	}

	// Undo takes back the run's own change only.
	for _, r := range []*Registry{a, b} {
		if res := r.Run("write_file", `{"path":"`+r.ActiveProjectName()+`/undo.txt","content":"x"}`); res.Error != "" {
			t.Fatalf("writing in %s: %s", r.ActiveProjectName(), res.Error)
		}
	}
	if res := a.Run("undo", `{}`); res.Error != "" {
		t.Fatalf("undo: %s", res.Error)
	}
	for project, want := range map[string]bool{"one": false, "two": true} {
		dir, _ := base.ProjectAbsPath(project)
		if _, err := os.Stat(filepath.Join(dir, "undo.txt")); (err == nil) != want {
			t.Errorf("after a's undo, %s/undo.txt there: %v, want %v", project, err == nil, want)
		}
	}

	// An undo stack handed on to the tab's next run keeps working.
	next := base.ForRun(b.undo)
	next.SetActiveProject("two")
	if res := next.Run("undo", `{}`); res.Error != "" || !strings.Contains(res.Output, "two/undo.txt") {
		t.Errorf("undo in b's next run: %+v", res)
	}
}

// Saved states are named by time and a random part, so two saved at once
// don't take the same name.
func TestSavedStateNamesDontRepeat(t *testing.T) {
	seen := map[string]bool{}
	for range 2000 {
		name := refStamp()
		if seen[name] {
			t.Fatalf("%s came up twice", name)
		}
		seen[name] = true
	}
}
