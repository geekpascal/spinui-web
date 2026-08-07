package assess

import (
	"fmt"
	"path/filepath"
	"strings"
)

// enrichTimelinePlayback groups the flat scrubber into scored turns, colors
// prompt markers by judgment, and builds a coarse time-use mix.
func enrichTimelinePlayback(timeline []TimelineEvent, duration int, brief, role string) ([]TimelineEvent, []TimelineTurn, *TimelineMix) {
	if len(timeline) == 0 {
		return timeline, nil, nil
	}
	if duration < 1 {
		duration = 1
	}

	var promptIdx []int
	for i, ev := range timeline {
		if ev.Kind == "prompt" {
			promptIdx = append(promptIdx, i)
		}
	}

	turns := make([]TimelineTurn, 0, len(promptIdx))
	var prevPrompt string
	for n, idx := range promptIdx {
		endIdx := len(timeline)
		endOffset := duration
		if n+1 < len(promptIdx) {
			endIdx = promptIdx[n+1]
			endOffset = timeline[promptIdx[n+1]].OffsetSec
		} else {
			for j := idx + 1; j < len(timeline); j++ {
				if timeline[j].Kind == "submit" {
					endIdx = j
					endOffset = timeline[j].OffsetSec
					break
				}
			}
		}
		if endOffset < timeline[idx].OffsetSec {
			endOffset = timeline[idx].OffsetSec
		}

		slice := timeline[idx:endIdx]
		turn := analyzeTimelineTurn(n+1, idx, timeline[idx], slice, endOffset, prevPrompt, brief, role)
		prevPrompt = turn.Prompt

		timeline[idx].Judgment = turn.Judgment
		timeline[idx].ScoreImpact = turn.ScoreImpact
		timeline[idx].Flagged = turn.Flagged
		if timeline[idx].Turn == 0 {
			timeline[idx].Turn = turn.Number
		}

		turns = append(turns, turn)
	}

	for i := range timeline {
		switch timeline[i].Kind {
		case "recovery":
			if timeline[i].Judgment == "" {
				timeline[i].Judgment = "good"
				timeline[i].ScoreImpact = "Recovery: error handled"
			}
		case "focus":
			if timeline[i].Judgment == "" {
				timeline[i].Judgment = "warn"
				timeline[i].ScoreImpact = "Focus: left assessment window"
				timeline[i].Flagged = true
			}
		case "preview":
			if timeline[i].Judgment == "" {
				timeline[i].Judgment = "good"
				timeline[i].ScoreImpact = "Verification: preview opened"
			}
		}
	}

	return timeline, turns, buildTimelineMix(timeline, duration)
}

