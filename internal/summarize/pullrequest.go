package summarize

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"

	"spinui/internal/llm"
)

const pullRequestSystem = `You write GitHub pull request titles and descriptions from a branch's commits and the files they change.

Reply in exactly this form, nothing before or after:
Title: <one line, under 70 characters, imperative mood, no trailing period>

<description in Markdown: one or two sentences on what the change does and why, then a "## Changes" heading with a short bullet list>

Rules:
- Describe what the branch changes for the people using or reviewing it.
- Don't invent changes, tests, issues or links that the commits don't show.
- No "This PR" opener, no emoji, no sign-off.`

// PullRequestText suggests a pull request's title and description from a
// branch's commits (subject, blank line, body; oldest first) and diff stat:
// the model's when there is one and its answer is usable, else built from
// the commits themselves.
func PullRequestText(ctx context.Context, client *llm.Client, project, branch string, commits []string, stat string) (title, body string) {
	if client != nil && len(commits) > 0 {
		sumCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if raw, err := client.QuickComplete(sumCtx, pullRequestSystem, pullRequestPrompt(project, branch, commits, stat), 1200); err == nil {
			if t, b, ok := parsePullRequestText(raw); ok {
				return t, b
			}
		}
	}
	return HeuristicPullRequestText(branch, commits)
}

func pullRequestPrompt(project, branch string, commits []string, stat string) string {
	var b strings.Builder
	b.WriteString("Project: " + project + "\nBranch: " + branch + "\n\nCommits, oldest first:\n")
	for _, c := range commits {
		b.WriteString("---\n" + strings.TrimSpace(cleanSubject(c)) + "\n")
	}
	if stat = strings.TrimSpace(stat); stat != "" {
		b.WriteString("\nFiles changed:\n" + stat + "\n")
	}
	return b.String()
}

// parsePullRequestText reads "Title: …" then the description.
func parsePullRequestText(raw string) (title, body string, ok bool) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```markdown")
	raw = strings.TrimSuffix(strings.TrimPrefix(raw, "```"), "```")
	first, rest, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	first = strings.TrimSpace(first)
	if !strings.HasPrefix(strings.ToLower(first), "title:") {
		return "", "", false
	}
	title = strings.Trim(strings.TrimSpace(first[len("title:"):]), "\"'`")
	title = strings.TrimSuffix(cleanSubject(title), ".")
	if title == "" || len([]rune(title)) > 100 {
		return "", "", false
	}
	return title, strings.TrimSpace(rest), true
}

var conventionalPrefix = regexp.MustCompile(`^[a-z]+(\([^)]*\))?!?:\s*`)

// cleanSubject drops SpinUI's "#HS:" mark and a Conventional Commits type
// from a commit subject, and capitalises what's left.
func cleanSubject(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSpace(strings.TrimPrefix(s, "#HS:"))
	s = conventionalPrefix.ReplaceAllString(s, "")
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// HeuristicPullRequestText builds a title and description without a model:
// one commit gives its own subject and body; several give the branch's
// name, or the newest subject when the name says nothing, and a list of
// the commits. (GitHub shows the files and line counts itself.)
func HeuristicPullRequestText(branch string, commits []string) (title, body string) {
	subjects := make([]string, 0, len(commits))
	for _, c := range commits {
		subject, _, _ := strings.Cut(strings.TrimSpace(c), "\n")
		if s := cleanSubject(subject); s != "" {
			subjects = append(subjects, s)
		}
	}
	if len(commits) == 1 && len(subjects) == 1 {
		_, rest, _ := strings.Cut(strings.TrimSpace(commits[0]), "\n")
		return subjects[0], strings.TrimSpace(rest)
	}
	title = branchTitle(branch)
	if title == "" && len(subjects) > 0 {
		title = subjects[len(subjects)-1]
	}
	if title == "" {
		title = "Changes from " + branch
	}
	var b strings.Builder
	if len(subjects) > 0 {
		b.WriteString("## Changes\n")
		for _, s := range subjects {
			b.WriteString("- " + s + "\n")
		}
	}
	return title, strings.TrimSpace(b.String())
}

var numberedBranch = regexp.MustCompile(`^(pr|patch|issue)-?\d+$`)

var branchKinds = map[string]bool{"feat": true, "feature": true, "fix": true, "bugfix": true, "hotfix": true,
	"chore": true, "docs": true, "refactor": true, "test": true, "tests": true, "ci": true, "perf": true, "style": true}

// branchTitle reads a title from a branch name: "feature/teal-heading" is
// "Teal heading". A name with nothing to read ("pr-7", "patch-1",
// "main") gives "".
func branchTitle(branch string) string {
	parts := strings.Split(branch, "/")
	name := parts[len(parts)-1]
	if len(parts) == 1 {
		if kind, rest, ok := strings.Cut(name, "-"); ok && branchKinds[strings.ToLower(kind)] {
			name = rest
		}
	}
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '.' })
	letters := 0
	for _, w := range words {
		for _, r := range w {
			if unicode.IsLetter(r) {
				letters++
			}
		}
	}
	lower := strings.ToLower(name)
	if letters < 3 || lower == "main" || lower == "master" || numberedBranch.MatchString(lower) {
		return ""
	}
	return cleanSubject(strings.Join(words, " "))
}
