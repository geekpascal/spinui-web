package tools

import (
	"fmt"
	"os"
	"strings"
)

func (r *Registry) diffFilesTool() Tool {
	return Tool{
		Name:        "diff_files",
		Description: "Compare two files or show changes between a file's current state and proposed new content. Helps the agent make surgical edits instead of rewriting entire files. Returns a unified diff.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative file path to diff against, e.g. my-app/index.html",
				},
				"new_content": map[string]any{
					"type":        "string",
					"description": "Proposed new content to compare against the current file. If empty, compares two existing files.",
				},
				"other_path": map[string]any{
					"type":        "string",
					"description": "Optional second file path to diff against the first file (instead of new_content).",
				},
			},
			"required": []string{"path"},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			newContent, _ := args["new_content"].(string)
			otherPath, _ := args["other_path"].(string)

			if path == "" {
				return Result{Error: "path is required"}
			}

			abs, err := r.workspace.Resolve(path)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot diff %s: %v", path, err)}
			}

			oldData, err := os.ReadFile(abs)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot read %s: %v", path, err)}
			}
			oldContent := string(oldData)

			var newData string
			if otherPath != "" {
				otherAbs, err := r.workspace.Resolve(otherPath)
				if err != nil {
					return Result{Error: fmt.Sprintf("cannot diff with %s: %v", otherPath, err)}
				}
				otherBytes, err := os.ReadFile(otherAbs)
				if err != nil {
					return Result{Error: fmt.Sprintf("cannot read %s: %v", otherPath, err)}
				}
				newData = string(otherBytes)
			} else if newContent != "" {
				newData = newContent
			} else {
				return Result{
					Output: fmt.Sprintf("File %s: %d lines, %d bytes\n(Provide new_content or other_path to see a diff)", path, strings.Count(oldContent, "\n")+1, len(oldContent)),
				}
			}

			diff := computeUnifiedDiff(path, otherPath, oldContent, newData)
			if diff == "" {
				return Result{Output: fmt.Sprintf("No differences between %s and the proposed content.", path)}
			}

			return Result{Output: diff}
		},
	}
}

func computeUnifiedDiff(pathA, pathB, oldContent, newContent string) string {
	oldLines := splitLinesForDiff(oldContent)
	newLines := splitLinesForDiff(newContent)

	if pathB == "" {
		pathB = pathA + " (proposed)"
	}

	ops := computeDiffOps(oldLines, newLines)
	if len(ops) == 0 {
		return ""
	}

	var out strings.Builder
	out.WriteString(fmt.Sprintf("--- %s\n", pathA))
	out.WriteString(fmt.Sprintf("+++ %s\n", pathB))

	const contextLines = 3
	hunks := groupDiffHunks(ops, len(oldLines), len(newLines), contextLines)

	for _, hunk := range hunks {
		out.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n",
			hunk.oldStart+1, hunk.oldEnd-hunk.oldStart,
			hunk.newStart+1, hunk.newEnd-hunk.newStart))

		for _, op := range hunk.ops {
			switch op.kind {
			case ' ':
				out.WriteString("  " + op.text + "\n")
			case '-':
				out.WriteString("- " + op.text + "\n")
			case '+':
				out.WriteString("+ " + op.text + "\n")
			}
		}
	}

	added, removed := 0, 0
	for _, op := range ops {
		if op.kind == '+' {
			added++
		} else if op.kind == '-' {
			removed++
		}
	}
	out.WriteString(fmt.Sprintf("\n--- %d lines removed, %d lines added ---", removed, added))
	return out.String()
}

type diffOp struct {
	kind    byte
	text    string
	oldLine int
	newLine int
}

type diffHunk struct {
	oldStart, oldEnd int
	newStart, newEnd int
	ops              []diffOp
}

func splitLinesForDiff(content string) []string {
	if content == "" {
		return []string{""}
	}
	lines := strings.Split(content, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return []string{""}
	}
	return lines
}

func computeDiffOps(oldLines, newLines []string) []diffOp {
	m, n := len(oldLines), len(newLines)
	lcs := make([][]int, m+1)
	for i := range lcs {
		lcs[i] = make([]int, n+1)
	}

	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if oldLines[i-1] == newLines[j-1] {
				lcs[i][j] = lcs[i-1][j-1] + 1
			} else if lcs[i-1][j] >= lcs[i][j-1] {
				lcs[i][j] = lcs[i-1][j]
			} else {
				lcs[i][j] = lcs[i][j-1]
			}
		}
	}

	var ops []diffOp
	i, j := m, n
	for i > 0 || j > 0 {
		if i > 0 && j > 0 && oldLines[i-1] == newLines[j-1] {
			ops = append(ops, diffOp{kind: ' ', text: oldLines[i-1], oldLine: i - 1, newLine: j - 1})
			i--
			j--
		} else if j > 0 && (i == 0 || lcs[i][j-1] >= lcs[i-1][j]) {
			ops = append(ops, diffOp{kind: '+', text: newLines[j-1], oldLine: i, newLine: j - 1})
			j--
		} else if i > 0 {
			ops = append(ops, diffOp{kind: '-', text: oldLines[i-1], oldLine: i - 1, newLine: j})
			i--
		}
	}

	for l, r := 0, len(ops)-1; l < r; l, r = l+1, r-1 {
		ops[l], ops[r] = ops[r], ops[l]
	}
	return ops
}

func groupDiffHunks(ops []diffOp, oldLen, newLen, context int) []diffHunk {
	if len(ops) == 0 {
		return nil
	}

	changed := make([]bool, len(ops))
	for i, op := range ops {
		changed[i] = op.kind != ' '
	}

	var hunks []diffHunk
	start := 0
	for start < len(ops) {
		firstChange := -1
		for i := start; i < len(ops); i++ {
			if changed[i] {
				firstChange = i
				break
			}
		}
		if firstChange < 0 {
			break
		}

		hunkStart := firstChange - context
		if hunkStart < start {
			hunkStart = start
		}

		hunkEnd := firstChange + 1
		for hunkEnd < len(ops) && changed[hunkEnd] {
			hunkEnd++
		}
		hunkEnd += context
		if hunkEnd > len(ops) {
			hunkEnd = len(ops)
		}

		if hunkEnd < len(ops) {
			next := hunkEnd
			for next < len(ops) && !changed[next] {
				next++
			}
			if next-hunkEnd < context*2 {
				hunkEnd = next + context
				if hunkEnd > len(ops) {
					hunkEnd = len(ops)
				}
			}
		}

		hunkOps := ops[hunkStart:hunkEnd]
		hunks = append(hunks, diffHunk{
			oldStart: hunkOps[0].oldLine,
			oldEnd:   hunkOps[len(hunkOps)-1].oldLine + 1,
			newStart: hunkOps[0].newLine,
			newEnd:   hunkOps[len(hunkOps)-1].newLine + 1,
			ops:      hunkOps,
		})

		start = hunkEnd
	}

	return hunks
}
