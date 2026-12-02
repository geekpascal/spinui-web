package llm

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Small local models often "call" a tool by writing the call as text, such
// as {"name": "write_file", "arguments": {...}} in a ```json fence, instead
// of using the server's tool-call channel. This file turns that text into
// real tool calls, keeps it off the screen while it streams, and repairs
// the near-miss names and argument keys these models write.

// withLocalToolCalls runs one model request for the local provider and turns
// tool calls written as text into real ones. A small model sometimes writes
// the same call again and again until it runs out of tokens; the stream is
// stopped as soon as a call repeats, and repeats are dropped.
func (c *Client) withLocalToolCalls(ctx context.Context, tools []ToolDefinition, onChunk func(Message), send func(context.Context, func(Message)) (Message, error)) (Message, error) {
	if c.cfg.Provider != LocalProviderID || len(tools) == 0 {
		return send(ctx, onChunk)
	}
	reqCtx, stop := context.WithCancel(ctx)
	defer stop()
	gate := newTextCallGate(onChunk, tools)
	gate.stop = stop
	msg, err := send(reqCtx, gate.push)
	if err != nil && gate.stopped && ctx.Err() == nil {
		err = nil // stopped on purpose: what came before the repeat stands
		msg.FinishReason = ""
	}
	content := MessageString(msg)
	var calls []ToolCall
	rest := content
	if len(msg.ToolCalls) == 0 {
		calls, rest = ParseTextToolCalls(content, tools)
	}
	if err != nil && len(calls) == 0 {
		gate.flush(false)
		return msg, err
	}
	if len(calls) > 0 {
		msg.Content = rest
		msg.ToolCalls = calls
		msg.FinishReason = "tool_calls"
	}
	gate.flush(len(calls) > 0)
	msg.ToolCalls = dedupeToolCalls(RepairToolCalls(msg.ToolCalls, tools))
	return msg, nil
}

// dedupeToolCalls drops calls identical to an earlier one in the same reply.
func dedupeToolCalls(calls []ToolCall) []ToolCall {
	if len(calls) < 2 {
		return calls
	}
	seen := map[string]bool{}
	out := calls[:0:0]
	for _, c := range calls {
		key := c.Function.Name + "\x00" + canonicalArgs(c.Function.Arguments)
		if seen[key] {
			continue
		}
		seen[key] = true
		c.Index = len(out)
		out = append(out, c)
	}
	return out
}

func canonicalArgs(raw string) string {
	var v any
	if json.Unmarshal([]byte(raw), &v) != nil {
		return raw
	}
	b, _ := json.Marshal(v) // map keys come out sorted
	return string(b)
}

