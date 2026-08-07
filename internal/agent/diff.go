package agent

import (
	"encoding/json"
	"strings"

	"spinui/internal/tools"
)

// FileChange describes a workspace file mutation for the UI.
type FileChange struct {
	Path         string `json:"path,omitempty"`
	Change       string `json:"change,omitempty"`
	OldContent   string `json:"oldContent,omitempty"`
	NewContent   string `json:"newContent,omitempty"`
	LinesAdded   int    `json:"linesAdded,omitempty"`
	LinesRemoved int    `json:"linesRemoved,omitempty"`
}

const maxDiffContent = 12000

func captureFileChange(registry interface {
	ReadFile(path string) (string, bool)
}, toolName, argsJSON string) FileChange {
	path := extractPathFromArgs(argsJSON)
	if path == "" || path == "file" {
		return FileChange{}
	}

	oldContent, existed := registry.ReadFile(path)
	change := FileChange{Path: path, OldContent: truncateContent(oldContent)}

	switch toolName {
	case "write_file":
		newContent := extractContentFromArgs(argsJSON)
		if !existed {
			change.Change = "created"
		} else {
			change.Change = "modified"
		}
		change.NewContent = truncateContent(newContent)
		change.LinesAdded, change.LinesRemoved = countLineChanges(oldContent, newContent)
	case "edit_file":
		oldStr, newStr, replaceAll := extractEditArgs(argsJSON)
		newContent := tools.PreviewEdit(oldContent, oldStr, newStr, replaceAll)
		change.Change = "modified"
		change.NewContent = truncateContent(newContent)
		change.LinesAdded, change.LinesRemoved = countLineChanges(oldContent, newContent)
	case "append_file":
		appendContent := extractContentFromArgs(argsJSON)
		combined := oldContent + appendContent
		change.Change = "appended"
		change.NewContent = truncateContent(combined)
		change.LinesAdded = strings.Count(appendContent, "\n")
		if appendContent != "" && !strings.HasSuffix(appendContent, "\n") {
			change.LinesAdded++
		}
	case "delete_file", "delete_dir":
		change.Change = "deleted"
		change.NewContent = ""
		change.LinesRemoved = strings.Count(oldContent, "\n")
		if oldContent != "" && !strings.HasSuffix(oldContent, "\n") {
			change.LinesRemoved++
		}
	}

	return change
}

func truncateContent(content string) string {
	if len(content) <= maxDiffContent {
		return content
	}
	return content[:maxDiffContent] + "\n… (truncated)"
}

func countLineChanges(old, new string) (added, removed int) {
	oldLines := splitLines(old)
	newLines := splitLines(new)
	i, j := 0, 0
	for i < len(oldLines) && j < len(newLines) {
		if oldLines[i] == newLines[j] {
			i++
			j++
			continue
		}
		if containsLine(newLines[j:], oldLines[i]) {
			added++
			j++
			continue
		}
		removed++
		i++
	}
	added += len(newLines) - j
	removed += len(oldLines) - i
	return added, removed
}

func containsLine(lines []string, target string) bool {
	for _, line := range lines {
		if line == target {
			return true
		}
	}
	return false
}

func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	return strings.Split(strings.TrimRight(content, "\n"), "\n")
}

func extractContentFromArgs(args string) string {
	var partial struct {
		Content string `json:"content"`
	}
	if json.Unmarshal([]byte(args), &partial) == nil {
		return partial.Content
	}
	return ""
}

func extractEditArgs(args string) (oldStr, newStr string, replaceAll bool) {
	var partial struct {
		OldStr     string `json:"old_str"`
		NewStr     string `json:"new_str"`
		ReplaceAll bool   `json:"replace_all"`
	}
	if json.Unmarshal([]byte(args), &partial) == nil {
		return partial.OldStr, partial.NewStr, partial.ReplaceAll
	}
	return "", "", false
}