func analyzeTimelineTurn(
	number, eventIndex int,
	promptEv TimelineEvent,
	slice []TimelineEvent,
	endOffset int,
	prevPrompt, brief, role string,
) TimelineTurn {
	prompt := strings.TrimSpace(promptEv.Body)
	turn := TimelineTurn{
		Number:       number,
		OffsetSec:    promptEv.OffsetSec,
		EndOffsetSec: endOffset,
		Label:        promptEv.Label,
		Prompt:       prompt,
		EventIndex:   eventIndex,
		Judgment:     "neutral",
	}
	if turn.Label == "" {
		turn.Label = fmt.Sprintf("Ask %d", number)
	}

	var (
		hasEdit, hasExplore, hasPreview, hasTerminal, hasLint, hasRecovery bool
		hasSteer, hasPlan, lintClean                                       bool
		agentBits                                                          []string
		resultBits                                                         []string
		files                                                              []string
	)

	for _, ev := range slice {
		files = mergeUniqueStrings(files, ev.Files)
		switch ev.Kind {
		case "edit", "candidate_edit":
			hasEdit = true
			agentBits = appendUniqueLimited(agentBits, compactTurnAction(ev), 6)
		case "explore":
			hasExplore = true
			agentBits = appendUniqueLimited(agentBits, compactTurnAction(ev), 6)
		case "tool":
			agentBits = appendUniqueLimited(agentBits, compactTurnAction(ev), 6)
		case "terminal":
			hasTerminal = true
			agentBits = appendUniqueLimited(agentBits, "ran terminal checks", 6)
			resultBits = appendUniqueLimited(resultBits, "Verified with terminal", 4)
		case "preview":
			hasPreview = true
			resultBits = appendUniqueLimited(resultBits, "Opened live preview", 4)
		case "lint":
			hasLint = true
			if strings.Contains(strings.ToLower(ev.Label+" "+ev.Body), "clean") {
				lintClean = true
				resultBits = appendUniqueLimited(resultBits, "Lint clean", 4)
			} else {
				resultBits = appendUniqueLimited(resultBits, "Lint reported issues", 4)
			}
		case "recovery":
			hasRecovery = true
			resultBits = appendUniqueLimited(resultBits, "Recovered from an error", 4)
		case "steer":
			hasSteer = true
		case "plan":
			hasPlan = true
			agentBits = appendUniqueLimited(agentBits, "worked the plan", 6)
		case "focus":
			resultBits = appendUniqueLimited(resultBits, "Left the assessment window", 4)
		}
	}

	turn.Files = files
	turn.AgentSummary = strings.Join(agentBits, " · ")
	if turn.AgentSummary == "" && hasPlan {
		turn.AgentSummary = "Plan interaction"
	}
	if turn.AgentSummary == "" && hasSteer {
		turn.AgentSummary = "Candidate steered the agent"
	}
	if turn.AgentSummary == "" {
		turn.AgentSummary = "No agent tool activity recorded after this prompt"
	}

	verified := hasPreview || hasTerminal || (hasLint && lintClean)
	expectsPreview := challengeExpectsLivePreview(role)
	similarToPrev := prevPrompt != "" && promptSimilarity(prevPrompt, prompt) > 0.55

	var impacts []string
	switch {
	case isBriefEcho(prompt, brief):
		turn.Judgment = "warn"
		turn.Flagged = true
		impacts = append(impacts, "Prompt craft: brief paste")
		resultBits = appendUniqueLimited(resultBits, "Prompt mostly echoed the challenge brief", 4)
	case similarToPrev && !verified && hasEdit:
		turn.Judgment = "warn"
		turn.Flagged = true
		impacts = append(impacts, "Iteration: blind retry")
		resultBits = appendUniqueLimited(resultBits, "Near-identical retry without checking the prior result", 4)
	case hasEdit && !verified && expectsPreview:
		turn.Judgment = "warn"
		turn.Flagged = true
		impacts = append(impacts, "Verification: no preview")
		resultBits = appendUniqueLimited(resultBits, "Edited without opening the live preview", 4)
	case hasEdit && !verified && !hasTerminal && !hasLint:
		turn.Judgment = "warn"
		turn.Flagged = true
		impacts = append(impacts, "Verification: unchecked")
		resultBits = appendUniqueLimited(resultBits, "Changed code without a clear verification step", 4)
	case hasRecovery:
		turn.Judgment = "good"
		impacts = append(impacts, "Recovery: handled")
	case hasExplore && hasEdit && verified:
		turn.Judgment = "good"
		impacts = append(impacts, "Process: explore → edit → verify")
	case verified && (hasEdit || hasExplore || hasTerminal):
		turn.Judgment = "good"
		impacts = append(impacts, "Verification: checked")
	case hasExplore && !hasEdit:
		turn.Judgment = "good"
		impacts = append(impacts, "Decomposition: explored first")
	case isVaguePrompt(prompt) && number > 1:
		turn.Judgment = "warn"
		turn.Flagged = true
		impacts = append(impacts, "Prompt craft: thin direction")
	case isContextualPrompt(prompt) || isSpecificPrompt(prompt, brief):
		if turn.Judgment == "neutral" {
			turn.Judgment = "good"
			impacts = append(impacts, "Prompt craft: grounded")
		}
	}

	if len(impacts) == 0 {
		impacts = append(impacts, "No score flag on this turn")
	}
	turn.ScoreImpact = strings.Join(impacts, " · ")
	if len(resultBits) == 0 {
		if hasEdit {
			turn.Result = "Edits applied — verification not observed"
		} else {
			turn.Result = "Turn completed"
		}
	} else {
		turn.Result = strings.Join(resultBits, " · ")
	}
	return turn
}

