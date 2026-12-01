package tools

import (
	"fmt"
	"os"
	"strings"
)

// editFileTool performs surgical find-and-replace edits on an existing file.
//
// This is the preferred tool for targeted changes: instead of rewriting an
// entire file (which wastes tokens and risks truncation), the model supplies
// the exact text to find (old_str) and what to replace it with (new_str).
//
// Matching strategy (in order):
//  1. Exact substring match.
//  2. Whitespace-tolerant match — tolerates leading-indentation drift that LLMs
//     frequently introduce, by comparing lines with their leading/trailing
//     whitespace normalized. The replacement re-indents new_str to align with
//     the matched block's original indentation.
//
// Safety:
//   - If old_str matches more than once and replace_all is false, the edit is
//     rejected and the model is told to add more surrounding context.
//   - If old_str is not found, a helpful error is returned.
//   - old_str must be non-empty (use write_file to create new files).
func (r *Registry) editFileTool() Tool {
	return Tool{
		Name: "edit_file",
		Description: "Make a surgical edit to an existing file by replacing an exact snippet of text. " +
			"PREFER THIS over write_file for changing part of a file — it is faster, cheaper, and avoids truncation. " +
			"Provide old_str (the exact text to find, including enough surrounding lines to be unique) and new_str (the replacement). " +
			"To delete code, set new_str to an empty string. Set replace_all=true to replace every occurrence. " +
			"If old_str is not unique, the edit is rejected — add more surrounding context. Use write_file only to create new files or fully rewrite small ones.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative file path to edit, e.g. my-app/index.html",
				},
				"old_str": map[string]any{
					"type":        "string",
					"description": "Exact text to find. Include enough surrounding lines to be unique in the file.",
				},
				"new_str": map[string]any{
					"type":        "string",
					"description": "Replacement text. Use an empty string to delete the matched text.",
				},
				"replace_all": map[string]any{
					"type":        "boolean",
					"description": "When true, replace every occurrence of old_str. Default false (requires a unique match).",
				},
			},
			"required": []string{"path", "old_str", "new_str"},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			oldStr, _ := args["old_str"].(string)
			newStr, _ := args["new_str"].(string)
			replaceAll, _ := args["replace_all"].(bool)
			return r.EditFile(path, oldStr, newStr, replaceAll)
		},
	}
}

// EditFile applies a find-and-replace edit to a workspace file.
func (r *Registry) EditFile(path, oldStr, newStr string, replaceAll bool) Result {
	if strings.TrimSpace(path) == "" {
		return Result{Error: "path is required"}
	}
	if oldStr == "" {
		return Result{Error: "old_str is required and cannot be empty. Use write_file to create a new file or fully rewrite one."}
	}
	if oldStr == newStr {
		return Result{Error: "old_str and new_str are identical — no change to apply."}
	}

	resolved, err := r.resolveScopedPath(path)
	if err != nil {
		return Result{Error: err.Error()}
	}
	if err := checkWritablePath(resolved); err != nil {
		return Result{Error: err.Error()}
	}
	// Snapshot the path the edit will actually touch, not the model's raw
	// spelling, or undo restores (or deletes) the wrong file.
	r.SnapshotBeforeWrite(resolved)
	abs, err := r.workspace.Resolve(resolved)
	if err != nil {
		return Result{Error: fmt.Sprintf("cannot edit %s: %v", path, err)}
	}

	data, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return Result{Error: fmt.Sprintf("%s does not exist. Use write_file to create it.", path)}
		}
		return Result{Error: fmt.Sprintf("cannot read %s: %v", path, err)}
	}
	content := string(data)

	updated, count, strategy, editErr := applyEdit(content, oldStr, newStr, replaceAll)
	if editErr != nil {
		r.captureLesson("edit-anchor",
			fmt.Sprintf("edit_file on %s missed its anchor: %s (old_str: %.160s)", path, editErr.Error(), strings.TrimSpace(oldStr)),
			[]string{"edit", "anchor-miss", path})
		return Result{Error: editErr.Error()}
	}

	if updated == content {
		return Result{Output: fmt.Sprintf("No change: replacement is identical to existing content in %s", path)}
	}

	if len(updated) > maxFileBytes {
		return Result{Error: fmt.Sprintf("edit would make %s %d bytes (max %d)", path, len(updated), maxFileBytes)}
	}

	if err := writeFileAtomic(abs, []byte(updated), 0o644); err != nil {
		return Result{Error: fmt.Sprintf("cannot write %s: %v", path, err)}
	}

	msg := fmt.Sprintf("Edited %s — replaced %d occurrence(s)", resolved, count)
	if strategy == matchFuzzy {
		msg += " (matched with whitespace-tolerant search)"
	}
	return Result{Output: msg}
}

// PreviewEdit returns what the file content would become after applying the
// edit, without writing anything. It is used by the UI-diff layer to show a
// preview. If the edit cannot be applied (no match), it returns the original
// content unchanged.
func PreviewEdit(content, oldStr, newStr string, replaceAll bool) string {
	if oldStr == "" || oldStr == newStr {
		return content
	}
	updated, _, _, err := applyEdit(content, oldStr, newStr, replaceAll)
	if err != nil {
		return content
	}
	return updated
}

type matchStrategy int

const (
	matchExact matchStrategy = iota
	matchFuzzy
)

