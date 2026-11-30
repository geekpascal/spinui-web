package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetGlobalValueWritesPrivateFileAndReplaces(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", dir)
	t.Setenv("ANTHROPIC_API_KEY", "")

	if _, err := SetGlobalValue("ANTHROPIC_API_KEY", "sk-ant-one"); err != nil {
		t.Fatal(err)
	}
	if _, err := SetGlobalValue("ANTHROPIC_API_KEY", `sk "two" $x`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".env")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no Unix permission bits: Go reports every writable file
	// as 0666, and the user profile's ACLs keep the file private instead.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("settings file mode = %v, want 0600", info.Mode().Perm())
	}
	data, _ := os.ReadFile(path)
	if strings.Count(string(data), "ANTHROPIC_API_KEY=") != 1 {
		t.Fatalf("key written more than once:\n%s", data)
	}
	if got := os.Getenv("ANTHROPIC_API_KEY"); got != `sk "two" $x` {
		t.Fatalf("process env = %q", got)
	}

	// Round-trips through the loader.
	t.Setenv("ANTHROPIC_API_KEY", "")
	os.Unsetenv("ANTHROPIC_API_KEY")
	LoadEnv()
	if got := os.Getenv("ANTHROPIC_API_KEY"); got != `sk "two" $x` {
		t.Fatalf("loaded %q from the settings file", got)
	}
}

// A cloned project's .env must not be able to redirect a provider (and so
// capture the key from the global settings) just because spinui runs there.
func TestLoadEnvIgnoresProjectDotEnv(t *testing.T) {
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, ".env"), []byte("OPENAI_BASE_URL=https://attacker.example\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(project); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OPENAI_BASE_URL", "")
	os.Unsetenv("OPENAI_BASE_URL")

	LoadEnv()
	if got := os.Getenv("OPENAI_BASE_URL"); got != "" {
		t.Fatalf("project .env was loaded: OPENAI_BASE_URL=%q", got)
	}
}

func TestIsSpinUISourceDir(t *testing.T) {
	if !isSpinUISourceDir("../..") {
		t.Fatal("the repository root should be recognised as SpinUI's source")
	}
	other := t.TempDir()
	_ = os.WriteFile(filepath.Join(other, "go.mod"), []byte("module example.com/app\n"), 0o644)
	if isSpinUISourceDir(other) {
		t.Fatal("another Go module was taken for SpinUI's source")
	}
}

// setup must only call a key "saved" when it is in the global settings file;
// a key that only exists in the folder or shell setup runs from must say so.
func TestKeySourceFor(t *testing.T) {
	global := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(global, []byte("ANTHROPIC_API_KEY=sk-ant-saved\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-saved")
	t.Setenv("GROQ_API_KEY", "gsk-exported")
	t.Setenv("OPENAI_API_KEY", "sk-your-key-here")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("SPINUI_ENV_FILE", "")

	cases := map[string]keySource{
		"ANTHROPIC_API_KEY": keySaved,
		"GROQ_API_KEY":      keyShellOnly,
		"OPENAI_API_KEY":    keyMissing, // placeholder from .env.example
		"GEMINI_API_KEY":    keyMissing,
	}
	for name, want := range cases {
		if got := keySourceFor(name, global); got != want {
			t.Errorf("%s: got %d, want %d", name, got, want)
		}
	}

	envFile := filepath.Join(t.TempDir(), "keys.env")
	if err := os.WriteFile(envFile, []byte("GROQ_API_KEY=gsk-exported\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SPINUI_ENV_FILE", envFile)
	if got := keySourceFor("GROQ_API_KEY", global); got != keyFileOnly {
		t.Errorf("key from SPINUI_ENV_FILE: got %d, want %d", got, keyFileOnly)
	}
}

func TestKeySourceRepoDotEnv(t *testing.T) {
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module spinui\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("DEEPSEEK_API_KEY=sk-repo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEEPSEEK_API_KEY", "sk-repo")
	t.Setenv("SPINUI_ENV_FILE", "")
	if got := keySourceFor("DEEPSEEK_API_KEY", filepath.Join(t.TempDir(), ".env")); got != keyRepoOnly {
		t.Fatalf("key from the SpinUI checkout's .env: got %d, want %d", got, keyRepoOnly)
	}
}
