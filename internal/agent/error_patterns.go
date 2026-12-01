// Package agent: error_patterns.go — learns from repeated tool failures and
// injects targeted corrective guidance into the agent conversation.
//
// Rather than just blocking repeating calls (loopguard), this categorises
// failures into patterns (shell-abuse, path-confusion, edit-mismatch, etc.)
// and gives the model specific, actionable advice tailored to the pattern.

package agent

import (
	"fmt"
	"strings"
	"sync"
)

// errorPattern categorises why a tool call is failing.
type errorPattern int

const (
	patNone            errorPattern = iota
	patShellAbuse                   // using run_command for file browsing
	patPathConfusion                // absolute paths or wrong project prefix
	patEditMismatch                 // edit_file old_str not found / ambiguous
	patWriteTruncation              // write_file/append_file content too large
	patMissingProject               // writing files without a project prefix
	patRateLimit                    // API rate-limiting or quota errors
	patContextOverflow              // hitting context window limits
)

type errorLearner struct {
	mu          sync.Mutex
	counts      map[errorPattern]int
	summaries   map[errorPattern]string
	lastEmitted map[errorPattern]int
}

func newErrorLearner() *errorLearner {
	return &errorLearner{
		counts:      make(map[errorPattern]int),
		summaries:   make(map[errorPattern]string),
		lastEmitted: make(map[errorPattern]int),
	}
}

func (el *errorLearner) reset() {
	el.mu.Lock()
	defer el.mu.Unlock()
	el.counts = make(map[errorPattern]int)
	el.summaries = make(map[errorPattern]string)
	el.lastEmitted = make(map[errorPattern]int)
}

func (el *errorLearner) observe(toolName, args, errMsg string) {
	pat := classifyError(toolName, args, errMsg)
	if pat == patNone {
		return
	}
	el.mu.Lock()
	defer el.mu.Unlock()
	el.counts[pat]++
	el.summaries[pat] = truncateForSummary(errMsg, 200)
}

func (el *errorLearner) guidance() string {
	el.mu.Lock()
	defer el.mu.Unlock()

	if len(el.counts) == 0 {
		return ""
	}

	var msgs []string
	for pat, count := range el.counts {
		if count < 2 || count <= el.lastEmitted[pat] {
			continue
		}
		msg := patternGuidance(pat, count)
		if msg == "" {
			continue
		}
		el.lastEmitted[pat] = count
		msgs = append(msgs, msg)
	}
	if len(msgs) == 0 {
		return ""
	}
	return "\n\n## ⚠ Error Pattern Guidance\n" + strings.Join(msgs, "\n\n")
}

func patternGuidance(pat errorPattern, count int) string {
	switch pat {
	case patShellAbuse:
		return fmt.Sprintf(
			"[Pattern: %d commands refused for safety. sudo, shutting the computer down and deleting the whole project or home folder never run: do not retry them or work around the refusal. Do the work another way, or ask the user to run that command themselves.]",
			count,
		)
	case patPathConfusion:
		return fmt.Sprintf(
			"[Pattern: %d path errors. Use project-relative paths (e.g. \"my-app/index.html\"), not absolute. "+
				"Use list_dir on the project name to discover its structure.]",
			count,
		)
	case patEditMismatch:
		return fmt.Sprintf(
			"[Pattern: %d edit_file mismatches. Copy EXACT text as old_str including indentation. Add more context if not unique.]",
			count,
		)
	case patWriteTruncation:
		return fmt.Sprintf(
			"[Pattern: %d truncated writes. Split into smaller chunks. Use append_file for extras. "+
				"Keep each call under 6000 characters.]",
			count,
		)
	case patMissingProject:
		return fmt.Sprintf(
			"[Pattern: %d missing-project errors. All file paths must include a project prefix, e.g. \"my-app/file.js\".]",
			count,
		)
	case patRateLimit:
		return fmt.Sprintf(
			"[Pattern: %d rate-limit errors. API is rate-limiting. Wait and batch read-only calls.]",
			count,
		)
	case patContextOverflow:
		return fmt.Sprintf(
			"[Pattern: %d context-overflow errors. Compress output, be concise, avoid re-reading files.]",
			count,
		)
	}
	return ""
}

func classifyError(toolName, args, errMsg string) errorPattern {
	lower := strings.ToLower(errMsg)

	if toolName == "run_command" {
		if strings.Contains(lower, "sandbox") || strings.Contains(lower, "blocked") || strings.Contains(lower, "not allowed for safety") {
			return patShellAbuse
		}
	}

	if strings.Contains(lower, "absolute path") ||
		strings.Contains(lower, "path must stay inside") ||
		strings.Contains(lower, "cannot access") ||
		(strings.Contains(lower, "only project") && strings.Contains(lower, "open")) {
		return patPathConfusion
	}

	if toolName == "edit_file" {
		if strings.Contains(lower, "matched 0") || strings.Contains(lower, "not found") ||
			strings.Contains(lower, "ambiguous") ||
			(strings.Contains(lower, "matched") && strings.Contains(lower, "times")) {
			return patEditMismatch
		}
	}

	if (toolName == "write_file" || toolName == "append_file") &&
		(strings.Contains(lower, "truncated") || strings.Contains(lower, "too large") || strings.Contains(lower, "max")) {
		return patWriteTruncation
	}

	if (toolName == "write_file" || toolName == "append_file" || toolName == "read_file") &&
		(strings.Contains(lower, "cannot write") && strings.Contains(lower, "workspace root") ||
			strings.Contains(lower, "must include a project")) {
		return patMissingProject
	}

	if strings.Contains(lower, "rate limit") || strings.Contains(lower, "too many requests") || strings.Contains(lower, "429") {
		return patRateLimit
	}

	if strings.Contains(lower, "context length") || strings.Contains(lower, "maximum context") ||
		strings.Contains(lower, "token limit") || strings.Contains(lower, "reduce the length") {
		return patContextOverflow
	}

	return patNone
}

func truncateForSummary(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
