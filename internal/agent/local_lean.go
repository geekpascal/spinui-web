package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"spinui/internal/llm"
)

// Lean mode is how SpinUI runs small models on the user's own computer. The
// full instructions (25K characters) and 28 tools fill most of a small
// model's context and give it more choices than it can weigh: a 3B model
// picked spinui_skills and manage_plan over write_file, or wrote its calls as
// JSON for the user to read. In lean mode it gets a short prompt written for
// it, only the tools that build software, and help with the near misses.
// SPINUI_LOCAL_FULL=1 turns lean mode off.

// leanLocal reports whether this run uses lean mode.
func (a *Agent) leanLocal() bool {
	if a.llm == nil || a.llm.Config().Provider != llm.LocalProviderID {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("SPINUI_LOCAL_FULL"))) {
	case "1", "true", "yes", "on":
		return false
	}
	return true
}

// leanToolNames are the tools a local model gets: files, search and the
// shell. Tools from MCP servers the user added are kept as well.
var leanToolNames = map[string]bool{
	"write_file": true, "read_file": true, "edit_file": true, "append_file": true,
	"delete_file": true, "list_dir": true, "grep_files": true, "run_command": true,
	"web_search": true,
}

func leanTools(defs []llm.ToolDefinition) []llm.ToolDefinition {
	out := make([]llm.ToolDefinition, 0, len(leanToolNames))
	for _, d := range defs {
		if leanToolNames[d.Function.Name] || strings.HasPrefix(d.Function.Name, "mcp__") {
			out = append(out, d)
		}
	}
	return out
}

// leanSystemPrompt is the whole system prompt in lean mode.
func leanSystemPrompt(project string, defs []llm.ToolDefinition) string {
	var names []string
	for _, d := range defs {
		names = append(names, d.Function.Name)
	}
	example, paths := "index.html", `Paths are relative to the current folder, for example index.html or css/style.css.`
	prefix := ""
	if project != "" {
		prefix = project + "/"
		example = project + "/index.html"
		paths = fmt.Sprintf(`The open project is %q. Every file goes inside it: write paths like %s/index.html or %s/css/style.css.`, project, project, project)
	}
	return fmt.Sprintf(`You are SpinUI, a coding agent on the user's computer. You build and change software by calling tools. The tools act on real files: nothing is made unless you call one.

Your tools: %s. There are no others.

To call a tool, reply with only the call, like this:
{"name": "write_file", "arguments": {"path": %q, "content": "<!DOCTYPE html>\n<html>…</html>"}}

How to work:
1. Do the task with tool calls, one step at a time. Don't ask for permission and don't describe what you would do: do it.
2. To create a file, call write_file with the complete contents. One file per call. Keep each file under about 250 lines.
3. To change a file that exists, read_file it, then edit_file with old_str copied exactly from it and the new_str to put there.
4. Use list_dir to see what is there. Use run_command only for real shell commands (npm install, python3 app.py, go test ./...).
5. Never paste code into your reply: code only counts once it is saved with write_file.
6. When everything is saved, reply in two or three plain sentences: what you made and how to open it.

%s

Websites: unless the user names a framework, save three files, in this order:
1. %[4]sindex.html: the whole page in one go, every section with real content about the user's subject (names, sentences, lists), never "Lorem ipsum" or "[Your Name]". It links style.css in <head> and script.js before </body>.
2. %[4]sstyle.css: all the styling (plain CSS, no <style> tag): a colour palette that suits the subject, a Google Font, a clear layout, and a media query for phones.
3. %[4]sscript.js: small touches (plain JavaScript, no <script> tag), such as smooth scrolling or a menu toggle.
Then reply with the summary.`,
		strings.Join(names, ", "), example, paths, prefix)
}

// leanUserMessages copies the history and drops the workspace header's
// pointer to spinui_mcp and spinui_skills, which lean mode doesn't offer.
func leanUserMessages(history []llm.Message) []llm.Message {
	out := make([]llm.Message, len(history))
	copy(out, history)
	for i, m := range out {
		if m.Role != "user" {
			continue
		}
		if s, ok := m.Content.(string); ok && strings.Contains(s, spinuiToolsHint) {
			out[i].Content = strings.Replace(s, " "+spinuiToolsHint, "", 1)
		}
	}
	return out
}

// leanFixPaths puts file paths that left out the open project inside it.
// Small models write css/style.css where SpinUI needs proj/css/style.css, and
// the tools refuse "css" as a second project.
func leanFixPaths(calls []llm.ToolCall, project string) []llm.ToolCall {
	if project == "" {
		return calls
	}
	for i, c := range calls {
		switch c.Function.Name {
		case "write_file", "read_file", "edit_file", "append_file", "delete_file", "list_dir", "grep_files":
		default:
			continue
		}
		var args map[string]any
		if json.Unmarshal([]byte(c.Function.Arguments), &args) != nil {
			continue
		}
		p, _ := args["path"].(string)
		fixed := leanFixPath(p, project)
		if fixed == p {
			continue
		}
		args["path"] = fixed
		var raw strings.Builder
		enc := json.NewEncoder(&raw)
		enc.SetEscapeHTML(false) // keep "<html>" readable to the model
		if enc.Encode(args) == nil {
			calls[i].Function.Arguments = strings.TrimRight(raw.String(), "\n")
		}
	}
	return calls
}

