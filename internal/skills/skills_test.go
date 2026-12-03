package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, dir, name, description, body string, extra map[string]string) string {
	t.Helper()
	sk := filepath.Join(dir, name)
	if err := os.MkdirAll(sk, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: " + name + "\ndescription: " + description + "\nmetadata:\n  version: 1\n---\n\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(sk, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, content := range extra {
		p := filepath.Join(sk, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return sk
}

func TestParse(t *testing.T) {
	dir := t.TempDir()
	sk := writeSkill(t, dir, "release-notes", `"Write release notes from git history."`, "# Steps\n1. Read the log.", nil)
	got, body, err := Parse(filepath.Join(sk, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "release-notes" || got.Description != "Write release notes from git history." {
		t.Fatalf("parsed %+v", got)
	}
	if !strings.HasPrefix(body, "# Steps") {
		t.Fatalf("body = %q", body)
	}

	bad := map[string]string{
		"no front matter": "# Just text",
		"unclosed":        "---\nname: x\ndescription: y\n",
		"no description":  "---\nname: x\n---\nbody",
		"invalid name":    "---\nname: Bad Name\ndescription: y\n---\nbody",
	}
	for label, content := range bad {
		p := filepath.Join(t.TempDir(), "SKILL.md")
		_ = os.WriteFile(p, []byte(content), 0o644)
		if _, _, err := Parse(p); err == nil {
			t.Errorf("%s: expected an error", label)
		}
	}
}

func TestDiscoverProjectWinsAndInstructionsLoad(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	global, _ := GlobalDir()
	writeSkill(t, global, "style", "Global style guide.", "global body", nil)
	writeSkill(t, global, "deploy", "How we deploy.", "deploy body", map[string]string{"scripts/check.sh": "echo ok\n"})

	project := t.TempDir()
	writeSkill(t, ProjectDir(project), "style", "This project's style guide.", "project body", nil)

	list := Discover(project)
	if len(list) != 2 {
		t.Fatalf("discovered %d skills, want 2: %+v", len(list), list)
	}
	style, ok := Find(project, "style")
	if !ok || style.Scope != "project" || style.Description != "This project's style guide." {
		t.Fatalf("project skill should win: %+v", style)
	}
	if body, _ := Instructions(style); body != "project body" {
		t.Fatalf("instructions = %q", body)
	}

	deploy, _ := Find(project, "deploy")
	if len(deploy.Files) != 1 || deploy.Files[0] != "scripts/check.sh" {
		t.Fatalf("bundled files = %v", deploy.Files)
	}
	if text, err := ReadFile(deploy, "scripts/check.sh"); err != nil || text != "echo ok\n" {
		t.Fatalf("ReadFile = %q, %v", text, err)
	}
	for _, escape := range []string{"../style/SKILL.md", "/etc/passwd", "."} {
		if _, err := ReadFile(deploy, escape); err == nil {
			t.Errorf("ReadFile(%q) escaped the skill folder", escape)
		}
	}
}

func TestInstallFromFolderAndRemove(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	src := t.TempDir()
	writeSkill(t, src, "pdf-forms", "Fill PDF forms.", "body", map[string]string{"forms.md": "reference"})
	if err := os.Symlink("/etc/hosts", filepath.Join(src, "pdf-forms", "hosts")); err != nil {
		t.Fatal(err)
	}

	installed, err := Install(filepath.Join(src, "pdf-forms"))
	if err != nil || len(installed) != 1 || installed[0].Name != "pdf-forms" {
		t.Fatalf("Install = %+v, %v", installed, err)
	}
	global, _ := GlobalDir()
	if _, err := os.Lstat(filepath.Join(global, "pdf-forms", "hosts")); err == nil {
		t.Fatal("a symlink was copied into the installed skill")
	}
	if _, ok := Find("", "pdf-forms"); !ok {
		t.Fatal("installed skill not discovered")
	}

	// A repository-style folder with several skills installs them all.
	multi := t.TempDir()
	writeSkill(t, filepath.Join(multi, "skills"), "one", "First.", "1", nil)
	writeSkill(t, filepath.Join(multi, "skills"), "two", "Second.", "2", nil)
	if got, err := Install(multi); err != nil || len(got) != 2 {
		t.Fatalf("multi install = %+v, %v", got, err)
	}

	if err := Remove("pdf-forms"); err != nil {
		t.Fatal(err)
	}
	if _, ok := Find("", "pdf-forms"); ok {
		t.Fatal("removed skill still found")
	}
	if err := Remove("pdf-forms"); err == nil {
		t.Fatal("removing a missing skill should fail")
	}
	if _, err := Install("-uvx-evil"); err == nil {
		t.Fatal("a non-folder, non-URL source was accepted")
	}
}

func TestParseMultilineDescriptionAndTriggers(t *testing.T) {
	dir := t.TempDir()
	skDir := filepath.Join(dir, "frontend-design")
	if err := os.MkdirAll(skDir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := `---
name: frontend-design
description: >
  Create distinctive, production-grade frontend interfaces
  with high design quality and bold typography.
triggers:
  - landing page
  - dashboard ui
tags: [css, design-system]
---

# Frontend Design
Always establish a strong visual hierarchy.
`
	if err := os.WriteFile(filepath.Join(skDir, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	sk, body, err := Parse(filepath.Join(skDir, "SKILL.md"))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	wantDesc := "Create distinctive, production-grade frontend interfaces with high design quality and bold typography."
	if sk.Description != wantDesc {
		t.Fatalf("description = %q, want %q", sk.Description, wantDesc)
	}
	if len(sk.Triggers) != 4 {
		t.Fatalf("triggers = %v, want 4 entries", sk.Triggers)
	}
	if !strings.Contains(body, "# Frontend Design") {
		t.Fatalf("unexpected body: %q", body)
	}
}

func TestMatchForTaskRanksRelevantSkills(t *testing.T) {
	list := []Skill{
		{
			Name:        "frontend-design",
			Description: "Build distinctive web interfaces, landing pages, typography, and color palettes.",
			Triggers:    []string{"landing page", "dashboard"},
			Scope:       "global",
		},
		{
			Name:        "pdf-forms",
			Description: "Fill and extract fields from PDF documents and tax forms.",
			Scope:       "global",
		},
		{
			Name:        "stripe-billing",
			Description: "Integrate Stripe checkout, subscriptions, and webhook billing flows.",
			Scope:       "project",
			Files:       []string{"references/webhooks.md"},
		},
	}

	uiMatches := MatchForTask(list, "Create a sleek SaaS landing page with custom typography and palette")
	if len(uiMatches) == 0 || uiMatches[0].Name != "frontend-design" {
		t.Fatalf("expected frontend-design first for UI task, got %+v", uiMatches)
	}
	for _, m := range uiMatches {
		if m.Name == "pdf-forms" {
			t.Fatalf("pdf-forms should not match a SaaS landing page task: %+v", uiMatches)
		}
	}

	billingMatches := MatchForTask(list, "Set up Stripe subscription webhooks")
	if len(billingMatches) == 0 || billingMatches[0].Name != "stripe-billing" {
		t.Fatalf("expected stripe-billing first, got %+v", billingMatches)
	}

	// Generic glue words alone should not trigger unrelated skills.
	if none := MatchForTask(list, "Please help me fix this file in the project"); len(none) != 0 {
		t.Fatalf("expected no matches for generic task, got %+v", none)
	}
}

func TestProjectSkillLifecycle(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	proj := t.TempDir()

	// SaveProject creates .spinui/skills/<name>/SKILL.md with valid frontmatter.
	sk, err := SaveProject(proj, "Brand Craft", "Build branded landing sections with our tokens.", []string{"hero", "brand"}, "# Brand Craft\nUse `.spinui/design.md` tokens.")
	if err != nil {
		t.Fatalf("SaveProject: %v", err)
	}
	if sk.Name != "brand-craft" || sk.Scope != "project" || len(sk.Triggers) != 2 {
		t.Fatalf("unexpected skill: %+v", sk)
	}

	// SaveProjectFile adds a bundled reference file and rejects traversal.
	if err := SaveProjectFile(proj, "brand-craft", "references/tokens.md", "primary: 215 75% 45%"); err != nil {
		t.Fatalf("SaveProjectFile: %v", err)
	}
	if err := SaveProjectFile(proj, "brand-craft", "../escape.txt", "bad"); err == nil {
		t.Fatal("expected traversal error from SaveProjectFile")
	}

	found, ok := Find(proj, "brand-craft")
	if !ok || len(found.Files) != 1 || found.Files[0] != "references/tokens.md" {
		t.Fatalf("expected bundled file on Find, got ok=%v %+v", ok, found)
	}

	// InstallProject installs from a local skill folder into .spinui/skills/.
	src := filepath.Join(t.TempDir(), "chart-kit")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte("---\nname: chart-kit\ndescription: Interactive SVG charts\n---\n\nBuild crisp charts.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	installed, err := InstallProject(proj, src)
	if err != nil || len(installed) != 1 || installed[0].Scope != "project" {
		t.Fatalf("InstallProject: installed=%+v err=%v", installed, err)
	}

	// RemoveProject removes the skill cleanly and rejects traversal.
	if err := RemoveProject(proj, "brand-craft"); err != nil {
		t.Fatalf("RemoveProject: %v", err)
	}
	if _, ok := Find(proj, "brand-craft"); ok {
		t.Fatal("brand-craft should be gone after RemoveProject")
	}
	if err := RemoveProject(proj, "../outside"); err == nil {
		t.Fatal("expected error for invalid skill name")
	}
}
