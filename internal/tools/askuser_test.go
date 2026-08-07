package tools

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeAskUserQuestions(t *testing.T) {
	allow := true
	questions := sanitizeAskUserQuestions([]AskUserQuestion{
		{
			Prompt: "How should training be priced?",
			Options: []AskUserOption{
				{Label: "Per course", Description: "One fee per campaign"},
				{Label: "Membership", Description: "One fee unlocks all"},
			},
			AllowOther: &allow,
		},
		{
			Prompt:  "Too few options",
			Options: []AskUserOption{{Label: "Only one"}},
		},
	})
	if len(questions) != 1 {
		t.Fatalf("expected 1 sanitized question, got %d", len(questions))
	}
	if questions[0].ID != "q1" {
		t.Fatalf("expected auto id q1, got %q", questions[0].ID)
	}
	if len(questions[0].Options) != 2 {
		t.Fatalf("expected 2 options, got %d", len(questions[0].Options))
	}
}

func TestFormatAskUserAnswers(t *testing.T) {
	allow := true
	payload := AskUserArgs{
		Questions: []AskUserQuestion{
			{
				ID:     "pricing",
				Prompt: "How should training be priced?",
				Options: []AskUserOption{
					{ID: "per_course", Label: "Per course"},
					{ID: "mixed", Label: "Mixed"},
				},
				AllowOther: &allow,
			},
		},
		Answers: []AskUserAnswer{
			{
				QuestionID: "pricing",
				OptionIDs:  []string{"per_course"},
				Labels:     []string{"Per course"},
			},
		},
	}
	out := formatAskUserAnswers(payload)
	if !strings.Contains(out, "How should training be priced?") {
		t.Fatalf("missing prompt in output: %s", out)
	}
	if !strings.Contains(out, "Per course") {
		t.Fatalf("missing label in output: %s", out)
	}
}

func TestRebuildAskUserArgsJSON(t *testing.T) {
	allow := false
	raw := RebuildAskUserArgsJSON(
		[]AskUserQuestion{{
			ID:         "q1",
			Prompt:     "Pick one",
			Options:    []AskUserOption{{ID: "a", Label: "A"}, {ID: "b", Label: "B"}},
			AllowOther: &allow,
		}},
		[]AskUserAnswer{{QuestionID: "q1", OptionIDs: []string{"a"}, Labels: []string{"A"}}},
	)
	var parsed AskUserArgs
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Answers) != 1 || parsed.Answers[0].Labels[0] != "A" {
		t.Fatalf("unexpected rebuild payload: %#v", parsed)
	}
}
