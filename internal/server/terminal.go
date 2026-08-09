package server

import (
	"strings"
)

// terminalCwd converts the terminal's project-relative working directory into
// the workspace-relative path the shell runner expects.
//
// The terminal pane tracks `cd` within the open project — "cd doc" in project
// "ecommerce" leaves it holding "doc". The runner resolves paths from the
// workspace root, so that has to become "ecommerce/doc"; sending "doc" made it
// look for a sibling of the project instead. An empty cwd is left alone: the
// runner already falls back to the active project.
func terminalCwd(project, cwd string) string {
	cwd = strings.Trim(strings.ReplaceAll(strings.TrimSpace(cwd), "\\", "/"), "/")
	if project == "" || cwd == "" {
		return cwd
	}
	// Tolerate a client that already sent the project prefix.
	if cwd == project || strings.HasPrefix(cwd, project+"/") {
		return cwd
	}
	return project + "/" + cwd
}
