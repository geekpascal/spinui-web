package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSplitIntoChunks(t *testing.T) {
	t.Parallel()

	short := "hello"
	if chunks := splitIntoChunks(short, 6000); len(chunks) != 1 || chunks[0] != short {
		t.Fatalf("expected single chunk, got %#v", chunks)
	}

	var b strings.Builder
	for i := 0; i < 8000; i++ {
		b.WriteString("x")
	}
	long := b.String()
	chunks := splitIntoChunks(long, 6000)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	rejoined := strings.Join(chunks, "")
	if rejoined != long {
		t.Fatalf("chunks lost data: got %d bytes, want %d", len(rejoined), len(long))
	}
	for _, c := range chunks[:len(chunks)-1] {
		if len(c) > 6000 {
			t.Fatalf("chunk exceeds max: %d", len(c))
		}
	}

	liney := strings.Repeat("line\n", 3000)
	chunks = splitIntoChunks(liney, 6000)
	rejoined = strings.Join(chunks, "")
	if rejoined != liney {
		t.Fatal("line-aware chunks lost data")
	}
}

func TestWriteFileAutoLargeContent(t *testing.T) {
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	r := &Registry{workspace: ws, runProjectNames: make(map[string]string)}

	content := strings.Repeat("a", 22737)
	result := r.WriteFileAuto("big-app/index.html", content)
	if result.Error != "" {
		t.Fatalf("WriteFileAuto failed: %s", result.Error)
	}
	if !strings.Contains(result.Output, "auto-split") {
		t.Fatalf("expected auto-split note in output, got %q", result.Output)
	}

	abs := filepath.Join(dir, "big-app", "index.html")
	data, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != content {
		t.Fatalf("file content mismatch: got %d bytes, want %d", len(data), len(content))
	}
}

func TestAppendFileAutoLargeContent(t *testing.T) {
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	r := &Registry{workspace: ws, runProjectNames: make(map[string]string)}

	seed := "<!-- head -->\n"
	if err := os.MkdirAll(filepath.Join(dir, "big-app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "big-app", "index.html"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}

	appendContent := strings.Repeat("b", 22737)
	result := r.AppendFileAuto("big-app/index.html", appendContent)
	if result.Error != "" {
		t.Fatalf("AppendFileAuto failed: %s", result.Error)
	}

	abs := filepath.Join(dir, "big-app", "index.html")
	data, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	want := seed + appendContent
	if string(data) != want {
		t.Fatalf("append mismatch: got %d bytes, want %d", len(data), len(want))
	}
}

func TestMapProjectPathUsesActiveProject(t *testing.T) {
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	if err := os.MkdirAll(filepath.Join(dir, "quiz-app"), 0o755); err != nil {
		t.Fatal(err)
	}

	r := &Registry{workspace: ws, runProjectNames: make(map[string]string)}
	r.SetActiveProject("quiz-app")

	mapped, note, err := r.mapProjectPath("qtester-ai/index.html")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mapped != "quiz-app/index.html" {
		t.Fatalf("expected quiz-app/index.html, got %q", mapped)
	}
	if note == "" {
		t.Fatal("expected steering note")
	}
}
