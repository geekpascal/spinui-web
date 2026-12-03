// Package manage gives the agent tools to change SpinUI itself, beyond the
// project it has open: the MCP servers and skills that every project uses.
// A user can then ask in the chat, "add this MCP server" with a link, and
// the agent reads the page and adds it.
//
// Listing is free; every change waits for the user's yes (the tools'
// NeedsApproval), and the approval shows exactly what will change, with
// secrets masked. Servers added here are never trusted: their tools ask
// before running until the user trusts them (spinui mcp trust, or Settings).
package manage

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"spinui/internal/mcp"
	"spinui/internal/skills"
	"spinui/internal/tools"
)

// Label is how approval prompts name these tools' owner.
const Label = "SpinUI settings"

// Tools returns the agent's tools for SpinUI's settings. projectDir gives
// the open project's folder, whose own skills are listed too.
func Tools(projectDir func() string) []tools.Tool {
	return []tools.Tool{mcpTool(), skillsTool(projectDir)}
}

// waitForServers bounds how long adding a server waits to report whether it
// started; a slow first `npx` download carries on in the background.
var waitForServers = 25 * time.Second

func str(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func strMap(args map[string]any, key string) map[string]string {
	raw, _ := args[key].(map[string]any)
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		out[k] = fmt.Sprint(v)
	}
	return out
}

func strList(args map[string]any, key string) []string {
	raw, _ := args[key].([]any)
	var out []string
	for _, v := range raw {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

func action(args map[string]any) string { return strings.ToLower(str(args, "action")) }

// ── MCP servers ─────────────────────────────────────────────────────────────

func mcpTool() tools.Tool {
	return tools.Tool{
		Name: "spinui_mcp",
		Description: "Manage SpinUI's own MCP servers, which every project can use (stored in SpinUI's settings, not in the project). " +
			"Use this whenever the user asks to add, install, connect, remove or switch off an MCP server; never edit config files or run commands for it. " +
			"To add a server from a link, first read the page with fetch_url, then pass its configuration: either the JSON block from its README " +
			`({"mcpServers": {...}} or one server object) as json, or command/args/env for a server SpinUI starts locally (such as npx -y @scope/server), ` +
			"or url/headers for a remote one. If it needs a token or key, ask the user for it; never invent one. " +
			"Every change waits for the user's approval. Servers added here are not trusted: their tools ask before running until the user trusts them.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action":    map[string]any{"type": "string", "enum": []string{"list", "add", "remove", "enable", "disable"}},
				"name":      map[string]any{"type": "string", "description": "The server's name: letters, digits, - and _ (for add without json, and for remove, enable, disable)"},
				"json":      map[string]any{"type": "string", "description": "add: the server's JSON configuration from its README"},
				"command":   map[string]any{"type": "string", "description": "add: the program that starts a local server, e.g. npx"},
				"args":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "add: its arguments, e.g. [\"-y\", \"@modelcontextprotocol/server-github\"]"},
				"env":       map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "add: environment variables for a local server, such as an API token"},
				"url":       map[string]any{"type": "string", "description": "add: the URL of a remote server"},
				"headers":   map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "add: HTTP headers for a remote server, such as Authorization"},
				"transport": map[string]any{"type": "string", "enum": []string{"http", "sse"}, "description": "add: a remote server's transport; http unless its README says SSE"},
			},
			"required": []string{"action"},
		},
		Execute:       mcpRun,
		NeedsApproval: func(args map[string]any) bool { return action(args) != "list" },
		ApprovalLabel: Label,
		Describe:      mcpDescribe,
	}
}

// serversFrom reads the servers an add call describes. Trust is never taken
// from it: that stays the user's decision.
func serversFrom(args map[string]any) (map[string]mcp.ServerConfig, error) {
	name := str(args, "name")
	var servers map[string]mcp.ServerConfig
	switch {
	case str(args, "json") != "":
		var err error
		if servers, err = mcp.ParseServers(str(args, "json"), name); err != nil {
			return nil, err
		}
	case str(args, "url") != "":
		servers = map[string]mcp.ServerConfig{name: {URL: str(args, "url"), Headers: strMap(args, "headers"), Type: str(args, "transport")}}
	case str(args, "command") != "":
		command, rest := str(args, "command"), strList(args, "args")
		if len(rest) == 0 && strings.Contains(command, " ") {
			fields := strings.Fields(command) // "npx -y @scope/server" in one string
			command, rest = fields[0], fields[1:]
		}
		servers = map[string]mcp.ServerConfig{name: {Command: command, Args: rest, Env: strMap(args, "env")}}
	default:
		return nil, fmt.Errorf("to add a server, give json, a command, or a url")
	}
	for n, cfg := range servers {
		if !mcp.ValidName(n) {
			return nil, fmt.Errorf("%q is not a usable server name (letters, digits, - and _, up to 40)", n)
		}
		if err := cfg.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		cfg.Trusted = false
		servers[n] = cfg
	}
	return servers, nil
}

