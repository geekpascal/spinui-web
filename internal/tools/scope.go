package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// checkProjectScope rejects paths outside the active project when one is open.
func (r *Registry) checkProjectScope(path string) error {
	active := r.ActiveProjectName()
	if active == "" {
		return nil
	}

	path = strings.TrimSpace(filepath.ToSlash(path))
	if path == "" || path == "." || path == active {
		return nil
	}

	if project, _, ok := splitProjectRel(path); ok {
		if project != active {
			return fmt.Errorf("only project %q is open — stay inside that project (not %q)", active, project)
		}
		return nil
	}

	if r.workspace.ProjectExists(path) && path != active {
		return fmt.Errorf("only project %q is open — cannot access %q", active, path)
	}
	return nil
}

// scopedDirPath picks the directory for list_dir/grep_files, defaulting to the open project.
func (r *Registry) scopedDirPath(path string) (string, error) {
	active := r.ActiveProjectName()
	path = strings.TrimSpace(path)
	if active != "" && (path == "" || path == ".") {
		return active, nil
	}
	if err := r.checkProjectScope(path); err != nil {
		return "", err
	}
	if active != "" && path != "" && !strings.Contains(filepath.ToSlash(path), "/") {
		if !r.workspace.ProjectExists(path) {
			joined := joinProjectPath(active, path)
			abs, err := r.workspace.Resolve(joined)
			if err == nil {
				if _, err := os.Stat(abs); os.IsNotExist(err) {
					return "", fmt.Errorf("project %q not found, and it does not exist as a subdirectory in active project %q", path, active)
				}
			}
			return joined, nil
		}
	}
	return path, nil
}

// resolveScopedPath resolves a file path, prefixing the active project when needed.
func (r *Registry) resolveScopedPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	if err := r.checkProjectScope(path); err != nil {
		return "", err
	}

	active := r.ActiveProjectName()
	slashPath := filepath.ToSlash(path)
	if active != "" {
		if _, _, ok := splitProjectRel(slashPath); !ok {
			if r.workspace.ProjectExists(slashPath) {
				if slashPath != active {
					return "", fmt.Errorf("only project %q is open — cannot access %q", active, slashPath)
				}
				return slashPath, nil
			}
			return joinProjectPath(active, slashPath), nil
		}
	}
	return path, nil
}

// isGitInternal reports whether a path points inside a .git directory. Writing
// there (core.fsmonitor, hooks/) gets code run by SpinUI's own git calls, with
// no approval prompt, so file tools refuse it.
func isGitInternal(path string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.EqualFold(strings.TrimSpace(seg), ".git") {
			return true
		}
	}
	return false
}

// checkWritablePath rejects mutation targets inside .git.
func checkWritablePath(path string) error {
	if isGitInternal(path) {
		return fmt.Errorf("files inside .git cannot be changed with file tools; use git commands instead")
	}
	return nil
}

// resolveDeletePath is the single gate for delete_file and delete_dir: it
// applies the open-project scope, refuses .git internals, and never lets the
// agent remove the workspace, a folder the user opened, or the project it is
// working in.
func (r *Registry) resolveDeletePath(path string) (string, string, error) {
	scoped, err := r.resolveScopedPath(path)
	if err != nil {
		return "", "", err
	}
	if err := checkWritablePath(scoped); err != nil {
		return "", "", err
	}
	abs, err := r.workspace.Resolve(scoped)
	if err != nil {
		return "", "", err
	}
	if r.workspace.isProtectedRoot(abs) {
		return "", "", fmt.Errorf("refusing to delete %s: it is the workspace or a folder opened from this machine", path)
	}
	if active := r.ActiveProjectName(); active != "" {
		if activeAbs, err := r.workspace.Resolve(active); err == nil && samePath(abs, activeAbs) {
			return "", "", fmt.Errorf("refusing to delete the open project %q itself; delete files or folders inside it", active)
		}
	}
	return scoped, abs, nil
}
