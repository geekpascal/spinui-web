package paths

import (
	"fmt"
	"os"
	"path/filepath"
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

// PruneOldSessions removes session directories that haven't been modified in maxDays.
func PruneOldSessions(maxDays int) error {
	root, err := DataRoot()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	
	threshold := time.Now().Add(-time.Duration(maxDays) * 24 * time.Hour)
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(threshold) {
			os.RemoveAll(filepath.Join(root, entry.Name()))
		}
	}
	return nil
}
