package server

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// Whether a worktree's branch needs other packages than its main checkout's.
// A worktree runs on the main checkout's packages (sharedPythonEnv,
// sharedNodeModules), which is exact while its dependency files are the
// main checkout's. A branch that changes them, a new package or another
// version, would run on the wrong ones: it needs its own install, which the
// Preview offers before running it.

// changedDependencyFile is the first of root's dependency files, of kind
// "python" or "node", that says other than main's, or "" when they agree.
// What isn't about packages doesn't count: comments, package.json's
// scripts, pyproject.toml's tool settings, the project's own version.
func changedDependencyFile(root, main, kind string) string {
	var files []string
	var read func(path string) (any, bool)
	switch kind {
	case "python":
		files = pythonDependencyFiles(root, main)
		read = readPythonDependencies
	case "node":
		files = []string{"package.json", "package-lock.json", "npm-shrinkwrap.json", "yarn.lock",
			"pnpm-lock.yaml", "bun.lock", "bun.lockb"}
		read = readNodeDependencies
	default:
		return ""
	}
	for _, name := range files {
		ours, have := read(filepath.Join(root, name))
		theirs, they := read(filepath.Join(main, name))
		if have != they || (have && !reflect.DeepEqual(ours, theirs)) {
			return name
		}
	}
	return ""
}

// pythonDependencyFiles are the files that say a Python project's packages,
// in either folder: requirements*.txt, pyproject.toml and the lockfiles.
func pythonDependencyFiles(folders ...string) []string {
	seen := map[string]bool{}
	var files []string
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			files = append(files, name)
		}
	}
	for _, folder := range folders {
		matches, _ := filepath.Glob(filepath.Join(folder, "requirements*.txt"))
		sort.Strings(matches)
		for _, match := range matches {
			add(filepath.Base(match))
		}
	}
	for _, name := range []string{"pyproject.toml", "uv.lock", "poetry.lock", "Pipfile", "Pipfile.lock"} {
		add(name)
	}
	return files
}

// readPythonDependencies reads what a Python dependency file says about
// packages: its lines without comments and blank ones, and of a
// pyproject.toml only the tables and the [project] dependencies array that
// name packages.
func readPythonDependencies(path string) (any, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	if filepath.Base(path) == "pyproject.toml" {
		return pyprojectDependencies(string(data)), true
	}
	return meaningfulLines(string(data), "#"), true
}

// meaningfulLines is text's lines, trimmed, without blank ones and comments
// that start with comment.
func meaningfulLines(text, comment string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, " "+comment); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, comment) {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}

var tomlTableHeader = regexp.MustCompile(`^\s*\[\[?\s*([^\]]+?)\s*\]\]?\s*(?:#.*)?$`)

// pyprojectDependencies is the part of a pyproject.toml that names
// packages: [project]'s dependencies and requires-python, and the tables
// for optional packages, dependency groups, Poetry's and uv's.
func pyprojectDependencies(text string) []string {
	var kept []string
	table := ""
	inArray := false
	depth := 0
	for _, line := range meaningfulLines(text, "#") {
		if m := tomlTableHeader.FindStringSubmatch(line); m != nil && !inArray {
			table = m[1]
			continue
		}
		switch {
		case table == "project":
			key := strings.TrimSpace(strings.SplitN(line, "=", 2)[0])
			if inArray || key == "dependencies" || key == "requires-python" {
				kept = append(kept, "project: "+line)
				if !inArray && key == "dependencies" {
					inArray = true
					depth = 0
				}
				if inArray {
					depth += strings.Count(line, "[") - strings.Count(line, "]")
					if depth <= 0 {
						inArray = false
					}
				}
			}
		case table == "project.optional-dependencies", table == "dependency-groups",
			strings.HasPrefix(table, "tool.poetry.") && strings.HasSuffix(table, "dependencies"),
			table == "tool.uv", strings.HasPrefix(table, "tool.uv.sources"), strings.HasPrefix(table, "tool.uv.index"):
			kept = append(kept, table+": "+line)
		}
	}
	return kept
}

// readNodeDependencies reads what a Node dependency file says about
// packages: of package.json, its four lists of packages; of
// package-lock.json and npm-shrinkwrap.json, all but the project's own name
// and version; any other lockfile, its bytes.
func readNodeDependencies(path string) (any, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	switch filepath.Base(path) {
	case "package.json":
		var pkg struct {
			Dependencies         map[string]string `json:"dependencies"`
			DevDependencies      map[string]string `json:"devDependencies"`
			OptionalDependencies map[string]string `json:"optionalDependencies"`
			PeerDependencies     map[string]string `json:"peerDependencies"`
		}
		if json.Unmarshal(data, &pkg) != nil {
			return string(data), true
		}
		return []map[string]string{pkg.Dependencies, pkg.DevDependencies, pkg.OptionalDependencies, pkg.PeerDependencies}, true
	case "package-lock.json", "npm-shrinkwrap.json":
		var lock map[string]any
		if json.Unmarshal(data, &lock) != nil {
			return string(data), true
		}
		delete(lock, "name")
		delete(lock, "version")
		if packages, ok := lock["packages"].(map[string]any); ok {
			if own, ok := packages[""].(map[string]any); ok {
				delete(own, "name")
				delete(own, "version")
			}
		}
		return lock, true
	}
	return string(bytes.TrimSpace(data)), true
}
