package config

import (
	"os"
	"strings"
	"sync"

	"github.com/joho/godotenv"
)

// Settings files reach the rest of SpinUI through the process environment,
// where providers, tools and the server read them. The rules:
//
//   - A variable set in the environment spinui started with is never changed
//     by a file, even when it is blank (test IDEs run with blank keys).
//   - Among the files, the first one given to Load wins.
//   - Refresh reads the files again, so a key saved by another spinui (setup
//     in another terminal, the IDE's Settings) reaches a running one.
//
// This package only changes or removes a variable whose current value is the
// one it set itself, so it never undoes what anything else set.
var env struct {
	sync.Mutex
	files []string          // settings files, highest precedence first
	wrote map[string]string // variables set from a file or SetValue, and the value set
}

// Load applies the settings files to the process environment, highest
// precedence first. A file that is missing now is still read by Refresh once
// it appears.
func Load(files ...string) {
	env.Lock()
	defer env.Unlock()
	env.files = append([]string(nil), files...)
	if env.wrote == nil {
		env.wrote = map[string]string{}
	}
	applyLocked()
}

// Refresh reads the files Load was given again and updates the variables
// they supplied: a changed value is replaced, a removed one is unset. It does
// nothing before Load.
func Refresh() {
	env.Lock()
	defer env.Unlock()
	if env.files == nil {
		return
	}
	applyLocked()
}

func applyLocked() {
	merged := map[string]string{}
	for i := len(env.files) - 1; i >= 0; i-- {
		vals, err := godotenv.Read(env.files[i])
		if err != nil {
			continue
		}
		for k, v := range vals {
			merged[k] = v
		}
	}
	for k, v := range merged {
		cur, set := os.LookupEnv(k)
		if set && !ownedLocked(k, cur) {
			continue
		}
		if !set || cur != v {
			_ = os.Setenv(k, v)
		}
		env.wrote[k] = v
	}
	for k, w := range env.wrote {
		if _, ok := merged[k]; ok {
			continue
		}
		if cur, set := os.LookupEnv(k); set && cur == w {
			_ = os.Unsetenv(k)
		}
		delete(env.wrote, k)
	}
}

func ownedLocked(name, current string) bool {
	w, ok := env.wrote[name]
	return ok && w == current
}

// recordLocked notes that SetValue set (or, for "", removed) name.
func recordLocked(name, value string) {
	if env.wrote == nil {
		env.wrote = map[string]string{}
	}
	if value == "" {
		delete(env.wrote, name)
		return
	}
	env.wrote[name] = value
}

// External returns name's value when it came from the environment spinui
// started with rather than from a settings file. Such a value wins over a
// saved one, so `spinui setup` warns about it.
func External(name string) (string, bool) {
	env.Lock()
	defer env.Unlock()
	cur, set := os.LookupEnv(name)
	if !set || ownedLocked(name, cur) {
		return "", false
	}
	return cur, true
}

// Environ is os.Environ without the variables a settings file supplied, for
// starting spinui again: the new process reads the files itself, and a value
// passed down would count as its real environment and hide later changes.
func Environ() []string {
	env.Lock()
	defer env.Unlock()
	all := os.Environ()
	out := make([]string, 0, len(all))
	for _, kv := range all {
		k, v, _ := strings.Cut(kv, "=")
		if k != "" && ownedLocked(k, v) {
			continue
		}
		out = append(out, kv)
	}
	return out
}
