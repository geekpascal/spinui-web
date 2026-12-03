package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"spinui/internal/config"
)

// ConfigDir is where an installed spinui keeps its settings.
func ConfigDir() (string, error) { return config.Dir() }

// GlobalEnvPath is the settings file `spinui setup` writes.
func GlobalEnvPath() (string, error) { return config.EnvPath() }

// LoadEnv reads settings. Precedence, highest first: the real environment,
// the file $SPINUI_ENV_FILE names, the global settings file (what `spinui
// setup` and Settings save), then the SpinUI source checkout's own .env (only
// when running from it). A key the user saved therefore wins over a
// development .env, which used to hide it and send an old key.
//
// The files are read again before each terminal turn and IDE chat (see
// config.Refresh), so a key saved while spinui runs is used without a restart.
//
// A .env in an arbitrary working folder is NOT read: spinui runs inside the
// user's projects, and a cloned repository's .env could otherwise redirect a
// provider's base URL and capture the API key from the global settings.
func LoadEnv() {
	var files []string
	if p := strings.TrimSpace(os.Getenv("SPINUI_ENV_FILE")); p != "" {
		files = append(files, p)
	}
	if p, err := GlobalEnvPath(); err == nil {
		files = append(files, p)
	}
	if isSpinUISourceDir(".") {
		if p, err := filepath.Abs(".env"); err == nil {
			files = append(files, p)
		}
	}
	config.Load(files...)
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

// SetGlobalValue writes KEY=value to the global settings file (mode 0600)
// and sets it in this process too.
func SetGlobalValue(key, value string) (string, error) { return config.SetValue(key, value) }
