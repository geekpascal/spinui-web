package tools

import (
	"encoding/json"
	"fmt"
	"strings"
)

// AskUserOption is one multiple-choice choice for a follow-up question.
type AskUserOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

// AskUserQuestion is a single clarifying question shown in the studio UI.
type AskUserQuestion struct {
	ID            string          `json:"id"`
	Prompt        string          `json:"prompt"`
	Options       []AskUserOption `json:"options"`
	AllowOther    *bool           `json:"allow_other,omitempty"`
	AllowMultiple bool            `json:"allow_multiple,omitempty"`
}

// AskUserAnswer is the user's response to one question.
type AskUserAnswer struct {
	QuestionID string   `json:"questionId"`
	OptionIDs  []string `json:"optionIds,omitempty"`
	Labels     []string `json:"labels,omitempty"`
	OtherText  string   `json:"otherText,omitempty"`
	Skipped    bool     `json:"skipped,omitempty"`
}

// AskUserArgs is the tool argument payload for ask_user.
type AskUserArgs struct {
	Questions []AskUserQuestion `json:"questions"`
	Answers   []AskUserAnswer   `json:"answers,omitempty"`
}

func (r *Registry) askUserTool() Tool {
	return Tool{
		Name: "ask_user",
		Description: "Ask the user clarifying follow-up questions with multiple-choice options before proceeding. " +
			"Use when requirements are ambiguous, there are meaningful product/tech tradeoffs, or you need a decision that would change architecture or UX. " +
			"Prefer 1–4 focused questions with 2–4 concrete options each (short label + optional description). " +
			"The studio shows a step-by-step question card (like Claude Code / Cursor) with keyboard shortcuts — do NOT paste the same questions as plain chat text. " +
			"Do NOT use for trivial confirmations after a plan is approved, and do not ask yes/no for every small step.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"questions": map[string]any{
					"type":        "array",
					"description": "1–4 questions asked in sequence in the studio UI",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"id": map[string]any{
								"type":        "string",
								"description": "Stable id for this question (e.g. pricing). Auto-generated if omitted.",
							},
							"prompt": map[string]any{
								"type":        "string",
								"description": "Clear question heading shown to the user",
							},
							"options": map[string]any{
								"type":        "array",
								"description": "2–4 concrete choices",
								"items": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"id": map[string]any{
											"type":        "string",
											"description": "Stable option id",
										},
										"label": map[string]any{
											"type":        "string",
											"description": "Short option title, without a number: the UI numbers options itself",
										},
										"description": map[string]any{
											"type":        "string",
											"description": "One sentence explaining when to pick this option",
										},
									},
									"required": []string{"label"},
								},
							},
							"allow_other": map[string]any{
								"type":        "boolean",
								"description": "Include an Other free-text option (default true)",
							},
							"allow_multiple": map[string]any{
								"type":        "boolean",
								"description": "Allow selecting multiple options (default false)",
							},
						},
						"required": []string{"prompt", "options"},
					},
				},
			},
			"required": []string{"questions"},
		},
		Execute: func(args map[string]any) Result {
			payload, err := normalizeAskUserArgs(args)
			if err != nil {
				return Result{Error: err.Error()}
			}
			if len(payload.Answers) == 0 {
				return Result{Error: "ask_user requires user answers from the studio UI"}
			}
			return Result{Output: formatAskUserAnswers(payload)}
		},
	}
}

func normalizeAskUserArgs(args map[string]any) (AskUserArgs, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		return AskUserArgs{}, fmt.Errorf("invalid ask_user args")
	}
	var payload AskUserArgs
	if err := json.Unmarshal(raw, &payload); err != nil {
		return AskUserArgs{}, fmt.Errorf("invalid ask_user args: %w", err)
	}
	payload.Questions = sanitizeAskUserQuestions(payload.Questions)
	if len(payload.Questions) == 0 {
		return AskUserArgs{}, fmt.Errorf("ask_user requires at least one question with options")
	}
	return payload, nil
}

func sanitizeAskUserQuestions(questions []AskUserQuestion) []AskUserQuestion {
	out := make([]AskUserQuestion, 0, len(questions))
	for i, q := range questions {
		prompt := strings.TrimSpace(q.Prompt)
		if prompt == "" {
			continue
		}
		id := strings.TrimSpace(q.ID)
		if id == "" {
			id = fmt.Sprintf("q%d", i+1)
		}
		opts := make([]AskUserOption, 0, len(q.Options))
		for j, opt := range q.Options {
			label := strings.TrimSpace(opt.Label)
			if label == "" {
				continue
			}
			optID := strings.TrimSpace(opt.ID)
			if optID == "" {
				optID = fmt.Sprintf("opt%d", j+1)
			}
			opts = append(opts, AskUserOption{
				ID:          optID,
				Label:       label,
				Description: strings.TrimSpace(opt.Description),
			})
			if len(opts) >= 4 {
				break
			}
		}
		if len(opts) < 2 {
			continue
		}
		allowOther := true
		if q.AllowOther != nil {
			allowOther = *q.AllowOther
		}
		out = append(out, AskUserQuestion{
			ID:            id,
			Prompt:        prompt,
			Options:       opts,
			AllowOther:    &allowOther,
			AllowMultiple: q.AllowMultiple,
		})
		if len(out) >= 4 {
			break
		}
	}
	return out
}

func formatAskUserAnswers(payload AskUserArgs) string {
	var b strings.Builder
	b.WriteString("User answers to follow-up questions:\n")
	byID := make(map[string]AskUserQuestion, len(payload.Questions))
	for _, q := range payload.Questions {
		byID[q.ID] = q
	}
	for i, ans := range payload.Answers {
		q := byID[ans.QuestionID]
		prompt := q.Prompt
		if prompt == "" {
			prompt = ans.QuestionID
		}
		if prompt == "" {
			prompt = fmt.Sprintf("Question %d", i+1)
		}
		b.WriteString(fmt.Sprintf("\n%d. %s\n", i+1, prompt))
		if ans.Skipped {
			b.WriteString("   → (skipped)\n")
			continue
		}
		if len(ans.Labels) > 0 {
			for _, label := range ans.Labels {
				b.WriteString(fmt.Sprintf("   → %s\n", label))
			}
		} else if len(ans.OptionIDs) > 0 {
			b.WriteString(fmt.Sprintf("   → %s\n", strings.Join(ans.OptionIDs, ", ")))
		}
		if text := strings.TrimSpace(ans.OtherText); text != "" {
			b.WriteString(fmt.Sprintf("   → Other: %s\n", text))
		}
		if !ans.Skipped && len(ans.Labels) == 0 && len(ans.OptionIDs) == 0 && strings.TrimSpace(ans.OtherText) == "" {
			b.WriteString("   → (no selection)\n")
		}
	}
	b.WriteString("\nIncorporate these decisions and continue. Do not re-ask the same questions.")
	return b.String()
}

// ParseAskUserArgsJSON decodes ask_user tool args from a JSON string.
func ParseAskUserArgsJSON(args string) (AskUserArgs, error) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(args), &raw); err != nil {
		return AskUserArgs{}, err
	}
	return normalizeAskUserArgs(raw)
}

// RebuildAskUserArgsJSON merges answers into the ask_user args payload.
func RebuildAskUserArgsJSON(questions []AskUserQuestion, answers []AskUserAnswer) string {
	payload := AskUserArgs{Questions: questions, Answers: answers}
	raw, _ := json.Marshal(payload)
	return string(raw)
}
