package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectBrainToolLifecycleAndSecretGuard(t *testing.T) {
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := NewRegistry("brain-tool-test-" + t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(reg.WorkspaceRoot())

	projDir, err := reg.ProjectAbsPath("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg.SetActiveProject("demo")

	// Template works without errors.
	res := reg.Run("project_brain", `{"action":"template","doc":"design"}`)
	if res.Error != "" || !strings.Contains(res.Output, "Design & UI DNA") {
		t.Fatalf("template failed: %+v", res)
	}

	// Secret values must be rejected.
	secRes := reg.Run("project_brain", `{"action":"write","doc":"notes","content":"API key is ghp_abcdefghijklmnopqrstuvwxyz0123"}`)
	if secRes.Error == "" || !strings.Contains(secRes.Error, "credential") {
		t.Fatalf("expected secret rejection, got %+v", secRes)
	}

	// Write + read + append + digest.
	wRes := reg.Run("project_brain", `{"action":"write","doc":"design","content":"# Design DNA\nPrimary: 215 75% 45%"}`)
	if wRes.Error != "" || !strings.Contains(wRes.Output, ".spinui/design.md") {
		t.Fatalf("write failed: %+v", wRes)
	}
	aRes := reg.Run("project_brain", `{"action":"append","doc":"design","content":"## Motion\n200ms ease-out"}`)
	if aRes.Error != "" {
		t.Fatalf("append failed: %+v", aRes)
	}
	rRes := reg.Run("project_brain", `{"action":"read","doc":"design"}`)
	if rRes.Error != "" || !strings.Contains(rRes.Output, "215 75% 45%") || !strings.Contains(rRes.Output, "200ms ease-out") {
		t.Fatalf("read failed: %+v", rRes)
	}
	stRes := reg.Run("project_brain", `{"action":"status"}`)
	if stRes.Error != "" || !strings.Contains(stRes.Output, "1 of 8 brain docs present") {
		t.Fatalf("status failed: %+v", stRes)
	}
	digest := reg.BrainDigest("update the design tokens")
	if !strings.Contains(digest, "215 75% 45%") {
		t.Fatalf("BrainDigest missing design doc:\n%s", digest)
	}
}

func TestSkillsDigestForTaskHighlightsMatchedSkills(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := NewRegistry("skills-digest-test-" + t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(reg.WorkspaceRoot())

	projDir, err := reg.ProjectAbsPath("shop")
	if err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(projDir, ".spinui", "skills", "ui-craft")
	if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: ui-craft\ndescription: >\n  Craft polished e-commerce storefront layouts, product cards, and typography.\ntriggers: [storefront, product card]\n---\n\n# UI Craft\nUse generous spacing.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "references", "grid.md"), []byte("grid rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg.SetActiveProject("shop")

	digest, names := reg.SkillsDigestForTask("Build an e-commerce storefront with product cards")
	if len(names) != 1 || names[0] != "ui-craft" {
		t.Fatalf("names = %v, want [ui-craft]", names)
	}
	for _, want := range []string{
		"## Installed Skills (use_skill)",
		"### Matched for this request (load BEFORE starting)",
		"`ui-craft` [project] (1 bundled file)",
		"storefront layouts",
	} {
		if !strings.Contains(digest, want) {
			t.Errorf("digest missing %q:\n%s", want, digest)
		}
	}
}
