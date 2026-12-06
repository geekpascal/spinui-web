package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"spinui/internal/paths"
)

// The explorer asks every few seconds whether a project's files changed
// outside SpinUI. It sends the sig of the tree it has: while nothing was
// added, removed or renamed the answer is "unchanged" with no tree, and any
// such change gives the new tree and a new sig. Editing a file's contents
// doesn't change the tree.
func TestProjectTreeSaysWhetherItChanged(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	sessionID := "sess-tree-sig"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	proj := filepath.Join(sessionDir, "app")
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(proj, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "<h1>App</h1>")
	write("src/main.js", "console.log(1)")

	s := New("0")
	type answer struct {
		Tree      []treeNode `json:"tree"`
		Sig       string     `json:"sig"`
		Unchanged bool       `json:"unchanged"`
	}
	ask := func(since string) answer {
		t.Helper()
		url := "/api/project/tree?session=" + sessionID + "&project=app"
		if since != "" {
			url += "&since=" + since
		}
		rec := httptest.NewRecorder()
		s.handleProjectTree(rec, httptest.NewRequest(http.MethodGet, url, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", url, rec.Code, rec.Body.String())
		}
		var a answer
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a
	}

	first := ask("")
	if first.Sig == "" || len(first.Tree) != 3 || first.Unchanged {
		t.Fatalf("the first answer: %+v, want the tree (src, index.html, src/main.js) and a sig", first)
	}
	if a := ask(first.Sig); !a.Unchanged || a.Tree != nil || a.Sig != first.Sig {
		t.Fatalf("asked again with nothing changed: %+v, want unchanged and no tree", a)
	}

	write("src/main.js", "console.log(2)")
	if a := ask(first.Sig); !a.Unchanged {
		t.Errorf("a file's contents changing changed the tree: %+v", a)
	}

	for _, change := range []struct {
		what string
		do   func()
		want string
	}{
		{"a file added", func() { write("notes.md", "# Notes") }, "notes.md"},
		{"a file renamed", func() {
			if err := os.Rename(filepath.Join(proj, "notes.md"), filepath.Join(proj, "todo.md")); err != nil {
				t.Fatal(err)
			}
		}, "todo.md"},
		{"a folder added", func() {
			if err := os.Mkdir(filepath.Join(proj, "docs"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "docs"},
	} {
		before := ask("").Sig
		change.do()
		a := ask(before)
		if a.Unchanged || a.Sig == before {
			t.Errorf("%s: the answer says unchanged (%+v)", change.what, a)
			continue
		}
		found := false
		for _, n := range a.Tree {
			found = found || n.Path == change.want
		}
		if !found {
			t.Errorf("%s: the new tree lacks %s: %+v", change.what, change.want, a.Tree)
		}
	}
}
