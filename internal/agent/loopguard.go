package agent

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"spinui/internal/tools"
)

// loopGuard detects when the agent repeats the same failing tool call and
// nudges it (with escalating force) to change approach instead of burning
// through the step budget on a command that will never succeed. This is the
// main defense against the "flailing with dir/cd/for/whoami" failure mode.
type loopGuard struct {
	// signature of the last failing call -> how many times in a row it failed
	lastSig   string
	repeats   int
	totalFail int

	// editFailsByPath counts consecutive edit_file failures on the same file
	// even when the (failing) old_str differs each time. Repeatedly guessing a
	// snippet that does not match means the model needs to read the file first.
	editFailsByPath map[string]int
}

// maxEditFailuresPerFile is how many edit_file failures on one path are tolerated
// before we tell the model to read the file and copy the exact text.
const maxEditFailuresPerFile = 2

// maxIdenticalFailures is how many times the exact same failing call is
// tolerated before we stop executing it entirely.
const maxIdenticalFailures = 3

func callSignature(toolName, args string) string {
	sum := sha1.Sum([]byte(toolName + "\x00" + strings.TrimSpace(args)))
	return toolName + ":" + hex.EncodeToString(sum[:8])
}

// observe records the outcome of a tool call. It returns:
//   - block: true if this exact failing call has repeated too often and should
//     NOT be executed again (the caller should feed back a corrective message).
//   - note:  an optional corrective message to append to the tool result that
//     the model will see, steering it to a different approach.
func (g *loopGuard) observe(toolName, args string, res tools.Result) (block bool, note string) {
	failed := res.Error != ""
	sig := callSignature(toolName, args)

	if !failed {
		// Success resets the streak.
		g.lastSig = ""
		g.repeats = 0
		if toolName == "edit_file" {
			if path := editPathFromArgs(args); path != "" && g.editFailsByPath != nil {
				delete(g.editFailsByPath, path)
			}
		}
		return false, ""
	}

	g.totalFail++
	if sig == g.lastSig {
		g.repeats++
	} else {
		g.lastSig = sig
		g.repeats = 1
	}

	// Per-file edit_file failure tracking: catches the "keep guessing a wrong
	// old_str" pattern that the identical-signature guard misses.
	if toolName == "edit_file" {
		if path := editPathFromArgs(args); path != "" {
			if g.editFailsByPath == nil {
				g.editFailsByPath = make(map[string]int)
			}
			g.editFailsByPath[path]++
			if g.editFailsByPath[path] >= maxEditFailuresPerFile {
				return true, fmt.Sprintf(
					"\n\n[Edit guard: edit_file has failed %d times on %q. BLOCKED. Call read_file on %q, copy the exact content (including indentation), then retry edit_file with that EXACT old_str.]",
					g.editFailsByPath[path], path, path,
				)
			}
		}
	}

	switch {
	case g.repeats >= maxIdenticalFailures:
		return true, repeatedFailureGuidance(toolName)
	case g.repeats == 2:
		return false, "\n\n[Loop warning: this call has now failed twice with the same arguments. Do NOT repeat it. " + alternativeFor(toolName) + "]"
	default:
		return false, ""
	}
}

// editPathFromArgs pulls the "path" field from an edit_file argument blob.
func editPathFromArgs(args string) string {
	var v struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(args), &v) == nil {
		return strings.TrimSpace(v.Path)
	}
	return ""
}

// shouldBlockBeforeRun reports whether the next call is an exact repeat of an
// already-blocked failing call, so the loop can skip executing it.
func (g *loopGuard) shouldBlockBeforeRun(toolName, args string) bool {
	if g.repeats >= maxIdenticalFailures && callSignature(toolName, args) == g.lastSig {
		return true
	}
	// Also block edit_file if we already exceeded per-file limit
	if toolName == "edit_file" {
		if path := editPathFromArgs(args); path != "" && g.editFailsByPath != nil {
			if g.editFailsByPath[path] >= maxEditFailuresPerFile {
				return true
			}
		}
	}
	return false
}

func repeatedFailureGuidance(toolName string) string {
	return fmt.Sprintf(
		"\n\n[Loop guard: \"%s\" has failed %d times with identical arguments and was NOT executed again. "+
			"Stop repeating it. %s If you cannot make progress, summarize what you found and ask the user for clarification.]",
		toolName, maxIdenticalFailures, alternativeFor(toolName),
	)
}

func alternativeFor(toolName string) string {
	switch toolName {
	case "run_command":
		return "To inspect files use list_dir and read_file with project-relative paths (e.g. \"<project>/file\") — never shell commands like dir/ls/cd/for/whoami. run_command is only for builds, tests and installs."
	case "read_file":
		return "Use list_dir first to confirm the exact path; the path must be project-relative (e.g. \"<project>/dir/file\"), not absolute."
	case "list_dir":
		return "Use the open project's name as the path (e.g. \"<project>\"); do not use absolute paths or the workspace root."
	case "edit_file":
		return "Read the file first and copy the exact old_str (including whitespace). If the match is ambiguous, add more surrounding lines to make it unique — do not retry the same arguments or fall back to rewriting the whole file."
	case "write_file", "append_file":
		return "For changes to an existing file, use edit_file (surgical find-and-replace) instead of rewriting. Write smaller content per call; if a call was truncated, split it into multiple append_file calls. Do not create throwaway Python/shell scripts — use read_file, edit_file, grep_files, and append_file directly."
	default:
		return "Try a different tool or a corrected argument."
	}
}
