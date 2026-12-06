// Package agent: progress.go — step-budget tracking with progressive tightening.
//
// Tracks how many steps the agent has taken, warns when approaching the budget,
// and provides progressive guidance to encourage timely completion.

package agent

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type progressTracker struct {
	step       int
	maxSteps   int
	lastWarnAt int
}

func newProgressTracker() *progressTracker {
	return &progressTracker{
		maxSteps: maxIterations(),
	}
}

// maxIterations is how many steps a run may take before it pauses and asks
// to go on. By default there is no such limit, as in Claude Code: a run goes
// on until the work is done or the user presses Stop, and the loop guard
// stops a call that keeps failing. MAX_ITERATIONS sets one; 0 means none.
func maxIterations() int {
	if v := strings.TrimSpace(os.Getenv("MAX_ITERATIONS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

// advance increments the counter and returns guidance if near budget.
func (pt *progressTracker) advance() string {
	pt.step++
	if pt.maxSteps <= 0 {
		return "" // no limit, so no budget to warn about
	}
	remaining := pt.maxSteps - pt.step
	pct := float64(pt.step) / float64(pt.maxSteps)

	switch {
	case remaining <= 3:
		if pt.lastWarnAt != pt.step {
			pt.lastWarnAt = pt.step
			return fmt.Sprintf(
				"\n\n## ⚠ CRITICAL: Only %d step(s) remaining (%d/%d). "+
					"Deliver your final answer NOW. No more tool calls unless essential.",
				remaining, pt.step, pt.maxSteps,
			)
		}
	case remaining <= 8:
		if pt.step-pt.lastWarnAt >= 5 {
			pt.lastWarnAt = pt.step
			return fmt.Sprintf(
				"\n\n## ⚠ Budget: %d steps left (%.0f%% used). Focus on finishing — avoid exploration.",
				remaining, pct*100,
			)
		}
	case remaining <= 20:
		if pt.step-pt.lastWarnAt >= 12 {
			pt.lastWarnAt = pt.step
			return fmt.Sprintf(
				"\n\n## Note: %d/%d steps used (%.0f%%). Batch read-only operations together.",
				pt.step, pt.maxSteps, pct*100,
			)
		}
	}
	return ""
}
