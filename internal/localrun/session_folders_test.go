package localrun

import (
	"testing"

	"spinui/internal/llm"
	"spinui/internal/store"
)

// Two folders must keep their own saved terminal chats: resuming in one must
// never show, or overwrite, the other's.
func TestSavedChatsStayWithTheirFolder(t *testing.T) {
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

	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.persistHistory([]llm.Message{{Role: "user", Content: "chat in folder A"}, {Role: "assistant", Content: "ok A"}})
	b.persistHistory([]llm.Message{{Role: "user", Content: "chat in folder B"}, {Role: "assistant", Content: "ok B"}})

	for _, tc := range []struct {
		name string
		sess *Session
		want string
	}{{"A", a, "chat in folder A"}, {"B", b, "chat in folder B"}} {
		if !tc.sess.HasSaved() {
			t.Errorf("folder %s: HasSaved() = false after saving its chat", tc.name)
			continue
		}
		msgs, err := tc.sess.LoadSaved()
		if err != nil || len(msgs) == 0 {
			t.Errorf("folder %s: LoadSaved() = %d messages, %v", tc.name, len(msgs), err)
			continue
		}
		if got := llm.MessageString(msgs[0]); got != tc.want {
			t.Errorf("folder %s resumed %q, want %q", tc.name, got, tc.want)
		}
	}

	// Clearing one folder's chat leaves the other's alone.
	a.Reset()
	if a.HasSaved() {
		t.Error("folder A still has a saved chat after Reset")
	}
	if !b.HasSaved() {
		t.Error("resetting folder A removed folder B's saved chat")
	}
}
