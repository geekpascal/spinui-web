package agent

import "testing"

// A file tool's path is credited to the project the tools write it to. The
// terminal UI writes bare paths ("note.txt", "src/app.go") into the open
// folder; reading the project off the path's first segment missed them, so a
// turn there never counted as a change and SpinUI's own repositories got no
// commit.
func TestTrackProjectFollowsTheToolsRouting(t *testing.T) {
	reg, _ := newTestRegistry(t, "app")
	reg.SetActiveProject("app")
	a := &Agent{tools: reg}

	for _, tc := range []struct{ path, want string }{
		{"note.txt", "app"},
		{"src/main.go", "app"}, // "src" is not a project: it is a folder of the open one
		{"app/index.html", "app"},
	} {
		got := map[string]bool{}
		a.trackProject(got, tc.path)
		if len(got) != 1 || !got[tc.want] {
			t.Errorf("trackProject(%q) = %v, want {%s}", tc.path, got, tc.want)
		}
	}

	// With no project open, a new top-level folder is a new project.
	reg.SetActiveProject("")
	got := map[string]bool{}
	a.trackProject(got, "todo/index.html")
	if !got["todo"] {
		t.Errorf("trackProject(todo/index.html) with nothing open = %v, want {todo}", got)
	}
}
