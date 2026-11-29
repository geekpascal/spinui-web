package paths

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const sessionFileName = "session.json"

// DataRoot returns the absolute directory where SpinUi stores session workspaces.
// Override with SPINUI_DATA_DIR; otherwise defaults to the OS user config folder (…/SpinUi).
func DataRoot() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("SPINUI_DATA_DIR")); custom != "" {
		abs, err := filepath.Abs(custom)
		if err != nil {
			return "", fmt.Errorf("invalid SPINUI_DATA_DIR: %w", err)
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return "", err
		}
		return abs, nil
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	root := filepath.Join(configDir, "SpinUi")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	return filepath.Abs(root)
}

// SessionDir returns the absolute workspace directory for a session, creating it if needed.
func SessionDir(sessionID string) (string, error) {
	root, err := DataRoot()
	if err != nil {
		return "", err
	}
	id := SanitizeSessionID(sessionID)
	if id == "" {
		return "", fmt.Errorf("invalid session id")
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Abs(dir)
}

// RemoveSessionDir deletes a session workspace directory from disk.
func RemoveSessionDir(sessionID string) error {
	root, err := DataRoot()
	if err != nil {
		return err
	}
	id := SanitizeSessionID(sessionID)
	if id == "" {
		return fmt.Errorf("invalid session id")
	}
	dir := filepath.Join(root, id)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return nil
}

// SessionDataFile returns the absolute path to a session's session.json file.
func SessionDataFile(sessionID string) (string, error) {
	dir, err := SessionDir(sessionID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, sessionFileName), nil
}

// UploadsDir returns the absolute path to a session's image upload folder.
func UploadsDir(sessionID string) (string, error) {
	dir, err := SessionDir(sessionID)
	if err != nil {
		return "", err
	}
	uploads := filepath.Join(dir, ".uploads")
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		return "", err
	}
	return uploads, nil
}

// DBPath returns the absolute path to the SQLite database file.
func DBPath() (string, error) {
	root, err := DataRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "spinui.db"), nil
}

// ListSessionIDs returns session folder names under the data root.
func ListSessionIDs() ([]string, error) {
	root, err := DataRoot()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			ids = append(ids, entry.Name())
		}
	}
	return ids, nil
}

// SanitizeSessionID normalizes a session id for use as a directory name.
func SanitizeSessionID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
	}
	return b.String()
}

// RetentionDays is how long an untouched session workspace is kept, read from
// SPINUI_RETENTION_DAYS. Pruning deletes generated code for good, so it is off
// unless the user asks for it: unset, 0, negative or unparseable all mean
// "never delete".
func RetentionDays() int {
	const defaultDays = 0
	raw := strings.TrimSpace(os.Getenv("SPINUI_RETENTION_DAYS"))
	if raw == "" {
		return defaultDays
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return defaultDays
	}
	return n
}

// newestModTime returns the most recent modification time anywhere under dir.
//
// A directory's own mtime only moves when an entry is added to or removed from
// that directory itself — editing session/project/index.html never touches
// session/. Judging staleness by the top-level mtime therefore deleted
// workspaces that were being actively worked on, as long as no new project had
// been created in them recently. This walks for the real answer.
func newestModTime(dir string) time.Time {
	newest := time.Time{}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// An unreadable subtree is not evidence of staleness; skip it and
			// keep whatever the rest of the walk finds.
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	return newest
}

// hasMounts reports whether a session has folders opened from outside the
// workspace. Those live on the user's own disk, so deleting the session drops
// the only record of the link while leaving the real directories orphaned.
func hasMounts(sessionDir string) bool {
	_, err := os.Stat(filepath.Join(sessionDir, ".mounts.json"))
	return err == nil
}

// PruneOldSessions removes session workspaces untouched for maxDays, and
// reports the session IDs it deleted so the caller can log them.
//
// This deletes generated code, so it errs toward keeping: a session is removed
// only when nothing anywhere inside it has changed within the window and it
// holds no opened-folder mounts.
func PruneOldSessions(maxDays int) ([]string, error) {
	if maxDays <= 0 {
		return nil, nil
	}
	root, err := DataRoot()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	threshold := time.Now().Add(-time.Duration(maxDays) * 24 * time.Hour)
	var pruned []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if hasMounts(dir) {
			continue
		}
		newest := newestModTime(dir)
		// A zero time means the walk found nothing readable — treat that as
		// "unknown", not "ancient", and leave the directory alone.
		if newest.IsZero() || !newest.Before(threshold) {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			continue
		}
		pruned = append(pruned, entry.Name())
	}
	return pruned, nil
}
