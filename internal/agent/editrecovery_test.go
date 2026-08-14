package agent

import (
	"strings"
	"testing"
)

func TestEditArgsFromJSON(t *testing.T) {
	t.Parallel()
	path, old := editArgsFromJSON(`{"path":"app/x.go","old_str":"hello","new_str":"hi"}`)
	if path != "app/x.go" || old != "hello" {
		t.Fatalf("editArgsFromJSON = (%q,%q), want (app/x.go,hello)", path, old)
	}
	path, old = editArgsFromJSON(`not json`)
	if path != "" || old != "" {
		t.Fatalf("editArgsFromJSON invalid = (%q,%q), want empty", path, old)
	}
}

func TestSuggestEditAnchorFindsRegion(t *testing.T) {
	t.Parallel()
	content := strings.Join([]string{
		"package main",
		"",
		"import \"fmt\"",
		"",
		"func main() {",
		"\tfmt.Println(\"hello\")",
		"}",
		"",
	}, "\n")

	snippet := suggestEditAnchor("main.go", content, "func main() {")
	if !strings.Contains(snippet, "func main() {") {
		t.Fatalf("expected snippet to contain the anchor line, got:\n%s", snippet)
	}
	if !strings.Contains(snippet, "main.go") {
		t.Fatalf("expected snippet to name the path, got:\n%s", snippet)
	}
	if !strings.Contains(snippet, "|") {
		t.Fatalf("expected line numbers, got:\n%s", snippet)
	}
}

func TestSuggestEditAnchorWhitespaceTolerant(t *testing.T) {
	t.Parallel()
	content := strings.Join([]string{
		"a",
		"b",
		"    func DoThing() error {",
		"c",
	}, "\n")

	// old_str with different leading indentation still finds the line.
	snippet := suggestEditAnchor("x.go", content, "func DoThing() error {")
	if !strings.Contains(snippet, "func DoThing() error {") {
		t.Fatalf("expected indentation-tolerant match, got:\n%s", snippet)
	}
}

func TestSuggestEditAnchorBounded(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString(strings.Repeat("x", 80) + "\n")
	}
	snippet := suggestEditAnchor("big.txt", b.String(), "not present anywhere")
	// Header + a bounded window; never the whole 5000-line file.
	if len(snippet) > 2200 {
		t.Fatalf("snippet too large: %d bytes", len(snippet))
	}
	if strings.Count(snippet, "\n") > 40 {
		t.Fatalf("snippet has too many lines: %d", strings.Count(snippet, "\n"))
	}
}

func TestLineSimilarityRanking(t *testing.T) {
	t.Parallel()
	exact := lineSimilarity("func main() {", "func main() {")
	contains := lineSimilarity("func main() { // entry", "func main() {")
	prefix := lineSimilarity("func mainX", "func main() {")
	unrelated := lineSimilarity("const x = 1", "func main() {")

	if exact <= contains {
		t.Fatalf("exact (%d) should beat containment (%d)", exact, contains)
	}
	if contains <= prefix {
		t.Fatalf("containment (%d) should beat prefix (%d)", contains, prefix)
	}
	if prefix <= unrelated {
		t.Fatalf("prefix (%d) should beat unrelated (%d)", prefix, unrelated)
	}
}

func TestFirstNonEmptyLine(t *testing.T) {
	t.Parallel()
	if got := firstNonEmptyLine("\n\n  hi\nbye"); got != "hi" {
		t.Fatalf("firstNonEmptyLine = %q, want %q", got, "hi")
	}
	if got := firstNonEmptyLine("   "); got != "" {
		t.Fatalf("firstNonEmptyLine = %q, want empty", got)
	}
}