// marshalArgs encodes tool arguments without Go's HTML escaping, so a file's
// "<html>" stays readable to the model instead of becoming "\u003chtml\u003e".
func marshalArgs(v any) (string, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// ParseTextToolCalls finds tool calls written as text in a reply: JSON in a
// fence, in <tool_call> tags, or bare; one call, several, or an array. It
// returns the calls and the reply with them removed. Only names the model
// could mean are taken (a known tool, a known alias, or an object that has
// both a name and arguments), so a package.json in a reply stays text.
func ParseTextToolCalls(content string, tools []ToolDefinition) ([]ToolCall, string) {
	if !strings.ContainsAny(content, "{[") {
		return nil, content
	}
	known := toolNames(tools)
	type found struct {
		span  [2]int // the bytes of content that held the calls
		calls []ToolCall
	}
	var all []found
	var spans [][2]int

	take := func(start, end int, raw string) bool {
		calls := callsFromJSON(raw, known)
		if len(calls) == 0 {
			calls = bareCalls(raw, known) // several calls one after another
		}
		if len(calls) == 0 {
			return false
		}
		all = append(all, found{[2]int{start, end}, calls})
		spans = append(spans, [2]int{start, end})
		return true
	}
	covered := func(i int) bool {
		for _, s := range spans {
			if i >= s[0] && i < s[1] {
				return true
			}
		}
		return false
	}

	// <tool_call>…</tool_call> (Qwen and Hermes templates).
	for _, m := range toolCallTagRE.FindAllStringSubmatchIndex(content, -1) {
		take(m[0], m[1], content[m[2]:m[3]])
	}
	// Fenced blocks: ```json, ```tool_call, or a bare ``` around JSON.
	for _, m := range fenceRE.FindAllStringSubmatchIndex(content, -1) {
		if covered(m[0]) {
			continue
		}
		lang := strings.ToLower(content[m[2]:m[3]])
		switch lang {
		case "", "json", "jsonc", "json5", "tool_call", "tool", "function", "javascript", "js":
		default:
			continue
		}
		take(m[0], m[1], content[m[4]:m[5]])
	}
	// Bare JSON anywhere else.
	for i := 0; i < len(content); i++ {
		if (content[i] != '{' && content[i] != '[') || covered(i) {
			continue
		}
		end, ok := jsonValueEnd(content, i)
		if !ok {
			continue
		}
		take(i, end, content[i:end])
		i = end - 1 // a JSON value that isn't a call is skipped whole
	}
	if len(all) == 0 {
		return nil, content
	}

	// The calls in the order they were written, and the reply without them
	// (or the fences they leave empty).
	sort.Slice(all, func(i, j int) bool { return all[i].span[0] < all[j].span[0] })
	var calls []ToolCall
	var b strings.Builder
	last := 0
	for _, f := range all {
		calls = append(calls, f.calls...)
		if f.span[0] < last {
			continue
		}
		b.WriteString(content[last:f.span[0]])
		last = f.span[1]
	}
	b.WriteString(content[last:])
	rest := emptyFenceRE.ReplaceAllString(b.String(), "")
	rest = strings.TrimSpace(blankLinesRE.ReplaceAllString(rest, "\n\n"))
	for i := range calls {
		calls[i].Index = i
		calls[i].ID = textCallIDPrefix + newLocalCallID()
		calls[i].Type = "function"
	}
	return calls, rest
}

var (
	toolCallTagRE = regexp.MustCompile(`(?s)<tool_call>\s*(.*?)\s*</tool_call>`)
	fenceRE       = regexp.MustCompile("(?s)```([A-Za-z_0-9]*)[ \t]*\r?\n(.*?)\r?\n?```")
	blankLinesRE  = regexp.MustCompile(`\n{3,}`)
	emptyFenceRE  = regexp.MustCompile("(?m)^[ \t]*```[A-Za-z_0-9]*[ \t]*\r?\n[ \t]*```[ \t]*$|^[ \t]*```(json|tool_call)[ \t]*$")
)

// bareCalls reads every JSON value in s and keeps the ones that are calls.
func bareCalls(s string, known map[string]bool) []ToolCall {
	var out []ToolCall
	for i := 0; i < len(s); i++ {
		if s[i] != '{' && s[i] != '[' {
			continue
		}
		end, ok := jsonValueEnd(s, i)
		if !ok {
			continue
		}
		out = append(out, callsFromJSON(s[i:end], known)...)
		i = end - 1
	}
	return out
}

// jsonValueEnd returns where the JSON object or array starting at s[start]
// ends. It tracks strings and nesting itself, so raw newlines inside strings
// (which small models write in file contents) don't stop it.
func jsonValueEnd(s string, start int) (int, bool) {
	depth, inStr, esc := 0, false, false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case ch == '\\':
				esc = true
			case ch == '"':
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return i + 1, true
			}
		}
	}
	return 0, false
}

// callsFromJSON reads one JSON value as zero or more tool calls.
func callsFromJSON(raw string, known map[string]bool) []ToolCall {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		if err := json.Unmarshal([]byte(repairJSONText(raw)), &v); err != nil {
			if v = unmarshalStrayQuotes(repairJSONText(raw)); v == nil {
				return nil
			}
		}
	}
	var out []ToolCall
	var visit func(v any, depth int)
	visit = func(v any, depth int) {
		if depth > 3 {
			return
		}
		switch x := v.(type) {
		case []any:
			for _, item := range x {
				visit(item, depth+1)
			}
		case map[string]any:
			if list, ok := x["tool_calls"].([]any); ok {
				visit(list, depth+1)
				return
			}
			if call, ok := callFromObject(x, known); ok {
				out = append(out, call)
			}
		}
	}
	visit(v, 0)
	return out
}

