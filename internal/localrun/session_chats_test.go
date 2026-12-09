package localrun

import (
	"testing"
	"time"

	"spinui/internal/llm"
	"spinui/internal/store"
)

// freshStore points the store at an empty database for one test.
func freshStore(t *testing.T) {
	t.Helper()
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	t.Setenv("SPINUI_PROVIDER", "anthropic")
	if store.DB != nil {
		_ = store.Close()
		store.DB = nil
	}
	t.Cleanup(func() {
		if store.DB != nil {
			_ = store.Close()
			store.DB = nil
		}
	})
}

func openSession(t *testing.T, dir string) *Session {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s
}

// turns builds a conversation of user and assistant messages, in order.
func turns(texts ...string) []llm.Message {
	msgs := make([]llm.Message, len(texts))
	for i, text := range texts {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		msgs[i] = llm.Message{Role: role, Content: text}
	}
	return msgs
}

// say saves msgs as s's conversation, as a finished turn does.
func say(s *Session, msgs []llm.Message) {
	s.mu.Lock()
	s.history = msgs
	s.mu.Unlock()
	s.persistHistory(msgs)
}

func savedTexts(t *testing.T, s *Session, chatID string) []string {
	t.Helper()
	_, msgs, _, err := store.LoadAgent(s.sessionID, chatID)
	if err != nil {
		t.Fatalf("LoadAgent(%s): %v", chatID, err)
	}
	var out []string
	for _, m := range msgs {
		out = append(out, llm.MessageString(m))
	}
	return out
}

func sameTexts(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// Two sessions open on one folder, as in two terminal tabs, each keep their
// own saved chat, and --resume picks up the one that finished a turn last.
func TestTwoSessionsOnOneFolderKeepTheirOwnChats(t *testing.T) {
	freshStore(t)
	dir := t.TempDir()
	a, b := openSession(t, dir), openSession(t, dir)
	if a.savedChatID() == b.savedChatID() {
		t.Fatalf("both sessions save to %s", a.savedChatID())
	}

	say(a, turns("a: hi", "a: hello"))
	time.Sleep(1100 * time.Millisecond) // the store keeps whole seconds
	say(b, turns("b: hey", "b: hey there"))

	if got := savedTexts(t, a, a.savedChatID()); !sameTexts(got, "a: hi", "a: hello") {
		t.Fatalf("a's chat after b's turn: %q", got)
	}
	if got := savedTexts(t, b, b.savedChatID()); !sameTexts(got, "b: hey", "b: hey there") {
		t.Fatalf("b's chat: %q", got)
	}

	// b finished a turn last, so a new session resumes b's chat.
	c := openSession(t, dir)
	msgs, err := c.LoadSaved()
	if err != nil {
		t.Fatalf("LoadSaved: %v", err)
	}
	if len(msgs) != 2 || llm.MessageString(msgs[0]) != "b: hey" {
		t.Fatalf("resumed %v, want b's chat", msgs)
	}

	// a takes a turn, so now it's the latest.
	time.Sleep(1100 * time.Millisecond)
	say(a, turns("a: hi", "a: hello", "a: and now?", "a: now this"))
	d := openSession(t, dir)
	msgs, err = d.LoadSaved()
	if err != nil {
		t.Fatalf("LoadSaved: %v", err)
	}
	if len(msgs) != 4 || llm.MessageString(msgs[2]) != "a: and now?" {
		t.Fatalf("resumed %v, want a's chat", msgs)
	}
	if d.savedChatID() != a.savedChatID() {
		t.Fatalf("the resumed session saves to %s, want a's chat %s", d.savedChatID(), a.savedChatID())
	}
	if got := savedTexts(t, b, b.savedChatID()); !sameTexts(got, "b: hey", "b: hey there") {
		t.Fatalf("b's chat after a's turn: %q", got)
	}
}

// /restart hands the conversation to the next process, which carries on in
// the same saved chat instead of starting another.
func TestRestartCarriesOnInTheSameChat(t *testing.T) {
	freshStore(t)
	dir := t.TempDir()
	before := openSession(t, dir)
	say(before, turns("fix the nav", "Fixed it."))
	file, err := before.SaveConversation()
	if err != nil {
		t.Fatalf("SaveConversation: %v", err)
	}

	after := openSession(t, dir)
	if _, err := after.RestoreConversation(file); err != nil {
		t.Fatalf("RestoreConversation: %v", err)
	}
	if after.savedChatID() != before.savedChatID() {
		t.Fatalf("after /restart the chat is %s, want %s", after.savedChatID(), before.savedChatID())
	}
	say(after, turns("fix the nav", "Fixed it.", "thanks", "You're welcome."))
	if got := savedTexts(t, after, before.savedChatID()); len(got) != 4 {
		t.Fatalf("the chat has %d messages after the turn, want 4", len(got))
	}
}

// A chat saved when each folder had one, under "terminal-<session>", still
// resumes, and the resumed session carries on in it.
func TestResumesAChatSavedBeforeChatsWerePerSession(t *testing.T) {
	freshStore(t)
	dir := t.TempDir()
	s := openSession(t, dir)
	if err := store.EnsureOpen(); err != nil {
		t.Fatal(err)
	}
	legacy := s.folderChatID()
	if err := store.SaveAgent(s.sessionID, legacy, s.Project, "old chat", turns("old question", "old answer"), nil); err != nil {
		t.Fatalf("SaveAgent: %v", err)
	}

	msgs, err := s.LoadSaved()
	if err != nil {
		t.Fatalf("LoadSaved: %v", err)
	}
	if len(msgs) != 2 || llm.MessageString(msgs[0]) != "old question" {
		t.Fatalf("resumed %v, want the old chat", msgs)
	}
	if s.savedChatID() != legacy {
		t.Fatalf("the resumed session saves to %s, want %s", s.savedChatID(), legacy)
	}
}

// /clear deletes only the session's own chat; another session's chat for the
// folder stays, and is what --resume finds next.
func TestClearKeepsOtherSessionsChats(t *testing.T) {
	freshStore(t)
	dir := t.TempDir()
	a, b := openSession(t, dir), openSession(t, dir)
	say(a, turns("a: hi", "a: hello"))
	time.Sleep(1100 * time.Millisecond)
	say(b, turns("b: hey", "b: hey there"))

	b.Reset()
	if got := savedTexts(t, a, a.savedChatID()); !sameTexts(got, "a: hi", "a: hello") {
		t.Fatalf("a's chat after b cleared: %q", got)
	}
	if !b.HasSaved() {
		t.Fatal("HasSaved() = false with a's chat still saved")
	}
	c := openSession(t, dir)
	msgs, err := c.LoadSaved()
	if err != nil || len(msgs) != 2 || llm.MessageString(msgs[0]) != "a: hi" {
		t.Fatalf("resumed %v (%v), want a's chat", msgs, err)
	}
}
