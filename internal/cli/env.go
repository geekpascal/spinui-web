package cli

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/joho/godotenv"
)

// ConfigDir is where an installed spinui keeps its settings:
// $SPINUI_CONFIG_DIR, else $XDG_CONFIG_HOME/spinui, else ~/.config/spinui
// (%AppData%\SpinUI on Windows).
func ConfigDir() (string, error) {
	if d := strings.TrimSpace(os.Getenv("SPINUI_CONFIG_DIR")); d != "" {
		return filepath.Abs(d)
	}
	if runtime.GOOS == "windows" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(base, "SpinUI"), nil
	}
	if x := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); x != "" {
		return filepath.Join(x, "spinui"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "spinui"), nil
}

// GlobalEnvPath is the settings file `spinui setup` writes.
func GlobalEnvPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".env"), nil
}

// LoadEnv reads settings. Precedence, highest first: the real environment,
// the SpinUI source checkout's own .env (only when running from it), then
// the global settings file. godotenv never overrides a variable that is
// already set, so loading in that order gives that precedence.
//
// A .env in an arbitrary working folder is NOT read: spinui runs inside the
// user's projects, and a cloned repository's .env could otherwise redirect a
// provider's base URL and capture the API key from the global settings.
func LoadEnv() {
	if p := strings.TrimSpace(os.Getenv("SPINUI_ENV_FILE")); p != "" {
		_ = godotenv.Load(p)
	}
	if isSpinUISourceDir(".") {
		_ = godotenv.Load(".env")
	}
	if p, err := GlobalEnvPath(); err == nil {
		if _, err := os.Stat(p); err == nil {
			_ = godotenv.Load(p)
		}
	}
}

// isSpinUISourceDir reports whether dir is a checkout of SpinUI itself, where
// `go run .` with a local .env is the documented development flow.
func isSpinUISourceDir(dir string) bool {
	f, err := os.Open(filepath.Join(dir, "go.mod"))
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")) == "spinui"
		}
	}
	return false
}

// SetGlobalValue writes KEY=value to the global settings file (mode 0600),
// replacing any existing line for KEY, and sets it in this process too.
func SetGlobalValue(key, value string) (string, error) {
	path, err := GlobalEnvPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}

	var lines []string
	if data, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}
	entry := key + "=" + quoteEnvValue(value)
	replaced := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		if strings.HasPrefix(trimmed, key+"=") {
			lines[i] = entry
			replaced = true
		}
	}
	if !replaced {
		if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
			lines = []string{"# SpinUI settings — written by `spinui setup`. Keep this file private."}
		}
		lines = append(lines, entry)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return "", err
	}
	_ = os.Chmod(path, 0o600)
	_ = os.Setenv(key, value)
	return path, nil
}

func quoteEnvValue(v string) string {
	if v != "" && !strings.ContainsAny(v, " \t#\"'\\$=") {
		return v
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return fmt.Sprintf(`"%s"`, r.Replace(v))
}
