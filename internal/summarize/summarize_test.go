package summarize

import "testing"

func TestHeuristicCommitMessageSingleFile(t *testing.T) {
	summary := "Files:\nM\tindex.html\n\nStats:\n index.html | 2 +-\n 1 file changed"
	got := HeuristicCommitMessage(summary)
	if got != "fix: update index.html" {
		t.Fatalf("HeuristicCommitMessage() = %q", got)
	}
}

func TestHeuristicCommitMessageCSS(t *testing.T) {
	summary := "Files:\nM\tstyles.css\nM\tapp.css"
	got := HeuristicCommitMessage(summary)
	if got != "style(css): update styles.css, app.css" {
		t.Fatalf("HeuristicCommitMessage() = %q", got)
	}
}

func TestNormalizeCommitMessageRejectsEmptyBody(t *testing.T) {
	got := normalizeCommitMessage("#HS")
	if got != "" {
		t.Fatalf("normalizeCommitMessage() = %q, want empty", got)
	}
}

func TestIsAcceptableCommitMessageRejectsGenericCounts(t *testing.T) {
	if isAcceptableCommitMessage("fix: update 28 files") {
		t.Fatal("expected generic file-count message to be rejected")
	}
	if !isAcceptableCommitMessage("fix: update landing page styles") {
		t.Fatal("expected descriptive message to be accepted")
	}
}
