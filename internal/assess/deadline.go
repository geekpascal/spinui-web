package assess

import "time"

// DeadlineGrace is a short buffer for clock skew / in-flight submit.
const DeadlineGrace = 15 * time.Second

// RunDeadline returns when an active assessment must be force-submitted.
func RunDeadline(run *Run) time.Time {
	if run == nil {
		return time.Time{}
	}
	limit := run.TimeLimitMinutes
	if limit <= 0 {
		limit = 30
	}
	return run.StartedAt.UTC().Add(time.Duration(limit)*time.Minute + DeadlineGrace)
}

// IsPastDeadline reports whether an active run has exceeded its time limit.
func IsPastDeadline(run *Run) bool {
	if run == nil || run.Status != RunStatusActive {
		return false
	}
	if run.StartedAt.IsZero() {
		return false
	}
	return time.Now().UTC().After(RunDeadline(run))
}

// ElapsedMinutes returns wall-clock minutes from start to submit (or now).
func ElapsedMinutes(run *Run) int {
	if run == nil || run.StartedAt.IsZero() {
		return 0
	}
	end := time.Now().UTC()
	if run.SubmittedAt != nil {
		end = run.SubmittedAt.UTC()
	}
	if !end.After(run.StartedAt) {
		return 0
	}
	mins := int(end.Sub(run.StartedAt.UTC()).Minutes())
	if mins == 0 && end.Sub(run.StartedAt.UTC()) > 0 {
		return 1
	}
	return mins
}
