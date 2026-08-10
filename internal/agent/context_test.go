package agent

import (
	"strings"
	"testing"

	"spinui/internal/llm"
)

func TestClassifyTask(t *testing.T) {
	t.Parallel()

	cases := []struct {
		task string
		want string
	}{
		{"rename my-app to cool-app", "minimal"},
		{"delete the old backup file", "minimal"},
		{"list projects", "minimal"},
		{"change the title to Hello World", "minimal"},
		{"add a dark mode toggle to the settings page", "moderate"},
		{"fix the navbar layout on mobile", "moderate"},
		{"continue fixing the build errors", "moderate"},
		{"build a React dashboard with charts", "full"},
		{"create a full stack todo app with authentication", "full"},
		{"search for the latest React Router setup and build a demo app", "full"},
		{"scaffold a portfolio site from scratch with multiple pages", "full"},
	}

	for _, tc := range cases {
		got := classifyTask(tc.task).name
		if tc.want == "full" {
			profileName, _ := systemPromptForTask(tc.task)
			got = profileName
		}
		if got != tc.want {
			t.Fatalf("classifyTask(%q) = %q, want %q", tc.task, got, tc.want)
		}
	}
}

func TestSystemPromptForTaskSizes(t *testing.T) {
	t.Setenv("SMART_CONTEXT", "1")

	_, minimal := systemPromptForTask("rename foo to bar")
	_, moderate := systemPromptForTask("add a footer link")
	_, full := systemPromptForTask("build a react ecommerce site")

	if len(minimal) >= len(moderate) {
		t.Fatalf("minimal prompt should be shorter than moderate: %d vs %d", len(minimal), len(moderate))
	}
	if len(moderate) >= len(full) {
		t.Fatalf("moderate prompt should be shorter than full: %d vs %d", len(moderate), len(full))
	}
}

func TestTaskForClassificationStripsWorkspaceContext(t *testing.T) {
	t.Parallel()

	task := taskForClassification([]llm.Message{{
		Role:    "user",
		Content: "[Workspace context: the user has project \"todo-app\" open. Modify that project in-place unless they explicitly ask for a new app.]\n\nrename the title to Daily Tasks",
	}})
	if !strings.Contains(task, "rename the title to Daily Tasks") {
		t.Fatalf("got %q", task)
	}
}

func TestSmartContextDisabledUsesFullPrompt(t *testing.T) {
	t.Setenv("SMART_CONTEXT", "0")
	name, prompt := systemPromptForTask("rename foo to bar")
	if name != "full" || prompt != systemPrompt {
		t.Fatalf("expected full system prompt when disabled")
	}
}

func TestBuildSystemPromptDiscouragesConsoleEmoji(t *testing.T) {
	t.Setenv("SMART_CONTEXT", "0")
	prompt := BuildSystemPrompt("build a python http server")
	if !strings.Contains(prompt, "emoji") && !strings.Contains(strings.ToLower(prompt), "non-ascii") {
		t.Fatalf("expected console emoji/non-ASCII guidance in prompt")
	}
	if !strings.Contains(prompt, "print") && !strings.Contains(prompt, "stdout") {
		t.Fatalf("expected console/print guidance in prompt, got len=%d", len(prompt))
	}
}