var callNameKeys = []string{"name", "tool", "tool_name", "function", "action", "command_name"}
var callArgKeys = []string{"arguments", "parameters", "args", "input", "params", "tool_input", "action_input"}

func callFromObject(obj map[string]any, known map[string]bool) (ToolCall, bool) {
	// OpenAI's own shape: {"type":"function","function":{"name":…,"arguments":…}}.
	if fn, ok := obj["function"].(map[string]any); ok {
		return callFromObject(fn, known)
	}
	name := ""
	for _, k := range callNameKeys {
		if s, ok := obj[k].(string); ok && strings.TrimSpace(s) != "" {
			name = strings.TrimSpace(s)
			break
		}
	}
	if name == "" || !toolNameRE.MatchString(name) {
		return ToolCall{}, false
	}
	var args any
	hasArgs := false
	for _, k := range callArgKeys {
		if a, ok := obj[k]; ok {
			args, hasArgs = a, true
			break
		}
	}
	resolved := resolveToolName(name, known)
	if !known[resolved] && !hasArgs {
		return ToolCall{}, false
	}
	if !hasArgs {
		// {"name":"write_file","path":"…","content":"…"}: the arguments sit
		// beside the name.
		rest := map[string]any{}
		for k, v := range obj {
			if k != "name" && k != "tool" && k != "tool_name" && k != "type" {
				rest[k] = v
			}
		}
		args = rest
	}
	if s, ok := args.(string); ok {
		// Arguments sent as a JSON string.
		var inner any
		if json.Unmarshal([]byte(s), &inner) == nil {
			args = inner
		}
	}
	if args == nil {
		args = map[string]any{}
	}
	argJSON, err := marshalArgs(args)
	if err != nil {
		return ToolCall{}, false
	}
	return ToolCall{Function: FunctionCall{Name: name, Arguments: argJSON}}, true
}

// textCallIDPrefix marks calls the model wrote as text, so they go back to
// it as text too (see toOllamaMessages).
const textCallIDPrefix = "text_"

var toolNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.:\-]{0,80}$`)

// repairJSONText escapes raw newlines, tabs and carriage returns inside
// strings, which models write when a file's contents span lines.
func repairJSONText(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 64)
	inStr, esc := false, false
	for _, r := range s {
		if inStr {
			switch {
			case esc:
				esc = false
			case r == '\\':
				esc = true
			case r == '"':
				inStr = false
			case r == '\n':
				b.WriteString(`\n`)
				continue
			case r == '\r':
				b.WriteString(`\r`)
				continue
			case r == '\t':
				b.WriteString(`\t`)
				continue
			}
		} else if r == '"' {
			inStr = true
		}
		b.WriteRune(r)
	}
	return b.String()
}

// unmarshalStrayQuotes reads JSON whose strings hold bare double quotes, as
// small models write code like querySelector('i[data-lucide="moon"]') into a
// file's contents. Where the parse breaks just after a quote, that quote was
// text, not the string's end: it is escaped and the parse tried again.
func unmarshalStrayQuotes(s string) any {
	b := []byte(s)
	for tries := 0; tries < 16; tries++ {
		var v any
		err := json.Unmarshal(b, &v)
		if err == nil {
			return v
		}
		var syn *json.SyntaxError
		if !errors.As(err, &syn) || syn.Offset < 2 || int(syn.Offset) > len(b) {
			return nil
		}
		// The byte that broke the parse, then back over spaces to the quote
		// the parser took as the end of a string.
		e := int(syn.Offset) - 1
		q := e - 1
		for q >= 0 && (b[q] == ' ' || b[q] == '\t') {
			q--
		}
		if q <= 0 || b[q] != '"' || b[q-1] == '\\' {
			return nil
		}
		fix := []byte{'\\', '"'}
		if b[e] == '"' {
			// Two quotes that touch are an empty attribute (alt=""); a quote
			// after a space is a missing comma, which this doesn't guess at.
			if e != q+1 {
				return nil
			}
			fix, e = []byte{'\\', '"', '\\', '"'}, e+1
		} else {
			e = q + 1
		}
		b = append(b[:q:q], append(fix, b[e:]...)...)
	}
	return nil
}

func toolNames(tools []ToolDefinition) map[string]bool {
	known := make(map[string]bool, len(tools))
	for _, t := range tools {
		known[t.Function.Name] = true
	}
	return known
}

// toolNameAliases are names small models reach for, mapped to SpinUI's tools.
var toolNameAliases = map[string]string{
	"create_file": "write_file", "write": "write_file", "save_file": "write_file",
	"writefile": "write_file", "file_write": "write_file", "write_to_file": "write_file",
	"create": "write_file", "new_file": "write_file", "make_file": "write_file",
	"put_file": "write_file", "overwrite_file": "write_file",
	"read": "read_file", "open_file": "read_file", "cat": "read_file",
	"view_file": "read_file", "readfile": "read_file", "file_read": "read_file",
	"get_file": "read_file", "view": "read_file",
	"edit": "edit_file", "replace": "edit_file", "str_replace": "edit_file",
	"modify_file": "edit_file", "update_file": "edit_file", "replace_in_file": "edit_file",
	"patch_file": "edit_file", "str_replace_editor": "edit_file",
	"ls": "list_dir", "list_files": "list_dir", "list_directory": "list_dir",
	"listdir": "list_dir", "dir": "list_dir", "list": "list_dir", "list_folder": "list_dir",
	"grep": "grep_files", "search": "grep_files", "search_files": "grep_files",
	"find_in_files": "grep_files", "search_code": "grep_files",
	"run": "run_command", "bash": "run_command", "shell": "run_command",
	"exec": "run_command", "execute": "run_command", "execute_command": "run_command",
	"run_shell": "run_command", "terminal": "run_command", "cmd": "run_command",
	"run_terminal_cmd": "run_command", "shell_command": "run_command", "run_bash": "run_command",
	"delete": "delete_file", "remove_file": "delete_file", "rm": "delete_file",
	"append": "append_file", "append_to_file": "append_file",
	"ask": "ask_user", "ask_question": "ask_user", "question": "ask_user",
	"lint": "lint_code",
}

// resolveToolName maps a near-miss name to the tool the model meant, if
// there is one; otherwise it returns the name unchanged.
func resolveToolName(name string, known map[string]bool) string {
	if known[name] {
		return name
	}
	n := strings.ToLower(strings.TrimSpace(name))
	for _, p := range []string{"functions.", "function.", "tools.", "tool.", "spinui.", "default_api."} {
		n = strings.TrimPrefix(n, p)
	}
	n = strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '.' {
			return '_'
		}
		return unicode.ToLower(r)
	}, n)
	if known[n] {
		return n
	}
	if to, ok := toolNameAliases[n]; ok && known[to] {
		return to
	}
	return name
}

// argAliases are argument keys small models use, mapped to the property
// SpinUI's tools call it. A key is renamed only when the tool has that
// property and the model didn't also send it.
var argAliases = map[string][]string{
	"file_path": {"path"}, "filepath": {"path"}, "filename": {"path"}, "file": {"path"},
	"file_name": {"path"}, "target_file": {"path"}, "target": {"path"}, "fname": {"path"},
	"directory": {"path", "cwd"}, "dir": {"path", "cwd"}, "folder": {"path"}, "dir_path": {"path"},
	"contents": {"content"}, "text": {"content"}, "data": {"content"}, "code": {"content"},
	"body": {"content"}, "file_content": {"content"}, "file_contents": {"content"}, "source": {"content"},
	"cmd": {"command"}, "script": {"command"}, "shell": {"command"}, "commandline": {"command"},
	"old": {"old_str"}, "old_string": {"old_str"}, "old_text": {"old_str"}, "find": {"old_str"},
	"original": {"old_str"}, "search": {"old_str", "pattern"}, "from": {"old_str"},
	"new": {"new_str"}, "new_string": {"new_str"}, "new_text": {"new_str"},
	"replacement": {"new_str"}, "replace": {"new_str"}, "to": {"new_str"},
	"query": {"pattern"}, "regex": {"pattern"}, "term": {"pattern"}, "keyword": {"pattern"},
	"workdir": {"cwd"}, "working_dir": {"cwd"}, "working_directory": {"cwd"},
}

// RepairToolCalls fixes near-miss tool names and argument keys so a call a
// small model almost got right runs instead of failing.
func RepairToolCalls(calls []ToolCall, tools []ToolDefinition) []ToolCall {
	if len(calls) == 0 || len(tools) == 0 {
		return calls
	}
	known := toolNames(tools)
	props := map[string]map[string]any{}
	for _, t := range tools {
		if p, ok := t.Function.Parameters["properties"].(map[string]any); ok {
			props[t.Function.Name] = p
		}
	}
	out := make([]ToolCall, len(calls))
	for i, call := range calls {
		call.Function.Name = resolveToolName(call.Function.Name, known)
		if p := props[call.Function.Name]; p != nil {
			call.Function.Arguments = repairArgs(call.Function.Arguments, p)
		}
		out[i] = call
	}
	return out
}

func repairArgs(raw string, props map[string]any) string {
	var args map[string]any
	if err := json.Unmarshal([]byte(raw), &args); err != nil || len(args) == 0 {
		return raw
	}
	changed := false
	for key, val := range args {
		if _, ok := props[key]; ok {
			continue
		}
		lower := strings.ToLower(key)
		for _, to := range argAliases[lower] {
			if _, has := props[to]; !has {
				continue
			}
			if _, set := args[to]; set {
				continue
			}
			args[to] = val
			delete(args, key)
			changed = true
			break
		}
	}
	if !changed {
		return raw
	}
	fixed, err := marshalArgs(args)
	if err != nil {
		return raw
	}
	return fixed
}

// textCallGate passes streamed text through, but holds back anything that
// could be a tool call written as text (a ```json fence, <tool_call>, or a
// line starting with { or [), so the raw JSON never flashes on screen. What
// was held is released at the end if it turned out not to be a call.
type textCallGate struct {
	out     func(Message)
	tools   []ToolDefinition
	stop    func() // ends the request; set by withLocalToolCalls
	stopped bool   // the model began repeating a call, so the request was ended
	held    strings.Builder
	pending strings.Builder // text not yet passed on
	shown   int             // bytes of the reply already passed on
	text    strings.Builder // the whole reply so far
	holding bool            // a call may have started; hold the rest
}

