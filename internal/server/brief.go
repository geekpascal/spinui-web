package server

import (
	"encoding/json"
	"strings"

	"spinui/internal/agent"
	"spinui/internal/llm"
)

// userBrief is a chat message as the user wrote it in the composer: the text
// they typed and the chips they attached, without the file contents and
// selected excerpts the agent's copy of the message carries. The chat shows
// it, and Edit and resend puts it back in the composer. Files and selections
// are kept as the IDE sent them, so they come back as the same chips.
// Pictures are not kept, only how many there were.
type userBrief struct {
	Text       string            `json:"text"`
	Files      []json.RawMessage `json:"files,omitempty"`
	Selections []json.RawMessage `json:"selections,omitempty"`
	Images     int               `json:"images,omitempty"`
}

// briefEventType marks the event that keeps a turn's brief in its round. It
// is never streamed, and the chat's rounds are sent to the IDE without it.
const briefEventType = "user_brief"

// maxBriefBytes bounds the brief kept with a turn. Its selections hold the
// selected text, which the agent's copy holds too; a brief bigger than this
// is not kept, and the chat falls back to the agent's copy.
const maxBriefBytes = 512 << 10

func briefEvent(b *userBrief) (agent.Event, bool) {
	if b == nil {
		return agent.Event{}, false
	}
	data, err := json.Marshal(b)
	if err != nil || len(data) > maxBriefBytes {
		return agent.Event{}, false
	}
	return agent.Event{Type: briefEventType, Args: string(data)}, true
}

// briefIn is the brief a round kept, if any.
func briefIn(round []agent.Event) *userBrief {
	for _, e := range round {
		if e.Type != briefEventType {
			continue
		}
		var b userBrief
		if json.Unmarshal([]byte(e.Args), &b) == nil {
			return &b
		}
	}
	return nil
}

// Attached files reach the agent ahead of the user's text, between these
// lines (see runChat).
const (
	attachedContextStart = "[Attached context — files/directories shared by the user:]\n"
	attachedContextEnd   = "\n[End of attached context. Use the above to inform your response and any file edits.]\n\n"
)

// briefFromStored is the brief of a message whose turn kept none (chats from
// before briefs were kept): the stored text, without the attached files'
// contents in front of it.
func briefFromStored(content any) *userBrief {
	text := getMessageText(content)
	if strings.HasPrefix(text, attachedContextStart) {
		if end := strings.Index(text, attachedContextEnd); end >= 0 {
			text = text[end+len(attachedContextEnd):]
		}
	}
	return &userBrief{Text: text}
}

// chatPositions are where the chat's messages (the user's and the agent's
// replies) sit in the stored history. The IDE numbers messages by this list.
func chatPositions(msgs []llm.Message) []int {
	pos := make([]int, 0, len(msgs))
	for i, m := range msgs {
		if m.Role == "user" || m.Role == "assistant" {
			pos = append(pos, i)
		}
	}
	return pos
}

// roundOf is the event round of the turn the user message at msgs[i] began,
// or -1. A turn saves its reply and its round together, so the round is the
// count of replies before it; a message whose turn never saved a reply (the
// server stopped mid-run) has none.
func roundOf(msgs []llm.Message, i int) int {
	if i+1 >= len(msgs) || msgs[i+1].Role != "assistant" {
		return -1
	}
	return repliesIn(msgs[:i])
}

// repliesIn counts the agent's replies, which is the number of turns whose
// rounds the messages cover.
func repliesIn(msgs []llm.Message) int {
	n := 0
	for _, m := range msgs {
		if m.Role == "assistant" {
			n++
		}
	}
	return n
}

// briefFor is the brief of the user message at msgs[i].
func briefFor(msgs []llm.Message, rounds [][]agent.Event, i int) *userBrief {
	if r := roundOf(msgs, i); r >= 0 && r < len(rounds) {
		if b := briefIn(rounds[r]); b != nil {
			return b
		}
	}
	return briefFromStored(msgs[i].Content)
}

// uiMessage is a chat message as the IDE shows it; a user's carries the brief.
type uiMessage struct {
	Role    string     `json:"role"`
	Content any        `json:"content"`
	Brief   *userBrief `json:"brief,omitempty"`
}

// chatForUI is the chat as the IDE shows it: the messages, each user message
// with its brief, and the turns' rounds without the briefs in them.
func chatForUI(msgs []llm.Message, rounds [][]agent.Event) ([]uiMessage, [][]agent.Event) {
	out := make([]uiMessage, 0, len(msgs))
	for _, i := range chatPositions(msgs) {
		m := uiMessage{Role: msgs[i].Role, Content: msgs[i].Content}
		if m.Role == "user" {
			m.Brief = briefFor(msgs, rounds, i)
		}
		out = append(out, m)
	}
	shown := make([][]agent.Event, len(rounds))
	for r, round := range rounds {
		kept := make([]agent.Event, 0, len(round))
		for _, e := range round {
			if e.Type != briefEventType {
				kept = append(kept, e)
			}
		}
		shown[r] = kept
	}
	return out, shown
}
