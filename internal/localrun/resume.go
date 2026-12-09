package localrun

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"spinui/internal/llm"
)

// A conversation handed from one spinui process to the next when the terminal
// UI restarts onto an updated version.
type savedConversation struct {
	Dir   string      `json:"dir"`
	Chat  string      `json:"chat,omitempty"` // the saved chat, so the next process carries on in it
	Turns []savedTurn `json:"turns"`
}

type savedTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// SaveConversation writes the conversation to a private temporary file and
// returns its path.
func (s *Session) SaveConversation() (string, error) {
	s.mu.Lock()
	conv := savedConversation{Dir: s.Dir, Chat: s.chatID}
	for _, m := range s.history {
		conv.Turns = append(conv.Turns, savedTurn{Role: m.Role, Content: llm.MessageString(m)})
	}
	s.mu.Unlock()

	data, err := json.Marshal(conv)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "spinui-conversation-*.json") // created 0600
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// RestoreConversation loads a conversation saved by SaveConversation for this
// folder and deletes the file. It returns the restored turns.
func (s *Session) RestoreConversation(path string) ([]llm.Message, error) {
	defer os.Remove(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var conv savedConversation
	if err := json.Unmarshal(data, &conv); err != nil {
		return nil, err
	}
	if filepath.Clean(conv.Dir) != filepath.Clean(s.Dir) {
		return nil, fmt.Errorf("the saved conversation is for %s, not %s", conv.Dir, s.Dir)
	}
	msgs := make([]llm.Message, 0, len(conv.Turns))
	for _, t := range conv.Turns {
		if t.Role == "user" || t.Role == "assistant" {
			msgs = append(msgs, llm.Message{Role: t.Role, Content: t.Content})
		}
	}
	s.mu.Lock()
	s.history = msgs
	if conv.Chat != "" && s.isFolderChat(conv.Chat) {
		s.chatID = conv.Chat
	}
	s.mu.Unlock()
	return msgs, nil
}
