package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type mountsFile struct {
	Projects map[string]string `json:"projects"`
}

func mountsPath(rootAbs string) string {
	return filepath.Join(rootAbs, ".mounts.json")
}

func (w *Workspace) loadMounts() error {
	w.mountsMu.Lock()
	defer w.mountsMu.Unlock()
	return w.loadMountsLocked()
}

// ReloadMounts re-reads .mounts.json from disk into the in-memory map. This
// keeps a long-lived (cached) workspace in sync with folders opened by the
// "open folder" endpoint, which writes the mounts file via a separate
// workspace instance.
func (w *Workspace) ReloadMounts() error {
	w.mountsMu.Lock()
	defer w.mountsMu.Unlock()
	// Replace the map wholesale so removed mounts also disappear.
	w.mounts = make(map[string]string)
	return w.loadMountsLocked()
}

// loadMountsLocked reads the mounts file. Caller must hold w.mountsMu.
func (w *Workspace) loadMountsLocked() error {
	if w.mounts == nil {
		w.mounts = make(map[string]string)
	}
	data, err := os.ReadFile(mountsPath(w.rootAbs))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var file mountsFile
	if err := json.Unmarshal(data, &file); err != nil {
		return err
	}
	if file.Projects == nil {
		return nil
	}
	for name, abs := range file.Projects {
		name = sanitizeProjectFolderName(name)
		abs = strings.TrimSpace(abs)
		if name == "" || abs == "" {
			continue
		}
		clean, err := filepath.Abs(abs)
		if err != nil {
			continue
		}
		if info, err := os.Stat(clean); err != nil || !info.IsDir() {
			continue
		}
		w.mounts[name] = clean
	}
	return nil
}

// saveMounts writes the mounts file. Caller must hold w.mountsMu.
func (w *Workspace) saveMounts() error {
	file := mountsFile{Projects: w.mounts}
	if file.Projects == nil {
		file.Projects = map[string]string{}
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(mountsPath(w.rootAbs), data, 0o644)
}

// IsMounted reports whether a project name refers to an opened local folder.
func (w *Workspace) IsMounted(name string) bool {
	name = sanitizeProjectFolderName(name)
	w.mountsMu.RLock()
	defer w.mountsMu.RUnlock()
	_, ok := w.mounts[name]
	return ok
}

// FindMountByPath returns the project name if a local path is already mounted.
func (w *Workspace) FindMountByPath(absPath string) (string, bool) {
	absPath, err := filepath.Abs(strings.TrimSpace(absPath))
	if err != nil {
		return "", false
	}
	w.mountsMu.RLock()
	defer w.mountsMu.RUnlock()
	for name, mountRoot := range w.mounts {
		if pathWithinRoot(absPath, mountRoot) && absPath == filepath.Clean(mountRoot) {
			return name, true
		}
	}
	return "", false
}

// MountedPath returns the absolute local path for a mounted project.
func (w *Workspace) MountedPath(name string) (string, bool) {
	name = sanitizeProjectFolderName(name)
	w.mountsMu.RLock()
	defer w.mountsMu.RUnlock()
	path, ok := w.mounts[name]
	return path, ok
}

// MountedProjects returns mounted project names in stable order.
func (w *Workspace) MountedProjects() []string {
	w.mountsMu.RLock()
	names := make([]string, 0, len(w.mounts))
	for name := range w.mounts {
		names = append(names, name)
	}
	w.mountsMu.RUnlock()
	sortStrings(names)
	return names
}

func sortStrings(items []string) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j] < items[j-1]; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// MountProject opens a local folder in the workspace under a project name.
func (w *Workspace) MountProject(name, absPath string) error {
	name = sanitizeProjectFolderName(name)
	if name == "" {
		return fmt.Errorf("project name is required")
	}
	absPath = strings.TrimSpace(absPath)
	if absPath == "" {
		return fmt.Errorf("folder path is required")
	}
	clean, err := filepath.Abs(absPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(clean)
	if err != nil {
		return fmt.Errorf("folder not found: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("path is not a folder")
	}
	if w.ProjectExists(name) && !w.IsMounted(name) {
		return fmt.Errorf("project %q already exists in this workspace", name)
	}
	w.mountsMu.Lock()
	defer w.mountsMu.Unlock()
	if w.mounts == nil {
		w.mounts = make(map[string]string)
	}
	w.mounts[name] = clean
	return w.saveMounts()
}

// UnmountOtherLocalFolders keeps one mounted local folder and removes the rest.
func (w *Workspace) UnmountOtherLocalFolders(keep string) ([]string, error) {
	keep = sanitizeProjectFolderName(keep)
	w.mountsMu.Lock()
	defer w.mountsMu.Unlock()
	removed := make([]string, 0)
	for name := range w.mounts {
		if name == keep {
			continue
		}
		delete(w.mounts, name)
		removed = append(removed, name)
	}
	if len(removed) == 0 {
		return nil, nil
	}
	sortStrings(removed)
	return removed, w.saveMounts()
}

// UnmountProject removes a mounted local folder from the workspace without deleting files.
func (w *Workspace) UnmountProject(name string) error {
	name = sanitizeProjectFolderName(name)
	w.mountsMu.Lock()
	defer w.mountsMu.Unlock()
	if _, ok := w.mounts[name]; !ok {
		return fmt.Errorf("project %q is not an opened folder", name)
	}
	delete(w.mounts, name)
	return w.saveMounts()
}

// DeriveMountName picks a project name from a local folder path.
func DeriveMountName(absPath string) string {
	base := filepath.Base(strings.TrimRight(filepath.Clean(absPath), string(os.PathSeparator)))
	return sanitizeProjectFolderName(base)
}

// RelForAbs maps an absolute path back to a workspace-relative path.
func (w *Workspace) RelForAbs(abs string) (string, error) {
	abs, err := filepath.Abs(abs)
	if err != nil {
		return "", err
	}
	w.mountsMu.RLock()
	for name, mountRoot := range w.mounts {
		if pathWithinRoot(abs, mountRoot) {
			rest, relErr := filepath.Rel(mountRoot, abs)
			w.mountsMu.RUnlock()
			if relErr != nil {
				return "", relErr
			}
			return joinProjectPath(name, filepath.ToSlash(rest)), nil
		}
	}
	w.mountsMu.RUnlock()
	rel, err := filepath.Rel(w.rootAbs, abs)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func (w *Workspace) pathWithinAllowedRoots(abs string) bool {
	if pathWithinRoot(abs, w.rootAbs) {
		return true
	}
	w.mountsMu.RLock()
	defer w.mountsMu.RUnlock()
	for _, mountRoot := range w.mounts {
		if pathWithinRoot(abs, mountRoot) {
			return true
		}
	}
	return false
}
