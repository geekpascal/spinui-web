package mcp

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"spinui/internal/tools"
)

type echoIn struct {
	Text string `json:"text" jsonschema:"what to echo back"`
}

// fakeConnect serves a tiny MCP server in-process for any config whose
// command is "fake"; anything else fails to start.
func fakeConnect(ctx context.Context, name string, cfg ServerConfig, _ io.Writer) (*sdk.ClientSession, error) {
	if cfg.Command != "fake" {
		return nil, errors.New("exec: \"" + cfg.Command + "\": executable file not found in $PATH")
	}
	server := sdk.NewServer(&sdk.Implementation{Name: name, Version: "test"}, nil)
	sdk.AddTool(server, &sdk.Tool{Name: "echo", Description: "Echo text back."}, func(ctx context.Context, req *sdk.CallToolRequest, in echoIn) (*sdk.CallToolResult, any, error) {
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "echo: " + in.Text}}}, nil, nil
	})
	sdk.AddTool(server, &sdk.Tool{Name: "fail", Description: "Always fails."}, func(ctx context.Context, req *sdk.CallToolRequest, _ struct{}) (*sdk.CallToolResult, any, error) {
		return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: "boom"}}}, nil, nil
	})
	st, ct := sdk.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		return nil, err
	}
	client := sdk.NewClient(&sdk.Implementation{Name: "spinui-test", Version: "test"}, nil)
	return client.Connect(ctx, ct, nil)
}

func testManager(t *testing.T) *Manager {
	t.Helper()
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	m := NewManager()
	m.connect = fakeConnect
	t.Cleanup(m.Close)
	return m
}

func TestManagerLifecycle(t *testing.T) {
	m := testManager(t)
	if err := m.Upsert(map[string]ServerConfig{"demo": {Command: "fake"}}); err != nil {
		t.Fatal(err)
	}
	m.WaitIdle(5 * time.Second)

	st := m.Status()
	if len(st) != 1 || st[0].State != StateReady || len(st[0].Tools) != 2 {
		t.Fatalf("status = %+v", st)
	}
	if !m.Handles("mcp__demo__echo") || m.Handles("mcp__demo__nope") || m.Handles("read_file") {
		t.Fatal("Handles is wrong")
	}
	defs := m.Definitions()
	if len(defs) != 2 {
		t.Fatalf("definitions = %d, want 2", len(defs))
	}
	fn := defs[0]["function"].(map[string]any)
	params := fn["parameters"].(map[string]any)
	if params["type"] != "object" {
		t.Fatalf("schema not an object: %v", params)
	}
	if !strings.Contains(fn["description"].(string), "demo MCP server") {
		t.Fatalf("description does not name the server: %v", fn["description"])
	}

	if res := m.Call("mcp__demo__echo", `{"text":"hi"}`); res.Error != "" || res.Output != "echo: hi" {
		t.Fatalf("echo = %+v", res)
	}
	if res := m.Call("mcp__demo__fail", `{}`); res.Error != "boom" {
		t.Fatalf("fail = %+v", res)
	}

	// Untrusted by default; trusting needs no restart.
	if !m.NeedsApproval("mcp__demo__echo") {
		t.Fatal("an untrusted server's tools must need approval")
	}
	yes := true
	if err := m.SetFlags("demo", nil, &yes); err != nil {
		t.Fatal(err)
	}
	if m.NeedsApproval("mcp__demo__echo") {
		t.Fatal("a trusted server's tools should run without asking")
	}
	if m.Status()[0].State != StateReady {
		t.Fatal("changing trust restarted the server")
	}

	no := false
	if err := m.SetFlags("demo", &no, nil); err != nil {
		t.Fatal(err)
	}
	if m.Handles("mcp__demo__echo") || m.Status()[0].State != StateOff {
		t.Fatal("a disabled server's tools are still offered")
	}

	if err := m.Remove("demo"); err != nil {
		t.Fatal(err)
	}
	if len(m.Status()) != 0 {
		t.Fatal("removed server still listed")
	}
}

func TestBrokenServerReportsError(t *testing.T) {
	m := testManager(t)
	if err := m.Upsert(map[string]ServerConfig{"broken": {Command: "does-not-exist"}}); err != nil {
		t.Fatal(err)
	}
	m.WaitIdle(5 * time.Second)
	st := m.Status()
	if st[0].State != StateError || !strings.Contains(st[0].Error, "not found") {
		t.Fatalf("status = %+v", st)
	}
	if len(m.Definitions()) != 0 {
		t.Fatal("a broken server offered tools")
	}
}