func names[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func mcpRun(args map[string]any) tools.Result {
	mgr := mcp.Default()
	name := str(args, "name")
	switch action(args) {
	case "list":
		return tools.Result{Output: describeStatus(mgr.Status(), nil)}
	case "add":
		servers, err := serversFrom(args)
		if err != nil {
			return tools.Result{Error: err.Error()}
		}
		if err := mgr.Upsert(servers); err != nil {
			return tools.Result{Error: err.Error()}
		}
		mgr.WaitIdle(waitForServers)
		return tools.Result{Output: "Added to SpinUI's MCP servers. Their tools ask before running until the user trusts the server (spinui mcp trust <name>, or Settings).\n" +
			describeStatus(mgr.Status(), servers)}
	case "remove":
		if err := mgr.Remove(name); err != nil {
			return tools.Result{Error: err.Error()}
		}
		return tools.Result{Output: fmt.Sprintf("Removed the %s MCP server.", name)}
	case "enable", "disable":
		on := action(args) == "enable"
		if err := mgr.SetFlags(name, &on, nil); err != nil {
			return tools.Result{Error: err.Error()}
		}
		if on {
			mgr.WaitIdle(waitForServers)
			return tools.Result{Output: "Turned it on.\n" + describeStatus(mgr.Status(), map[string]mcp.ServerConfig{name: {}})}
		}
		return tools.Result{Output: fmt.Sprintf("Turned the %s MCP server off.", name)}
	}
	return tools.Result{Error: `action must be list, add, remove, enable or disable`}
}

// describeStatus lists servers and their state, only those in only if set.
func describeStatus(all []mcp.ServerStatus, only map[string]mcp.ServerConfig) string {
	var b strings.Builder
	for _, st := range all {
		if only != nil {
			if _, ok := only[st.Name]; !ok {
				continue
			}
		}
		fmt.Fprintf(&b, "- %s (%s %s): %s", st.Name, st.Transport, st.Target, st.State)
		if st.Error != "" {
			fmt.Fprintf(&b, ": %s", st.Error)
		}
		if len(st.Tools) > 0 {
			fmt.Fprintf(&b, ", %d tools: %s", len(st.Tools), strings.Join(st.Tools, ", "))
		}
		if !st.Enabled {
			b.WriteString(", turned off")
		}
		if st.Trusted {
			b.WriteString(", trusted")
		}
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return "No MCP servers are set up."
	}
	return strings.TrimRight(b.String(), "\n")
}

// mask hides most of a value that may be a secret, keeping enough to
// recognise it: ghp_…Xy.
func mask(v string) string {
	if len(v) < 10 {
		return "•••"
	}
	return v[:4] + "…" + v[len(v)-2:]
}

func describeServer(name string, cfg mcp.ServerConfig) string {
	var b strings.Builder
	if cfg.Transport() == "stdio" {
		fmt.Fprintf(&b, "%s: runs %s", name, strings.TrimSpace(cfg.Command+" "+strings.Join(cfg.Args, " ")))
	} else {
		fmt.Fprintf(&b, "%s: connects to %s (%s)", name, cfg.URL, cfg.Transport())
	}
	for _, k := range names(cfg.Env) {
		fmt.Fprintf(&b, "\n  env %s=%s", k, mask(cfg.Env[k]))
	}
	for _, k := range names(cfg.Headers) {
		fmt.Fprintf(&b, "\n  header %s: %s", k, mask(cfg.Headers[k]))
	}
	return b.String()
}

func mcpDescribe(args map[string]any) (string, string) {
	name := str(args, "name")
	switch action(args) {
	case "list":
		return "List MCP servers", ""
	case "add":
		servers, err := serversFrom(args)
		if err != nil {
			return "Add an MCP server", "This configuration can't be used: " + err.Error()
		}
		var lines []string
		for _, n := range names(servers) {
			lines = append(lines, describeServer(n, servers[n]))
		}
		title := "Add MCP server " + strings.Join(names(servers), ", ")
		return title, strings.Join(lines, "\n") + "\nIts tools will ask before running until you trust it."
	case "remove":
		return "Remove MCP server " + name, ""
	case "enable":
		return "Turn on MCP server " + name, ""
	case "disable":
		return "Turn off MCP server " + name, ""
	}
	return "Change MCP servers", fmt.Sprint(args)
}

// ── Skills ──────────────────────────────────────────────────────────────────

func skillsTool(projectDir func() string) tools.Tool {
	return tools.Tool{
		Name: "spinui_skills",
		Description: "Manage SpinUI's skills: instructions SpinUI can use in every project (scope='global', default) or only in the open project (scope='project', stored in .spinui/skills/). " +
			"Use this whenever the user asks to add, install or remove a skill from a folder or git URL; never copy skill files by hand. " +
			"install takes a git repository URL or a folder; one repository may hold several skills. Installing copies files only and runs nothing. " +
			"Installing and removing wait for the user's approval.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{"type": "string", "enum": []string{"list", "install", "remove"}},
				"source": map[string]any{"type": "string", "description": "install: a git repository URL (https://… or git@…) or a folder"},
				"name":   map[string]any{"type": "string", "description": "remove: the skill's name"},
				"scope":  map[string]any{"type": "string", "enum": []string{"global", "project"}, "description": "Optional: 'global' (default, all projects) or 'project' (only this project, in .spinui/skills/)"},
			},
			"required": []string{"action"},
		},
		Execute: func(args map[string]any) tools.Result {
			dir := ""
			if projectDir != nil {
				dir = projectDir()
			}
			scope := strings.ToLower(str(args, "scope"))
			switch action(args) {
			case "list":
				found := skills.Discover(dir)
				if len(found) == 0 {
					return tools.Result{Output: "No skills are installed."}
				}
				var b strings.Builder
				for _, sk := range found {
					fmt.Fprintf(&b, "- %s (%s): %s\n", sk.Name, sk.Scope, sk.Description)
				}
				return tools.Result{Output: strings.TrimRight(b.String(), "\n")}
			case "install":
				var installed []skills.Skill
				var err error
				if scope == "project" {
					installed, err = skills.InstallProject(dir, str(args, "source"))
				} else {
					installed, err = skills.Install(str(args, "source"))
				}
				if err != nil {
					return tools.Result{Error: err.Error()}
				}
				var b strings.Builder
				if scope == "project" {
					b.WriteString("Installed into this project (.spinui/skills/):")
				} else {
					b.WriteString("Installed:")
				}
				for _, sk := range installed {
					fmt.Fprintf(&b, "\n- %s: %s", sk.Name, sk.Description)
				}
				return tools.Result{Output: b.String()}
			case "remove":
				name := str(args, "name")
				var err error
				if scope == "project" {
					err = skills.RemoveProject(dir, name)
				} else {
					err = skills.Remove(name)
				}
				if err != nil {
					return tools.Result{Error: err.Error()}
				}
				if scope == "project" {
					return tools.Result{Output: "Removed the " + name + " project skill from .spinui/skills/."}
				}
				return tools.Result{Output: "Removed the " + name + " skill."}
			}
			return tools.Result{Error: "action must be list, install or remove"}
		},
		NeedsApproval: func(args map[string]any) bool { return action(args) != "list" },
		ApprovalLabel: Label,
		Describe: func(args map[string]any) (string, string) {
			projectScoped := strings.EqualFold(str(args, "scope"), "project")
			switch action(args) {
			case "install":
				dest := "for all projects"
				if projectScoped {
					dest = "for this project (.spinui/skills/)"
				}
				return "Install skills", "from " + str(args, "source") + " " + dest + "\nIt copies the skill's files; nothing in it runs."
			case "remove":
				if projectScoped {
					return "Remove project skill " + str(args, "name"), "from .spinui/skills/"
				}
				return "Remove skill " + str(args, "name"), ""
			}
			return "List skills", ""
		},
	}
}

// Register adds the tools to a session's registry.
func Register(r *tools.Registry) {
	r.Add(Tools(func() string {
		dir, err := r.ProjectAbsPath(r.ActiveProjectName())
		if err != nil {
			return ""
		}
		return dir
	})...)
}
