package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/brain"
	"spinui/internal/llm"
)

func TestPromptsMentionSkillsAndProjectBrain(t *testing.T) {
	for name, text := range map[string]string{
		"systemPrompt":              systemPrompt,
		"moderateProfile":           moderateProfile.systemPrompt,
		"minimalProfile":            minimalProfile.systemPrompt,
		"kimiOperatingChecklist":    kimiOperatingChecklist,
		"suicodeOperatingChecklist": suicodeOperatingChecklist,
	} {
		if !strings.Contains(text, "use_skill") {
			t.Errorf("%s does not mention use_skill", name)
		}
		if !strings.Contains(text, "project_brain") {
			t.Errorf("%s does not mention project_brain", name)
		}
	}
}

func TestAgentInjectsProjectBrainAndMatchedSkills(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_AUTO_CHECK", "0")
	reg, proj := newTestRegistry(t, "studio")
	reg.SetActiveProject("studio")

	// Seed .spinui/ Project Brain docs and a project skill.
	if _, err := brain.Write(proj, "design", "# Design DNA\nPrimary: 263 70% 50% (Electric Violet)"); err != nil {
		t.Fatal(err)
	}
	if _, err := brain.Write(proj, "icons", "# Icons\nLibrary: Phosphor Icons\nSearch: ph-magnifying-glass"); err != nil {
		t.Fatal(err)
	}
	skDir := filepath.Join(proj, ".spinui", "skills", "motion-craft")
	if err := os.MkdirAll(skDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skMD := "---\nname: motion-craft\ndescription: >\n  Micro-interactions, transitions, and CSS keyframe animations.\n---\n\nAlways wrap animations in prefers-reduced-motion.\n"
	if err := os.WriteFile(filepath.Join(skDir, "SKILL.md"), []byte(skMD), 0o644); err != nil {
		t.Fatal(err)
	}

	var capturedSystem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if m.Role == "system" {
				capturedSystem, _ = m.Content.(string)
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"Done.\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := llm.NewClientFromConfig(llm.Config{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		APIKey:   "test-key",
		Model:    "gpt-4o",
	})
	ag := New(client, reg)
	if _, err := ag.Run(context.Background(), "Add smooth CSS animations and icons to the hero section"); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	for _, want := range []string{
		"## Project Brain (.spinui/)",
		"Electric Violet",
		"ph-magnifying-glass",
		"## Installed Skills (use_skill)",
		"### Matched for this request (load BEFORE starting)",
		"`motion-craft` [project]",
	} {
		if !strings.Contains(capturedSystem, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
}
