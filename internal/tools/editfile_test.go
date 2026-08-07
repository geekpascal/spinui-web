package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func newEditTestRegistry(t *testing.T) (*Registry, string) {
	t.Helper()
	dir := t.TempDir()
	ws := &Workspace{Root: dir, rootAbs: dir}
	r := &Registry{
		workspace:       ws,
		runProjectNames: make(map[string]string),
		undo:            NewUndoService(dir),
	}
	return r, dir
}

func writeSeed(t *testing.T, dir, rel, content string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFileContent(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestEditFileExactMatch(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/index.html", "<title>Old Title</title>\n<body>hi</body>\n")

	res := r.EditFile("app/index.html", "<title>Old Title</title>", "<title>New Title</title>", false)
	if res.Error != "" {
		t.Fatalf("edit failed: %s", res.Error)
	}
	got := readFileContent(t, dir, "app/index.html")
	want := "<title>New Title</title>\n<body>hi</body>\n"
	if got != want {
		t.Fatalf("content mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestEditFileAmbiguousMatchRejected(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/main.js", "const x = 1;\nconst x = 1;\n")

	res := r.EditFile("app/main.js", "const x = 1;", "const x = 2;", false)
	if res.Error == "" {
		t.Fatal("expected ambiguous-match error, got success")
	}
	// File must be unchanged.
	if got := readFileContent(t, dir, "app/main.js"); got != "const x = 1;\nconst x = 1;\n" {
		t.Fatalf("file should be unchanged on ambiguous match, got %q", got)
	}
}

func TestEditFileReplaceAll(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/main.js", "foo();\nfoo();\nbar();\n")

	res := r.EditFile("app/main.js", "foo();", "baz();", true)
	if res.Error != "" {
		t.Fatalf("edit failed: %s", res.Error)
	}
	got := readFileContent(t, dir, "app/main.js")
	want := "baz();\nbaz();\nbar();\n"
	if got != want {
		t.Fatalf("replace_all mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestEditFileDeletion(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/style.css", "a{}\n.debug{outline:1px solid red}\nb{}\n")

	res := r.EditFile("app/style.css", ".debug{outline:1px solid red}\n", "", false)
	if res.Error != "" {
		t.Fatalf("edit failed: %s", res.Error)
	}
	got := readFileContent(t, dir, "app/style.css")
	want := "a{}\nb{}\n"
	if got != want {
		t.Fatalf("deletion mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestEditFileNotFound(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/index.html", "<h1>Hello</h1>\n")

	res := r.EditFile("app/index.html", "does not exist", "x", false)
	if res.Error == "" {
		t.Fatal("expected not-found error")
	}
}

func TestEditFileMissingFile(t *testing.T) {
	r, _ := newEditTestRegistry(t)
	res := r.EditFile("app/missing.html", "x", "y", false)
	if res.Error == "" {
		t.Fatal("expected error for missing file")
	}
}

func TestEditFileEmptyOldStr(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/index.html", "hi\n")
	res := r.EditFile("app/index.html", "", "y", false)
	if res.Error == "" {
		t.Fatal("expected error for empty old_str")
	}
}

func TestEditFileFuzzyIndentationMatch(t *testing.T) {
	// File uses tabs; the model supplies the snippet with spaces.
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/main.go", "func main() {\n\tprintln(\"old\")\n}\n")

	res := r.EditFile("app/main.go", "    println(\"old\")", "    println(\"new\")", false)
	if res.Error != "" {
		t.Fatalf("fuzzy edit failed: %s", res.Error)
	}
	got := readFileContent(t, dir, "app/main.go")
	// The replacement should be re-indented with the original tab.
	want := "func main() {\n\tprintln(\"new\")\n}\n"
	if got != want {
		t.Fatalf("fuzzy mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestEditFileFuzzyMultiLine(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	seed := "function greet() {\n  console.log('hi')\n  return 1\n}\n"
	writeSeed(t, dir, "app/app.js", seed)

	// Different indentation in the needle.
	old := "console.log('hi')\nreturn 1"
	res := r.EditFile("app/app.js", old, "console.log('hello')\nreturn 2", false)
	if res.Error != "" {
		t.Fatalf("fuzzy multiline edit failed: %s", res.Error)
	}
	got := readFileContent(t, dir, "app/app.js")
	want := "function greet() {\n  console.log('hello')\n  return 2\n}\n"
	if got != want {
		t.Fatalf("fuzzy multiline mismatch:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestEditFileNoOpIdentical(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/index.html", "hello world\n")
	res := r.EditFile("app/index.html", "hello", "hello", false)
	if res.Error == "" {
		t.Fatal("expected identical old/new error")
	}
}

func TestEditFileSnapshotsForUndo(t *testing.T) {
	r, dir := newEditTestRegistry(t)
	writeSeed(t, dir, "app/index.html", "v1\n")

	res := r.EditFile("app/index.html", "v1", "v2", false)
	if res.Error != "" {
		t.Fatalf("edit failed: %s", res.Error)
	}
	if got := readFileContent(t, dir, "app/index.html"); got != "v2\n" {
		t.Fatalf("expected v2, got %q", got)
	}

	msg, err := r.undo.Undo(r.workspace)
	if err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	_ = msg
	if got := readFileContent(t, dir, "app/index.html"); got != "v1\n" {
		t.Fatalf("undo did not restore original; got %q", got)
	}
}

func TestApplyEditExactSingle(t *testing.T) {
	out, n, strat, err := applyEdit("a b c", "b", "X", false)
	if err != nil {
		t.Fatal(err)
	}
	if out != "a X c" || n != 1 || strat != matchExact {
		t.Fatalf("unexpected: out=%q n=%d strat=%d", out, n, strat)
	}
}

func TestPreviewEditNoMatchReturnsOriginal(t *testing.T) {
	original := "hello\n"
	if got := PreviewEdit(original, "nope", "x", false); got != original {
		t.Fatalf("expected original on no-match, got %q", got)
	}
}
