package memory

import (
	"os"
	"path/filepath"
	"testing"
)

func testPath(t *testing.T) string {
	return filepath.Join(t.TempDir(), "memory.json")
}

func TestAddSearchAndPersistence(t *testing.T) {
	path := testPath(t)
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if err := s.Add(Lesson{Kind: "build-command", Text: "go build ./... works in myapp", Tags: []string{"go", "build"}, Project: "myapp"}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := s.Add(Lesson{Kind: "edit-anchor", Text: "edit_file old_str anchor often differs by whitespace", Tags: []string{"edit"}, Project: "myapp"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	// Persisted to disk.
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected memory file to exist: %v", err)
	}

	// Reopen and confirm reload.
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(s2.Lessons) != 2 {
		t.Fatalf("got %d lessons after reopen, want 2", len(s2.Lessons))
	}

	got := s2.Search("build command", 5)
	if len(got) == 0 {
		t.Fatal("expected search to return the build lesson")
	}
	if got[0].Kind != "build-command" {
		t.Fatalf("top result kind = %s, want build-command", got[0].Kind)
	}
}

func TestAddDeduplicatesByKindAndText(t *testing.T) {
	s, err := Open(testPath(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	l := Lesson{Kind: "convention", Text: "use tabs", Project: "p"}
	if err := s.Add(l); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(l); err != nil {
		t.Fatal(err)
	}
	if len(s.Lessons) != 1 {
		t.Fatalf("expected dedupe to keep 1 lesson, got %d", len(s.Lessons))
	}
}

func TestRecentFiltersByProject(t *testing.T) {
	s, err := Open(testPath(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	s.Add(Lesson{Kind: "build-command", Text: "a", Project: "one"})
	s.Add(Lesson{Kind: "build-command", Text: "b", Project: "two"})
	s.Add(Lesson{Kind: "build-command", Text: "c", Project: "one"})

	got := s.Recent("one", 10)
	if len(got) != 2 {
		t.Fatalf("Recent(one) = %d lessons, want 2", len(got))
	}
	if got[0].Text != "c" {
		t.Fatalf("newest-first order broken: first = %s, want c", got[0].Text)
	}
}

func TestSearchEmptyQuery(t *testing.T) {
	s, err := Open(testPath(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := s.Search("   ", 5); got != nil {
		t.Fatalf("expected nil for empty query, got %v", got)
	}
}

func TestTokenizeAndStem(t *testing.T) {
	toks := tokenize("Building reliable Anchors! Edited, editing")
	joined := ""
	for _, tok := range toks {
		joined += tok + " "
	}
	// "building" -> "build", "editing" -> "edit"
	if !contains(toks, "build") || !contains(toks, "edit") {
		t.Fatalf("expected stemmed terms build/edit in %v", toks)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
