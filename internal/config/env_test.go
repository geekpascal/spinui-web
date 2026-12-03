package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// unset clears names for the test (restored afterwards) and forgets what
// this package set before the restore runs.
func unset(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		t.Setenv(n, "")
		os.Unsetenv(n)
	}
	t.Cleanup(func() { Load() })
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadGivesTheFirstFilePrecedence(t *testing.T) {
	unset(t, "SPINUI_T_KEY", "SPINUI_T_ONLY_LOW")
	dir := t.TempDir()
	high, low := filepath.Join(dir, "high.env"), filepath.Join(dir, "low.env")
	write(t, high, "SPINUI_T_KEY=saved\n")
	write(t, low, "SPINUI_T_KEY=stale\nSPINUI_T_ONLY_LOW=x\n")

	Load(high, low)
	if got := os.Getenv("SPINUI_T_KEY"); got != "saved" {
		t.Fatalf("SPINUI_T_KEY = %q, want the first file's value", got)
	}
	if got := os.Getenv("SPINUI_T_ONLY_LOW"); got != "x" {
		t.Fatalf("a value only the second file has was not loaded: %q", got)
	}
}

// The environment spinui started with wins, even blank: a test IDE runs with
// blank keys so that no saved key can reach a real provider.
func TestLoadNeverOverridesTheRealEnvironment(t *testing.T) {
	unset(t, "SPINUI_T_SHELL", "SPINUI_T_BLANK")
	t.Setenv("SPINUI_T_SHELL", "from-shell")
	t.Setenv("SPINUI_T_BLANK", "")
	file := filepath.Join(t.TempDir(), ".env")
	write(t, file, "SPINUI_T_SHELL=from-file\nSPINUI_T_BLANK=from-file\n")

	Load(file)
	if got := os.Getenv("SPINUI_T_SHELL"); got != "from-shell" {
		t.Fatalf("SPINUI_T_SHELL = %q", got)
	}
	if got, set := os.LookupEnv("SPINUI_T_BLANK"); !set || got != "" {
		t.Fatalf("a blank variable was filled from a file: %q", got)
	}
	if v, ok := External("SPINUI_T_SHELL"); !ok || v != "from-shell" {
		t.Fatalf("External(SPINUI_T_SHELL) = %q, %v", v, ok)
	}

	write(t, file, "SPINUI_T_SHELL=changed\n")
	Refresh()
	if got := os.Getenv("SPINUI_T_SHELL"); got != "from-shell" {
		t.Fatalf("Refresh changed a shell variable: %q", got)
	}
}

// Another spinui (setup in another terminal) changes the file; Refresh
// brings the change, and a removed value goes away.
func TestRefreshPicksUpChangesFromAnotherProcess(t *testing.T) {
	unset(t, "SPINUI_T_KEY", "SPINUI_T_GONE", "SPINUI_T_NEW")
	file := filepath.Join(t.TempDir(), ".env")
	write(t, file, "SPINUI_T_KEY=one\nSPINUI_T_GONE=x\n")
	Load(file)
	if v, ok := External("SPINUI_T_KEY"); ok {
		t.Fatalf("a value from a file counted as external: %q", v)
	}

	write(t, file, "SPINUI_T_KEY=two\nSPINUI_T_NEW=y\n")
	Refresh()
	if got := os.Getenv("SPINUI_T_KEY"); got != "two" {
		t.Fatalf("SPINUI_T_KEY = %q, want two", got)
	}
	if got := os.Getenv("SPINUI_T_NEW"); got != "y" {
		t.Fatalf("SPINUI_T_NEW = %q, want y", got)
	}
	if _, set := os.LookupEnv("SPINUI_T_GONE"); set {
		t.Fatal("a value removed from the file is still set")
	}

	// Something else in the process set it since: leave that alone.
	os.Setenv("SPINUI_T_KEY", "set-by-code")
	write(t, file, "SPINUI_T_KEY=three\n")
	Refresh()
	if got := os.Getenv("SPINUI_T_KEY"); got != "set-by-code" {
		t.Fatalf("Refresh overwrote a value it did not set: %q", got)
	}
}

func TestSetValueIsTrackedAndAtomic(t *testing.T) {
	unset(t, "SPINUI_T_KEY")
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)
	Load(filepath.Join(dir, ".env"))

	if _, err := SetValue("SPINUI_T_KEY", "one"); err != nil {
		t.Fatal(err)
	}
	if v, ok := External("SPINUI_T_KEY"); ok {
		t.Fatalf("a saved value counted as external: %q", v)
	}
	// Saved again from another process: Refresh follows the file.
	write(t, filepath.Join(dir, ".env"), "SPINUI_T_KEY=two\n")
	Refresh()
	if got := os.Getenv("SPINUI_T_KEY"); got != "two" {
		t.Fatalf("SPINUI_T_KEY = %q, want two", got)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != ".env" {
			t.Fatalf("SetValue left %s behind", e.Name())
		}
	}
}

// A restarted spinui must read the files itself: values they supplied are
// left out of the environment passed to it, everything else is kept.
func TestEnvironLeavesOutFileValues(t *testing.T) {
	unset(t, "SPINUI_T_KEY", "SPINUI_T_SHELL")
	t.Setenv("SPINUI_T_SHELL", "kept")
	file := filepath.Join(t.TempDir(), ".env")
	write(t, file, "SPINUI_T_KEY=from-file\n")
	Load(file)

	env := Environ()
	if slices.Contains(env, "SPINUI_T_KEY=from-file") {
		t.Fatal("a value from a settings file was passed on")
	}
	if !slices.Contains(env, "SPINUI_T_SHELL=kept") {
		t.Fatal("a real environment variable was dropped")
	}
}
