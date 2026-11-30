package localrun

import (
	"os"
	"testing"

	"spinui/internal/llm"
)

func TestConversationSurvivesARestart(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("DEEPSEEK_API_KEY", "sk-test-not-real")
	dir := t.TempDir()
	before, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	before.history = []llm.Message{
		{Role: "user", Content: "add a dark mode toggle"},
		{Role: "assistant", Content: "Done: the toggle is in the header."},
	}
	path, err := before.SaveConversation()
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("saved conversation must be private: %v %v", info, err)
	}

	after, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	turns, err := after.RestoreConversation(path)
	if err != nil || len(turns) != 2 || after.Turns() != 1 || llm.MessageString(turns[1]) != "Done: the toggle is in the header." {
		t.Fatalf("restored %v (turns %d), err %v", turns, after.Turns(), err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the saved conversation file should be deleted once loaded")
	}

	// A conversation saved for another folder is not loaded into this one.
	other, _ := Open(t.TempDir())
	path2, _ := before.SaveConversation()
	if _, err := other.RestoreConversation(path2); err == nil || other.Turns() != 0 {
		t.Fatal("a conversation from another folder must not be restored")
	}
}
