// Package summarize generates short commit messages via the LLM.
package summarize

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"spinui/internal/llm"
)

const (
	commitSystem = `You are an expert Git commit message writer. Generate a single-line Conventional Commits message for the described file changes.

Format: <type>(<scope>): <description>

Types: feat, fix, refactor, style, chore, docs, test, perf, ci
Scope: optional — area of code (ui, api, css, db, config, etc.)

Rules:
- Describe WHAT changed, not how
- Use imperative mood ("Add", "Fix", "Remove", not "Added", "Fixed")
- Max 72 characters total
- No quotes, no periods at end
- Be specific about files/components changed

Good examples:
- feat(ui): add hero section and navigation
- fix(css): resolve landing page layout overflow
- refactor: remove unused zip archive utility
- chore: scaffold Next.js project with TypeScript
- style: update color palette and spacing tokens
- docs: add API usage examples

Bad examples (never write these):
- updated 28 files
- pls continue
- added stuff
- some changes
- fix stuff
- chore: save project changes`
)

// ResolveCommitMessage picks the best commit line: AI summary, then heuristic, then minimal fallback.
func ResolveCommitMessage(ctx context.Context, client *llm.Client, project, changeSummary, taskHint string) string {
	changeSummary = strings.TrimSpace(changeSummary)
	if changeSummary == "" {
		return "#HS: chore: save project changes"
	}

	sumCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	if client != nil {
		user := buildCommitPrompt(project, changeSummary, taskHint)
		// Reasoning models consume this budget before emitting any content; a
		// tight cap returns "" and silently degrades every message to heuristics.
		if raw, err := client.QuickComplete(sumCtx, commitSystem, user, 512); err == nil {
			if msg := normalizeCommitMessage(raw); isAcceptableCommitMessage(msg) {
				return "#HS: " + msg
			}
		}
	}

	if msg := HeuristicCommitMessage(changeSummary); msg != "" {
		return "#HS: " + msg
	}
	return "#HS: chore: save project changes"
}

// CommitMessage summarizes staged file changes into a #HS: commit line.
func CommitMessage(ctx context.Context, client *llm.Client, project, changeSummary, taskHint string) (string, error) {
	msg := ResolveCommitMessage(ctx, client, project, changeSummary, taskHint)
	if !isAcceptableCommitMessage(msg) {
		return "", fmt.Errorf("could not derive commit message")
	}
	return msg, nil
}

// HeuristicCommitMessage describes changes from git output without the LLM.
func HeuristicCommitMessage(changeSummary string) string {
	changeSummary = strings.TrimSpace(changeSummary)
	if changeSummary == "" {
		return ""
	}

	files := parseChangedFiles(changeSummary)
	if len(files) == 0 {
		return ""
	}

	// Determine type from file changes
	hasNewFiles := false
	hasDeletedFiles := false
	hasModifiedFiles := false

	var paths []string
	for _, f := range files {
		paths = append(paths, f.path)
	}

	cssOnly := allCSS(paths)
	hasCSSFiles := hasCSS(paths)
	configFile := hasName(paths, "go.mod") || hasName(paths, "package.json") || hasName(paths, ".gitignore")

	for _, f := range files {
		switch f.status {
		case 'A':
			hasNewFiles = true
		case 'D':
			hasDeletedFiles = true
		case 'M', 'R', 'C':
			hasModifiedFiles = true
		}
	}

	// Scope detection
	scope := ""
	if cssOnly {
		scope = "css"
	} else if configFile {
		scope = "config"
	} else if hasCSSFiles {
		scope = "ui"
	} else if hasNewFiles && !hasModifiedFiles && !hasDeletedFiles {
		scope = "feat"
	}

	// Type detection
	changeType := "chore"
	if hasNewFiles && (hasModifiedFiles || hasDeletedFiles) {
		changeType = "feat"
	} else if hasNewFiles && !hasModifiedFiles {
		changeType = "feat"
	} else if hasDeletedFiles && !hasNewFiles {
		changeType = "refactor"
	} else if cssOnly {
		changeType = "style"
	} else if len(files) <= 2 {
		changeType = "fix"
	}

	// Build message from file labels
	labels := make([]string, 0, len(files))
	for _, f := range files {
		labels = append(labels, friendlyFileLabel(f.path))
	}

	message := changeType
	if scope != "" && scope != changeType {
		message += "(" + scope + ")"
	}
	message += ": "

	if len(labels) == 1 {
		verb := "update"
		if hasNewFiles && len(files) == 1 {
			verb = "add"
		} else if hasDeletedFiles && len(files) == 1 {
			verb = "remove"
		}
		message += verb + " " + labels[0]
	} else if len(labels) <= 3 {
		message += "update " + strings.Join(labels, ", ")
	} else {
		firstFile := friendlyFileLabel(filepath.Base(files[0].path))
		message += "update " + firstFile + " and " + fmt.Sprintf("%d other files", len(files)-1)
	}

	// Ensure max length
	if utf8.RuneCountInString(message) > 72 {
		runes := []rune(message)
		message = string(runes[:69]) + "..."
	}

	return message
}

