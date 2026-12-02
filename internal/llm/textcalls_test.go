package llm

import (
	"encoding/json"
	"strings"
	"testing"
)

func coreTools() []ToolDefinition {
	def := func(name string, props ...string) ToolDefinition {
		p := map[string]any{}
		for _, k := range props {
			p[k] = map[string]any{"type": "string"}
		}
		return ToolDefinition{Type: "function", Function: FunctionDefinition{
			Name: name, Parameters: map[string]any{"type": "object", "properties": p},
		}}
	}
	return []ToolDefinition{
		def("write_file", "path", "content"),
		def("read_file", "path"),
		def("edit_file", "path", "old_str", "new_str"),
		def("list_dir", "path"),
		def("run_command", "command", "cwd"),
	}
}

func argsOf(t *testing.T, call ToolCall) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(call.Function.Arguments), &m); err != nil {
		t.Fatalf("arguments %q: %v", call.Function.Arguments, err)
	}
	return m
}

func TestParseTextToolCalls(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		calls   []string // tool names, in order
		rest    string
		content string // write_file content, when checked
	}{
		{
			name:  "fenced json",
			in:    "I'll create the page.\n```json\n{\"name\": \"write_file\", \"arguments\": {\"path\": \"index.html\", \"content\": \"<h1>Hi</h1>\"}}\n```",
			calls: []string{"write_file"},
			rest:  "I'll create the page.",
		},
		{
			name:  "bare, two in a row",
			in:    `{"name": "write_file", "arguments": {"path": "a.css", "content": "body{}"}}` + "\n" + `{"name": "write_file", "arguments": {"path": "b.js", "content": "x()"}}`,
			calls: []string{"write_file", "write_file"},
		},
		{
			name:    "raw newlines inside the file",
			in:      "```json\n{\"name\": \"write_file\", \"arguments\": {\"path\": \"index.html\", \"content\": \"<html>\n  <body></body>\n</html>\"}}\n```",
			calls:   []string{"write_file"},
			content: "<html>\n  <body></body>\n</html>",
		},
		{
			name:  "array",
			in:    `[{"name": "list_dir", "arguments": {"path": "."}}, {"name": "read_file", "arguments": {"path": "a"}}]`,
			calls: []string{"list_dir", "read_file"},
		},
		{
			name:  "tool_call tags",
			in:    "<tool_call>\n{\"name\": \"run_command\", \"arguments\": {\"command\": \"ls\"}}\n</tool_call>\nDone.",
			calls: []string{"run_command"},
			rest:  "Done.",
		},
		{
			name:  "arguments as a JSON string",
			in:    `{"name": "read_file", "arguments": "{\"path\": \"x.go\"}"}`,
			calls: []string{"read_file"},
		},
		{
			name:  "openai shape",
			in:    `{"type": "function", "function": {"name": "list_dir", "arguments": {"path": "src"}}}`,
			calls: []string{"list_dir"},
		},
		{
			name:  "several calls in one fence",
			in:    "```json\n{\"name\": \"write_file\", \"arguments\": {\"path\": \"a\", \"content\": \"1\"}}\n{\"name\": \"write_file\", \"arguments\": {\"path\": \"b\", \"content\": \"2\"}}\n```",
			calls: []string{"write_file", "write_file"},
		},
		{
			name: "package.json is not a call",
			in:   "Here it is:\n```json\n{\"name\": \"my-app\", \"version\": \"1.0.0\"}\n```",
			rest: "Here it is:\n```json\n{\"name\": \"my-app\", \"version\": \"1.0.0\"}\n```",
		},
		{
			name: "prose with braces",
			in:   "Use {curly} braces in CSS like `a { color: red }`.",
			rest: "Use {curly} braces in CSS like `a { color: red }`.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, rest := ParseTextToolCalls(tc.in, coreTools())
			var names []string
			for _, c := range calls {
				names = append(names, c.Function.Name)
				if c.ID == "" || c.Type != "function" {
					t.Errorf("call %+v has no ID or type", c)
				}
			}
			if strings.Join(names, ",") != strings.Join(tc.calls, ",") {
				t.Fatalf("calls = %v, want %v", names, tc.calls)
			}
			if tc.rest != "" || len(tc.calls) > 0 && rest != "" {
				if rest != tc.rest {
					t.Errorf("rest = %q, want %q", rest, tc.rest)
				}
			}
			if tc.content != "" {
				if got := argsOf(t, calls[0])["content"]; got != tc.content {
					t.Errorf("content = %q, want %q", got, tc.content)
				}
			}
		})
	}
}

func TestRepairToolCalls(t *testing.T) {
	calls, _ := ParseTextToolCalls(`{"name": "create_file", "arguments": {"file_path": "a.txt", "text": "hi"}}`, coreTools())
	calls = RepairToolCalls(calls, coreTools())
	if len(calls) != 1 || calls[0].Function.Name != "write_file" {
		t.Fatalf("calls = %+v, want write_file", calls)
	}
	args := argsOf(t, calls[0])
	if args["path"] != "a.txt" || args["content"] != "hi" || args["file_path"] != nil {
		t.Errorf("args = %v, want path and content", args)
	}

	// A key the tool already has is left alone, and so is an unknown tool.
	fixed := RepairToolCalls([]ToolCall{
		{Function: FunctionCall{Name: "functions.run-command", Arguments: `{"cmd": "ls", "command": "pwd"}`}},
		{Function: FunctionCall{Name: "spinui_skills", Arguments: `{"file_path": "x"}`}},
	}, coreTools())
	if fixed[0].Function.Name != "run_command" || argsOf(t, fixed[0])["command"] != "pwd" {
		t.Errorf("run_command = %+v", fixed[0])
	}
	if fixed[1].Function.Name != "spinui_skills" || fixed[1].Function.Arguments != `{"file_path": "x"}` {
		t.Errorf("unknown tool changed: %+v", fixed[1])
	}
}

