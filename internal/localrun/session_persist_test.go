package localrun

import (
	"testing"

	"spinui/internal/llm"
	"spinui/internal/store"
)

func TestSessionPersistsAndResumesAcrossReopen(t *testing.T) {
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

	projectDir := t.TempDir()
	sess1, err := Open(projectDir)
	if err != nil {
		t.Fatalf("Open(1): %v", err)
	}
	if sess1.HasSaved() {
		t.Fatal("fresh folder should not have saved history yet")
	}

	history := []llm.Message{
		{Role: "user", Content: "add health endpoint"},
		{Role: "assistant", Content: "Added /healthz."},
	}
	sess1.mu.Lock()
	sess1.history = history
	sess1.mu.Unlock()
	sess1.persistHistory(history)

	if !sess1.HasSaved() {
		t.Fatal("expected HasSaved() to be true after persistHistory")
	}

	// Re-open the same folder in a fresh Session and resume from SQLite.
	sess2, err := Open(projectDir)
	if err != nil {
		t.Fatalf("Open(2): %v", err)
	}
	loaded, err := sess2.LoadSaved()
	if err != nil {
		t.Fatalf("LoadSaved: %v", err)
	}
	if len(loaded) != 2 || llm.MessageString(loaded[0]) != "add health endpoint" || llm.MessageString(loaded[1]) != "Added /healthz." {
		t.Fatalf("unexpected resumed messages: %#v", loaded)
	}
	if sess2.Turns() != 1 {
		t.Fatalf("Turns() = %d, want 1", sess2.Turns())
	}

	// Reset clears both memory and SQLite persistence.
	sess2.Reset()
	if sess2.HasSaved() {
		t.Fatal("Reset() should clear saved conversation from SQLite")
	}
}
