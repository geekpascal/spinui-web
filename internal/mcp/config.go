// Package mcp connects SpinUI to Model Context Protocol servers, so the agent
// can use the tools they provide (GitHub, databases, browsers, …).
//
// Servers are configured in ~/.config/spinui/mcp.json using the same
// {"mcpServers": {...}} shape Claude Desktop, Cursor and most MCP READMEs use,
// so a snippet from a server's documentation can be pasted in as-is.
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"spinui/internal/config"
)

// ServerConfig is one MCP server: a local command (stdio) or a remote URL.
type ServerConfig struct {
	Type     string            `json:"type,omitempty"` // "stdio", "http" or "sse"; inferred when empty
	Command  string            `json:"command,omitempty"`
	Args     []string          `json:"args,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	URL      string            `json:"url,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Disabled bool              `json:"disabled,omitempty"`
	// Trusted servers' tools run without asking first.
	Trusted bool `json:"trusted,omitempty"`
}

// File is the whole mcp.json.
type File struct {
	MCPServers map[string]ServerConfig `json:"mcpServers"`
}

// Transport reports how SpinUI talks to the server.
func (c ServerConfig) Transport() string {
	switch strings.ToLower(strings.TrimSpace(c.Type)) {
	case "sse":
		return "sse"
	case "http", "streamable-http", "streamablehttp":
		return "http"
	case "stdio":
		return "stdio"
	}
	if c.URL != "" {
		return "http"
	}
	return "stdio"
}

// Validate reports a config that cannot be started.
func (c ServerConfig) Validate() error {
	switch c.Transport() {
	case "stdio":
		if strings.TrimSpace(c.Command) == "" {
			return errors.New(`a local server needs a "command"`)
		}
	default:
		u, err := url.Parse(strings.TrimSpace(c.URL))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New(`a remote server needs an http(s) "url"`)
		}
	}
	return nil
}

var nameRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,39}$`)

// ValidName reports whether name can identify a server (it becomes part of
// each tool's name, so it is kept short and plain).
func ValidName(name string) bool { return nameRE.MatchString(name) }

// ConfigPath is ~/.config/spinui/mcp.json.
func ConfigPath() (string, error) { return config.Path("mcp.json") }

// Load reads mcp.json; a missing file is an empty configuration.
func Load() (File, error) {
	f := File{MCPServers: map[string]ServerConfig{}}
	path, err := ConfigPath()
	if err != nil {
		return f, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if f.MCPServers == nil {
		f.MCPServers = map[string]ServerConfig{}
	}
	return f, nil
}

// Save writes mcp.json privately (it can hold tokens in env or headers).
func Save(f File) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if f.MCPServers == nil {
		f.MCPServers = map[string]ServerConfig{}
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

// Names lists configured servers in order.
func (f File) Names() []string {
	names := make([]string, 0, len(f.MCPServers))
	for n := range f.MCPServers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ParseServers reads what a user pastes: a whole {"mcpServers": {...}} block,
// a bare {"name": {...}} map, or — when fallbackName is given — a single
// server object.
func ParseServers(raw, fallbackName string) (map[string]ServerConfig, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("paste the server's JSON configuration")
	}
	var wrapped File
	if err := json.Unmarshal([]byte(raw), &wrapped); err == nil && len(wrapped.MCPServers) > 0 {
		return checkAll(wrapped.MCPServers)
	}
	var single ServerConfig
	if err := json.Unmarshal([]byte(raw), &single); err == nil && (single.Command != "" || single.URL != "") {
		if fallbackName == "" {
			return nil, errors.New("give the server a name")
		}
		return checkAll(map[string]ServerConfig{fallbackName: single})
	}
	var bare map[string]ServerConfig
	if err := json.Unmarshal([]byte(raw), &bare); err == nil && len(bare) > 0 {
		return checkAll(bare)
	}
	return nil, errors.New(`could not read that: expected {"mcpServers": {"name": {"command": ...}}} or a server object`)
}

func checkAll(servers map[string]ServerConfig) (map[string]ServerConfig, error) {
	for name, cfg := range servers {
		if !ValidName(name) {
			return nil, fmt.Errorf("%q is not a usable server name (letters, digits, - and _, up to 40)", name)
		}
		if err := cfg.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return servers, nil
}