// applyEdit returns the edited content, the number of replacements, the match
// strategy used, and an error if the match was missing or ambiguous.
func applyEdit(content, oldStr, newStr string, replaceAll bool) (string, int, matchStrategy, error) {
	// ── Strategy 1: exact match ───────────────────────────────────────────
	if n := strings.Count(content, oldStr); n > 0 {
		if n > 1 && !replaceAll {
			return "", 0, matchExact, fmt.Errorf(
				"old_str matched %d times — the match must be unique.\n"+
					"ACTION REQUIRED: Provide more surrounding context (lines) in your old_str to uniquely identify the block, or set replace_all=true to replace all %d occurrences.",
				n, n,
			)
		}
		if replaceAll {
			return strings.ReplaceAll(content, oldStr, newStr), n, matchExact, nil
		}
		return strings.Replace(content, oldStr, newStr, 1), 1, matchExact, nil
	}

	// ── Strategy 2: whitespace-tolerant line match ────────────────────────
	matches := countFuzzyMatches(content, oldStr)
	if matches > 0 {
		if matches > 1 && !replaceAll {
			return "", 0, matchFuzzy, fmt.Errorf(
				"old_str matched %d times (ignoring indentation) — the match must be unique. Add more surrounding lines, or set replace_all=true.",
				matches,
			)
		}
		updated, count := fuzzyLineReplace(content, oldStr, newStr, replaceAll)
		return updated, count, matchFuzzy, nil
	}

	fileSnippet := content
	if len(fileSnippet) > 500 {
		fileSnippet = fileSnippet[:500] + "\n... (truncated)"
	}

	return "", 0, matchExact, fmt.Errorf(
		"edit_file failed: old_str not found.\n"+
			"ACTION REQUIRED: Immediately call read_file, analyze the exact content (including whitespace), and try again with an EXACT copy-paste.\n\n"+
			"Current file content (snippet):\n%s", fileSnippet,
	)
}

// trimmedNeedleLines splits oldStr into per-line, whitespace-trimmed needle
// lines. It returns nil if the snippet is effectively empty.
func trimmedNeedleLines(oldStr string) []string {
	oldLines := strings.Split(strings.Trim(oldStr, "\n"), "\n")
	if len(oldLines) == 0 || (len(oldLines) == 1 && strings.TrimSpace(oldLines[0]) == "") {
		return nil
	}
	trimmed := make([]string, len(oldLines))
	for i, l := range oldLines {
		trimmed[i] = strings.TrimSpace(l)
	}
	return trimmed
}

// countFuzzyMatches counts non-overlapping whitespace-tolerant matches of oldStr.
func countFuzzyMatches(content, oldStr string) int {
	needle := trimmedNeedleLines(oldStr)
	if needle == nil {
		return 0
	}
	lines := strings.Split(content, "\n")
	count := 0
	for i := 0; i+len(needle) <= len(lines); {
		if matchesAt(lines, needle, i) {
			count++
			i += len(needle)
			continue
		}
		i++
	}
	return count
}

// fuzzyLineReplace matches oldStr against content on a line-by-line basis,
// ignoring leading/trailing whitespace on each line. This absorbs the common
// failure where an LLM reproduces a snippet with slightly different indentation.
// On replacement, new_str lines are re-indented using the indentation of the
// first matched line so the result stays aligned with surrounding code.
func fuzzyLineReplace(content, oldStr, newStr string, replaceAll bool) (string, int) {
	contentLines := strings.Split(content, "\n")
	oldTrimmed := trimmedNeedleLines(oldStr)
	if oldTrimmed == nil {
		return content, 0
	}

	newLines := strings.Split(newStr, "\n")

	var out []string
	count := 0
	i := 0
	for i < len(contentLines) {
		if matchesAt(contentLines, oldTrimmed, i) && (replaceAll || count == 0) {
			indent := leadingWhitespace(contentLines[i])
			out = append(out, reindent(newLines, indent)...)
			count++
			i += len(oldTrimmed)
			continue
		}
		out = append(out, contentLines[i])
		i++
	}

	return strings.Join(out, "\n"), count
}

func matchesAt(lines, trimmedNeedle []string, start int) bool {
	if start+len(trimmedNeedle) > len(lines) {
		return false
	}
	for k, want := range trimmedNeedle {
		if strings.TrimSpace(lines[start+k]) != want {
			return false
		}
	}
	return true
}

func leadingWhitespace(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " \t"))]
}

// reindent aligns replacement lines to the matched block's base indentation
// while preserving the *relative* indentation between new_str lines.
//
// Because fuzzy matching is indentation-insensitive, new_str may arrive with
// arbitrary leading whitespace. We strip the common leading indent shared by
// all non-empty new_str lines, then re-prefix each with the matched block's
// indent. This keeps nested structure intact without doubling indentation.
func reindent(newLines []string, indent string) []string {
	base := commonLeadingWhitespace(newLines)
	out := make([]string, len(newLines))
	for i, l := range newLines {
		if strings.TrimSpace(l) == "" {
			out[i] = ""
			continue
		}
		stripped := strings.TrimPrefix(l, base)
		out[i] = indent + stripped
	}
	return out
}

// commonLeadingWhitespace returns the longest whitespace prefix shared by every
// non-empty line. It is used to normalize new_str before re-indentation.
func commonLeadingWhitespace(lines []string) string {
	prefix := ""
	first := true
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		lead := leadingWhitespace(l)
		if first {
			prefix = lead
			first = false
			continue
		}
		prefix = commonPrefix(prefix, lead)
		if prefix == "" {
			break
		}
	}
	return prefix
}

func commonPrefix(a, b string) string {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return a[:i]
}
