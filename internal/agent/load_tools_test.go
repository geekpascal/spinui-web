package agent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"spinui/internal/llm"
	"spinui/internal/tools"
)

// crmServer is an MCP server with more tools than every request should carry.
type crmServer struct{}

func (crmServer) Definitions() []map[string]any {
	var defs []map[string]any
	for i := range 20 {
		defs = append(defs, map[string]any{"type": "function", "function": map[string]any{
			"name": fmt.Sprintf("mcp__crm__tool_%d", i), "description": strings.Repeat("d", 1000),
			"parameters": map[string]any{"type": "object", "properties": map[string]any{}},
		}})
	}
	return defs
}
func (crmServer) Handles(name string) bool         { return strings.HasPrefix(name, "mcp__crm__") }
func (crmServer) Call(string, string) tools.Result { return tools.Result{Output: "3 open deals"} }
func (crmServer) NeedsApproval(string) bool        { return false }
func (crmServer) ReadOnly(string) bool             { return true }
func (crmServer) Describe(name string) (string, string) {
	return "crm", strings.TrimPrefix(name, "mcp__crm__")
}

// sentTools are the tools a request offered the model.
func sentTools(t *testing.T, body string) []string {
	t.Helper()
	var req struct {
		Tools []llm.ToolDefinition `json:"tools"`
	}
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range req.Tools {
		names = append(names, d.Function.Name)
	}
	return names
}

func TestAgentLoadsAnMCPServerWhenItNeedsIt(t *testing.T) {
	for _, lean := range []bool{false, true} {
		t.Run(fmt.Sprintf("lean=%v", lean), func(t *testing.T) {
			t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
			t.Setenv("SPINUI_AUTO_CHECK", "0")
			tools.SetExternalTools(crmServer{})
			t.Cleanup(func() { tools.SetExternalTools(nil) })
			reg, _ := newTestRegistry(t, "shop")
			reg.SetActiveProject("shop")

			model := &standInModel{turn: func(n int, last string) (string, string, string) {
				switch n {
				case 1:
					return "", "load_tools", `{"server":"crm"}`
				case 2:
					return "", "mcp__crm__tool_4", `{}`
				}
				return "There are 3 open deals.", "", ""
			}}
			srv := model.serve(t)
			cfg := llm.Config{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "test", Model: "gpt-4o"}
			if lean {
				cfg.Provider, cfg.Model = llm.LocalProviderID, "qwen3:8b"
			}
			answer, _ := runStandIn(t, cfg, reg, "How many deals are open?")
			if !strings.Contains(answer, "3 open deals") || len(model.body) != 3 {
				t.Fatalf("answer %q after %d requests", answer, len(model.body))
			}
			before, after := sentTools(t, model.body[0]), sentTools(t, model.body[1])
			if !slices.Contains(before, "load_tools") || slices.Contains(before, "mcp__crm__tool_4") {
				t.Errorf("first request offered %v, want load_tools in place of the server's tools", before)
			}
			if slices.Contains(after, "load_tools") || !slices.Contains(after, "mcp__crm__tool_4") {
				t.Errorf("request after loading offered %v, want the server's tools", after)
			}
			if lean && !strings.Contains(model.body[1], "mcp__crm__tool_4, ") {
				t.Error("the lean prompt still lists the old tools as the only ones")
			}
			if !strings.Contains(model.last[2], "3 open deals") {
				t.Errorf("the tool's answer didn't come back: %q", model.last[2])
			}
		})
	}
}

func TestAgentStartsWithAServerTheUserNames(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	tools.SetExternalTools(crmServer{})
	t.Cleanup(func() { tools.SetExternalTools(nil) })
	reg, _ := newTestRegistry(t, "shop")
	model := &standInModel{turn: func(int, string) (string, string, string) { return "Done.", "", "" }}
	srv := model.serve(t)
	runStandIn(t, llm.Config{Provider: "openai", BaseURL: srv.URL + "/v1", APIKey: "test", Model: "gpt-4o"}, reg, "List the open deals in the CRM")
	if got := sentTools(t, model.body[0]); !slices.Contains(got, "mcp__crm__tool_4") {
		t.Errorf("the named server's tools weren't there from the start: %v", got)
	}
}

func TestUserWordsLeaveOutWhatTheIDEQuotes(t *testing.T) {
	picked := "The user pointed at this element in the preview of / (`index.html`, around line 35); it's the element they mean:\n" +
		"- selector: `span.brand__mark`\n- size: 30×30px\n- computed styles: color: rgb(166, 163, 255); font-family: Poppins\n\n" +
		"```html\n<span class=\"brand__mark\"></span>\n```\n\nput this image in an img folder"
	if got := userWords(picked); got != "put this image in an img folder" {
		t.Errorf("userWords = %q", got)
	}
	if got := userWords("- make the logo bigger\n- fix the footer"); got != "- make the logo bigger\n- fix the footer" {
		t.Errorf("the user's own list was cut: %q", got)
	}
}
