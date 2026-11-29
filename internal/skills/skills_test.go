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
