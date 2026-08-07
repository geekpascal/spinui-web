package agent

import (
	"fmt"
	"strings"

	"spinui/internal/tools"
)

// SelfHealConfig controls auto-lint behavior.
type SelfHealConfig struct {
	Enabled    bool
	MaxRetries int // Max auto-fix attempts per step
}

// DefaultSelfHealConfig returns the default self-healing config.
func DefaultSelfHealConfig() SelfHealConfig {
	return SelfHealConfig{
		Enabled:    true,
		MaxRetries: 2,
	}
}

// SelfHealer runs lint on mutated files and generates feedback for the model.
type SelfHealer struct {
	tracker *tools.LintTracker
	config  SelfHealConfig
}

// NewSelfHealer creates a self-healing service.
func NewSelfHealer(config SelfHealConfig) *SelfHealer {
	return &SelfHealer{
		tracker: tools.NewLintTracker(),
		config:  config,
	}
}

// Tracker returns the lint tracker for recording mutations.
func (sh *SelfHealer) Tracker() *tools.LintTracker {
	return sh.tracker
}

// FlushLintFeedback runs lint on all pending mutations and returns feedback.
func (sh *SelfHealer) FlushLintFeedback(reg *tools.Registry) []LintFeedback {
	results := tools.RunLintOnMutations(reg, sh.tracker)
	var feedback []LintFeedback
	for _, r := range results {
		if !r.Clean {
			feedback = append(feedback, LintFeedback{
				Path:     r.Path,
				Errors:   r.Errors,
				Severity: "warning",
			})
		}
	}
	return feedback
}

// LintFeedback is lint output to feed back to the model.
type LintFeedback struct {
	Path     string `json:"path"`
	Errors   string `json:"errors"`
	Severity string `json:"severity"` // "warning" or "error"
}

// FormatLintFeedback formats lint issues for the model's context.
func FormatLintFeedback(items []LintFeedback) string {
	if len(items) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("## Lint Check Results\n")
	b.WriteString("The following files have issues that should be fixed:\n\n")

	for _, item := range items {
		b.WriteString(fmt.Sprintf("### %s\n", item.Path))
		b.WriteString(fmt.Sprintf("```\n%s\n```\n\n", item.Errors))
	}

	b.WriteString("Please fix these issues using write_file or append_file, then re-run lint_code to verify.\n")
	return b.String()
}

// HasErrors returns true if any feedback has errors.
func HasErrors(items []LintFeedback) bool {
	for _, item := range items {
		if item.Severity == "error" {
			return true
		}
	}
	return false
}
