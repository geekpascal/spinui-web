package server

import (
	"os"
	"path/filepath"
	"testing"

	"spinui/internal/paths"
)

func TestHasNextJSAPIRoutes(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", root)
	sessionID := "test-session"
	project := "my-app"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	projectDir := filepath.Join(sessionDir, project)
	apiDir := filepath.Join(projectDir, "pages", "api")
	if err := os.MkdirAll(apiDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apiDir, "hello.js"), []byte("export default () => {}"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !hasNextJSAPIRoutes(sessionID, project) {
		t.Fatal("expected API routes to be detected")
	}
	if hasNextJSAPIRoutes(sessionID, "other-app") {
		t.Fatal("expected no API routes for missing project")
	}
}

func TestProjectDevScript(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	pkg := `{"scripts":{"dev":"next dev","build":"next build"}}`
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}

	script, err := projectDevScript(root)
	if err != nil {
		t.Fatal(err)
	}
	if script != "dev" {
		t.Fatalf("got %q, want dev", script)
	}
}

func TestNextPreviewErrorWithAPIRoutes(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SPINUI_DATA_DIR", root)
	sessionID := "sess"
	project := "url-shortener"
	sessionDir, err := paths.SessionDir(sessionID)
	if err != nil {
		t.Fatal(err)
	}
	projectDir := filepath.Join(sessionDir, project)
	if err := os.MkdirAll(filepath.Join(projectDir, "pages", "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkg := `{"dependencies":{"next":"14.0.0"}}`
	if err := os.WriteFile(filepath.Join(projectDir, "package.json"), []byte(pkg), 0o644); err != nil {
		t.Fatal(err)
	}

	msg := nextPreviewError(sessionID, project)
	if !contains(msg, "API routes") {
		t.Fatalf("expected API routes hint, got %q", msg)
	}
}
