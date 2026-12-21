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

// Every prompt size tells the agent to change files with its file tools,
// not with inline code: SpinUI can't check inline code, so it waits for a
// yes even in auto-approve mode. The agent once edited a CSS file with
// python3 - <<'EOF' and the user was asked to approve it with YOLO on.
func TestEveryPromptKeepsFileChangesInTheFileTools(t *testing.T) {
	t.Setenv("SMART_CONTEXT", "1")
	for _, task := range []string{"rename foo to bar", "add a footer link", "build a react ecommerce site"} {
		name, prompt := systemPromptForTask(task)
		if !strings.Contains(prompt, noScriptEditsRule) {
			t.Errorf("the %s prompt doesn't steer file changes away from inline scripts", name)
		}
	}
	if lean := leanSystemPrompt("proj", nil); !strings.Contains(lean, "never to change files") {
		t.Error("the lean prompt doesn't steer file changes away from inline scripts")
	}
}

func TestSmartContextDisabledUsesFullPrompt(t *testing.T) {
	t.Setenv("SMART_CONTEXT", "0")
	name, prompt := systemPromptForTask("rename foo to bar")
	if name != "full" || prompt != systemPrompt {
		t.Fatalf("expected full system prompt when disabled")
	}
}

func TestModelGuidanceOnlyReinforcesKimi(t *testing.T) {
	t.Setenv("SMART_CONTEXT", "0")

	kimi := BuildSystemPromptForModel("build a whatsapp clone", "kimi-k3")
	if !strings.Contains(kimi, "OPERATING CHECKLIST") {
		t.Fatal("expected Kimi to get the operating checklist")
	}
	if !strings.Contains(kimi, `design_tool(aspect="assets")`) {
		t.Fatal("expected the checklist to name the assets tool call")
	}
	if !strings.HasPrefix(kimi, BuildSystemPrompt("build a whatsapp clone")) {
		t.Fatal("model guidance must be appended, not replace the base prompt")
	}

	for _, model := range []string{"claude-sonnet-5", "deepseek-chat", ""} {
		if got := BuildSystemPromptForModel("build a whatsapp clone", model); strings.Contains(got, "OPERATING CHECKLIST") {
			t.Fatalf("model %q should not get Kimi reinforcement", model)
		}
	}
}

func TestPromptsPointAtLiveAssetHosts(t *testing.T) {
	t.Setenv("SMART_CONTEXT", "0")
	// source.unsplash.com was retired and now answers 503; emitting it puts
	// broken images in every generated build.
	for _, prompt := range []string{systemPrompt, minimalProfile.systemPrompt, moderateProfile.systemPrompt, kimiOperatingChecklist} {
		if strings.Contains(prompt, "source.unsplash.com") && !strings.Contains(prompt, "DISCONTINUED") && !strings.Contains(prompt, "discontinued") {
			t.Fatal("prompt offers source.unsplash.com without marking it dead")
		}
		if !strings.Contains(prompt, `design_tool(aspect="assets")`) {
			t.Fatal("every profile must route asset URLs through design_tool(aspect=\"assets\")")
		}
	}
}

// A new screen is grounded in real, well-made sites before it's designed.
// The references and look_at_site need no search key, so every profile can
// do it, with or without web_search.
func TestPromptsGroundDesignInReferences(t *testing.T) {
	for name, prompt := range map[string]string{
		"full":     systemPrompt,
		"minimal":  minimalProfile.systemPrompt,
		"moderate": moderateProfile.systemPrompt,
		"kimi":     kimiOperatingChecklist,
	} {
		if !strings.Contains(prompt, `design_tool(aspect="references"`) || !strings.Contains(prompt, "look_at_site") {
			t.Errorf("the %s prompt doesn't send UI work through design_tool(aspect=\"references\") and look_at_site", name)
		}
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

// A model that writes a long file in one call runs out of its reply's
// output limit partway, leaving a half-written file to recover. Every
// profile says up front to write it in parts, one per reply, and none says
// the server takes care of large writes: it can't, the cut is in the reply.
func TestPromptsSayToWriteLongFilesInParts(t *testing.T) {
	prompts := map[string]string{
		"full":     systemPrompt,
		"minimal":  minimalProfile.systemPrompt,
		"moderate": moderateProfile.systemPrompt,
		"kimi":     kimiOperatingChecklist,
		"suicode":  suicodeOperatingChecklist,
	}
	for name, prompt := range prompts {
		for _, want := range []string{"under 6000 characters", "append_file", "one part per reply"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("%s prompt doesn't say %q", name, want)
			}
		}
		if strings.Contains(prompt, "auto-chunk") {
			t.Errorf("%s prompt still says the server chunks large writes", name)
		}
	}
}

// Each rule is said once, one way: these contradicted what SpinUI does, or
// another line of the same prompt.
func TestPromptsDoNotContradictThemselves(t *testing.T) {
	full := systemPrompt
	for _, gone := range []string{
		"requires user approval",        // commands that only read run without asking
		"Write one file per tool call",  // several writes in one reply run at once
		"use lint_code to catch syntax", // every write is linted already
	} {
		if strings.Contains(full, gone) {
			t.Errorf("the full prompt still says %q", gone)
		}
	}
	for _, want := range []string{"Every file write is auto-linted", "they run at the same time"} {
		if !strings.Contains(full, want) {
			t.Errorf("the full prompt no longer says %q", want)
		}
	}
}
