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
