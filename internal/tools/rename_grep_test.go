package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenameProject(t *testing.T) {
	dir := t.TempDir()
	w := &Workspace{Root: dir, rootAbs: dir}

	project := filepath.Join(dir, "quiz-app")
	if err := os.MkdirAll(filepath.Join(project, "js"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "index.html"), []byte(`<title>quiz-app</title>`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := w.RenameProject("quiz-app", "qtest"); err != nil {
		t.Fatal(err)
	}
	if w.ProjectExists("quiz-app") {
		t.Fatal("old project should not exist")
	}
	if !w.ProjectExists("qtest") {
		t.Fatal("renamed project should exist")
	}
}

func TestGrepFiles(t *testing.T) {
	dir := t.TempDir()
	w := &Workspace{Root: dir, rootAbs: dir}

	project := filepath.Join(dir, "demo-app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "index.html"), []byte("Hello demo-app\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := &Registry{workspace: w, tools: make(map[string]Tool), runProjectNames: make(map[string]string)}
	r.register(r.grepFilesTool())

	result := r.Run("grep_files", `{"pattern":"demo-app"}`)
	if result.Error != "" {
		t.Fatalf("grep failed: %s", result.Error)
	}
	if !strings.Contains(result.Output, "demo-app/index.html") {
		t.Fatalf("expected match in output, got %q", result.Output)
	}
}

func TestGrepFilesIgnoreCase(t *testing.T) {
	dir := t.TempDir()
	w := &Workspace{Root: dir, rootAbs: dir}

	project := filepath.Join(dir, "demo-app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "index.html"), []byte("Hello DEMO-APP\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := &Registry{workspace: w, tools: make(map[string]Tool), runProjectNames: make(map[string]string)}
	r.register(r.grepFilesTool())

	result := r.Run("grep_files", `{"pattern":"demo-app","ignore_case":true}`)
	if result.Error != "" {
		t.Fatalf("grep failed: %s", result.Error)
	}
	if !strings.Contains(result.Output, "demo-app/index.html") {
		t.Fatalf("expected case-insensitive match, got %q", result.Output)
	}
}

func TestGrepFilesRegex(t *testing.T) {
	dir := t.TempDir()
	w := &Workspace{Root: dir, rootAbs: dir}

	project := filepath.Join(dir, "demo-app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "app.js"), []byte("const total = 42;\nconst count = 7;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := &Registry{workspace: w, tools: make(map[string]Tool), runProjectNames: make(map[string]string)}
	r.register(r.grepFilesTool())

	result := r.Run("grep_files", `{"pattern":"\\bcount\\b","regex":true}`)
	if result.Error != "" {
		t.Fatalf("grep failed: %s", result.Error)
	}
	if !strings.Contains(result.Output, "demo-app/app.js:2:") {
		t.Fatalf("expected regex word match, got %q", result.Output)
	}
	if strings.Contains(result.Output, "total") {
		t.Fatalf("regex should not match total, got %q", result.Output)
	}
}