// FallbackCommitMessage is kept for compatibility; prefer HeuristicCommitMessage.
func FallbackCommitMessage(changeSummary string) string {
	if msg := HeuristicCommitMessage(changeSummary); msg != "" {
		return "#HS: " + msg
	}
	return "#HS: chore: save project changes"
}

func buildCommitPrompt(project, changeSummary, taskHint string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Project: %s\n\n", project))

	if strings.TrimSpace(taskHint) != "" && !isVagueHint(taskHint) {
		b.WriteString(fmt.Sprintf("User task: %s\n\n", strings.TrimSpace(taskHint)))
	}

	b.WriteString("Changes:\n")
	b.WriteString(changeSummary)
	return b.String()
}

func isAcceptableCommitMessage(msg string) bool {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return false
	}

	// Strip #HS: or #Sui: prefix if present
	cleaned := msg
	if strings.HasPrefix(cleaned, "#HS:") {
		cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "#HS:"))
	} else if strings.HasPrefix(cleaned, "HS:") {
		cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "HS:"))
	} else if strings.HasPrefix(cleaned, "#Sui:") {
		cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "#Sui:"))
	} else if strings.HasPrefix(cleaned, "Sui:") {
		cleaned = strings.TrimSpace(strings.TrimPrefix(cleaned, "Sui:"))
	}

	if cleaned == "" {
		return false
	}

	lower := strings.ToLower(cleaned)

	// Reject common bad patterns
	badPatterns := []string{
		"updated 28", "pls continue", "added stuff", "some changes",
		"fix stuff", "save project changes", "changes at",
		"working on", "work in progress", "wip",
		"update 28", "update files",
	}
	for _, p := range badPatterns {
		if strings.Contains(lower, p) {
			return false
		}
	}

	// Must have a conventional commit type prefix
	validPrefixes := []string{
		"feat", "fix", "chore", "refactor", "style", "docs",
		"test", "perf", "ci", "build", "revert",
	}
	hasValidPrefix := false
	for _, p := range validPrefixes {
		if strings.HasPrefix(lower, p) {
			// Check it's followed by (, :, or space
			rest := lower[len(p):]
			if strings.HasPrefix(rest, "(") || strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, " ") {
				hasValidPrefix = true
				break
			}
		}
	}
	if !hasValidPrefix {
		return false
	}

	// Must have meaningful content after prefix
	colonIdx := strings.Index(cleaned, ":")
	if colonIdx < 0 || colonIdx == len(cleaned)-1 {
		return false
	}
	description := strings.TrimSpace(cleaned[colonIdx+1:])
	if len(splitWords(description)) < 2 {
		return false
	}

	const max = 72
	if utf8.RuneCountInString(cleaned) > max {
		return false
	}

	return true
}

