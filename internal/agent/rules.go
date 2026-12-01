package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"spinui/internal/tools"
)

// projectInstructionFiles are repo-level instruction files loaded automatically
// into the system prompt whenever an active project is open (in both the
// browser IDE and the terminal UI).
var projectInstructionFiles = []string{
	filepath.Join(".spinui", "rules.md"),
	"AGENTS.md",
	"CLAUDE.md",
}

// maxProjectRulesBytes caps the combined size of auto-loaded repo instructions
// so an unusually large doc cannot crowd out the model's context window.
const maxProjectRulesBytes = 12 * 1024

// loadProjectInstructions reads repo-level instruction files from the active
// project root and formats them for inclusion in the system prompt.
func loadProjectInstructions(reg *tools.Registry) string {
	if reg == nil {
		return ""
	}
	active := strings.TrimSpace(reg.ActiveProjectName())
	if active == "" {
		return ""
	}
	root, err := reg.ProjectAbsPath(active)
	if err != nil || root == "" {
		return ""
	}
	return loadProjectInstructionsFromDir(root)
}

func loadProjectInstructionsFromDir(root string) string {
	var b strings.Builder
	remaining := maxProjectRulesBytes
	loaded := 0

	for _, rel := range projectInstructionFiles {
		if remaining <= 0 {
			break
		}
		abs := filepath.Join(root, rel)
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(data))
		if text == "" {
			continue
		}
		truncated := false
		if len(text) > remaining {
			text = text[:remaining]
			truncated = true
		}
		remaining -= len(text)

		if loaded == 0 {
			b.WriteString("## Project Instructions\nFollow these repository conventions and rules:\n")
		}
		b.WriteString(fmt.Sprintf("\n### %s\n%s", filepath.ToSlash(rel), text))
		if truncated {
			b.WriteString("\n… [truncated]")
		}
		b.WriteString("\n")
		loaded++
	}

	return strings.TrimSpace(b.String())
}
