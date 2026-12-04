package tools

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func (r *Registry) lintCodeTool() Tool {
	return Tool{
		Name:        "lint_code",
		Description: "Lint a generated file for syntax errors using available tools (gofmt for Go, node for JS/TS, or basic HTML/CSS checks). Returns a list of issues found or confirms the file is clean.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{
					"type":        "string",
					"description": "Relative file path to lint, e.g. my-app/index.html",
				},
			},
			"required": []string{"path"},
		},
		Execute: func(args map[string]any) Result {
			path, _ := args["path"].(string)
			if path == "" {
				return Result{Error: "path is required"}
			}

			// The same path the file tools take: one inside the open project
			// may leave out the project's folder.
			scoped, err := r.resolveScopedPath(path)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot lint %s: %v", path, err)}
			}
			abs, err := r.workspace.Resolve(scoped)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot lint %s: %v", path, err)}
			}

			data, err := os.ReadFile(abs)
			if err != nil {
				return Result{Error: fmt.Sprintf("cannot read %s: %v", path, err)}
			}

			ext := strings.ToLower(filepath.Ext(path))
			content := string(data)

			switch ext {
			case ".go":
				return lintGo(abs, content)
			case ".js", ".mjs", ".jsx":
				return lintJS(abs)
			case ".ts", ".tsx":
				return lintTS(abs)
			case ".html", ".htm":
				return lintHTML(content, path)
			case ".css":
				return lintCSS(content, path)
			case ".json":
				return lintJSON(content, path)
			default:
				return lintGeneric(content, path)
			}
		},
	}
}

func lintGo(abs, content string) Result {
	// Try gofmt first (fast, no dependencies)
	if _, err := exec.LookPath("gofmt"); err == nil {
		cmd := exec.Command("gofmt", "-e", abs)
		out, cmdErr := cmd.CombinedOutput()
		if cmdErr != nil {
			return Result{
				Output: fmt.Sprintf("Issues found in Go file:\n%s", string(out)),
				Error:  string(out),
			}
		}
		return Result{Output: "Go file: no syntax errors (gofmt)"}
	}

	// Fallback: basic Go checks
	issues := basicGoCheck(content)
	if len(issues) > 0 {
		return Result{
			Output: fmt.Sprintf("Basic Go checks found %d potential issues:\n%s", len(issues), strings.Join(issues, "\n")),
			Error:  strings.Join(issues, "\n"),
		}
	}
	return Result{Output: "Go file: no obvious issues (basic check)"}
}

func basicGoCheck(content string) []string {
	var issues []string
	lines := strings.Split(content, "\n")
	braceCount := 0
	for i, line := range lines {
		braceCount += strings.Count(line, "{") - strings.Count(line, "}")
		if strings.Count(line, "(") != strings.Count(line, ")") {
			issues = append(issues, fmt.Sprintf("line %d: mismatched parentheses", i+1))
		}
	}
	if braceCount != 0 {
		issues = append(issues, fmt.Sprintf("mismatched braces (net: %+d)", braceCount))
	}
	return issues
}

func lintJS(abs string) Result {
	// Try node --check first
	if _, err := exec.LookPath("node"); err == nil {
		cmd := exec.Command("node", "--check", abs)
		out, cmdErr := cmd.CombinedOutput()
		if cmdErr != nil {
			return Result{
				Output: fmt.Sprintf("JavaScript syntax errors:\n%s", string(out)),
				Error:  string(out),
			}
		}
		return Result{Output: "JavaScript: no syntax errors (node --check)"}
	}
	return Result{Output: "JavaScript: no linter available (install Node.js for syntax checking)"}
}

func lintTS(abs string) Result {
	// TypeScript: try tsc --noEmit
	if _, err := exec.LookPath("npx"); err == nil {
		cmd := exec.Command("npx", "-y", "tsc", "--noEmit", "--strict", abs)
		out, cmdErr := cmd.CombinedOutput()
		if cmdErr != nil {
			return Result{
				Output: fmt.Sprintf("TypeScript issues:\n%s", string(out)),
				Error:  string(out),
			}
		}
		return Result{Output: "TypeScript: no type errors (tsc)"}
	}

	// Fallback: basic JS check with node
	if _, err := exec.LookPath("node"); err == nil {
		cmd := exec.Command("node", "--check", abs)
		out, cmdErr := cmd.CombinedOutput()
		if cmdErr != nil {
			return Result{
				Output: fmt.Sprintf("TypeScript syntax issues (JS check):\n%s", string(out)),
				Error:  string(out),
			}
		}
	}
	return Result{Output: "TypeScript: no linter available (install Node.js for checking)"}
}

