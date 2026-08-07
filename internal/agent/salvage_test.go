package agent

import (
	"strings"
	"testing"
)

func TestSalvageWriteArgsTruncatedJSON(t *testing.T) {
	t.Parallel()

	args := `{"path":"qtester-ai/index.html","content":"<!DOCTYPE html>\n<html><body>hello`
	path, content, ok := salvageWriteArgs(args)
	if !ok {
		t.Fatal("expected salvage ok")
	}
	if path != "qtester-ai/index.html" {
		t.Fatalf("path = %q", path)
	}
	if !strings.Contains(content, "<!DOCTYPE html>") {
		t.Fatalf("content missing doctype: %q", content)
	}
}

func TestSalvageWriteArgsNoPath(t *testing.T) {
	t.Parallel()

	_, _, ok := salvageWriteArgs(`{"content":"hello world"}`)
	if ok {
		t.Fatal("expected not ok without path")
	}
}

func TestExtractPartialContentEscapes(t *testing.T) {
	t.Parallel()

	args := `{"path":"a/b.txt","content":"line1\nline2\t\"quote`
	got := extractPartialContentFromArgs(args)
	want := "line1\nline2\t\"quote"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
