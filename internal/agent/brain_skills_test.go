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

// Every prompt sends an exact copy of a website to clone_site, before any
// plan or design step, instead of a rebuild by hand.
func TestPromptsSendExactCopiesToCloneSite(t *testing.T) {
	for name, text := range map[string]string{
		"systemPrompt":    systemPrompt,
		"moderateProfile": moderateProfile.systemPrompt,
		"minimalProfile":  minimalProfile.systemPrompt,
	} {
		if !strings.Contains(text, `"clone / copy / mirror`) && !strings.Contains(text, `("clone https://…"`) {
			t.Errorf("%s doesn't say when to use clone_site", name)
		}
		if !strings.Contains(text, "clone_site(url) first") {
			t.Errorf("%s doesn't send a copy to clone_site first", name)
		}
		if !strings.Contains(text, "Never rebuild a site by hand") && !strings.Contains(text, "never rebuild a site by hand") {
			t.Errorf("%s doesn't rule out rebuilding a site by hand", name)
		}
	}
	// The full prompt lets the copy skip the plan, and keeps the new-app
	// rules off it.
	for _, want := range []string{
		"The one exception is clone_site for an exact copy",
		"Always (both paths; not for a clone_site copy",
		"(not a clone_site copy): bootstrap the brain",
		"never hand-draw a mockup of a site you can copy",
	} {
		if !strings.Contains(systemPrompt, want) {
			t.Errorf("systemPrompt doesn't say %q", want)
		}
	}
}

// Every prompt sends "give my project the look of <url>" to take_design,
// keeps the project's own setup and content, and checks the result with
// compare_design; a part of a site stays RULE #1's. The look is also the
// site's icons, pictures, drawings and hover changes, not colours alone.
func TestPromptsSendAWebsitesLookToTakeDesign(t *testing.T) {
	for name, text := range map[string]string{
		"systemPrompt":    systemPrompt,
		"moderateProfile": moderateProfile.systemPrompt,
		"minimalProfile":  minimalProfile.systemPrompt,
	} {
		for _, want := range []string{
			"look and feel of",
			"take_design(url)",
			"Keep the project's own framework",
			"next/font/local",
			"logo, photos",
			"licence",
			"contrast",
			"compare_design(reference=url",
			"never an empty box",
			"hover",
			"take_design, compare_design",
		} {
			if want == "take_design, compare_design" && name != "moderateProfile" {
				continue // the tool list is the moderate profile's
			}
			if !strings.Contains(text, want) {
				t.Errorf("%s doesn't say %q", name, want)
			}
		}
	}
	for _, want := range []string{
		"RULE #0b — DID THE USER ASK TO GIVE THEIR OWN PROJECT A WEBSITE'S LOOK?",
		"is RULE #0b: take_design and its kit come first",
		"take_design is research, not an edit",
		"nor for a take_design port, RULE #0b",
		"RULE #1 and look_at_site are enough",
		"The look is more than colours and type. Bring its icons",
		"make the project's own in their style",
		"build me an app inspired by <url>",
		"- take_design — ",
		"- compare_design — ",
		`manage_plan action="snapshot", url`,
	} {
		if !strings.Contains(systemPrompt, want) {
			t.Errorf("systemPrompt doesn't say %q", want)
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
