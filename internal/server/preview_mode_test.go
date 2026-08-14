package server

import (
	"os"
	"path/filepath"
	"testing"

	"spinui/internal/paths"
)

func writeProjectFile(t *testing.T, root, rel, body string) {
	t.Helper()
	abs := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDetectPreviewModeViteNeedsLive(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", dataRoot)
	sessionID := "sess"
	project := "vite-app"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)
	writeProjectFile(t, root, "package.json", `{
		"scripts":{"dev":"vite","build":"vite build"},
		"devDependencies":{"vite":"5.0.0"}
	}`)
	writeProjectFile(t, root, "index.html", `<html><script type="module" src="/src/main.js"></script></html>`)
	if err := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}

	plan := detectPreviewMode(sessionID, project)
	if plan.Mode != PreviewModeNPMDev {
		t.Fatalf("mode = %s, want npm-dev", plan.Mode)
	}
	if !plan.CanDevPreview {
		t.Fatal("expected canDevPreview")
	}
	if plan.AllowStaticFallback {
		t.Fatal("vite with node_modules must not fall back to source index.html")
	}
	if _, err := resolvePreviewEntry(sessionID, project, "index.html"); err == nil {
		t.Fatal("expected resolvePreviewEntry to reject source vite index.html")
	}
}

func TestDetectPreviewModeExpressNeedsLive(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", dataRoot)
	sessionID := "sess"
	project := "api-app"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)
	writeProjectFile(t, root, "package.json", `{
		"scripts":{"start":"node server.js"},
		"dependencies":{"express":"4.18.0"}
	}`)
	writeProjectFile(t, root, "README.md", "# API")
	writeProjectFile(t, root, "server.js", `console.log("hi")`)
	if err := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}

	plan := detectPreviewMode(sessionID, project)
	if plan.Mode != PreviewModeNPMDev || plan.Framework != "express" {
		t.Fatalf("plan = %#v", plan)
	}
	if !shouldUseLivePreview(plan) {
		t.Fatal("express should use live preview")
	}
}

func TestDetectPreviewModeStaticHTML(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", dataRoot)
	sessionID := "sess"
	project := "static-site"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)
	writeProjectFile(t, root, "index.html", `<html><body>Hi</body></html>`)

	plan := detectPreviewMode(sessionID, project)
	if plan.Mode != PreviewModeStatic {
		t.Fatalf("mode = %s, want static", plan.Mode)
	}
	if !plan.CanDevPreview || !shouldUseLivePreview(plan) {
		t.Fatal("static HTML should run on its own preview origin")
	}
	got, err := resolvePreviewEntry(sessionID, project, "index.html")
	if err != nil || got != "index.html" {
		t.Fatalf("got %q err=%v", got, err)
	}
}

func TestDetectPreviewModeGo(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", dataRoot)
	sessionID := "sess"
	project := "go-api"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(sessionDir, project)
	writeProjectFile(t, root, "go.mod", "module example.com/go-api\n\ngo 1.22\n")
	writeProjectFile(t, root, "main.go", "package main\nfunc main() {}")

	plan := detectPreviewMode(sessionID, project)
	if plan.Mode != PreviewModeGoDev || !plan.CanDevPreview {
		t.Fatalf("plan = %#v", plan)
	}
}

func TestBuildNPMDevCommandPortFlags(t *testing.T) {
	t.Parallel()
	if got := buildNPMDevCommand("dev", "vite", 4173); got != "npm run dev -- --host 127.0.0.1 --port 4173" {
		t.Fatalf("vite command = %q", got)
	}
	if got := buildNPMDevCommand("dev", "next", 4173); got != "npm run dev -- --hostname 127.0.0.1 -p 4173" {
		t.Fatalf("next command = %q", got)
	}
}