func compactTurnAction(ev TimelineEvent) string {
	switch ev.Kind {
	case "edit", "candidate_edit":
		if len(ev.Files) == 1 {
			return "edited " + filepath.Base(ev.Files[0])
		}
		if len(ev.Files) > 1 {
			return fmt.Sprintf("edited %d files", len(ev.Files))
		}
		return "edited files"
	case "explore":
		if len(ev.Files) == 1 {
			return "read " + filepath.Base(ev.Files[0])
		}
		if len(ev.Files) > 1 {
			return fmt.Sprintf("read %d files", len(ev.Files))
		}
		return "explored code"
	case "tool":
		return strings.ToLower(humanToolName(ev.ToolName))
	default:
		return strings.TrimSpace(ev.Label)
	}
}

func appendUniqueLimited(dst []string, item string, limit int) []string {
	item = strings.TrimSpace(item)
	if item == "" || limit <= 0 {
		return dst
	}
	for _, existing := range dst {
		if existing == item {
			return dst
		}
	}
	if len(dst) >= limit {
		return dst
	}
	return append(dst, item)
}

func buildTimelineMix(timeline []TimelineEvent, duration int) *TimelineMix {
	if duration < 1 || len(timeline) == 0 {
		return nil
	}
	weights := map[string]float64{
		"prompt": 0, "steer": 0, "plan": 0, "attachment": 0,
		"edit": 0, "explore": 0, "tool": 0, "candidate_edit": 0, "candidate_file": 0,
		"clipboard": 0, "terminal": 0, "navigate": 0,
		"preview": 0, "lint": 0, "recovery": 0,
		"focus": 0,
	}
	for i, ev := range timeline {
		if _, ok := weights[ev.Kind]; !ok {
			continue
		}
		next := duration
		if i+1 < len(timeline) {
			next = timeline[i+1].OffsetSec
		}
		span := next - ev.OffsetSec
		if span < 1 {
			span = 1
		}
		if span > 120 {
			span = 120
		}
		weights[ev.Kind] += float64(span)
	}

	directing := weights["prompt"] + weights["steer"] + weights["plan"] + weights["attachment"]
	working := weights["edit"] + weights["explore"] + weights["tool"] + weights["candidate_edit"] +
		weights["candidate_file"] + weights["clipboard"] + weights["navigate"]
	verifying := weights["preview"] + weights["lint"] + weights["recovery"] + weights["terminal"]
	away := weights["focus"]
	total := directing + working + verifying + away
	if total <= 0 {
		return nil
	}
	pct := func(v float64) int {
		return int(v*100/total + 0.5)
	}
	mix := &TimelineMix{
		DirectingPct: pct(directing),
		WorkingPct:   pct(working),
		VerifyingPct: pct(verifying),
		AwayPct:      pct(away),
	}
	sum := mix.DirectingPct + mix.WorkingPct + mix.VerifyingPct + mix.AwayPct
	if sum != 100 && sum > 0 {
		mix.WorkingPct += 100 - sum
		if mix.WorkingPct < 0 {
			mix.DirectingPct += mix.WorkingPct
			mix.WorkingPct = 0
		}
	}
	return mix
}

