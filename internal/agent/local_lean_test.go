package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinui/internal/llm"
)

func TestLeanToolsKeepsCoreAndMCP(t *testing.T) {
	var defs []llm.ToolDefinition
	for _, n := range []string{"spinui_mcp", "write_file", "design_tool", "run_command", "mcp__tavily__search", "manage_plan", "read_file"} {
		defs = append(defs, llm.ToolDefinition{Type: "function", Function: llm.FunctionDefinition{Name: n}})
	}
	var got []string
	for _, d := range leanTools(defs) {
		got = append(got, d.Function.Name)
	}
	if strings.Join(got, ",") != "write_file,run_command,mcp__tavily__search,read_file" {
		t.Errorf("lean tools = %v", got)
	}
	prompt := leanSystemPrompt("proj", leanTools(defs))
	for _, want := range []string{"write_file, run_command, mcp__tavily__search, read_file", "proj/index.html", "proj/css/style.css", "2. proj/style.css"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	if strings.Contains(prompt, "design_tool") || strings.Contains(prompt, "spinui_skills") {
		t.Error("prompt names tools lean mode doesn't offer")
	}
}

func TestLeanFixPath(t *testing.T) {
	for in, want := range map[string]string{
		"css/style.css":      "proj/css/style.css",
		"./js/app.js":        "proj/js/app.js",
		"proj/index.html":    "proj/index.html",
		"index.html":         "index.html", // the tools already scope a bare name
		"/abs/path.txt":      "/abs/path.txt",
		"../elsewhere/x.txt": "../elsewhere/x.txt",
		"proj":               "proj",
	} {
		if got := leanFixPath(in, "proj"); got != want {
			t.Errorf("leanFixPath(%q) = %q, want %q", in, got, want)
		}
	}
	calls := leanFixPaths([]llm.ToolCall{
		{Function: llm.FunctionCall{Name: "write_file", Arguments: `{"path":"css/a.css","content":"x"}`}},
		{Function: llm.FunctionCall{Name: "run_command", Arguments: `{"command":"ls","path":"css/a"}`}},
	}, "proj")
	if !strings.Contains(calls[0].Function.Arguments, `"path":"proj/css/a.css"`) {
		t.Errorf("write_file args = %s", calls[0].Function.Arguments)
	}
	if calls[1].Function.Arguments != `{"command":"ls","path":"css/a"}` {
		t.Errorf("run_command changed: %s", calls[1].Function.Arguments)
	}
	if got := leanFixPaths(calls, ""); got[0].Function.Arguments != calls[0].Function.Arguments {
		t.Error("no open project should change nothing")
	}
}

func TestLeanUserMessagesDropsSpinUITools(t *testing.T) {
	history := []llm.Message{{Role: "user", Content: WorkspaceContextPrefix("proj") + "]\n\nbuild a site"}}
	got := llm.MessageString(leanUserMessages(history)[0])
	if strings.Contains(got, "spinui_mcp") || !strings.HasSuffix(got, "outside \"proj\". Modify in-place unless they explicitly ask for a new app.]\n\nbuild a site") {
		t.Errorf("got %q", got)
	}
	if !strings.Contains(llm.MessageString(history[0]), "spinui_mcp") {
		t.Error("the caller's history was changed")
	}
}

func TestLeanCodeNudge(t *testing.T) {
	code := "Here's your page:\n```html\n" + strings.Repeat("<p>line</p>\n", 10) + "```"
	if msg, ok := leanCodeNudge(code, "proj"); !ok || !strings.Contains(msg, `"proj/index.html"`) {
		t.Errorf("nudge = %q, %v", msg, ok)
	}
	if _, ok := leanCodeNudge("Run it with:\n```\nopen index.html\n```", "proj"); ok {
		t.Error("a short command block is not pasted code")
	}
	shellSteps := "1. Check:\n```sh\nnode -v\nnpm -v\n```\n2. Then:\n```sh\ncd site\n```\n3. Install:\n```sh\nnpm install\n```\nDone."
	if _, ok := leanCodeNudge(shellSteps, "proj"); ok {
		t.Error("short shell blocks are not pasted code")
	}
	if _, ok := leanCodeNudge("```bash\n"+strings.Repeat("echo hi\n", 10)+"```", "proj"); ok {
		t.Error("a long shell block is not a file")
	}
	if _, ok := leanCodeNudge("I made the site: open index.html.", ""); ok {
		t.Error("a plain summary is not pasted code")
	}
}

type fakeFiles map[string]string

func (f fakeFiles) ReadFile(p string) (string, bool) { s, ok := f[p]; return s, ok }

func TestLeanCheckWrite(t *testing.T) {
	page := strings.Repeat("<p>line</p>\n", 40)
	files := fakeFiles{"proj/index.html": page}

	// A fragment over a whole page is refused.
	_, refusal := leanCheckCall(files, "write_file", `{"path":"proj/index.html","content":"<h2>Project</h2>\n<p>x</p>"}`)
	if !strings.Contains(refusal, "has 40 lines") || !strings.Contains(refusal, "append_file") {
		t.Errorf("refusal = %q", refusal)
	}
	// A full rewrite, a new file and other tools go through.
	for _, args := range []string{
		`{"path":"proj/index.html","content":"` + strings.Repeat(`<p>new</p>\n`, 30) + `"}`,
		`{"path":"proj/about.html","content":"<p>hi</p>"}`,
	} {
		if _, refusal := leanCheckCall(files, "write_file", args); refusal != "" {
			t.Errorf("%s refused: %s", args, refusal)
		}
	}
	if _, refusal := leanCheckCall(files, "append_file", `{"path":"proj/index.html","content":"x"}`); refusal != "" {
		t.Error("append_file refused")
	}
	whole := fakeFiles{"proj/index.html": "<html><body><main></main></body></html>\n"}
	if _, refusal := leanCheckCall(whole, "append_file", `{"path":"proj/index.html","content":"<section>Pricing</section>"}`); !strings.Contains(refusal, "ends with </html>") {
		t.Errorf("appending after </html> should be refused, got %q", refusal)
	}

	// <style> and <script> wrappers come off stylesheets and scripts.
	fixed, _ := leanCheckCall(files, "write_file", `{"path":"proj/style.css","content":"<style>\nbody { color: red; }\n</style>"}`)
	if fixed != `{"content":"body { color: red; }\n","path":"proj/style.css"}` {
		t.Errorf("css = %s", fixed)
	}
	fixed, _ = leanCheckCall(files, "write_file", `{"path":"proj/script.js","content":"<script>\nalert(1 < 2);\n</script>"}`)
	if !strings.Contains(fixed, `"alert(1 < 2);\n"`) {
		t.Errorf("js = %s", fixed)
	}
	same := `{"path":"proj/index.html","content":"<style>a{}</style>"}`
	if fixed, _ := leanCheckCall(fakeFiles{}, "write_file", same); fixed != same {
		t.Errorf("an html file lost its <style>: %s", fixed)
	}
}

func TestLeanResultHintNamesSavedFiles(t *testing.T) {
	hint := leanResultHint("write_file", false, []string{"proj/index.html", "proj/style.css"})
	if !strings.Contains(hint, "proj/index.html, proj/style.css") {
		t.Errorf("hint = %q", hint)
	}
	if leanResultHint("read_file", false, nil) != "" || leanResultHint("write_file", true, nil) != "" {
		t.Error("only saves get the hint")
	}
}

func TestLeanRepeatsOnly(t *testing.T) {
	files := fakeFiles{"proj/index.html": "<h1>Hi</h1>\n", "proj/style.css": "body{}\n"}
	call := func(name, args string) llm.ToolCall {
		return llm.ToolCall{Function: llm.FunctionCall{Name: name, Arguments: args}}
	}
	same := []llm.ToolCall{
		call("write_file", `{"path":"proj/index.html","content":"<h1>Hi</h1>"}`),
		call("write_file", `{"path":"proj/style.css","content":"<style>body{}</style>"}`),
	}
	if !leanRepeatsOnly(files, same, map[string]bool{}) {
		t.Error("writes that change nothing should count as repeats")
	}
	changed := append(same, call("write_file", `{"path":"proj/script.js","content":"x()"}`))
	if leanRepeatsOnly(files, changed, map[string]bool{}) {
		t.Error("a new file is not a repeat")
	}
	ls := call("list_dir", `{"path":"proj"}`)
	if leanRepeatsOnly(files, []llm.ToolCall{ls}, map[string]bool{}) {
		t.Error("a first list_dir is not a repeat")
	}
	if !leanRepeatsOnly(files, []llm.ToolCall{ls}, map[string]bool{leanCallKey(ls): true}) {
		t.Error("the same list_dir again is a repeat")
	}
}

func TestLeanClosingWords(t *testing.T) {
	for _, text := range []string{
		"**Summary**: Created a portfolio site for an engineering student with HTML, CSS and JS.",
		"I've created a three-page site. Open index.html in your browser.",
		"The website is ready: open index.html to see it.",
		"**What you made:**\n- `p/index.html`: the page.\n\n**How to open it:**\n- Open `p/index.html` in a web browser.",
	} {
		if !leanClosingWords(text) {
			t.Errorf("%q should close the run", text)
		}
	}
	for _, text := range []string{"", "Next I'll write the stylesheet.", "Let me create index.html first.", "I created index.html. Next, the stylesheet."} {
		if leanClosingWords(text) {
			t.Errorf("%q should not close the run", text)
		}
	}
}

func TestLeanCheckCommand(t *testing.T) {
	static := fakeFiles{"proj/index.html": "<h1>Hi</h1>"}
	for _, cmd := range []string{"npm install", "npm start", "yarn dev", "npx serve"} {
		_, refusal := leanCheckCall(static, "run_command", `{"command":"`+cmd+`","cwd":"proj"}`)
		if !strings.Contains(refusal, "no package.json") {
			t.Errorf("%q: refusal = %q", cmd, refusal)
		}
	}
	node := fakeFiles{"proj/package.json": "{}"}
	for _, args := range []string{
		`{"command":"npm install","cwd":"proj"}`,
		`{"command":"ls -la","cwd":"proj"}`,
		`{"command":"npm init -y && npm install express","cwd":"proj"}`,
	} {
		if _, refusal := leanCheckCall(node, "run_command", args); refusal != "" {
			t.Errorf("%s refused: %s", args, refusal)
		}
	}
}

func TestLeanKeepsFilesThePageLoads(t *testing.T) {
	reg, proj := newTestRegistry(t, "site")
	writeManifest(t, proj, "index.html", `<link rel="stylesheet" href="css/style.css"><p>Hi</p>`)
	if err := os.MkdirAll(filepath.Join(proj, "css"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeManifest(t, proj, "css/style.css", "p{color:red}")
	writeManifest(t, proj, "style.css", ".pricing{}")
	if _, refusal := leanCheckCall(reg, "delete_file", `{"path":"site/css/style.css"}`); !strings.Contains(refusal, "Not deleted") {
		t.Errorf("deleting the stylesheet the page loads should be refused, got %q", refusal)
	}
	if _, refusal := leanCheckCall(reg, "delete_file", `{"path":"site/style.css"}`); refusal != "" {
		t.Errorf("a file no page loads may be deleted, got %q", refusal)
	}
	// What the 3B model did live: wrote the pricing styles into a new
	// style.css next to the page, which loads css/style.css.
	for _, tool := range []string{"write_file", "append_file"} {
		_, refusal := leanCheckCall(reg, tool, `{"path":"site/style.css","content":".pricing{padding:20px}"}`)
		if !strings.Contains(refusal, "the page loads site/css/style.css") || !strings.Contains(refusal, "append_file site/css/style.css") {
			t.Errorf("%s to a style.css no page loads should point at css/style.css, got %q", tool, refusal)
		}
	}
	if _, refusal := leanCheckCall(reg, "append_file", `{"path":"site/css/style.css","content":".pricing{padding:20px}"}`); refusal != "" {
		t.Errorf("adding to the stylesheet the page loads should be allowed, got %q", refusal)
	}
	if _, refusal := leanCheckCall(reg, "write_file", `{"path":"site/css/pricing.css","content":".pricing{padding:20px}"}`); refusal != "" {
		t.Errorf("a new stylesheet with its own name should be allowed, got %q", refusal)
	}
}

func TestLeanRefusesSwappingAPageForAnother(t *testing.T) {
	page := "<header class=\"site-header\">Blood-Tracker</header>\n"
	for i := 0; i < 12; i++ {
		page += fmt.Sprintf("<article><h3>Feature %d</h3><p>Something real about feature %d.</p></article>\n", i, i)
	}
	files := fakeFiles{"site/index.html": page}
	generic := `{"path":"site/index.html","content":"<header><h1>Blood Tracker</h1></header>\n<ul><li>Real-time tracking of blood levels</li></ul>"}`
	if refusal := leanCheckRewrite(files, generic, "Add a pricing section"); !strings.Contains(refusal, "drop 13 of its 13 lines") {
		t.Errorf("a different page over the user's should be refused, got %q", refusal)
	}
	if refusal := leanCheckRewrite(files, generic, "Redesign the landing page"); refusal != "" {
		t.Errorf("a redesign may replace the page, got %q", refusal)
	}
	// What a 3B model did live: kept the head and the section it had just
	// added, and swapped the rest for a generic page.
	head := "<!DOCTYPE html>\n<html lang=\"en\">\n<meta charset=\"UTF-8\">\n<link rel=\"stylesheet\" href=\"css/style.css\">\n"
	section := strings.Repeat("<div class=\"plan\"><h3>Clinic</h3><p>Price: $500</p></div>\n", 1) +
		"<p>Start with basic services.</p>\n<p>Access to advanced services.</p>\n<p>Global access to services.</p>\n<h2>Pricing Plans</h2>\n<div class=\"pricing-section\">\n"
	withSection := fakeFiles{"site/index.html": head + page + section}
	swapped, _ := json.Marshal(map[string]string{"path": "site/index.html", "content": head + "<header><h1>Blood Tracker</h1></header>\n" + section})
	if refusal := leanCheckRewrite(withSection, string(swapped), "Add a pricing section"); !strings.Contains(refusal, "drop 13 of its") {
		t.Errorf("keeping only boilerplate and the new section should be refused, got %q", refusal)
	}
	b, _ := json.Marshal(map[string]string{"path": "site/index.html", "content": page + "<section id=\"pricing\">Plans</section>\n"})
	if refusal := leanCheckRewrite(files, string(b), "Add a pricing section"); refusal != "" {
		t.Errorf("the whole page plus a section is fine, got %q", refusal)
	}
}

// Live run: after npm install was refused, the 3B model tried npm init,
// yarn init and pnpm init on the plain Blood-Tracker site.
func TestLeanRefusesNpmInitOnAPlainSite(t *testing.T) {
	site := fakeFiles{"site/index.html": "<h1>Hi</h1>"}
	for _, cmd := range []string{"npm init -y", "yarn init -y", "pnpm init", "bun init", "npx create-vite@latest app", "npm init -y && npm install lucide"} {
		args, _ := json.Marshal(map[string]string{"command": cmd, "cwd": "site"})
		if refusal := leanCheckInit(site, string(args), "Add a pricing section"); !strings.HasPrefix(refusal, "Not run: site/index.html is a plain HTML site") {
			t.Errorf("%q on a plain site should be refused, got %q", cmd, refusal)
		}
	}
	init := `{"command":"npm init -y","cwd":"site"}`
	if refusal := leanCheckInit(site, init, "Turn this into a Vite app"); refusal != "" {
		t.Errorf("a task that asks for Vite may run npm init, got %q", refusal)
	}
	if refusal := leanCheckInit(fakeFiles{}, `{"command":"npm init -y","cwd":"api"}`, "Start an API"); refusal != "" {
		t.Errorf("a folder with no page yet may start a Node project, got %q", refusal)
	}
	withPkg := fakeFiles{"site/index.html": "<h1>Hi</h1>", "site/package.json": "{}"}
	if refusal := leanCheckInit(withPkg, init, "Add a pricing section"); refusal != "" {
		t.Errorf("a project with a package.json is left alone, got %q", refusal)
	}
	if refusal := leanCheckInit(site, `{"command":"ls","cwd":"site"}`, "Add a pricing section"); refusal != "" {
		t.Errorf("other commands are left alone, got %q", refusal)
	}
}

// Live run: the 3B model asked to run npm install on the plain Blood-Tracker
// site. SpinUI showed the approval card first and refused the command only
// after the user allowed it. A command lean mode refuses never asks.
func TestLeanRefusesBeforeAskingToRun(t *testing.T) {
	t.Setenv("SPINUI_LOCAL_FULL", "")
	t.Setenv("SPINUI_AUTO_CHECK", "0")
	reg, proj := newTestRegistry(t, "site")
	writeManifest(t, proj, "index.html", "<!doctype html><title>Hi</title><h1>Hi</h1>")
	model := &standInModel{turn: func(n int, last string) (string, string, string) {
		if n == 1 {
			return "", "run_command", `{"command":"npm install","cwd":"site"}`
		}
		return "Done.", "", ""
	}}
	srv := model.serve(t)
	ag := New(llm.NewClientFromConfig(llm.Config{Provider: llm.LocalProviderID, BaseURL: srv.URL + "/v1", Model: "stand-in:3b"}), reg)
	asked := 0
	ag.SetApprovalHandler(func(ctx context.Context, toolName, args string) (bool, string, error) {
		asked++
		return true, args, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var refused string
	if _, err := ag.RunWithEvents(ctx, "Add a pricing section", func(e Event) bool {
		if e.Type == "tool_result" && e.Name == "run_command" {
			refused = e.Error
		}
		return true
	}); err != nil {
		t.Fatalf("run: %v", err)
	}
	if asked != 0 {
		t.Errorf("the approval card opened %d times for a command lean mode refuses", asked)
	}
	if !strings.HasPrefix(refused, "Not run: there is no package.json here") {
		t.Errorf("want npm install refused, got %q", refused)
	}
}