// The agent's tool registry offers MCP tools and routes calls to them.
func TestRegistryUsesMCPTools(t *testing.T) {
	m := testManager(t)
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	if err := m.Upsert(map[string]ServerConfig{"demo": {Command: "fake"}}); err != nil {
		t.Fatal(err)
	}
	m.WaitIdle(5 * time.Second)
	tools.SetExternalTools(m)
	t.Cleanup(func() { tools.SetExternalTools(nil) })

	reg, err := tools.NewRegistry("mcp-test")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range reg.Definitions() {
		if d["function"].(map[string]any)["name"] == "mcp__demo__echo" {
			found = true
		}
	}
	if !found {
		t.Fatal("registry does not offer the MCP tool")
	}
	if res := reg.Run("mcp__demo__echo", `{"text":"via registry"}`); res.Output != "echo: via registry" {
		t.Fatalf("registry call = %+v", res)
	}
	if !tools.ExternalNeedsApproval("mcp__demo__echo") || tools.ExternalNeedsApproval("read_file") {
		t.Fatal("approval routing is wrong")
	}
	if server, tool := tools.DescribeExternal("mcp__demo__echo"); server != "demo" || tool != "echo" {
		t.Fatalf("Describe = %s, %s", server, tool)
	}
}

func TestParseServers(t *testing.T) {
	cases := []struct {
		raw, name string
		want      []string
		wantErr   bool
	}{
		{`{"mcpServers":{"github":{"command":"npx","args":["-y","@modelcontextprotocol/server-github"]}}}`, "", []string{"github"}, false},
		{`{"fs":{"command":"npx"},"remote":{"url":"https://mcp.example.com/mcp"}}`, "", []string{"fs", "remote"}, false},
		{`{"command":"uvx","args":["mcp-server-time"]}`, "time", []string{"time"}, false},
		{`{"command":"uvx"}`, "", nil, true},
		{`{"bad name!":{"command":"x"}}`, "", nil, true},
		{`{"web":{"url":"ftp://nope"}}`, "", nil, true},
		{`not json`, "x", nil, true},
	}
	for _, tc := range cases {
		got, err := ParseServers(tc.raw, tc.name)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: expected an error", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", tc.raw, err)
			continue
		}
		for _, n := range tc.want {
			if _, ok := got[n]; !ok {
				t.Errorf("%s: missing server %s", tc.raw, n)
			}
		}
	}
}

func TestQualifyStaysWithinLimits(t *testing.T) {
	q := qualify("my.server", strings.Repeat("very_long_tool_name_", 6))
	if len(q) > 64 || !strings.HasPrefix(q, "mcp__my_server__") {
		t.Fatalf("qualify = %q (%d)", q, len(q))
	}
}

// A real stdio server process: started from mcp.json, its tools called, and
// its environment limited to the scrubbed base plus what the config gives it.
func TestStdioServerEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a server binary")
	}
	bin := filepath.Join(t.TempDir(), "echoserver")
	build := exec.Command("go", "build", "-o", bin, "./testdata/echoserver")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the test server: %v\n%s", err, out)
	}

	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-must-not-leak")
	m := NewManager() // the real connector
	t.Cleanup(m.Close)
	if err := m.Upsert(map[string]ServerConfig{"echo": {Command: bin, Env: map[string]string{"GREETING": "hello"}}}); err != nil {
		t.Fatal(err)
	}
	m.WaitIdle(30 * time.Second)
	if st := m.Status(); st[0].State != StateReady {
		t.Fatalf("server did not start: %+v", st)
	}
	if res := m.Call("mcp__echo__echo", `{"text":"over stdio"}`); res.Output != "echo: over stdio" {
		t.Fatalf("echo = %+v", res)
	}
	if res := m.Call("mcp__echo__getenv", `{"name":"GREETING"}`); res.Output != "hello" {
		t.Fatalf("configured env not passed: %+v", res)
	}
	if res := m.Call("mcp__echo__getenv", `{"name":"ANTHROPIC_API_KEY"}`); res.Output != "<unset>" {
		t.Fatalf("SpinUI's own API key reached the MCP server: %+v", res)
	}
}

// A call ends with the run it's for.
func TestCallEndsWithItsRun(t *testing.T) {
	m := testManager(t)
	if err := m.Upsert(map[string]ServerConfig{"demo": {Command: "fake"}}); err != nil {
		t.Fatal(err)
	}
	m.WaitIdle(5 * time.Second)
	ctx, stop := context.WithCancel(context.Background())
	if res := m.CallContext(ctx, "mcp__demo__echo", `{"text":"hi"}`); res.Output != "echo: hi" {
		t.Fatalf("while the run goes on: %+v", res)
	}
	stop()
	if res := m.CallContext(ctx, "mcp__demo__echo", `{"text":"hi"}`); !strings.Contains(res.Error, "canceled") {
		t.Fatalf("once the run is stopped: %+v", res)
	}
}
