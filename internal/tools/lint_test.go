package tools

import (
	"strings"
	"testing"
)

func TestLintHTMLEmptyTagDoesNotPanic(t *testing.T) {
	cases := []string{
		"<>",
		"< >",
		"<></>",
		"<div><></div>",
		"<>\n<div></div>",
		"<img src=x>",
		"<!DOCTYPE html><html><body></body></html>",
		"<div class=\"x\"></div>",
	}
	for _, content := range cases {
		result := lintHTML(content, "index.html")
		if strings.Contains(content, "<>") || strings.Contains(content, "< >") {
			if result.Error == "" && !strings.Contains(result.Output, "empty") {
				t.Errorf("lintHTML(%q) should report an empty tag, got %q", content, result.Output)
			}
		}
	}
}
