package assess

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTree materializes files under dir, creating parent folders.
func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestContainsAnyRecursesNestedTree(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"index.html":        "<html></html>",
		"src/api/routes.js": "const TAGS = ['work']",
		"src/ui/list.js":    "render()",
	})
	found, detail := containsAny(dir, "", []string{"tags"})
	if !found {
		t.Fatalf("expected needle found in nested file, got %s", detail)
	}
}

func TestContainsAnySkipsDependencyFolders(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"src/app.js":              "plain",
		"node_modules/pkg/dep.js": "secret-needle",
		"__pycache__/mod.pyc":     "secret-needle",
	})
	found, _ := containsAny(dir, "", []string{"secret-needle"})
	if found {
		t.Fatal("needles inside node_modules/__pycache__ must not count")
	}
}

func TestContainsAnyNestedFilePath(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"src/api/routes.js": "router.get('/tags')",
		"src/ui/list.js":    "nothing here",
	})
	found, _ := containsAny(dir, "src/api/routes.js", []string{"/tags"})
	if !found {
		t.Fatal("expected needle found via nested relative path")
	}
	found, _ = containsAny(dir, "src/ui/list.js", []string{"/tags"})
	if found {
		t.Fatal("needle should not be found in the other file")
	}
}

func TestCountFilesWithExtRecurses(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"a.js":                "",
		"src/b.js":            "",
		"src/deep/c.js":       "",
		"docs/readme.md":      "",
		"node_modules/x/d.js": "",
	})
	if got := countFilesWithExt(dir, ".js"); got != 3 {
		t.Fatalf("expected 3 js files (node_modules excluded), got %d", got)
	}
}

func TestRunCheckMinFilesAcrossFolders(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"src/a.js":     "",
		"src/lib/b.js": "",
	})
	c := runCheck(CheckSpec{ID: "m", Type: "min_files", Ext: ".js", Min: 2}, dir, nil)
	if !c.Passed {
		t.Fatalf("min_files should count nested files: %s", c.Detail)
	}
}

// TestSeedStarterRecreatesNestedTree pins the recursive seeding behavior
// against a real nested starter (ch-fs-notes-tags).
func TestSeedStarterRecreatesNestedTree(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SeedStarter(dir, "ch-fs-notes-tags"); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(dir, "ch-fs-notes-tags")
	for _, rel := range []string{
		"README.md",
		"index.html",
		"package.json",
		"src/app.js",
		"src/model.js",
		"src/store.js",
		"src/ui/noteList.js",
		"src/utils/dom.js",
		"styles/base.css",
		"tests/run.js",
		"tests/tags.js",
		"docs/tickets/NOTELY-214.md",
	} {
		if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected seeded file %s: %v", rel, err)
		}
	}
	// Flat leftovers from the pre-revamp starter must not exist.
	if _, err := os.Stat(filepath.Join(project, "styles.css")); !os.IsNotExist(err) {
		t.Fatal("root styles.css should not exist in the nested starter")
	}
	data, err := os.ReadFile(filepath.Join(project, "src", "model.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "createNote") {
		t.Fatal("seeded src/model.js content mismatch")
	}
}

// TestSeedStarterWipesPriorWork keeps the relaunch invariant: reseeding must
// remove anything the previous session left behind, including nested edits.
func TestSeedStarterWipesPriorWork(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := SeedStarter(dir, "ch-fs-notes-tags"); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(dir, "ch-fs-notes-tags")
	leftover := filepath.Join(project, "src", "ui", "hack.js")
	if err := os.WriteFile(leftover, []byte("candidate work"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SeedStarter(dir, "ch-fs-notes-tags"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatal("reseed must wipe prior session work")
	}
}

// TestStartersSeedAndChecksExecute seeds every challenge and runs its
// completion checks against the pristine starter. Guards two invariants:
// seeding recreates the tree, and no starter ships pre-solved.
func TestStartersSeedAndChecksExecute(t *testing.T) {
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	for _, summary := range ListChallenges() {
		ch, err := GetChallenge(summary.ID)
		if err != nil {
			t.Fatalf("%s: %v", summary.ID, err)
		}
		t.Run(ch.ID, func(t *testing.T) {
			dir := t.TempDir()
			if err := SeedStarter(dir, ch.ProjectName); err != nil {
				t.Fatalf("seed: %v", err)
			}
			projectDir := filepath.Join(dir, ch.ProjectName)
			if len(listProjectTextFiles(projectDir)) < 2 {
				t.Fatal("starter seeded fewer than 2 text files")
			}
			result := evaluateCompletion(ch, projectDir, nil)
			if result.Passed {
				t.Fatal("starter ships pre-solved: all checks pass before any work")
			}
			for _, c := range result.Checks {
				if strings.Contains(c.Detail, "unknown check type") {
					t.Fatalf("check %s uses an unknown type", c.ID)
				}
				if strings.Contains(c.Detail, "timed out") {
					t.Fatalf("check %s verification command timed out on the pristine starter", c.ID)
				}
			}
		})
	}
}
