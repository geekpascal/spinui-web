package tools

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMountProjectResolve(t *testing.T) {
	root := t.TempDir()
	externalRoot := t.TempDir()
	external := filepath.Join(externalRoot, "my-repo")
	if err := os.MkdirAll(filepath.Join(external, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(external, "src", "main.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}

	w := &Workspace{Root: root, rootAbs: root, mounts: make(map[string]string)}
	if err := w.MountProject("my-repo", external); err != nil {
		t.Fatal(err)
	}

	rootAbs, err := w.Resolve("my-repo")
	if err != nil {
		t.Fatal(err)
	}
	if rootAbs != external {
		t.Fatalf("expected mounted project root, got %q", rootAbs)
	}

	abs, err := w.Resolve("my-repo/src/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if abs != filepath.Join(external, "src", "main.go") {
		t.Fatalf("expected mounted path, got %q", abs)
	}

	rel, err := w.RelForAbs(abs)
	if err != nil {
		t.Fatal(err)
	}
	if rel != "my-repo/src/main.go" {
		t.Fatalf("expected workspace-relative path, got %q", rel)
	}
}

func TestUnmountOtherLocalFolders(t *testing.T) {
	root := t.TempDir()
	externalRoot := t.TempDir()
	first := filepath.Join(externalRoot, "alpha")
	second := filepath.Join(externalRoot, "beta")
	for _, dir := range []string{first, second} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	w := &Workspace{Root: root, rootAbs: root, mounts: make(map[string]string)}
	if err := w.MountProject("alpha", first); err != nil {
		t.Fatal(err)
	}
	if err := w.MountProject("beta", second); err != nil {
		t.Fatal(err)
	}

	removed, err := w.UnmountOtherLocalFolders("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != "beta" {
		t.Fatalf("removed = %#v", removed)
	}
	if !w.IsMounted("alpha") || w.IsMounted("beta") {
		t.Fatal("expected only alpha to remain mounted")
	}
}

func TestUnmountProject(t *testing.T) {
	root := t.TempDir()
	externalRoot := t.TempDir()
	external := filepath.Join(externalRoot, "keep-me")
	if err := os.MkdirAll(external, 0o755); err != nil {
		t.Fatal(err)
	}

	w := &Workspace{Root: root, rootAbs: root, mounts: make(map[string]string)}
	if err := w.MountProject("keep-me", external); err != nil {
		t.Fatal(err)
	}
	if err := w.UnmountProject("keep-me"); err != nil {
		t.Fatal(err)
	}
	if w.IsMounted("keep-me") {
		t.Fatal("expected project to be unmounted")
	}
	if _, err := os.Stat(external); err != nil {
		t.Fatalf("external folder should still exist: %v", err)
	}
}
