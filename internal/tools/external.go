package tools

import "sync"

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
	// Describe returns a human label: the server and the tool's own name.
	Describe(name string) (server, tool string)
}

var (
	externalMu sync.RWMutex
	external   ExternalTools
)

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

// DescribeExternal returns the server and tool names for display.
func DescribeExternal(name string) (server, tool string) {
	if e := externalTools(); e != nil {
		return e.Describe(name)
	}
	return "", name
}
