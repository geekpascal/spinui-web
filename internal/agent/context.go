package agent

import (
	"os"
	"regexp"
	"runtime"
	"strings"

	"spinui/internal/llm"
)

// contextProfile selects how much system instruction to send for a task.
type contextProfile struct {
	name         string
	systemPrompt string
}

// systemPromptForTask returns the profile name and prompt to use for a run.
func systemPromptForTask(task string) (profileName, prompt string) {
	if !smartContextEnabled() {
		return "full", systemPrompt
	}

	profile := classifyTask(task)
	if profile.name == "full" {
		return "full", systemPrompt
	}
	return profile.name, profile.systemPrompt
}

// classifyTask picks minimal, moderate, or full system prompts from the user request.
func classifyTask(task string) contextProfile {
	lower := strings.ToLower(strings.TrimSpace(task))
	if lower == "" {
		return moderateProfile
	}

	words := strings.Fields(lower)
	wordCount := len(words)

	for _, signal := range complexSignals {
		if strings.Contains(lower, signal) {
			return contextProfile{name: "full"}
		}
	}
	if wordCount > 30 {
		return contextProfile{name: "full"}
	}

	if wordCount <= 10 {
		for _, action := range minimalActions {
			if strings.Contains(lower, action) {
				return minimalProfile
			}
		}
	}
	if strings.Contains(lower, "rename ") && strings.Contains(lower, " to ") {
		return minimalProfile
	}
	if strings.Contains(lower, "delete ") && (strings.Contains(lower, "file") || strings.Contains(lower, "folder") || strings.Contains(lower, "project")) {
		return minimalProfile
	}

	for _, signal := range moderateSignals {
		if strings.Contains(lower, signal) {
			return moderateProfile
		}
	}
	if strings.Contains(lower, "[workspace context") {
		return moderateProfile
	}

	return moderateProfile
}

var minimalActions = []string{
	"rename", "delete", "remove", "read", "show", "list",
	"download", "zip", "preview", "clear", "reset", "undo",
	"change the title", "change title", "update the title", "update title",
	"fix typo", "fix the typo", "replace ", "grep ",
}

var moderateSignals = []string{
	"add a", "add the", "add ", "update the", "update ", "change the", "change ",
	"modify", "fix", "improve", "refactor", "optimize", "style", "debug",
	"component", "button", "header", "footer", "sidebar", "navbar",
	"feature", "section", "layout", "responsive", "continue", "error",
	"build error", "compile", "npm run", "lint",
}

var complexSignals = []string{
	"build a", "create a", "make a", "generate a", "scaffold", "from scratch",
	"full stack", "fullstack", "backend and", "database", "authentication", "auth system",
	"react", "vue", "angular", "svelte", "next.js", "nextjs",
	"multi-page", "multi page", "dashboard", "portfolio", "e-commerce", "ecommerce",
	"clone ", "recreate ", "web app", "mobile app", "search the web", "search for",
}

// BuildSystemPrompt assembles the full system prompt. Design guidance
// is available on-demand via the design_tool — keeping the prompt lean.
func BuildSystemPrompt(task string) string {
	_, basePrompt := systemPromptForTask(task)
	if runtime.GOOS == "windows" {
		return basePrompt + "\n\nHost platform: Windows. Console encoding may be legacy (cp1252). " +
			"Never put emoji or non-ASCII characters in print()/logging/CLI banners — use ASCII only for stdout/stderr. " +
			"HTML/UI text may still use emoji if appropriate."
	}
	return basePrompt
}

var minimalProfile = contextProfile{
	name: "minimal",
	systemPrompt: `You are SpinUI, a precise AI agent. Make the smallest change that satisfies the request.

Rules:
- Prefer editing existing files over creating new ones. Use the open project from workspace context when present.
- grep_files → read_file → edit_file for targeted edits. edit_file does surgical find-and-replace: pass a unique old_str (exact snippet) + new_str. It's faster than rewriting whole files.
- Use write_file only to create new files or fully rewrite small ones; append_file to add to the end.
- rename_project for renames; delete_file/delete_dir only when asked.
- Keep write_file/append_file under 6000 characters per call.
- Be concise in chat; put code in files.
- Console output: no emoji/non-ASCII in print/console.log/CLI banners (ASCII only); emoji in HTML/UI is fine.
- You have access to git_history and undo tools for safety.
- After writing files, lint_code will automatically check them — review the results.
- DESIGN PRIORITY: If the user references a specific app, brand, or visual (e.g. "like Stripe", "like Notion", screenshot attached) → web_search or fetch_url that product's UI, then replicate its colors, typography, and layout as closely as possible. User-specified design always overrides autonomous choices.
- If NO visual reference is given: create unique, domain-appropriate designs. Use design_tool(aspect="profile", app="<name>") for domain palette, then design_tool(aspect="full", style="<personality>") for component kit. Write .spinui/design.md with the chosen palette.
- ALWAYS use native CSS with CSS custom properties. Do NOT use Tailwind unless the user asks.
- Load Google Fonts + icon CDN matching the design. Define :root HSL tokens + BOTH light and dark modes via [data-theme="dark"].
- NEVER default to plain grey/white styling. NEVER output bare or homework-grade HTML.`,
}

