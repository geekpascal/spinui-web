package tools

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// fakeServers are MCP servers with a number of tools each, every one with a
// definition of about 1,500 characters.
type fakeServers map[string]int

func (f fakeServers) Definitions() []map[string]any {
	var defs []map[string]any
	for server, n := range f {
		for i := range n {
			defs = append(defs, map[string]any{"type": "function", "function": map[string]any{
				"name": fmt.Sprintf("mcp__%s__tool_%d", server, i), "description": strings.Repeat("d", 1400),
				"parameters": map[string]any{"type": "object"},
			}})
		}
	}
	return defs
}

func (f fakeServers) Handles(name string) bool {
	return strings.HasPrefix(name, "mcp__")
}
func (fakeServers) Call(name, _ string) Result { return Result{Output: "called " + name} }
func (fakeServers) NeedsApproval(string) bool  { return false }
func (fakeServers) ReadOnly(string) bool       { return false }
func (fakeServers) Describe(name string) (string, string) {
	parts := strings.SplitN(name, "__", 3)
	return parts[1], parts[2]
}

func withServers(t *testing.T, f fakeServers) *Registry {
	t.Helper()
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	SetExternalTools(f)
	t.Cleanup(func() { SetExternalTools(nil) })
	reg, err := NewRegistry("load-tools-test")
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

// offered counts each server's tools in the registry's list, and returns
// load_tools' description ("" when it isn't offered).
func offered(reg *Registry) (perServer map[string]int, loader string) {
	perServer = map[string]int{}
	for _, d := range reg.Definitions() {
		fn := d["function"].(map[string]any)
		name := fn["name"].(string)
		if parts := strings.SplitN(name, "__", 3); len(parts) == 3 {
			perServer[parts[1]]++
		}
		if name == loadToolsName {
			loader = fn["description"].(string)
		}
	}
	return perServer, loader
}

func TestSmallMCPServersAreAlwaysOffered(t *testing.T) {
	reg := withServers(t, fakeServers{"notes": 2, "time": 1})
	got, loader := offered(reg)
	if got["notes"] != 2 || got["time"] != 1 || loader != "" {
		t.Fatalf("offered %v, load_tools %q, want every tool and nothing to load", got, loader)
	}
}

func TestLargeMCPServersWaitToBeLoaded(t *testing.T) {
	reg := withServers(t, fakeServers{"bigcrm": 30, "notes": 2})
	got, loader := offered(reg)
	if got["bigcrm"] != 0 || got["notes"] != 2 {
		t.Fatalf("offered %v, want only the small server's tools", got)
	}
	if !strings.Contains(loader, "- bigcrm: tool_0") || !strings.Contains(loader, "tool_29") || strings.Contains(loader, "notes") {
		t.Fatalf("load_tools doesn't say what waits:\n%s", loader)
	}

	if res := reg.Run(loadToolsName, `{"server":"nope"}`); !strings.Contains(res.Error, "bigcrm, notes") {
		t.Errorf("wrong name: %+v", res)
	}
	// The model may already know a tool's name, from earlier in the chat.
	if res := reg.Run("mcp__bigcrm__tool_3", `{}`); res.Output != "called mcp__bigcrm__tool_3" {
		t.Errorf("a waiting tool can't be called: %+v", res)
	}

	if res := reg.Run(loadToolsName, `{"server":"BigCRM"}`); res.Error != "" || !strings.Contains(res.Output, "mcp__bigcrm__tool_7") {
		t.Fatalf("load: %+v", res)
	}
	if got, loader = offered(reg); got["bigcrm"] != 30 || got["notes"] != 2 || loader != "" {
		t.Fatalf("after loading: %v, load_tools %q", got, loader)
	}
}

// A server stays loaded for the rest of the chat, in that agent tab only.
func TestLoadedServersLastForTheChat(t *testing.T) {
	base := withServers(t, fakeServers{"bigcrm": 30})
	turn := func(agent string) *Registry {
		run := base.ForRun(nil)
		run.SetActiveAgent(agent)
		return run
	}
	if res := turn("tab-1").Run(loadToolsName, `{"server":"bigcrm"}`); res.Error != "" {
		t.Fatal(res.Error)
	}
	if got, _ := offered(turn("tab-1")); got["bigcrm"] != 30 {
		t.Error("the next turn lost the loaded server")
	}
	if got, _ := offered(turn("tab-2")); got["bigcrm"] != 0 {
		t.Error("another tab got the server too")
	}
}

func TestNamingAServerLoadsIt(t *testing.T) {
	reg := withServers(t, fakeServers{"mycv": 30, "big-crm": 30, "tavily": 30})
	reg.LoadToolsNamedIn("update my CV with the new job", "thanks")
	got, loader := offered(reg)
	if got["mycv"] != 30 || got["big-crm"] != 0 || got["tavily"] != 0 || !strings.Contains(loader, "tavily") {
		t.Fatalf("offered %v after naming mycv", got)
	}
	for text, want := range map[string]bool{
		"use the mycv mcp":           true,
		"my cv":                      true,
		"My-CV please":               true,
		"update my account":          false,
		"mycvs":                      false,
		"the cv is mine":             false,
		"":                           false,
		"put it on my cv, then stop": true,
	} {
		if got := namesServer(text, "mycv"); got != want {
			t.Errorf("namesServer(%q, mycv) = %v, want %v", text, got, want)
		}
	}
	if !namesServer("add it to bigcrm", "big-crm") || namesServer("anything", "--") {
		t.Error("punctuation in a server's name isn't ignored")
	}
}

// The order can't change from one request to the next, or every message
// misses the provider's prompt cache.
func TestMCPToolsKeepTheirOrder(t *testing.T) {
	reg := withServers(t, fakeServers{"a": 2, "b": 2, "c": 2, "large": 40, "larger": 50})
	first, _ := json.Marshal(reg.Definitions())
	for range 10 {
		if next, _ := json.Marshal(reg.Definitions()); !slices.Equal(first, next) {
			t.Fatal("the tool list changed between two requests")
		}
	}
}