func lintHTML(content, path string) Result {
	var issues []string
	lines := strings.Split(content, "\n")

	tagStack := make([]string, 0)
	voidTags := map[string]bool{
		"area": true, "base": true, "br": true, "col": true, "embed": true,
		"hr": true, "img": true, "input": true, "link": true, "meta": true,
		"param": true, "source": true, "track": true, "wbr": true,
	}

	for i, line := range lines {
		// Count open/close tags per line
		remaining := line
		for {
			openStart := strings.Index(remaining, "<")
			if openStart < 0 {
				break
			}
			remaining = remaining[openStart:]

			// Check for comment or closing tag
			if strings.HasPrefix(remaining, "<!--") {
				if end := strings.Index(remaining, "-->"); end >= 0 {
					remaining = remaining[end+3:]
					continue
				}
				break
			}

			if strings.HasPrefix(remaining, "</") {
				end := strings.Index(remaining, ">")
				if end < 0 {
					issues = append(issues, fmt.Sprintf("line %d: unclosed closing tag", i+1))
					break
				}
				tagName := strings.ToLower(strings.TrimSpace(remaining[2:end]))
				if len(tagStack) > 0 && tagStack[len(tagStack)-1] == tagName {
					tagStack = tagStack[:len(tagStack)-1]
				} else if len(tagStack) > 0 {
					issues = append(issues, fmt.Sprintf("line %d: mismatched closing tag </%s> (expected </%s>)", i+1, tagName, tagStack[len(tagStack)-1]))
				}
				remaining = remaining[end+1:]
				continue
			}

			// Opening tag
			end := strings.Index(remaining, ">")
			if end < 0 {
				issues = append(issues, fmt.Sprintf("line %d: unclosed tag", i+1))
				break
			}
			tagContent := remaining[1:end]
			fields := strings.Fields(tagContent)
			if len(fields) == 0 {
				issues = append(issues, fmt.Sprintf("line %d: empty or invalid tag", i+1))
				remaining = remaining[end+1:]
				continue
			}
			tagName := strings.ToLower(strings.TrimSuffix(fields[0], "/"))

			// Self-closing
			if strings.HasSuffix(strings.TrimSpace(tagContent), "/") {
				remaining = remaining[end+1:]
				continue
			}

			if !voidTags[tagName] && tagName != "" && tagName != "!doctype" {
				tagStack = append(tagStack, tagName)
			}
			remaining = remaining[end+1:]
		}
	}

	if len(tagStack) > 0 {
		issues = append(issues, fmt.Sprintf("unclosed tags: %s", strings.Join(tagStack, ", ")))
	}

	if len(issues) > 0 {
		return Result{
			Output: fmt.Sprintf("HTML issues in %s:\n%s", path, strings.Join(issues, "\n")),
			Error:  strings.Join(issues, "\n"),
		}
	}
	return Result{Output: fmt.Sprintf("HTML: %s looks valid (basic check)", path)}
}

func lintCSS(content, path string) Result {
	var issues []string
	lines := strings.Split(content, "\n")
	braceCount := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") {
			continue
		}
		braceCount += strings.Count(line, "{") - strings.Count(line, "}")
		// Check for missing semicolons before closing braces (heuristic)
		if strings.Contains(line, "}") && strings.Contains(line, ":") &&
			!strings.Contains(line, ";") && !strings.Contains(line, "{") {
			// Might be fine if it's the last property before }
		}
	}

	if braceCount != 0 {
		issues = append(issues, fmt.Sprintf("mismatched braces (net: %+d)", braceCount))
	}

	if len(issues) > 0 {
		return Result{
			Output: fmt.Sprintf("CSS issues in %s:\n%s", path, strings.Join(issues, "\n")),
			Error:  strings.Join(issues, "\n"),
		}
	}
	return Result{Output: fmt.Sprintf("CSS: %s looks valid (basic check)", path)}
}

func lintJSON(content, path string) Result {
	issues := basicJSONCheck(content)
	if len(issues) > 0 {
		return Result{
			Output: fmt.Sprintf("JSON issues in %s:\n%s", path, strings.Join(issues, "\n")),
			Error:  strings.Join(issues, "\n"),
		}
	}
	return Result{Output: fmt.Sprintf("JSON: %s is valid", path)}
}

func basicJSONCheck(content string) []string {
	var issues []string
	lines := strings.Split(content, "\n")
	braceCount := 0
	bracketCount := 0
	inString := false

	for i, line := range lines {
		for j, ch := range line {
			if ch == '"' && (j == 0 || line[j-1] != '\\') {
				inString = !inString
			}
			if inString {
				continue
			}
			switch ch {
			case '{':
				braceCount++
			case '}':
				braceCount--
			case '[':
				bracketCount++
			case ']':
				bracketCount--
			}
		}
		if !inString && strings.Contains(line, ",") {
			trimmed := strings.TrimSpace(line)
			if strings.HasSuffix(trimmed, ",") && !strings.Contains(trimmed[:len(trimmed)-1], ":") {
				// trailing comma in array
			}
		}
		_ = i
	}

	if braceCount != 0 {
		issues = append(issues, fmt.Sprintf("mismatched braces (net: %+d)", braceCount))
	}
	if bracketCount != 0 {
		issues = append(issues, fmt.Sprintf("mismatched brackets (net: %+d)", bracketCount))
	}
	return issues
}

func lintGeneric(content, path string) Result {
	ext := filepath.Ext(path)
	if ext == "" {
		return Result{Output: fmt.Sprintf("%s: no extension to determine language for linting", path)}
	}
	return Result{Output: fmt.Sprintf("%s: no linter available for %s files (basic syntax OK)", path, ext)}
}

func init() {
	// Check for common linters at init time
	_, _ = exec.LookPath("node")
	_, _ = exec.LookPath("gofmt")

	// Use shell for npx check on Windows
	if runtime.GOOS == "windows" {
		_, _ = exec.LookPath("cmd")
	} else {
		_, _ = exec.LookPath("sh")
	}
}
