package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"spinui/internal/paths"
)

// Workspace confines tool access to a generated-app directory.
type Workspace struct {
	Root     string
	rootAbs  string
	mountsMu sync.RWMutex
	mounts   map[string]string // project name -> absolute local folder path
}

// NewWorkspace creates (if needed) and returns a scoped workspace for one session.
func NewWorkspace(sessionID string) (*Workspace, error) {
	abs, err := paths.SessionDir(sessionID)
	if err != nil {
		return nil, err
	}
	ws := &Workspace{Root: abs, rootAbs: abs, mounts: make(map[string]string)}
	if err := ws.loadMounts(); err != nil {
		return nil, err
	}
	return ws, nil
}

// Resolve maps a relative path to an absolute path inside the workspace or a mounted folder.
func (w *Workspace) Resolve(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || rel == "." {
		return w.rootAbs, nil
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("path must stay inside the workspace")
	}
	if filepath.IsAbs(clean) {
		return "", fmt.Errorf("absolute paths are not allowed")
	}

	slashClean := filepath.ToSlash(clean)
	if !strings.Contains(slashClean, "/") {
		if mountRoot, mounted := w.MountedPath(slashClean); mounted {
			return mountRoot, nil
		}
	}

	if project, rest, ok := splitProjectRel(slashClean); ok {
		if mountRoot, mounted := w.MountedPath(project); mounted {
			if rest == "" {
				return mountRoot, nil
			}
			abs := filepath.Join(mountRoot, filepath.FromSlash(rest))
			abs, err := filepath.Abs(abs)
			if err != nil {
				return "", err
			}
			if !pathWithinRoot(abs, mountRoot) {
				return "", fmt.Errorf("path must stay inside the project")
			}
			if !withinRootReal(abs, mountRoot) {
				return "", errSymlinkEscape
			}
			return abs, nil
		}
	}

	abs := filepath.Join(w.rootAbs, clean)
	abs, err := filepath.Abs(abs)
	if err != nil {
		return "", err
	}
	if !pathWithinRoot(abs, w.rootAbs) {
		return "", fmt.Errorf("path must stay inside the workspace")
	}
	if !withinRootReal(abs, w.rootAbs) {
		return "", errSymlinkEscape
	}
	return abs, nil
}

var errSymlinkEscape = fmt.Errorf("path leads outside the workspace through a symbolic link")

// realPath resolves symlinks in the longest existing prefix of abs and
// re-attaches the part that does not exist yet, giving the location a read or
// write would actually touch.
func realPath(abs string) (string, error) {
	abs = filepath.Clean(abs)
	existing := abs
	var tail []string
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return abs, nil
		}
		tail = append([]string{filepath.Base(existing)}, tail...)
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		// A dangling link: following it on write would create the target
		// wherever it points, so treat it as unresolvable.
		return "", err
	}
	return filepath.Join(append([]string{resolved}, tail...)...), nil
}

// withinRootReal reports whether abs still lies under root once symlinks in
// both are resolved. The lexical check alone lets a link inside a cloned repo
// (secrets -> ~/.ssh) carry reads and writes anywhere on disk.
func withinRootReal(abs, root string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		realRoot = filepath.Clean(root)
	}
	real, err := realPath(abs)
	if err != nil {
		return false
	}
	return pathWithinRoot(real, realRoot)
}

// ProjectExists reports whether a top-level project folder exists in the workspace.
func (w *Workspace) ProjectExists(name string) bool {
	name = sanitizeProjectFolderName(name)
	if name == "" || name == "." {
		return false
	}
	if w.IsMounted(name) {
		return true
	}
	abs, err := w.Resolve(name)
	if err != nil {
		return false
	}
	info, err := os.Stat(abs)
	return err == nil && info.IsDir()
}

// UniqueProjectName returns base or base-N when the folder already exists.
func (w *Workspace) UniqueProjectName(base string) string {
	base = sanitizeProjectFolderName(base)
	if base == "" {
		base = "app"
	}
	if !w.ProjectExists(base) {
		return base
	}
	for i := 2; i < 10000; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !w.ProjectExists(candidate) {
			return candidate
		}
	}
	return fmt.Sprintf("%s-%d", base, time.Now().Unix())
}

// RenameProject renames a top-level project folder inside the workspace.
func (w *Workspace) RenameProject(from, to string) error {
	from = sanitizeProjectFolderName(from)
	to = sanitizeProjectFolderName(to)
	if from == "" || to == "" {
		return fmt.Errorf("from and to project names are required")
	}
	if from == to {
		return fmt.Errorf("project is already named %s", to)
	}
	if w.IsMounted(from) {
		return fmt.Errorf("cannot rename opened folder %q — remove it from the workspace first", from)
	}
	if !w.ProjectExists(from) {
		return fmt.Errorf("project %q not found", from)
	}
	if w.ProjectExists(to) {
		return fmt.Errorf("project %q already exists", to)
	}

	fromAbs, err := w.Resolve(from)
	if err != nil {
		return err
	}
	toAbs, err := w.Resolve(to)
	if err != nil {
		return err
	}
	return os.Rename(fromAbs, toAbs)
}

func splitProjectRel(path string) (project, rest string, ok bool) {
	path = strings.TrimSpace(filepath.ToSlash(path))
	path = strings.TrimPrefix(path, "./")
	parts := strings.Split(path, "/")
	if len(parts) < 2 || parts[0] == "" {
		return "", "", false
	}
	return parts[0], strings.Join(parts[1:], "/"), true
}

func joinProjectPath(project, rest string) string {
	if rest == "" {
		return project
	}
	return project + "/" + rest
}

func sanitizeProjectFolderName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.Trim(name, "/\\.")
	if name == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "app"
	}
	return out
}

func pathWithinRoot(abs, root string) bool {
	abs = filepath.Clean(abs)
	root = filepath.Clean(root)
	if runtime.GOOS == "windows" {
		abs = strings.ToLower(abs)
		root = strings.ToLower(root)
	}
	if abs == root {
		return true
	}
	sep := string(os.PathSeparator)
	return strings.HasPrefix(abs, root+sep)
}

func sanitizeID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "default"
	}
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "default"
	}
	return out
}

// SanitizeProjectName normalizes a user-supplied project name into a safe
// folder name. It returns "" when the input has no usable characters.
func SanitizeProjectName(name string) string {
	if strings.TrimSpace(name) == "" {
		return ""
	}
	return sanitizeProjectFolderName(name)
}
