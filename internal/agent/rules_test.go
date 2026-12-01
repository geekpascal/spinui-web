package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadProjectInstructionsReadsRulesAndAgentsAndClaudeMD(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".spinui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".spinui", "rules.md"), []byte("Always run gofmt."), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("Use table-driven tests."), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("Prefer stdlib over deps."), 0o644); err != nil {
		t.Fatal(err)
	}

	got := loadProjectInstructionsFromDir(dir)
	for _, want := range []string{
		"## Project Instructions",
		"### .spinui/rules.md",
		"Always run gofmt.",
		"### AGENTS.md",
		"Use table-driven tests.",
		"### CLAUDE.md",
		"Prefer stdlib over deps.",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
}

func TestLoadProjectInstructionsCapsSize(t *testing.T) {
	dir := t.TempDir()
	huge := strings.Repeat("a", maxProjectRulesBytes+5000)
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(huge), 0o644); err != nil {
		t.Fatal(err)
	}
	got := loadProjectInstructionsFromDir(dir)
	if !strings.Contains(got, "[truncated]") {
		t.Fatal("expected large AGENTS.md to be truncated")
	}
	if len(got) > maxProjectRulesBytes+512 {
		t.Fatalf("output too large: %d bytes", len(got))
	}
}

func TestLoadProjectInstructionsEmptyWhenNonePresent(t *testing.T) {
	if got := loadProjectInstructionsFromDir(t.TempDir()); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

// "hi" in a repo once got a pitch for unrelated new apps; the prompt now says
// to answer about the open project, and how to reach files elsewhere.
func TestSystemPromptCoversGreetingsAndOutsideFiles(t *testing.T) {
	for _, want := range []string{
		"If the user only greets you",
		"the reply is about THAT project",
		"Do NOT pitch unrelated new apps",
		"import_file",
		"read_external_file",
		"view_image",
	} {
		if !strings.Contains(systemPrompt, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
}
