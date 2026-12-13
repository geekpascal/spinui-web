package tools

import (
	"strings"
	"testing"
)

type summaryFake struct{ desc string }

func (f summaryFake) Definitions() []map[string]any {
	return []map[string]any{{"type": "function", "function": map[string]any{
		"name": "mcp__tavily__tavily_search", "description": f.desc,
	}}}
}
func (summaryFake) Handles(name string) bool         { return name == "mcp__tavily__tavily_search" }
func (summaryFake) Call(string, string) Result       { return Result{} }
func (summaryFake) NeedsApproval(string) bool        { return true }
func (summaryFake) ReadOnly(string) bool             { return true }
func (summaryFake) Describe(string) (string, string) { return "tavily", "tavily_search" }

// Approval prompts show the first sentence of the tool's own description,
// without the "[server MCP server]" tag the agent sees.
func TestExternalSummary(t *testing.T) {
	cases := []struct{ desc, want string }{
		{"[tavily MCP server] Search the web for real-time information. Returns snippets and URLs.", "Search the web for real-time information."},
		{"[tavily MCP server] Map a website's structure\nwith depth and limits", "Map a website's structure"},
		{"[x MCP server] ", ""},
		{"[x MCP server] v1.2 of the tool. More.", "v1.2 of the tool."},
	}
	for _, c := range cases {
		SetExternalTools(summaryFake{c.desc})
		if got := ExternalSummary("mcp__tavily__tavily_search"); got != c.want {
			t.Errorf("%q: got %q, want %q", c.desc, got, c.want)
		}
	}
	if got := ExternalSummary("read_file"); got != "" {
		t.Errorf("a built-in tool got a summary: %q", got)
	}
	SetExternalTools(summaryFake{"[x MCP server] " + strings.Repeat("word ", 40)})
	if got := ExternalSummary("mcp__tavily__tavily_search"); len([]rune(got)) > 140 || got[len(got)-len("…"):] != "…" {
		t.Errorf("long summary not cut: %q", got)
	}
	SetExternalTools(nil)
}
