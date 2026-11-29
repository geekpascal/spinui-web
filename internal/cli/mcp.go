package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"spinui/internal/mcp"
)

const mcpUsage = `Usage:
  spinui mcp list
  spinui mcp add <name> [--env KEY=VALUE]... [--trust] -- <command> [args...]
  spinui mcp add <name> --url <https://…> [--header "Name: value"]... [--trust]
  spinui mcp add-json [<name>] '<json from a server's README>'
  spinui mcp remove <name>
  spinui mcp trust|untrust|enable|disable <name>

Examples:
  spinui mcp add github --env GITHUB_PERSONAL_ACCESS_TOKEN=ghp_… -- npx -y @modelcontextprotocol/server-github
  spinui mcp add time -- uvx mcp-server-time
  spinui mcp add docs --url https://example.com/mcp
`

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// cmdMCP manages the MCP servers whose tools the agent can use.
func cmdMCP(args []string) int {
	if len(args) == 0 {
		fmt.Print(mcpUsage)
		return 2
	}
	mgr := mcp.Default()
	fail := func(err error) int {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}

	switch args[0] {
	case "list", "ls":
		if err := mgr.Sync(); err != nil {
			return fail(err)
		}
		mgr.WaitIdle(45 * time.Second)
		printMCPStatus(os.Stdout, mgr.Status())
		defer mgr.Close()
		return 0

	case "add":
		if len(args) < 2 || strings.HasPrefix(args[1], "-") {
			fmt.Print(mcpUsage)
			return 2
		}
		name := args[1]
		fs := flag.NewFlagSet("mcp add", flag.ContinueOnError)
		var env, headers multiFlag
		fs.Var(&env, "env", "KEY=VALUE for a local server (repeatable)")
		fs.Var(&headers, "header", `"Name: value" for a remote server (repeatable)`)
		url := fs.String("url", "", "URL of a remote (HTTP) MCP server")
		sse := fs.Bool("sse", false, "the remote server uses the older SSE transport")
		trust := fs.Bool("trust", false, "run this server's tools without asking first")
		if err := fs.Parse(args[2:]); err != nil {
			return 2
		}
		cfg := mcp.ServerConfig{Trusted: *trust, URL: strings.TrimSpace(*url)}
		if cfg.URL != "" {
			if *sse {
				cfg.Type = "sse"
			}
			cfg.Headers = map[string]string{}
			for _, h := range headers {
				k, v, ok := strings.Cut(h, ":")
				if !ok {
					return fail(fmt.Errorf("--header %q: use \"Name: value\"", h))
				}
				cfg.Headers[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		} else {
			rest := fs.Args()
			if len(rest) == 0 {
				return fail(fmt.Errorf("give the command after --, e.g. spinui mcp add %s -- npx -y <package>", name))
			}
			cfg.Command, cfg.Args = rest[0], rest[1:]
			cfg.Env = map[string]string{}
			for _, kv := range env {
				k, v, ok := strings.Cut(kv, "=")
				if !ok || k == "" {
					return fail(fmt.Errorf("--env %q: use KEY=VALUE", kv))
				}
				cfg.Env[k] = v
			}
		}
		return addMCPServers(mgr, map[string]mcp.ServerConfig{name: cfg})

	case "add-json":
		name, raw := "", ""
		switch len(args) {
		case 2:
			raw = args[1]
		case 3:
			name, raw = args[1], args[2]
		default:
			fmt.Print(mcpUsage)
			return 2
		}
		if raw == "-" {
			data, _ := io.ReadAll(os.Stdin)
			raw = string(data)
		}
		servers, err := mcp.ParseServers(raw, name)
		if err != nil {
			return fail(err)
		}
		return addMCPServers(mgr, servers)

	case "remove", "rm":
		if len(args) != 2 {
			fmt.Print(mcpUsage)
			return 2
		}
		if err := mgr.Remove(args[1]); err != nil {
			return fail(err)
		}
		fmt.Printf("%s removed %s\n", okStyle.Render("✓"), args[1])
		return 0

	case "trust", "untrust", "enable", "disable":
		if len(args) != 2 {
			fmt.Print(mcpUsage)
			return 2
		}
		on := args[0] == "trust" || args[0] == "enable"
		var err error
		if args[0] == "trust" || args[0] == "untrust" {
			err = mgr.SetFlags(args[1], nil, &on)
		} else {
			err = mgr.SetFlags(args[1], &on, nil)
		}
		if err != nil {
			return fail(err)
		}
		fmt.Printf("%s %s: %s\n", okStyle.Render("✓"), args[1], args[0]+"ed")
		return 0
	}
	fmt.Print(mcpUsage)
	return 2
}

func addMCPServers(mgr *mcp.Manager, servers map[string]mcp.ServerConfig) int {
	if err := mgr.Upsert(servers); err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", errStyle.Render("✗"), err)
		return 1
	}
	defer mgr.Close()
	fmt.Println(mutedStyle.Render("  Connecting…"))
	mgr.WaitIdle(45 * time.Second)
	var added []mcp.ServerStatus
	for _, st := range mgr.Status() {
		if _, ok := servers[st.Name]; ok {
			added = append(added, st)
		}
	}
	printMCPStatus(os.Stdout, added)
	return 0
}

func printMCPStatus(w io.Writer, servers []mcp.ServerStatus) {
	if path, err := mcp.ConfigPath(); err == nil {
		fmt.Fprintf(w, "\n  %s  %s\n\n", brandStyle.Render("MCP servers"), mutedStyle.Render(tildePath(path)))
	}
	if len(servers) == 0 {
		fmt.Fprintf(w, "  None yet. Add one with %s\n\n", cmdStyle.Render("spinui mcp add <name> -- <command>"))
		return
	}
	for _, st := range servers {
		dot, state := mutedStyle.Render("○"), mutedStyle.Render(st.State)
		switch st.State {
		case mcp.StateReady:
			dot, state = okStyle.Render("●"), okStyle.Render(fmt.Sprintf("%d tools", len(st.Tools)))
		case mcp.StateError:
			dot, state = errStyle.Render("●"), errStyle.Render("error")
		case mcp.StateStarting:
			dot, state = warnStyle.Render("●"), warnStyle.Render("starting")
		case mcp.StateOff:
			state = mutedStyle.Render("disabled")
		}
		trust := ""
		if st.Trusted {
			trust = warnStyle.Render("  trusted")
		}
		fmt.Fprintf(w, "  %s %-16s %s%s\n", dot, st.Name, state, trust)
		fmt.Fprintf(w, "    %s\n", mutedStyle.Render(st.Transport+" · "+st.Target))
		if st.Error != "" {
			fmt.Fprintf(w, "    %s\n", errStyle.Render(st.Error))
		}
		if len(st.Tools) > 0 {
			fmt.Fprintf(w, "    %s\n", mutedStyle.Render(strings.Join(st.Tools, ", ")))
		}
	}
	fmt.Fprintln(w)
}