func newTextCallGate(out func(Message), tools []ToolDefinition) *textCallGate {
	return &textCallGate{out: out, tools: tools}
}

func (g *textCallGate) push(delta Message) {
	s, _ := delta.Content.(string)
	if s != "" && g.holding && g.stop != nil && !g.stopped {
		g.held.WriteString(s)
		if strings.ContainsAny(s, "}]`>") && repeatsACall(g.held.String(), g.tools) {
			g.stopped = true
			g.stop()
		}
	}
	if g.out == nil {
		return
	}
	if s == "" {
		g.out(delta)
		return
	}
	g.text.WriteString(s)
	g.pending.WriteString(s)
	rest := delta
	rest.Content = nil
	if rest.ReasoningContent != "" || len(rest.ToolCalls) > 0 {
		g.out(rest)
	}
	if g.holding {
		return
	}
	p := g.pending.String()
	cut, hold := callStart(g.text.String(), g.shown, p)
	if cut > 0 {
		g.out(Message{Role: "assistant", Content: p[:cut]})
		g.shown += cut
		p = p[cut:]
		g.pending.Reset()
		g.pending.WriteString(p)
	}
	g.holding = hold
	if hold {
		g.held.WriteString(p)
	}
}

// repeatsACall reports whether the last complete call in text is one the
// model already wrote earlier in the same reply.
func repeatsACall(text string, tools []ToolDefinition) bool {
	calls, _ := ParseTextToolCalls(text, tools)
	if len(calls) < 2 {
		return false
	}
	last := calls[len(calls)-1]
	key := last.Function.Name + "\x00" + canonicalArgs(last.Function.Arguments)
	for _, c := range calls[:len(calls)-1] {
		if c.Function.Name+"\x00"+canonicalArgs(c.Function.Arguments) == key {
			return true
		}
	}
	return false
}

