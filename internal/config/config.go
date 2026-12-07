// Package config locates and edits SpinUI's per-user settings: the private
// settings file (~/.config/spinui/.env) and the folders next to it (MCP
// servers, skills). The CLI, the web server and the TUI all read and write
// through here.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Dir is where SpinUI keeps its settings: $SPINUI_CONFIG_DIR, else
// $XDG_CONFIG_HOME/spinui, else ~/.config/spinui (%AppData%\SpinUI on Windows).
func Dir() (string, error) {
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

// Path joins name onto Dir.
func Path(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

// EnvPath is the private settings file `spinui setup` and Settings write.
func EnvPath() (string, error) { return Path(".env") }

// SetValue writes KEY=value to the settings file (mode 0600), replacing any
// existing line for KEY, and applies it to this process. An empty value
// removes the key from both.
func SetValue(key, value string) (string, error) {
	path, err := EnvPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	env.Lock()
	defer env.Unlock()

	var lines []string
	if data, err := os.ReadFile(path); err == nil {
		lines = strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}
	kept := lines[:0]
	for _, line := range lines {
		trimmed := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		if strings.HasPrefix(trimmed, key+"=") {
			continue
		}
		kept = append(kept, line)
	}
	lines = kept
	if len(lines) == 0 || (len(lines) == 1 && lines[0] == "") {
		lines = []string{"# SpinUI settings — written by `spinui setup` and Settings. Keep this file private."}
	}
	if value != "" {
		lines = append(lines, key+"="+quote(value))
	}

	if err := writePrivate(path, []byte(strings.Join(lines, "\n")+"\n")); err != nil {
		return "", err
	}
	if value == "" {
		_ = os.Unsetenv(key)
	} else {
		_ = os.Setenv(key, value)
	}
	recordLocked(key, value)
	return path, nil
}

// writePrivate replaces path with data (mode 0600) in one step, so another
// spinui reading its settings mid-write sees the old file or the new one,
// never a half-written file without its keys.
func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".env-*.tmp") // created 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op once renamed
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	_ = os.Chmod(path, 0o600)
	return nil
}

func quote(v string) string {
	if v != "" && !strings.ContainsAny(v, " \t#\"'\\$=") {
		return v
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return fmt.Sprintf(`"%s"`, r.Replace(v))
}
