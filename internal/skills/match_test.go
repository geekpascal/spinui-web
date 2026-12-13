package skills

import (
	"slices"
	"testing"
)

// installed is a set like a real one: long descriptions that name the tasks
// they are not for, several skills about the same subject, and short ones
// that start with "use when".
func installed() []Skill {
	return []Skill{
		{Name: "docx", Scope: "global", Description: "Use this skill to create, read, edit or change Word documents (.docx). Use it for any Word document, Word template, or Word report with headings, page numbers and a table of contents, and for tracked changes or comments in Word. Do NOT use it for PDFs, spreadsheets, Google Docs, settings pages, login forms, or coding work that has nothing to do with documents."},
		{Name: "xlsx", Scope: "global", Description: "Use this skill when a spreadsheet is the main input or output: open, read, edit or fix an .xlsx, .csv or .tsv spreadsheet, add columns and formulas, format cells, or clean up messy rows into a proper spreadsheet. Do NOT trigger when the main output is a Word document, an HTML report, a script or a database pipeline."},
		{Name: "pptx", Scope: "global", Description: "Use this skill when slides are involved in any way: make a slide deck, pitch deck or presentation, read or extract text from a presentation, edit slides, or combine and split .pptx slide files. Trigger on deck, slides or presentation, even when the content ends up in an email or summary."},
		{Name: "pdf", Scope: "global", Description: "Use this skill for anything with PDF files: extract text and tables from a PDF, merge or split PDFs, rotate pages, add watermarks, fill PDF forms, or run OCR on a scanned PDF."},
		{Name: "claude-api", Scope: "global", Description: "Reference for the Claude API and the Anthropic SDK: model ids, pricing, streaming, tool use, caching, agents and token counting. Read it when the code imports anthropic or the user asks about Claude models. Skip when the project uses another provider, or for commits, readme updates and general programming."},
		{Name: "frontend-design", Scope: "global", Description: "Guidance for distinctive visual design when building new UI: typography, layout and color choices for landing pages and components."},
		{Name: "mcp-builder", Scope: "global", Description: "Guide for creating MCP servers that let models use external services through well designed tools, in Python or TypeScript with the MCP SDK."},
		{Name: "systematic-debugging", Scope: "global", Description: "Use when you meet a bug, a failing test or unexpected behavior, before proposing fixes."},
		{Name: "test-driven-development", Scope: "global", Description: "Use when implementing a feature or bugfix, before writing implementation code."},
		{Name: "requesting-code-review", Scope: "global", Description: "Use when completing tasks or before merging, to check that the work meets its requirements."},
		{Name: "using-git-worktrees", Scope: "global", Description: "Use when starting feature work that needs its own workspace: creates git worktrees."},
		{Name: "writing-skills", Scope: "global", Description: "Use when creating or editing skills, or checking that skills work."},
	}
}

func matchedNames(task string) []string {
	var names []string
	for _, sk := range MatchForTask(installed(), task) {
		names = append(names, sk.Name)
	}
	return names
}

func TestMatchForTaskLeavesOrdinaryRequestsAlone(t *testing.T) {
	for _, task := range []string{
		"fix the login bug in the settings page",
		"update the readme and commit",
		"start the server",
		"add a dark mode toggle",
		"write a simple plan",
		"build a pricing page for my bakery",
		"explain how the router works",
		"how can we improve this application, which is yourself, so how can you improve yourself to be much better in your environment? let me know. check for things not currectly optimised well, compare and suggest improvement",
	} {
		if got := matchedNames(task); len(got) != 0 {
			t.Errorf("%q matched %v, want none", task, got)
		}
	}
}

func TestMatchForTaskFindsTheRightSkill(t *testing.T) {
	for task, want := range map[string]string{
		"write a word document with the meeting notes":       "docx",
		"make a spreadsheet of my expenses":                  "xlsx",
		"turn the report into a slide deck for the board":    "pptx",
		"fill in the tax form pdf":                           "pdf",
		"add claude to my app using the anthropic api":       "claude-api",
		"build an mcp server for our tickets":                "mcp-builder",
		"use git worktrees for this feature":                 "using-git-worktrees",
		"use the frontend design skill on the pricing table": "frontend-design",
	} {
		got := matchedNames(task)
		if len(got) == 0 || got[0] != want {
			t.Errorf("%q matched %v, want %s first", task, got, want)
		}
	}
	if got := matchedNames("write a word document with the meeting notes"); slices.Contains(got, "xlsx") {
		t.Errorf("xlsx matched a Word document, which its description rules out: %v", got)
	}
}

// A pasted page shares a word or two with every skill.
func TestMatchForTaskExpectsMoreOfALongTask(t *testing.T) {
	pasted := `The current list is solid for a full-stack engineer, but a few things would make it stronger.
		Lead with the outcome of each job rather than the duties, and put numbers on it: revenue, latency, team size.
		Move the streaming dashboard to the top, since it shows design and backend skills together. Shorten the summary
		to three lines, merge the two freelance entries, and drop the table of tools in favour of one line per project.
		Mention the review process you set up, the pricing experiment, and how you split the team in two for the launch.`
	if got := matchedNames(pasted); len(got) != 0 {
		t.Errorf("a pasted text matched %v, want none", got)
	}
	if got := matchedNames(pasted + " and then fill in the pdf form with the pdf skill, /pdf"); !slices.Contains(got, "pdf") {
		t.Errorf("a long task that names a skill matched %v, want pdf", got)
	}
}

func TestMentionsWholeWords(t *testing.T) {
	for _, c := range []struct {
		text, phrase string
		want         bool
	}{
		{"fix the pdf export", "pdf", true},
		{"open pdfs", "pdf", false},
		{"google and go", "go", true},
		{"google it", "go", false},
		{"report.docx", "docx", true},
		{"anything", "", false},
	} {
		if got := mentions(c.text, c.phrase); got != c.want {
			t.Errorf("mentions(%q, %q) = %v, want %v", c.text, c.phrase, got, c.want)
		}
	}
}