func isVagueHint(hint string) bool {
	lower := strings.ToLower(strings.TrimSpace(hint))
	vague := []string{
		"", "continue", "pls continue", "please continue",
		"continue working", "continue please", "yes", "ok",
		"okay", "go ahead", "proceed", "do it", "make it work",
	}
	for _, v := range vague {
		if lower == v {
			return true
		}
	}
	return false
}

type changedFile struct {
	status byte
	path   string
}

func parseChangedFiles(summary string) []changedFile {
	var files []changedFile
	for _, line := range strings.Split(summary, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Match lines like: M\tpath/to/file.go or A\tpath/to/file.go
		if len(line) > 1 && (line[0] == 'M' || line[0] == 'A' || line[0] == 'D' || line[0] == 'R' || line[0] == 'C') {
			if line[1] == '\t' || line[1] == ' ' {
				path := strings.TrimSpace(line[2:])
				if path != "" {
					files = append(files, changedFile{status: line[0], path: path})
				}
			}
		}
	}
	return files
}

func friendlyFileLabel(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)

	// Remove common suffixes that add noise
	name = strings.TrimSuffix(name, ".min")
	name = strings.TrimSuffix(name, "_test")

	// Map extensions to readable labels
	switch ext {
	case ".go":
		return name + ".go"
	case ".js", ".jsx":
		return name + ".js"
	case ".ts", ".tsx":
		return name + ".ts"
	case ".css", ".scss", ".less":
		return name + ".css"
	case ".html", ".htm":
		return name + ".html"
	case ".json":
		return name + ".json"
	case ".md":
		return name + ".md"
	case ".yml", ".yaml":
		return name + ".yml"
	case ".svg":
		return name + ".svg"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return name + ".img"
	default:
		return base
	}
}

func allCSS(paths []string) bool {
	if len(paths) == 0 {
		return false
	}
	for _, p := range paths {
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".css" && ext != ".scss" && ext != ".less" {
			return false
		}
	}
	return true
}

func hasCSS(paths []string) bool {
	for _, p := range paths {
		ext := strings.ToLower(filepath.Ext(p))
		if ext == ".css" || ext == ".scss" || ext == ".less" {
			return true
		}
	}
	return false
}

func hasName(paths []string, name string) bool {
	for _, p := range paths {
		if strings.HasSuffix(p, name) || p == name {
			return true
		}
	}
	return false
}

func normalizeCommitMessage(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Remove trailing punctuation
	s = strings.TrimRight(s, ".,!?;:")
	// Remove common wrapping
	s = strings.Trim(s, "\"'`*_")
	// Remove leading list markers
	s = regexp.MustCompile(`^[-*•]\s*`).ReplaceAllString(s, "")
	s = strings.Join(strings.Fields(s), " ")

	// Strip #HS: or #Sui: prefix if present
	if strings.HasPrefix(s, "#HS:") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "#HS:"))
	} else if strings.HasPrefix(s, "HS:") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "HS:"))
	} else if strings.HasPrefix(s, "#Sui:") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "#Sui:"))
	} else if strings.HasPrefix(s, "Sui:") {
		s = strings.TrimSpace(strings.TrimPrefix(s, "Sui:"))
	}

	if s == "" || s == "#HS" || strings.EqualFold(s, "HS") || s == "#Sui" || strings.EqualFold(s, "Sui") {
		return ""
	}

	const max = 72
	if utf8.RuneCountInString(s) > max {
		runes := []rune(s)
		s = string(runes[:max-1]) + "…"
	}
	return s
}

func splitWords(s string) []string {
	var out []string
	for _, word := range strings.Fields(s) {
		word = strings.Trim(word, ".,!?;:")
		if word != "" {
			out = append(out, word)
		}
	}
	return out
}

func cleanText(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

