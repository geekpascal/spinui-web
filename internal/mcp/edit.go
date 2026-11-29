package mcp

import "fmt"

// Upsert adds or replaces servers in mcp.json and applies the change.
func (m *Manager) Upsert(servers map[string]ServerConfig) error {
	f, err := Load()
	if err != nil {
		return err
	}
	for name, cfg := range servers {
		if !ValidName(name) {
			return fmt.Errorf("%q is not a usable server name", name)
		}
		if err := cfg.Validate(); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		f.MCPServers[name] = cfg
	}
	if err := Save(f); err != nil {
		return err
	}
	return m.Sync()
}

// Remove deletes a server from mcp.json and stops it.
func (m *Manager) Remove(name string) error {
	f, err := Load()
	if err != nil {
		return err
	}
	if _, ok := f.MCPServers[name]; !ok {
		return fmt.Errorf("no MCP server named %q", name)
	}
	delete(f.MCPServers, name)
	if err := Save(f); err != nil {
		return err
	}
	return m.Sync()
}

// SetFlags turns a server on or off and/or changes whether it is trusted.
func (m *Manager) SetFlags(name string, enabled, trusted *bool) error {
	f, err := Load()
	if err != nil {
		return err
	}
	cfg, ok := f.MCPServers[name]
	if !ok {
		return fmt.Errorf("no MCP server named %q", name)
	}
	if enabled != nil {
		cfg.Disabled = !*enabled
	}
	if trusted != nil {
		cfg.Trusted = *trusted
	}
	f.MCPServers[name] = cfg
	if err := Save(f); err != nil {
		return err
	}
	return m.Sync()
}
