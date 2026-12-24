package tools

import (
	"context"
	"regexp"
	"strings"
	"sync"
)

// ExternalTools are tools that live outside SpinUI — today, the tools of the
// user's MCP servers. The registry offers their definitions alongside its own
// and routes calls to them; the provider decides which need approval.
type ExternalTools interface {
	// Definitions returns tool schemas in the same shape as Registry's.
	Definitions() []map[string]any
	// Handles reports whether name is one of these tools.
	Handles(name string) bool
	// Call runs the tool with JSON arguments.
	Call(name, argsJSON string) Result
	// NeedsApproval reports whether the user must confirm a call first.
	NeedsApproval(name string) bool
	// ReadOnly reports whether the tool says it changes nothing.
	ReadOnly(name string) bool
	// Describe returns a human label: the server and the tool's own name.
	Describe(name string) (server, tool string)
}

var (
	externalMu sync.RWMutex
	external   ExternalTools
)

// ContextCaller is an ExternalTools whose calls take the run's context, to
// stop with it and to report their steps (package steps).
type ContextCaller interface {
	CallContext(ctx context.Context, name, argsJSON string) Result
}

// SetExternalTools installs the provider every registry consults.
func SetExternalTools(e ExternalTools) {
	externalMu.Lock()
	external = e
	externalMu.Unlock()
}

func externalTools() ExternalTools {
	externalMu.RLock()
	defer externalMu.RUnlock()
	return external
}

// IsExternalTool reports whether name belongs to an external provider.
func IsExternalTool(name string) bool {
	e := externalTools()
	return e != nil && e.Handles(name)
}

// ExternalNeedsApproval reports whether an external tool call must be
// confirmed by the user before it runs.
func ExternalNeedsApproval(name string) bool {
	e := externalTools()
	return e != nil && e.Handles(name) && e.NeedsApproval(name)
}

// ExternalReadOnly reports whether an external tool says it changes nothing,
// so it can run at the same time as other reads.
func ExternalReadOnly(name string) bool {
	e := externalTools()
	return e != nil && e.Handles(name) && e.ReadOnly(name)
}

// DescribeExternal returns the server and tool names for display.
func DescribeExternal(name string) (server, tool string) {
	if e := externalTools(); e != nil {
		return e.Describe(name)
	}
	return "", name
}

// ExternalSummary returns the first sentence of an external tool's own
// description, for approval prompts ("Search the web for real-time
// information."), or "" when it has none.
func ExternalSummary(name string) string {
	e := externalTools()
	if e == nil || !e.Handles(name) {
		return ""
	}
	for _, def := range e.Definitions() {
		fn, _ := def["function"].(map[string]any)
		if fn == nil || fn["name"] != name {
			continue
		}
		desc, _ := fn["description"].(string)
		return firstSentence(serverTagRe.ReplaceAllString(desc, ""), 140)
	}
	return ""
}

// serverTagRe matches the "[name MCP server] " Definitions puts in front.
var serverTagRe = regexp.MustCompile(`^\s*\[[^\]]*\]\s*`)

// firstSentence is s up to its first sentence end or line break, at most max
// characters.
func firstSentence(s string, max int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	for i := 0; i+1 < len(s); i++ {
		if (s[i] == '.' || s[i] == '!' || s[i] == '?') && s[i+1] == ' ' {
			s = s[:i+1]
			break
		}
	}
	if r := []rune(s); len(r) > max {
		s = strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}