func leanFixPath(p, project string) string {
	clean := strings.TrimSpace(filepath.ToSlash(p))
	if clean == "" || filepath.IsAbs(clean) || strings.HasPrefix(clean, "~") {
		return p
	}
	clean = strings.TrimPrefix(clean, "./")
	if clean == "." || clean == project || strings.HasPrefix(clean, project+"/") || strings.HasPrefix(clean, "../") {
		return p
	}
	if !strings.Contains(clean, "/") {
		return p // the tools already put a bare file name inside the project
	}
	return project + "/" + clean
}

// codeFenceRE finds one fenced code block of eight lines or more (no line
// inside starts with a backtick, so it can't run across several blocks).
var codeFenceRE = regexp.MustCompile("```([A-Za-z0-9_+-]*)[ \t]*\r?\n((?:(?:[^`\n][^\n]*)?\n){8,}?)[ \t]*```")

// shellLangs are fence languages for commands to run, not files to save.
var shellLangs = map[string]bool{"sh": true, "bash": true, "shell": true, "zsh": true, "console": true, "powershell": true, "cmd": true, "text": true, "txt": true}

// leanCodeNudge is the message sent when a small model pastes code into its
// reply instead of saving it, at most twice a run.
func leanCodeNudge(reply, project string) (string, bool) {
	pasted := false
	for _, m := range codeFenceRE.FindAllStringSubmatch(reply, -1) {
		if !shellLangs[strings.ToLower(m[1])] {
			pasted = true
		}
	}
	if !pasted {
		return "", false
	}
	path := "index.html"
	if project != "" {
		path = project + "/index.html"
	}
	return fmt.Sprintf(`You put code in your reply, but nothing was saved. Save each file now with write_file, one call per file, for example:
{"name": "write_file", "arguments": {"path": %q, "content": "…the full file…"}}
Then reply with a short summary and no code.`, path), true
}

// leanResultHint follows a tool result in lean mode with what to do next.
// After saving a file, small models tend to save the same file again, or to
// stop without saying anything; naming the files saved so far keeps them on
// track.
func leanResultHint(toolName string, failed bool, saved []string) string {
	switch {
	case failed && toolName == "edit_file":
		return "\n\n[Simpler: read_file it, then write_file the whole file with your change.]"
	case failed:
		return ""
	case toolName == "write_file" || toolName == "append_file" || toolName == "edit_file":
		return fmt.Sprintf("\n\n[Saved. Files saved so far: %s. Don't save these again unless something in them is wrong. "+
			"Next: save the next file the task needs, or if every file is done, reply with a short summary.]", strings.Join(saved, ", "))
	}
	return ""
}

// leanCheckCall looks at a call before it runs. For run_command see
// leanCheckCommand. For write_file it strips a
// <style> or <script> wrapper a small model put around a .css or .js file,
// and refuses a write that would replace most of an existing file with a
// few lines: small models use write_file to add a fragment, which wipes the
// page they wrote a step before. It returns the arguments to run with, or
// why the call was refused.
func leanCheckCall(reg interface{ ReadFile(string) (string, bool) }, toolName, argsJSON string) (string, string) {
	if toolName == "run_command" {
		return argsJSON, leanCheckCommand(reg, argsJSON)
	}
	if toolName != "write_file" {
		return argsJSON, ""
	}
	var args map[string]any
	if json.Unmarshal([]byte(argsJSON), &args) != nil {
		return argsJSON, ""
	}
	path, _ := args["path"].(string)
	content, ok := args["content"].(string)
	if path == "" || !ok {
		return argsJSON, ""
	}
	if stripped := stripTagWrapper(path, content); stripped != content {
		content = stripped
		args["content"] = content
		var b strings.Builder
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		if enc.Encode(args) == nil {
			argsJSON = strings.TrimRight(b.String(), "\n")
		}
	}
	if reg == nil {
		return argsJSON, ""
	}
	old, exists := reg.ReadFile(path)
	if !exists {
		return argsJSON, ""
	}
	oldLines, newLines := countLines(old), countLines(content)
	if oldLines >= 20 && newLines*3 < oldLines {
		return argsJSON, fmt.Sprintf("Not saved: %s has %d lines, and write_file would replace all of them with these %d. "+
			"To add to the file, use edit_file (put new_str where it belongs) or append_file. "+
			"To replace the file, write_file the complete new file.", path, oldLines, newLines)
	}
	return argsJSON, ""
}

