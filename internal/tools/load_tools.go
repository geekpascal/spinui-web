package tools

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// loadToolsName is the tool that brings in a waiting MCP server's tools.
const loadToolsName = "load_tools"

// maxReadyToolChars is how much of the users' MCP tool definitions every
// request carries. Servers beyond it, the largest first, wait until they are
// needed: one with a few dozen tools can outweigh all of SpinUI's own, and
// its definitions are paid for on every step of every task.
const maxReadyToolChars = 10_000

// maxListedTools is how many of a waiting server's tools are named.
const maxListedTools = 60

// loadedServers remembers which MCP servers each agent tab has loaded. The
// registries of one session share it, so a server stays loaded from one turn
// to the next.
type loadedServers struct {
	mu      sync.Mutex
	byAgent map[string]map[string]bool
}

func (l *loadedServers) add(agent, server string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byAgent == nil {
		l.byAgent = map[string]map[string]bool{}
	}
	if l.byAgent[agent] == nil {
		l.byAgent[agent] = map[string]bool{}
	}
	l.byAgent[agent][server] = true
}

func (l *loadedServers) has(agent, server string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.byAgent[agent][server]
}

// externalServer is one MCP server's tools.
type externalServer struct {
	name  string
	defs  []map[string]any
	tools []string // full names, as the model calls them
	chars int
}

// externalServers groups the external tools by server, by name.
func externalServers() []externalServer {
	e := externalTools()
	if e == nil {
		return nil
	}
	byName := map[string]*externalServer{}
	for _, def := range e.Definitions() {
		fn, _ := def["function"].(map[string]any)
		tool, _ := fn["name"].(string)
		name, _ := e.Describe(tool)
		s := byName[name]
		if s == nil {
			s = &externalServer{name: name}
			byName[name] = s
		}
		raw, _ := json.Marshal(def)
		s.defs = append(s.defs, def)
		s.tools = append(s.tools, tool)
		s.chars += len(raw)
	}
	out := make([]externalServer, 0, len(byName))
	for _, s := range byName {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// splitExternal returns the MCP servers whose tools go with every request,
// and the ones that wait for load_tools.
func (r *Registry) splitExternal() (ready, waiting []externalServer) {
	all := externalServers()
	agent := r.ActiveAgent()
	bySize := append([]externalServer(nil), all...)
	sort.SliceStable(bySize, func(i, j int) bool { return bySize[i].chars < bySize[j].chars })
	room := maxReadyToolChars
	fits := map[string]bool{}
	for _, s := range bySize {
		if r.loaded.has(agent, s.name) {
			fits[s.name] = true
		} else if s.chars <= room {
			room -= s.chars
			fits[s.name] = true
		}
	}
	for _, s := range all {
		if fits[s.name] {
			ready = append(ready, s)
		} else {
			waiting = append(waiting, s)
		}
	}
	return ready, waiting
}

// LoadToolsNamedIn loads the MCP servers the user's messages name, so a
// request such as "update my cv with the mycv tools" starts with them.
func (r *Registry) LoadToolsNamedIn(messages ...string) {
	_, waiting := r.splitExternal()
	for _, s := range waiting {
		for _, m := range messages {
			if namesServer(m, s.name) {
				r.loaded.add(r.ActiveAgent(), s.name)
				break
			}
		}
	}
}

// namesServer reports whether text names a server, however it is spaced:
// "my cv" and "My-CV" both name mycv.
func namesServer(text, server string) bool {
	plain := func(c rune) bool { return (c < 'a' || c > 'z') && (c < '0' || c > '9') }
	want := strings.Join(strings.FieldsFunc(strings.ToLower(server), plain), "")
	if want == "" {
		return false
	}
	words := strings.FieldsFunc(strings.ToLower(text), plain)
	for i := range words {
		joined := ""
		for _, w := range words[i:] {
			joined += w
			if joined == want {
				return true
			}
			if len(joined) >= len(want) {
				break
			}
		}
	}
	return false
}

func (r *Registry) loadToolsTool() Tool {
	return Tool{
		Name:        loadToolsName,
		Description: "Load the tools of an MCP server the user connected.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"server": map[string]any{"type": "string", "description": "The server's name, as listed above"},
			},
			"required": []string{"server"},
		},
		Execute: func(args map[string]any) Result {
			name := strings.TrimSpace(argString(args, "server"))
			var names []string
			for _, s := range externalServers() {
				if strings.EqualFold(s.name, name) {
					r.loaded.add(r.ActiveAgent(), s.name)
					return Result{Output: fmt.Sprintf("Loaded %d tools from %s. Call them by name from now on:\n- %s", len(s.tools), s.name, strings.Join(s.tools, "\n- "))}
				}
				names = append(names, s.name)
			}
			if len(names) == 0 {
				return Result{Error: "no MCP server is connected"}
			}
			return Result{Error: fmt.Sprintf("no connected MCP server named %q (connected: %s)", name, strings.Join(names, ", "))}
		},
	}
}

// waitingDescription is load_tools' description: what waits to be loaded.
func waitingDescription(waiting []externalServer) string {
	var b strings.Builder
	b.WriteString("Load the tools of an MCP server the user connected. These servers have too many tools to list in full, so theirs aren't in your tools yet. " +
		"When a task needs one, load it first; its tools then appear in your tools and stay for the rest of the chat. Don't load one the task doesn't need.")
	for _, s := range waiting {
		short := make([]string, 0, len(s.tools))
		for _, t := range s.tools {
			_, own := DescribeExternal(t)
			short = append(short, own)
		}
		more := ""
		if n := len(short) - maxListedTools; n > 0 {
			short, more = short[:maxListedTools], fmt.Sprintf(" and %d more", n)
		}
		fmt.Fprintf(&b, "\n- %s: %s%s", s.name, strings.Join(short, ", "), more)
	}
	return b.String()
}
