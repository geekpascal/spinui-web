package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

// editArgsFromJSON extracts path and old_str from an edit_file argument blob.
// It returns empty strings when the blob is not valid JSON or omits fields.
func editArgsFromJSON(args string) (path, oldStr string) {
	var v struct {
		Path   string `json:"path"`
		OldStr string `json:"old_str"`
	}
	if json.Unmarshal([]byte(args), &v) == nil {
		return strings.TrimSpace(v.Path), v.OldStr
	}
	return "", ""
}

// editAnchorRadius is how many lines above/below the best match are included.
const editAnchorRadius = 12

// editAnchorMaxLen bounds the total size of the suggested snippet so a huge
// file never bloats the conversation context.
const editAnchorMaxLen = 1600

// suggestEditAnchor returns a bounded, line-numbered snippet of content centred
// on the line most similar to the first non-empty line of oldStr. It is used
// after an edit_file miss to hand the model the exact text (and indentation) it
// needs to construct a correct old_str — without dumping the whole file.
func suggestEditAnchor(path, content, oldStr string) string {
	anchor := firstNonEmptyLine(oldStr)
	lines := strings.Split(content, "\n")

	best := -1
	bestScore := 0
	for i, line := range lines {
		if s := lineSimilarity(line, anchor); s > bestScore {
			bestScore = s
			best = i
		}
	}
	if best < 0 {
		best = 0
	}

	start := best - editAnchorRadius
	if start < 0 {
		start = 0
	}
	end := best + editAnchorRadius + 1
	if end > len(lines) {
		end = len(lines)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Suggested anchor in %q (nearest match to old_str):\n", path)
	total := 0
	for i := start; i < end; i++ {
		line := fmt.Sprintf("%5d | %s\n", i+1, lines[i])
		if total+len(line) > editAnchorMaxLen && i > start {
			b.WriteString("   ... (snippet truncated)\n")
			break
		}
		b.WriteString(line)
		total += len(line)
	}
	return b.String()
}

// firstNonEmptyLine returns the first line of s whose trimmed form is non-empty.
func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(line); t != "" {
			return t
		}
	}
	return ""
}

// lineSimilarity scores how well a candidate file line matches an anchor line.
// Exact matches win, then containment, then longest common prefix.
func lineSimilarity(line, anchor string) int {
	a := strings.ToLower(strings.TrimSpace(anchor))
	l := strings.ToLower(strings.TrimSpace(line))
	if a == "" || l == "" {
		return 0
	}
	if l == a {
		return 10000
	}
	if strings.Contains(l, a) {
		return 5000 + len(a)
	}
	if strings.Contains(a, l) {
		return 4000 + len(l)
	}
	return sharedPrefixLen(l, a)
}

func sharedPrefixLen(a, b string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	i := 0
	for i < n && a[i] == b[i] {
		i++
	}
	return i
}
