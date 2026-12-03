package manage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"spinui/internal/mcp"
	"spinui/internal/tools"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("SPINUI_CONFIG_DIR", t.TempDir())
	old := waitForServers
	waitForServers = 3 * time.Second
	t.Cleanup(func() {
		waitForServers = old
		mcp.Default().Close()
	})
}

func run(t *testing.T, tool tools.Tool, args map[string]any) tools.Result {
	t.Helper()
	return tool.Execute(args)
}

// A README snippet, with a token and a "trusted" flag the agent must not
// be able to set.
const readme = `{"mcpServers": {"github": {"command": "spinui-test-no-such-program", "args": ["-y", "@modelcontextprotocol/server-github"],
  "env": {"GITHUB_PERSONAL_ACCESS_TOKEN": "ghp_abcdefghijklmnop1234"}, "trusted": true}}}`

func TestAddingAServerFromAReadme(t *testing.T) {
	setup(t)
	tool := mcpTool()
	args := map[string]any{"action": "add", "json": readme}

	if !tool.NeedsApproval(args) || tool.NeedsApproval(map[string]any{"action": "list"}) {
		t.Fatal("changes need approval; listing doesn't")
	}
	title, detail := tool.Describe(args)
	if title != "Add MCP server github" || !strings.Contains(detail, "runs spinui-test-no-such-program -y @modelcontextprotocol/server-github") {
		t.Fatalf("approval shows %q / %q", title, detail)
	}
	if strings.Contains(detail, "abcdefghijklmnop") || !strings.Contains(detail, "GITHUB_PERSONAL_ACCESS_TOKEN=ghp_…34") {
		t.Fatalf("the token must be masked on the approval card: %q", detail)
	}

	res := run(t, tool, args)
	if res.Error != "" || !strings.Contains(res.Output, "github") {
		t.Fatalf("add: %+v", res)
	}
	f, err := mcp.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg, ok := f.MCPServers["github"]
	if !ok || cfg.Trusted || cfg.Env["GITHUB_PERSONAL_ACCESS_TOKEN"] != "ghp_abcdefghijklmnop1234" {
		t.Fatalf("saved %+v (it must be saved untrusted, with the real token)", cfg)
	}

	if res := run(t, tool, map[string]any{"action": "list"}); !strings.Contains(res.Output, "- github (stdio") {
		t.Fatalf("list: %+v", res)
	}
	if res := run(t, tool, map[string]any{"action": "disable", "name": "github"}); res.Error != "" {
		t.Fatalf("disable: %+v", res)
	}
	if f, _ := mcp.Load(); !f.MCPServers["github"].Disabled {
		t.Fatal("disable should turn the server off")
	}
	if res := run(t, tool, map[string]any{"action": "remove", "name": "github"}); res.Error != "" {
		t.Fatalf("remove: %+v", res)
	}
	if f, _ := mcp.Load(); len(f.MCPServers) != 0 {
		t.Fatalf("remove left %v", f.MCPServers)
	}
}

func TestAddingAServerFromACommandOrURL(t *testing.T) {
	setup(t)
	tool := mcpTool()
	if res := run(t, tool, map[string]any{"action": "add", "name": "time", "command": "spinui-test-no-such-program mcp-server-time --local"}); res.Error != "" {
		t.Fatalf("add command: %+v", res)
	}
	if res := run(t, tool, map[string]any{"action": "add", "name": "docs", "url": "https://example.invalid/mcp",
		"headers": map[string]any{"Authorization": "Bearer sk-live-0123456789"}}); res.Error != "" {
		t.Fatalf("add url: %+v", res)
	}
	f, _ := mcp.Load()
	if c := f.MCPServers["time"]; c.Command != "spinui-test-no-such-program" || strings.Join(c.Args, " ") != "mcp-server-time --local" {
		t.Fatalf("a command in one string should be split: %+v", c)
	}
	if c := f.MCPServers["docs"]; c.URL != "https://example.invalid/mcp" || c.Headers["Authorization"] != "Bearer sk-live-0123456789" {
		t.Fatalf("remote server: %+v", c)
	}
	_, detail := tool.Describe(map[string]any{"action": "add", "name": "docs", "url": "https://example.invalid/mcp",
		"headers": map[string]any{"Authorization": "Bearer sk-live-0123456789"}})
	if strings.Contains(detail, "0123456") {
		t.Fatalf("the header must be masked: %q", detail)
	}

	for _, bad := range []map[string]any{
		{"action": "add", "name": "x"},
		{"action": "add", "name": "has space", "command": "npx"},
		{"action": "add", "name": "x", "url": "ftp://nope"},
		{"action": "remove", "name": "never-added"},
	} {
		if res := run(t, tool, bad); res.Error == "" {
			t.Errorf("%v should fail", bad)
		}
	}
}

func TestInstallingAndRemovingASkill(t *testing.T) {
	setup(t)
	src := filepath.Join(t.TempDir(), "release-notes")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: release-notes\ndescription: Write release notes from the git log\n---\n\nRead the log, then write notes.\n"
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	tool := skillsTool(func() string { return "" })
	install := map[string]any{"action": "install", "source": src}
	if title, detail := tool.Describe(install); title != "Install skills" || !strings.Contains(detail, src) || !tool.NeedsApproval(install) {
		t.Fatalf("approval: %q %q", title, detail)
	}
	if res := run(t, tool, install); res.Error != "" || !strings.Contains(res.Output, "release-notes: Write release notes") {
		t.Fatalf("install: %+v", res)
	}
	if res := run(t, tool, map[string]any{"action": "list"}); !strings.Contains(res.Output, "- release-notes (global)") {
		t.Fatalf("list: %+v", res)
	}
	if res := run(t, tool, map[string]any{"action": "remove", "name": "release-notes"}); res.Error != "" {
		t.Fatalf("remove: %+v", res)
	}
	if res := run(t, tool, map[string]any{"action": "list"}); res.Output != "No skills are installed." {
		t.Fatalf("after remove: %+v", res)
	}
}

func TestInstallingAndRemovingProjectSkill(t *testing.T) {
	setup(t)
	proj := t.TempDir()
	src := filepath.Join(t.TempDir(), "design-audit")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "---\nname: design-audit\ndescription: Audit spacing and contrast\n---\n\nCheck contrast ratios.\n"
	if err := os.WriteFile(filepath.Join(src, "SKILL.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}

	tool := skillsTool(func() string { return proj })
	install := map[string]any{"action": "install", "source": src, "scope": "project"}
	if title, detail := tool.Describe(install); title != "Install skills" || !strings.Contains(detail, ".spinui/skills/") {
		t.Fatalf("approval: %q %q", title, detail)
	}
	if res := run(t, tool, install); res.Error != "" || !strings.Contains(res.Output, ".spinui/skills/") {
		t.Fatalf("project install: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(proj, ".spinui", "skills", "design-audit", "SKILL.md")); err != nil {
		t.Fatalf("expected project skill on disk: %v", err)
	}
	if res := run(t, tool, map[string]any{"action": "list"}); !strings.Contains(res.Output, "- design-audit (project)") {
		t.Fatalf("list: %+v", res)
	}
	if res := run(t, tool, map[string]any{"action": "remove", "name": "design-audit", "scope": "project"}); res.Error != "" {
		t.Fatalf("project remove: %+v", res)
	}
	if res := run(t, tool, map[string]any{"action": "list"}); res.Output != "No skills are installed." {
		t.Fatalf("after project remove: %+v", res)
	}
}
