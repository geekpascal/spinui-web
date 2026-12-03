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

func TestProjectBrainSaveAndDeleteSkill(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	reg, err := NewRegistry("brain-skill-test-" + t.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(reg.WorkspaceRoot())

	projDir, err := reg.ProjectAbsPath("studio")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg.SetActiveProject("studio")

	// Reject secrets in project skills.
	sec := reg.Run("project_brain", `{"action":"save_skill","skill_name":"bad","skill_description":"Bad skill","content":"token ghp_abcdefghijklmnopqrstuvwxyz0123"}`)
	if sec.Error == "" || !strings.Contains(sec.Error, "credential") {
		t.Fatalf("expected secret rejection, got %+v", sec)
	}

	// Save a project skill + bundled file.
	saveRes := reg.Run("project_brain", `{"action":"save_skill","skill_name":"card-playbook","skill_description":"Build consistent pricing and feature cards.","skill_triggers":["pricing","cards"],"content":"# Card Playbook\nUse 16px padding and subtle borders."}`)
	if saveRes.Error != "" || !strings.Contains(saveRes.Output, ".spinui/skills/card-playbook/SKILL.md") {
		t.Fatalf("save_skill failed: %+v", saveRes)
	}
	fileRes := reg.Run("project_brain", `{"action":"save_skill","skill_name":"card-playbook","skill_file":"references/examples.md","content":"Example pricing card markup"}`)
	if fileRes.Error != "" || !strings.Contains(fileRes.Output, "references/examples.md") {
		t.Fatalf("save_skill bundled file failed: %+v", fileRes)
	}

	// use_skill can immediately load it and read the bundled file.
	useRes := reg.Run("use_skill", `{"name":"card-playbook"}`)
	if useRes.Error != "" || !strings.Contains(useRes.Output, "Use 16px padding") {
		t.Fatalf("use_skill failed: %+v", useRes)
	}
	refRes := reg.Run("use_skill", `{"name":"card-playbook","file":"references/examples.md"}`)
	if refRes.Error != "" || !strings.Contains(refRes.Output, "Example pricing card markup") {
		t.Fatalf("use_skill bundled file failed: %+v", refRes)
	}

	// Delete the project skill.
	delRes := reg.Run("project_brain", `{"action":"delete_skill","skill_name":"card-playbook"}`)
	if delRes.Error != "" {
		t.Fatalf("delete_skill failed: %+v", delRes)
	}
	afterDel := reg.Run("use_skill", `{"name":"card-playbook"}`)
	if afterDel.Error == "" {
		t.Fatalf("expected use_skill to fail after delete_skill, got %+v", afterDel)
	}
}