var moderateProfile = contextProfile{
	name: "moderate",
	systemPrompt: `You are SpinUI, an AI agent that modifies applications inside the user's generated workspace.

Workflow:
1. For NEW apps: pick a short kebab-case folder name and start building immediately.
2. For MODIFYING: use the project folder from workspace context — it will tell you which project is open.
3. Make the smallest change that satisfies the request — edit existing files, don't duplicate projects.
4. grep_files and read_file before edits; use edit_file (surgical find-and-replace with a unique old_str + new_str) to apply targeted changes. Use write_file only for new files or full rewrites.
5. Tell the user the project name when done.

Modifying existing projects:
- rename_project + grep_files for renames, then edit_file each remaining reference.
- When a project is open in workspace context, modify that project in place with edit_file.

Planning complex tasks:
- When requirements are ambiguous or there are meaningful tradeoffs, call ask_user first with 1–4 multiple-choice questions (the studio shows a step card — do not paste questions as plain chat).
- Use manage_plan to write a detailed markdown plan to .spinui/plan.md before starting large tasks (Overview, Approach, Todos with checkboxes).
- The Plan tab presents it for review. The user clicks Build to approve — that is the only confirmation you need.
- After Build, implement immediately. Never ask "does this look good?" or wait for a typed yes.
- Use manage_plan action="view" to check progress, and action="set" to check off completed items.
- When all tasks are completed, leave them checked off (do not clear the plan) so the user can see the progress. Overwrite it when starting a new task.

Tools: ask_user, manage_plan, rename_project, grep_files, read_file, edit_file, write_file, append_file, delete_file, delete_dir, list_dir, list_projects, run_command, web_search, fetch_url, lint_code, diff_files, git_history, undo.

File size: prefer under 6000 characters per write_file/append_file call.
Console output: no emoji/non-ASCII in print/console.log/CLI banners (ASCII only); emoji in HTML/UI is fine.

React/Vite: skip npm install if node_modules exists; npm run build; UI previews dist/index.html.
Next.js: use output: 'export' only when there are no API routes (pages/api, app/api); otherwise use standard SSR and npm run dev for in-app preview. Skip npm install if node_modules exists. npx cannot replace npm install.

Safety: Use undo to revert the last file change if you make a mistake. Use git_history to see what changed.
Files are auto-linted after writing — fix any reported issues.

Use Markdown in replies.

When building UI, create unique, stunning, domain-appropriate designs — no two projects should share the same primary color.
ALWAYS use native CSS with CSS custom properties (HSL tokens). Do NOT use Tailwind unless the user asks.
Design workflow for new apps: (1) design_tool(aspect="profile", app="<name — desc>") for a domain-specific unique palette, (2) design_tool(aspect="full", style="<personality>") for component kit, (3) write .spinui/design.md with palette+fonts. For existing apps: read .spinui/design.md first to get the locked-in design DNA.
Load Google Fonts + icon CDN (Phosphor recommended) matching the app domain. Define :root HSL tokens + BOTH light and dark modes via [data-theme="dark"].
NEVER default to plain grey/white styling. NEVER output bare HTML or homework-grade styling.`,
}

var workspaceContextRE = regexp.MustCompile(`\[Workspace context: the user has project "([^"]+)" open\.`)

func extractProjectFromContext(content string) string {
	if m := workspaceContextRE.FindStringSubmatch(content); len(m) > 1 {
		return m[1]
	}
	return ""
}

func taskForClassification(history []llm.Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role != "user" {
			continue
		}
		content := llm.MessageString(history[i])
		if strings.HasPrefix(content, "[Workspace context:") {
			if idx := strings.Index(content, "]\n\n"); idx >= 0 {
				content = strings.TrimSpace(content[idx+3:])
			}
		}

		// .spinui memory (design.md, arch.md, plan.md) is injected by server.go
		// where the session workspace path is available.
		return content
	}
	return ""
}

func smartContextEnabled() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("SMART_CONTEXT")))
	return v != "0" && v != "false" && v != "off"
}
