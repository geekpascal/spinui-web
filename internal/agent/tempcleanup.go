package agent

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"

	"spinui/internal/tools"
)

// scriptCleanupTracker removes one-off helper scripts the agent creates and runs
// during a task (e.g. add_route.py) so they are not left in the user's project.
type scriptCleanupTracker struct {
	created  map[string]bool
	executed map[string]bool
}

func newScriptCleanupTracker() *scriptCleanupTracker {
	return &scriptCleanupTracker{
		created:  make(map[string]bool),
		executed: make(map[string]bool),
	}
}

var protectedScriptNames = map[string]bool{
	"app.py": true, "main.py": true, "manage.py": true, "setup.py": true,
	"wsgi.py": true, "asgi.py": true, "__init__.py": true, "conftest.py": true,
	"run.py": true, "server.py": true, "config.py": true, "settings.py": true,
}

var scriptRunPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:python3?|py)\s+([^\s|&;><]+)`),
	regexp.MustCompile(`(?i)\bnode\s+([^\s|&;><]+\.(?:js|mjs|cjs))`),
	regexp.MustCompile(`(?i)\b(?:bash|sh)\s+([^\s|&;><]+\.sh)`),
}

func isDisposableScript(path string) bool {
	path = filepath.ToSlash(strings.TrimSpace(path))
	if path == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(path))
	if protectedScriptNames[base] {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".py", ".sh", ".ps1", ".rb", ".pl":
		return true
	default:
		return false
	}
}

func (t *scriptCleanupTracker) recordWrite(path, change string) {
	if change != "created" || !isDisposableScript(path) {
		return
	}
	t.created[filepath.ToSlash(path)] = true
}

func (t *scriptCleanupTracker) recordDelete(path string) {
	path = filepath.ToSlash(strings.TrimSpace(path))
	delete(t.created, path)
	delete(t.executed, path)
}

func (t *scriptCleanupTracker) recordRun(command, cwd string) {
	for _, ref := range extractScriptRefs(command) {
		if path := t.matchTracked(resolveScriptPath(cwd, ref)); path != "" {
			t.executed[path] = true
		}
	}
}

func (t *scriptCleanupTracker) cleanupAfterRun(reg *tools.Registry, command, cwd string, succeeded bool) string {
	if reg == nil {
		return ""
	}
	if succeeded {
		t.recordRun(command, cwd)
	}
	return t.deleteExecuted(reg)
}

func (t *scriptCleanupTracker) sweepRemaining(reg *tools.Registry) string {
	if reg == nil {
		return ""
	}
	return t.deleteExecuted(reg)
}

func (t *scriptCleanupTracker) deleteExecuted(reg *tools.Registry) string {
	if len(t.executed) == 0 {
		return ""
	}
	var deleted []string
	for path := range t.executed {
		if !t.created[path] {
			continue
		}
		payload, _ := json.Marshal(map[string]string{"path": path})
		result := reg.Run("delete_file", string(payload))
		if result.Error != "" {
			continue
		}
		deleted = append(deleted, path)
		delete(t.created, path)
		delete(t.executed, path)
	}
	if len(deleted) == 0 {
		return ""
	}
	return "\n\n[Auto-cleanup: removed temporary helper script(s): " + strings.Join(deleted, ", ") + "]"
}

func extractScriptRefs(command string) []string {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil
	}
	seen := make(map[string]bool)
	var refs []string
	for _, segment := range splitCommandSegments(command) {
		for _, re := range scriptRunPatterns {
			for _, m := range re.FindAllStringSubmatch(segment, -1) {
				if len(m) < 2 {
					continue
				}
				ref := strings.Trim(m[1], `"'`)
				if ref == "" || seen[ref] {
					continue
				}
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	return refs
}

func splitCommandSegments(command string) []string {
	parts := strings.FieldsFunc(command, func(r rune) bool {
		return r == '&' || r == ';' || r == '|'
	})
	if len(parts) == 0 {
		return []string{command}
	}
	return parts
}

func resolveScriptPath(cwd, ref string) string {
	ref = filepath.ToSlash(strings.Trim(strings.TrimSpace(ref), `"'`))
	if ref == "" {
		return ""
	}
	if strings.Contains(ref, "/") {
		return ref
	}
	cwd = filepath.ToSlash(strings.TrimSpace(cwd))
	if cwd == "" || cwd == "." {
		return ref
	}
	return cwd + "/" + ref
}

func (t *scriptCleanupTracker) matchTracked(scriptPath string) string {
	scriptPath = filepath.ToSlash(strings.TrimSpace(scriptPath))
	if scriptPath == "" {
		return ""
	}
	if t.created[scriptPath] {
		return scriptPath
	}
	base := filepath.Base(scriptPath)
	for path := range t.created {
		if filepath.Base(path) == base {
			return path
		}
	}
	return ""
}

func extractRunCommandArgs(argsJSON string) (command, cwd string) {
	var partial struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
	}
	if json.Unmarshal([]byte(argsJSON), &partial) == nil {
		return strings.TrimSpace(partial.Command), strings.TrimSpace(partial.Cwd)
	}
	return "", ""
}
