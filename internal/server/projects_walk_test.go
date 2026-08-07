package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShouldSkipProjectDir(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"node_modules", ".git", ".agent", ".spinui", ".next", "dist", "build"} {
		if !shouldSkipProjectDir(name) {
			t.Fatalf("expected %q to be skipped", name)
		}
	}
	if shouldSkipProjectDir("src") {
		t.Fatal("src should not be skipped")
	}
}

func TestShouldSkipProjectFile(t *testing.T) {
	t.Parallel()

	skippedFiles := []string{
		".env",
		".env.local",
		".env.development",
		".env.production",
		".env.test",
	}
	for _, name := range skippedFiles {
		if !shouldSkipProjectFile(name) {
			t.Errorf("expected %q to be skipped", name)
		}
	}

	preservedFiles := []string{
		".env.example",
		".env.sample",
		".env.template",
		"main.go",
		"package.json",
		"index.html",
	}
	for _, name := range preservedFiles {
		if shouldSkipProjectFile(name) {
			t.Errorf("expected %q NOT to be skipped", name)
		}
	}
}

func TestZipDownloadFiltering(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	// Helper to create nested files
	createFile := func(relPath string) {
		absPath := filepath.Join(tmpDir, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(absPath), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absPath, []byte("content"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Create structure
	createFile("index.html")
	createFile("package.json")
	createFile("node_modules/lodash/index.js")
	createFile("venv/bin/activate")
	createFile(".venv/pyvenv.cfg")
	createFile(".env")
	createFile(".env.local")
	createFile(".env.example")
	createFile("src/main.js")

	var collected []string
	err := filepath.Walk(tmpDir, func(path string, fi os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if fi.IsDir() {
			if path != tmpDir && shouldSkipProjectDir(fi.Name()) {
				return filepath.SkipDir
			}
			return nil
		}

		if shouldSkipProjectFile(fi.Name()) {
			return nil
		}

		rel, err := filepath.Rel(tmpDir, path)
		if err != nil {
			return err
		}
		collected = append(collected, filepath.ToSlash(rel))
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error walking: %v", err)
	}

	expected := map[string]bool{
		"index.html":   true,
		"package.json": true,
		".env.example": true,
		"src/main.js":  true,
	}

	unexpected := map[string]bool{
		"node_modules/lodash/index.js": true,
		"venv/bin/activate":            true,
		".venv/pyvenv.cfg":             true,
		".env":                         true,
		".env.local":                   true,
	}

	for _, path := range collected {
		if unexpected[path] {
			t.Errorf("found unexpected file in walk: %s", path)
		}
		delete(expected, path)
	}

	if len(expected) > 0 {
		t.Errorf("missing expected files in walk: %v", expected)
	}
}
