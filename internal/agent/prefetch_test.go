package agent

import (
	"strings"
	"testing"
)

type fakeProbe map[string]string

func (f fakeProbe) ReadFile(path string) (string, bool) {
	s, ok := f[path]
	return s, ok
}

func TestDetectProjectType(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		project string
		files   fakeProbe
		want    projectType
	}{
		{"empty project unknown", "", fakeProbe{}, projUnknown},
		{"go mod", "p", fakeProbe{"p/go.mod": "module p"}, projGo},
		{"package json", "p", fakeProbe{"p/package.json": "{}"}, projNode},
		{"requirements", "p", fakeProbe{"p/requirements.txt": "flask"}, projPython},
		{"pyproject", "p", fakeProbe{"p/pyproject.toml": "[project]"}, projPython},
		{"static html", "p", fakeProbe{"p/index.html": "<html>"}, projStatic},
		{"no markers", "p", fakeProbe{}, projUnknown},
	}
	for _, c := range cases {
		if got := detectProjectType(c.files, c.project); got != c.want {
			t.Errorf("%s: detectProjectType = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestWarmList(t *testing.T) {
	t.Parallel()

	t.Run("no project", func(t *testing.T) {
		items := warmList("")
		if len(items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(items))
		}
		if items[0].name != "list_dir" || items[1].name != "list_projects" {
			t.Errorf("unexpected items: %+v", items)
		}
	})

	t.Run("with project", func(t *testing.T) {
		items := warmList("myapp")
		if len(items) != 8 {
			t.Fatalf("expected 8 items, got %d", len(items))
		}
		if items[0].name != "list_dir" || !strings.Contains(items[0].args, "myapp") {
			t.Errorf("first item = %+v, want list_dir of myapp", items[0])
		}
		seen := map[string]bool{}
		for _, it := range items {
			seen[it.name] = true
		}
		if !seen["read_file"] || !seen["git_history"] {
			t.Errorf("expected read_file and git_history in warm list: %+v", items)
		}
		// Marker files must be scoped to the project.
		joined := ""
		for _, it := range items {
			joined += it.args
		}
		for _, marker := range []string{"myapp/go.mod", "myapp/package.json", "myapp/requirements.txt", "myapp/.spinui/plan.md"} {
			if !strings.Contains(joined, marker) {
				t.Errorf("warm list missing %s", marker)
			}
		}
	})
}
