package agent

import (
	"spinui/internal/llm"
)

func (a *Agent) injectLintFeedback(step int, emit func(Event) bool, messages []llm.Message) []llm.Message {
	lintResults := a.healer.FlushLintFeedback(a.tools)
	if len(lintResults) > 0 {
		lintMsg := FormatLintFeedback(lintResults)
		emit(Event{Type: "lint", Content: lintMsg, Step: step})
		messages = append(messages, llm.Message{
			Role:    "user",
			Content: lintMsg,
		})
	}
	return messages
}
