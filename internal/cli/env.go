package cli

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"

	"spinui/internal/config"
)

// ConfigDir is where an installed spinui keeps its settings.
func ConfigDir() (string, error) { return config.Dir() }

// GlobalEnvPath is the settings file `spinui setup` writes.
func GlobalEnvPath() (string, error) { return config.EnvPath() }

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

// SetGlobalValue writes KEY=value to the global settings file (mode 0600)
// and sets it in this process too.
func SetGlobalValue(key, value string) (string, error) { return config.SetValue(key, value) }
