package summarize

import (
	"context"
	"regexp"
	"strings"
	"time"

	"spinui/internal/llm"
)

const projectNameSystem = `You name software projects. Given a description of what someone wants to build, reply with ONLY a short folder name.

Rules:
- 1-3 words, lowercase, hyphen-separated (kebab-case)
- Name the THING being built, not the action. "build me a tip calculator" -> "tip-calculator"
- No filler words: build, make, create, app, please, want, need, simple, new
- No file extensions, no paths, no quotes, no explanation
- ASCII letters, digits and hyphens only

Examples:
"Build a kanban board with drag and drop" -> kanban-board
"I want a landing page for a coffee shop with a menu section" -> coffee-shop-landing
"make me a CLI that converts csv to json" -> csv-to-json
"a dashboard showing revenue charts for my store" -> revenue-dashboard`

var (
	projectNameAllowed = regexp.MustCompile(`[^a-z0-9-]+`)
	projectNameDashes  = regexp.MustCompile(`-{2,}`)
)

// projectNameStopWords are words that describe the request rather than the thing
// being built. Dropped by the heuristic fallback.
var projectNameStopWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "but": true,
	"i": true, "me": true, "my": true, "we": true, "our": true, "you": true, "your": true,
	"build": true, "make": true, "create": true, "generate": true, "write": true,
	"add": true, "please": true, "can": true, "could": true, "would": true,
	"want": true, "wants": true, "need": true, "needs": true, "like": true,
	"help": true, "let": true, "lets": true, "give": true, "show": true, "set": true,
	"up": true, "new": true, "simple": true, "basic": true, "quick": true, "small": true,
	"nice": true, "good": true, "clean": true, "modern": true, "beautiful": true,
	"app": true, "application": true, "project": true, "website": true, "site": true,
	"thing": true, "something": true, "some": true, "that": true, "which": true,
	"with": true, "for": true, "from": true, "to": true, "of": true, "in": true,
	"on": true, "at": true, "by": true, "as": true, "is": true, "it": true, "its": true,
	"using": true, "use": true, "uses": true, "do": true, "does": true, "will": true,
	"should": true, "must": true, "have": true, "has": true, "get": true, "put": true,
}

// ProjectName derives a folder name from a free-form build request. It asks the
// model for a name and falls back to a heuristic when that is unavailable or
// unusable, so project creation never blocks on the LLM.
func ProjectName(ctx context.Context, client *llm.Client, task string) string {
	task = strings.TrimSpace(task)
	if task == "" {
		return "app"
	}

	if client != nil {
		nameCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		// Reasoning models spend this budget thinking before emitting content —
		// too small a cap returns an empty string, silently forcing the fallback.
		if raw, err := client.QuickComplete(nameCtx, projectNameSystem, task, 512); err == nil {
			if name := normalizeProjectName(raw); isAcceptableProjectName(name) {
				return name
			}
		}
	}

	return HeuristicProjectName(task)
}

// HeuristicProjectName picks a name without the LLM by dropping request filler
// and keeping the first few meaningful words.
func HeuristicProjectName(task string) string {
	lower := strings.ToLower(strings.TrimSpace(task))

	// Only the first sentence describes the thing; the rest is usually detail.
	if idx := strings.IndexAny(lower, ".\n!?"); idx > 0 {
		lower = lower[:idx]
	}
	// "a kanban board that lets you..." — everything after the relative clause
	// is behavior, not identity.
	for _, cut := range []string{" that ", " which ", " where ", " so i ", " so that ", " with a ", " using "} {
		if idx := strings.Index(lower, cut); idx > 0 {
			lower = lower[:idx]
			break
		}
	}

	words := meaningfulWords(lower)
	if len(words) == 0 {
		// The clause cut removed everything of substance ("...app that converts
		// csv to json"). Retry against the whole request before giving up.
		words = meaningfulWords(strings.ToLower(task))
	}

	name := normalizeProjectName(strings.Join(words, "-"))
	if name == "" {
		return "app"
	}
	return name
}

// meaningfulWords returns up to three words that name a thing, skipping the
// filler that describes the request itself.
func meaningfulWords(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})

	var words []string
	for _, w := range fields {
		if projectNameStopWords[w] || len(w) < 2 {
			continue
		}
		words = append(words, w)
		if len(words) == 3 {
			break
		}
	}
	return words
}

func normalizeProjectName(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))

	// Models sometimes answer with quotes, backticks, or "Name: foo".
	name = strings.Trim(name, "`\"'")
	if idx := strings.LastIndex(name, ":"); idx >= 0 && idx < len(name)-1 {
		name = strings.TrimSpace(name[idx+1:])
	}
	// Keep only the first line/token — a chatty reply should not become a path.
	if idx := strings.IndexAny(name, "\n\r"); idx >= 0 {
		name = name[:idx]
	}
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, " ", "-")
	name = strings.ReplaceAll(name, "_", "-")
	name = projectNameAllowed.ReplaceAllString(name, "")
	name = projectNameDashes.ReplaceAllString(name, "-")
	name = strings.Trim(name, "-")

	if len(name) > 40 {
		name = strings.Trim(name[:40], "-")
	}
	return name
}

func isAcceptableProjectName(name string) bool {
	if name == "" || len(name) > 40 {
		return false
	}
	// A model that ignored the instruction and wrote a sentence.
	if strings.Count(name, "-") > 3 {
		return false
	}
	return true
}