// streamThroughGate sends text a few bytes at a time, as a model streams it,
// and returns what reached the screen.
func streamThroughGate(t *testing.T, text string, step int) string {
	t.Helper()
	var shown strings.Builder
	g := newTextCallGate(func(m Message) {
		if s, ok := m.Content.(string); ok {
			shown.WriteString(s)
		}
	}, coreTools())
	for i := 0; i < len(text); i += step {
		end := i + step
		if end > len(text) {
			end = len(text)
		}
		g.push(Message{Role: "assistant", Content: text[i:end]})
	}
	calls, _ := ParseTextToolCalls(text, coreTools())
	g.flush(len(calls) > 0)
	return shown.String()
}

func TestTextCallGateHidesCalls(t *testing.T) {
	reply := "I'll create the page.\n```json\n{\"name\": \"write_file\", \"arguments\": {\"path\": \"index.html\", \"content\": \"<h1>Hi</h1>\"}}\n```\nThat's the start."
	for _, step := range []int{1, 3, 17} {
		got := streamThroughGate(t, reply, step)
		if strings.Contains(got, "{") || strings.Contains(got, "```") {
			t.Errorf("step %d: call JSON reached the screen: %q", step, got)
		}
		if !strings.HasPrefix(got, "I'll create the page.") || !strings.HasSuffix(got, "That's the start.") {
			t.Errorf("step %d: prose lost: %q", step, got)
		}
	}
}

func TestTextCallGatePassesOrdinaryText(t *testing.T) {
	for _, reply := range []string{
		"Here's a snippet:\n```html\n<div>{x}</div>\n```\nUse it anywhere.",
		"Config:\n```json\n{\"name\": \"my-app\", \"version\": \"1.0.0\"}\n```",
		"[link](https://example.com) and {braces} mid-line.",
	} {
		for _, step := range []int{1, 5} {
			if got := streamThroughGate(t, reply, step); got != reply {
				t.Errorf("step %d:\n got %q\nwant %q", step, got, reply)
			}
		}
	}
}

func TestDedupeToolCalls(t *testing.T) {
	calls := dedupeToolCalls([]ToolCall{
		{Function: FunctionCall{Name: "write_file", Arguments: `{"path":"a","content":"1"}`}},
		{Function: FunctionCall{Name: "write_file", Arguments: `{"content":"1","path":"a"}`}},
		{Function: FunctionCall{Name: "write_file", Arguments: `{"path":"b","content":"1"}`}},
	})
	if len(calls) != 2 || calls[1].Index != 1 {
		t.Errorf("calls = %+v, want a and b", calls)
	}
}

// Live run: qwen2.5-coder:3b wrote an attribute selector with bare double
// quotes inside the file's contents, which made the whole call invalid JSON.
func TestParseTextToolCallsWithBareQuotesInContent(t *testing.T) {
	tools := append(coreTools(), ToolDefinition{Type: "function", Function: FunctionDefinition{
		Name: "append_file", Parameters: map[string]any{"type": "object", "properties": map[string]any{
			"path": map[string]any{"type": "string"}, "content": map[string]any{"type": "string"},
		}},
	}})
	reply := "```json\n" + `{"name": "append_file", "arguments": {"path": "site/js/script.js", "content": "\n\nif (document.querySelector('i[data-lucide="moon"]')) {\n  lucide.createIcons();\n}\n"}}` + "\n```"
	calls, rest := ParseTextToolCalls(reply, tools)
	if len(calls) != 1 || calls[0].Function.Name != "append_file" {
		t.Fatalf("want the append_file call, got %d calls, rest %q", len(calls), rest)
	}
	args := argsOf(t, calls[0])
	if want := `document.querySelector('i[data-lucide="moon"]')`; !strings.Contains(args["content"].(string), want) {
		t.Errorf("content lost the selector: %q", args["content"])
	}
	if args["path"] != "site/js/script.js" || rest != "" {
		t.Errorf("path %q, rest %q", args["path"], rest)
	}

	// An empty attribute is two quotes that touch.
	empty := "```json\n" + `{"name": "append_file", "arguments": {"path": "site/index.html", "content": "<img src="logo.png" alt="">"}}` + "\n```"
	if calls, _ := ParseTextToolCalls(empty, tools); len(calls) != 1 {
		t.Errorf("want the call with alt=\"\", got %d", len(calls))
	} else if got := argsOf(t, calls[0])["content"]; got != `<img src="logo.png" alt="">` {
		t.Errorf("content %q", got)
	}

	// Broken in another way: still not a call.
	if calls, _ := ParseTextToolCalls("```json\n"+`{"name": "append_file", "arguments": {"path": "a.js" "content": "x"}}`+"\n```", tools); len(calls) != 0 {
		t.Errorf("a missing comma isn't a stray quote, got %+v", calls)
	}
}