// flush passes on what is still held. When the reply held calls, only the
// text around them is passed on.
func (g *textCallGate) flush(hadCalls bool) {
	if g.out == nil {
		return
	}
	p := g.pending.String()
	g.pending.Reset()
	if hadCalls {
		_, p = ParseTextToolCalls(p, g.tools)
		if p = strings.TrimSpace(p); p != "" && g.shown > 0 {
			p = "\n\n" + p
		}
	}
	if p != "" {
		g.out(Message{Role: "assistant", Content: p})
	}
}

// callStart looks at the text not yet shown and returns how much of it is
// safe to show now, and whether what follows could be a tool call. It only
// holds text from the start of a line.
func callStart(all string, shown int, pending string) (int, bool) {
	for i := 0; i < len(pending); i++ {
		atLineStart := (shown+i == 0) || all[shown+i-1] == '\n'
		if !atLineStart {
			continue
		}
		j := i
		for j < len(pending) && (pending[j] == ' ' || pending[j] == '\t') {
			j++
		}
		rest := pending[j:]
		switch maybeCall(rest) {
		case callYes:
			return i, true
		case callMaybe:
			return i, false // wait for more text before deciding
		}
	}
	// Keep a trailing partial line back only if it could still become a call
	// start; otherwise everything can be shown.
	return len(pending), false
}

type callGuess int

const (
	callNo callGuess = iota
	callMaybe
	callYes
)

// maybeCall says whether text at the start of a line opens a tool call.
func maybeCall(s string) callGuess {
	if s == "" {
		return callMaybe
	}
	switch {
	case strings.HasPrefix(s, "```"):
		nl := strings.IndexByte(s, '\n')
		if nl < 0 {
			lang := strings.TrimSpace(s[3:])
			if lang == "" || strings.HasPrefix("json", lang) || strings.HasPrefix(lang, "json") || strings.HasPrefix("tool_call", lang) {
				return callMaybe
			}
			return callNo
		}
		lang := strings.ToLower(strings.TrimSpace(s[3:nl]))
		switch lang {
		case "json", "jsonc", "json5", "tool_call", "tool", "function":
			return callYes
		case "":
			body := strings.TrimLeft(s[nl+1:], " \t\r\n")
			if body == "" {
				return callMaybe
			}
			if body[0] == '{' || body[0] == '[' {
				return callYes
			}
		}
		return callNo
	case strings.HasPrefix("```", s), strings.HasPrefix("<tool_call>", s):
		return callMaybe
	case strings.HasPrefix(s, "<tool_call>"):
		return callYes
	case s[0] == '{' || s[0] == '[':
		// Hold only when the first key names a call: {"name": …, {"tool": …,
		// {"function": …, [{"name": ….
		t := strings.TrimLeft(s, "[{ \t\r\n")
		if t == "" {
			return callMaybe
		}
		if t[0] != '"' {
			return callNo
		}
		end := strings.IndexByte(t[1:], '"')
		if end < 0 {
			key := t[1:]
			for _, k := range callNameKeys {
				if strings.HasPrefix(k, key) {
					return callMaybe
				}
			}
			return callNo
		}
		key := t[1 : 1+end]
		for _, k := range append(callNameKeys, "tool_calls", "type") {
			if key == k {
				return callYes
			}
		}
		return callNo
	}
	return callNo
}
