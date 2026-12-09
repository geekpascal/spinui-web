package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A fresh project must ignore credentials from the very first commit: commits
// stage with `git add -A` and the publish flow pushes whatever was committed,
// so a missing .env rule is a leaked key.
func TestEnsureGitignoreWritesCredentialDefaults(t *testing.T) {
	dir := t.TempDir()
	ensureGitignore(dir)

	content := readGitignore(t, dir)
	for _, pattern := range []string{".spinui", ".env", ".env.*", "!.env.example", "*.pem", ".venv/", "venv/", "*.log"} {
		if !gitignoreHasPattern(content, pattern) {
			t.Errorf("fresh .gitignore missing %q\ngot:\n%s", pattern, content)
		}
	}
}

// Projects created before the credential rules existed have to pick them up,
// otherwise every project already on disk stays exposed forever.
func TestEnsureGitignoreTopsUpLegacyProjects(t *testing.T) {
	dir := t.TempDir()
	writeGitignore(t, dir, legacySpinUIGitignore)

	ensureGitignore(dir)

	content := readGitignore(t, dir)
	if !gitignoreHasPattern(content, ".env") {
		t.Errorf(".env not added to a legacy .gitignore\ngot:\n%s", content)
	}
	// The rules that were already there must not be duplicated.
	if n := strings.Count(content, "\n.spinui\n"); n > 1 {
		t.Errorf(".spinui duplicated %d times\ngot:\n%s", n, content)
	}
}

// The user's own rules survive a top-up.
func TestEnsureGitignorePreservesUserContent(t *testing.T) {
	dir := t.TempDir()
	writeGitignore(t, dir, "# my rules\ncoverage/\n*.log\n")

	ensureGitignore(dir)

	content := readGitignore(t, dir)
	for _, want := range []string{"coverage/", "*.log", "# my rules"} {
		if !strings.Contains(content, want) {
			t.Errorf("user rule %q was dropped\ngot:\n%s", want, content)
		}
	}
	if !gitignoreHasPattern(content, ".env") {
		t.Errorf(".env not appended\ngot:\n%s", content)
	}
}

// Running twice must be a no-op the second time, or every commit would grow
// the file with another "Added by SpinUI" block.
func TestEnsureGitignoreIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	ensureGitignore(dir)
	first := readGitignore(t, dir)

	ensureGitignore(dir)
	second := readGitignore(t, dir)

	if first != second {
		t.Errorf("second run changed the file\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

// ".env.example" must not satisfy the ".env" rule — a substring check would
// leave the real credential file tracked.
func TestGitignoreHasPatternMatchesWholeLines(t *testing.T) {
	content := ".env.example\n# see .env for secrets\n"
	if gitignoreHasPattern(content, ".env") {
		t.Error(".env reported present, but only .env.example and a comment are")
	}
	if !gitignoreHasPattern(content, ".env.example") {
		t.Error(".env.example reported absent")
	}
}

// ProjectHasFiles treats untouched scaffolding as empty. Both the current and
// the pre-credentials default have to be recognised, or existing empty
// projects would suddenly look non-empty.
func TestIsSpinUIGitignoreAcceptsCurrentAndLegacy(t *testing.T) {
	for name, body := range map[string]string{
		"current": spinUIGitignore,
		"earlier": earlierSpinUIGitignore,
		"legacy":  legacySpinUIGitignore,
	} {
		dir := t.TempDir()
		writeGitignore(t, dir, body)
		if !isSpinUIGitignore(filepath.Join(dir, ".gitignore")) {
			t.Errorf("%s default not recognised as SpinUI's own", name)
		}
	}

	dir := t.TempDir()
	writeGitignore(t, dir, legacySpinUIGitignore+"secrets.txt\n")
	if isSpinUIGitignore(filepath.Join(dir, ".gitignore")) {
		t.Error("a user-edited .gitignore was treated as SpinUI's own")
	}
}

func writeGitignore(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(body), 0o644); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}
}

func readGitignore(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	return string(data)
}