func countLines(s string) int {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

var (
	styleWrapperRE  = regexp.MustCompile(`(?is)^\s*<style[^>]*>(.*)</style>\s*$`)
	scriptWrapperRE = regexp.MustCompile(`(?is)^\s*<script(?:\s+type="[^"]*")?\s*>(.*)</script>\s*$`)
)

// stripTagWrapper removes the <style> or <script> tags a small model put
// around a stylesheet or script file, which would stop it working.
func stripTagWrapper(path, content string) string {
	ext := strings.ToLower(filepath.Ext(path))
	var re *regexp.Regexp
	switch ext {
	case ".css", ".scss":
		re = styleWrapperRE
	case ".js", ".mjs", ".ts":
		re = scriptWrapperRE
	default:
		return content
	}
	if m := re.FindStringSubmatch(content); m != nil {
		return strings.TrimSpace(m[1]) + "\n"
	}
	return content
}

// leanRepeatsOnly reports whether every call in a reply repeats work already
// done: a write_file whose file already holds exactly that content, or a call
// identical to one made earlier in the run. A small model that has finished
// tends to send its last batch of files again rather than stop; when that is
// all a reply holds, the run is over.
func leanRepeatsOnly(reg interface{ ReadFile(string) (string, bool) }, calls []llm.ToolCall, done map[string]bool) bool {
	if len(calls) == 0 {
		return false
	}
	for _, c := range calls {
		if done[leanCallKey(c)] {
			continue
		}
		if c.Function.Name != "write_file" || reg == nil {
			return false
		}
		var args struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if json.Unmarshal([]byte(c.Function.Arguments), &args) != nil || args.Path == "" {
			return false
		}
		old, ok := reg.ReadFile(args.Path)
		if !ok {
			return false
		}
		if strings.TrimSpace(old) != strings.TrimSpace(args.Content) &&
			strings.TrimSpace(old) != strings.TrimSpace(stripTagWrapper(args.Path, args.Content)) {
			return false
		}
	}
	return true
}

// leanCallKey identifies a call by its tool and arguments.
func leanCallKey(c llm.ToolCall) string {
	var v any
	if json.Unmarshal([]byte(c.Function.Arguments), &v) != nil {
		return c.Function.Name + "\x00" + c.Function.Arguments
	}
	b, _ := json.Marshal(v)
	return c.Function.Name + "\x00" + string(b)
}

// closingRE matches the wrap-up a model writes once the work is saved:
// "**Summary**: …", "I've created a portfolio site …", "The site is ready".
var closingRE = regexp.MustCompile(`(?i)(^|\n)\s*(\*\*|#+\s*)?summary\b|\b(i've|i have|i) (now )?(created|built|made|finished)\b|\b(site|website|page|app) is (now )?(ready|done|complete)|\bwhat you made\b|\bhow to open\b|\bopen [^\n]*\.html\b[^\n]* in (a|your) (web )?browser`)

var (
	summaryHeadRE = regexp.MustCompile(`(?i)(^|\n)\s*(\*\*|#+\s*)?(summary|what you made|how to open)\b`)
	moreToDoRE    = regexp.MustCompile(`(?i)\b(next|then|let me|let's|i'll|i will|going to|now i)\b`)
)

// leanClosingWords reports whether a reply's text reads as the final summary
// rather than a step on the way ("I created index.html; next, the styles").
func leanClosingWords(text string) bool {
	text = strings.TrimSpace(text)
	if len(text) < 30 || !closingRE.MatchString(text) {
		return false
	}
	return summaryHeadRE.MatchString(text) || !moreToDoRE.MatchString(text)
}

var packageManagerRE = regexp.MustCompile(`^\s*(npm|npx|yarn|pnpm|bun)\s+(i|install|ci|start|run|dev|serve|build|add)\b`)

// leanCheckCommand refuses npm-style commands in a project with no
// package.json. Small models run "npm install" and "npm start" after writing
// a plain HTML site, which fails or leaves stray files behind, and then tell
// the user to install Node.
func leanCheckCommand(reg interface{ ReadFile(string) (string, bool) }, argsJSON string) string {
	if reg == nil {
		return ""
	}
	var args struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
	}
	if json.Unmarshal([]byte(argsJSON), &args) != nil || !packageManagerRE.MatchString(args.Command) {
		return ""
	}
	if strings.Contains(args.Command, "&&") || strings.Contains(args.Command, ";") {
		return "" // a compound command may create the project first
	}
	dir := strings.Trim(strings.TrimSpace(args.Cwd), "/")
	if dir == "." {
		dir = ""
	}
	pkg := "package.json"
	if dir != "" {
		pkg = dir + "/package.json"
	}
	if _, ok := reg.ReadFile(pkg); ok {
		return ""
	}
	return "Not run: there is no package.json here, so there is nothing for " + strings.Fields(args.Command)[0] +
		" to install or start. A site made of HTML, CSS and JavaScript files needs no build step: the user opens index.html in a browser (in SpinUI, the Preview tab). Continue with the files, or reply with a short summary if they are done."
}
