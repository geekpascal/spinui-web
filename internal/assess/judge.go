package assess

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"spinui/internal/llm"
)

// runAIJudge asks an LLM to review the session transcript against the
// HyperHat rubric and produce a qualitative report (narrative, strengths,
// improvements). It is strictly best-effort: any failure (no API key,
// timeout, malformed response) returns nil and scoring proceeds rules-only.
//
// Set ASSESS_AI_JUDGE=off to disable.
func runAIJudge(run *Run, ch Challenge, s signals, dims map[string]int, completion CompletionResult) *AIInsights {
	if strings.EqualFold(os.Getenv("ASSESS_AI_JUDGE"), "off") {
		return nil
	}
	client, err := llm.NewClient()
	if err != nil {
		return nil // no provider configured — rules-only scoring
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	system := `You are the HyperHat assessment judge. HyperHat measures how well a person works WITH an AI coding agent — not whether they can code from scratch. You review a candidate's session transcript and telemetry summary against this rubric:

- Prompt Quality: specific, contextual, actionable direction beats vague commands.
- Verification: checking the agent's output (preview, reading code) before trusting it.
- Iteration Efficiency: direct progress; no thrashing or blind retries.
- Task Decomposition: working in deliberate steps with a plan.
- Recovery & Debugging: diagnosing failures before re-prompting.
- Output Quality: whether the final result met the brief.

Red flags to call out honestly when evidenced: pasting the challenge brief (verbatim or lightly paraphrased) as the main prompt (that is delegation, not direction — skilled operators restate the task in their own words, sequence it, and add constraints), burning excessive tokens through unfocused iteration, and accepting output without checking it.

Respond with ONLY a JSON object, no markdown fences, in this exact shape:
{"patternSummary":"2-4 sentence summary of how this candidate works with AI","promptTips":["tip 1","tip 2"],"coachNote":"one sentence of overall coaching guidance"}

Rules: patternSummary must be concrete and reference actual behavior from the transcript. 1-3 promptTips, each a single crisp sentence. coachNote must be constructive and forward-looking. Never invent behavior that is not evidenced. Address the candidate as "you".`

	user := buildJudgePrompt(run, ch, s, dims, completion)

	raw, err := client.QuickComplete(ctx, system, user, 600)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}

	insights := parseJudgeResponse(raw)
	if insights == nil {
		return nil
	}
	return insights
}

func buildJudgePrompt(run *Run, ch Challenge, s signals, dims map[string]int, completion CompletionResult) string {
	var b strings.Builder

	fmt.Fprintf(&b, "CHALLENGE: %s (%s track, %s level, %d min limit)\n", ch.Title, ch.Role, ch.Difficulty, ch.TimeLimitMinutes)

	brief := ch.Brief
	if len(brief) > 900 {
		brief = brief[:900] + "…"
	}
	fmt.Fprintf(&b, "\nBRIEF:\n%s\n", brief)

	fmt.Fprintf(&b, "\nTELEMETRY SUMMARY:\n")
	fmt.Fprintf(&b, "- prompts sent: %d (avg length %d chars)\n", s.promptCount, s.avgPromptLen)
	fmt.Fprintf(&b, "- preview opens: %d, tool calls observed: %d\n", s.previewCount, s.toolCallCount)
	fmt.Fprintf(&b, "- explored code before first edit: %v\n", s.exploredFirst)
	fmt.Fprintf(&b, "- near-identical blind retries: %d\n", s.blindRetries)
	fmt.Fprintf(&b, "- prompts that were mostly the brief pasted verbatim: %d\n", s.briefEchoPrompts)
	if s.totalTokens > 0 {
		soft, hard := tokenBudgets(ch.Difficulty)
		fmt.Fprintf(&b, "- LLM tokens consumed: ~%s (budget ~%s soft / ~%s hard for %s)\n",
			formatCompactInt(s.totalTokens), formatCompactInt(soft), formatCompactInt(hard), ch.Difficulty)
		band, eff := tokenEconomy(s, ch.Difficulty, completion)
		fmt.Fprintf(&b, "- token economy: %s (%d/100)\n", band, eff)
	}
	fmt.Fprintf(&b, "- tab switches: %d, session length: %d min\n", s.tabSwitches, s.durationMinutes)

	fmt.Fprintf(&b, "\nOBJECTIVE COMPLETION (status=%s, passed=%v):\n", completion.Status, completion.Passed)
	if completion.Evidence.Reason != "" {
		fmt.Fprintf(&b, "Evidence gate: %s\n", completion.Evidence.Reason)
	}
	for _, c := range completion.Checks {
		status := "PASS"
		if c.Status != "" {
			status = strings.ToUpper(c.Status)
		} else if !c.Passed {
			status = "FAIL"
		}
		label := c.Label
		if label == "" {
			label = c.ID
		}
		fmt.Fprintf(&b, "- [%s] %s\n", status, label)
	}

	fmt.Fprintf(&b, "\nRULES-BASED DIMENSION SCORES (0-200):\n")
	for k, v := range dims {
		fmt.Fprintf(&b, "- %s: %d\n", k, v)
	}

	fmt.Fprintf(&b, "\nCANDIDATE PROMPTS (in order):\n")
	const maxPrompts = 25
	prompts := s.promptTexts
	if len(prompts) > maxPrompts {
		prompts = prompts[len(prompts)-maxPrompts:]
		fmt.Fprintf(&b, "(earlier prompts truncated)\n")
	}
	for i, p := range prompts {
		p = strings.TrimSpace(p)
		if len(p) > 400 {
			p = p[:400] + "…"
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, p)
	}

	return b.String()
}

// parseJudgeResponse tolerates prose or markdown fences around the JSON.
func parseJudgeResponse(raw string) *AIInsights {
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start == -1 || end == -1 || end <= start {
		return nil
	}
	var out AIInsights
	if err := json.Unmarshal([]byte(raw[start:end+1]), &out); err != nil {
		return nil
	}
	if strings.TrimSpace(out.CoachNote) == "" && len(out.PromptTips) == 0 && strings.TrimSpace(out.PatternSummary) == "" {
		return nil
	}
	return &out
}