func linkKeyMoments(moments []KeyMoment, timeline []TimelineEvent, turns []TimelineTurn) []KeyMoment {
	if len(moments) == 0 {
		return moments
	}
	findKind := func(kinds ...string) (TimelineEvent, bool) {
		want := map[string]bool{}
		for _, k := range kinds {
			want[k] = true
		}
		for _, ev := range timeline {
			if want[ev.Kind] {
				return ev, true
			}
		}
		return TimelineEvent{}, false
	}
	findFlaggedTurn := func(substr string) (TimelineTurn, bool) {
		substr = strings.ToLower(substr)
		for _, t := range turns {
			blob := strings.ToLower(t.ScoreImpact + " " + t.Result)
			if strings.Contains(blob, substr) && t.Flagged {
				return t, true
			}
		}
		for _, t := range turns {
			blob := strings.ToLower(t.ScoreImpact + " " + t.Result)
			if strings.Contains(blob, substr) {
				return t, true
			}
		}
		return TimelineTurn{}, false
	}
	firstPrompt := func() (TimelineTurn, bool) {
		if len(turns) == 0 {
			return TimelineTurn{}, false
		}
		return turns[0], true
	}
	firstGood := func() (TimelineTurn, bool) {
		for _, t := range turns {
			if t.Judgment == "good" {
				return t, true
			}
		}
		return firstPrompt()
	}

	out := make([]KeyMoment, len(moments))
	copy(out, moments)
	for i := range out {
		desc := strings.ToLower(out[i].Description)
		var offset, turnNum int
		linked := false
		switch {
		case strings.Contains(desc, "no preview") || strings.Contains(desc, "little verification") || strings.Contains(desc, "without visual"):
			if t, ok := findFlaggedTurn("verification"); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			} else if ev, ok := findKind("edit"); ok {
				offset, turnNum, linked = ev.OffsetSec, ev.Turn, true
			}
		case strings.Contains(desc, "retry") || strings.Contains(desc, "re-prompt"):
			if t, ok := findFlaggedTurn("blind retry"); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			} else if t, ok := findFlaggedTurn("iteration"); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			}
		case strings.Contains(desc, "preview") && out[i].Kind == "good":
			if ev, ok := findKind("preview"); ok {
				offset, turnNum, linked = ev.OffsetSec, ev.Turn, true
			}
		case strings.Contains(desc, "explored") || strings.Contains(desc, "read code"):
			if ev, ok := findKind("explore"); ok {
				offset, turnNum, linked = ev.OffsetSec, ev.Turn, true
			} else if t, ok := firstGood(); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			}
		case strings.Contains(desc, "plan"):
			if ev, ok := findKind("plan"); ok {
				offset, turnNum, linked = ev.OffsetSec, ev.Turn, true
			}
		case strings.Contains(desc, "tab switch"):
			if ev, ok := findKind("focus"); ok {
				offset, turnNum, linked = ev.OffsetSec, ev.Turn, true
			}
		case strings.Contains(desc, "brief") || strings.Contains(desc, "delegation") || strings.Contains(desc, "paste"):
			if t, ok := findFlaggedTurn("brief"); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			} else if t, ok := firstPrompt(); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			}
		case strings.Contains(desc, "structured") || strings.Contains(desc, "step-by-step") || strings.Contains(desc, "opening"):
			if t, ok := firstPrompt(); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			}
		case strings.Contains(desc, "recovery"):
			if ev, ok := findKind("recovery"); ok {
				offset, turnNum, linked = ev.OffsetSec, ev.Turn, true
			}
		case strings.Contains(desc, "criteria met") || strings.Contains(desc, "unverified") || strings.Contains(desc, "failed"):
			if ev, ok := findKind("submit"); ok {
				offset, linked = ev.OffsetSec, true
			}
		case out[i].Kind == "good":
			if t, ok := firstGood(); ok {
				offset, turnNum, linked = t.OffsetSec, t.Number, true
			}
		case out[i].Kind == "warn":
			for _, t := range turns {
				if t.Flagged {
					offset, turnNum, linked = t.OffsetSec, t.Number, true
					break
				}
			}
		}
		if linked {
			out[i].OffsetSec = offset
			out[i].Turn = turnNum
			out[i].Linked = true
		}
	}
	return out
}
