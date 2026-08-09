package server

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// fsEntry is one row in the open-folder browser: a directory (or volume root).
type fsEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
}

// handleFSList powers the directory browser inside the "Open folder" dialog.
//
//	GET /api/fs/list?path=…
//
// An empty path returns the volume roots (drive letters on Windows, "/"
// elsewhere) plus the user's home directory. Otherwise it lists the
// directories inside the given absolute folder path, sorted
// case-insensitively, with a "parent" path for the Up button. When the path
// is itself a root (no parent), "parent" is "" and the client falls back to
// the volume roots. Errors are returned as {ok:false,error} so the dialog can
// show them inline.
func (s *Server) handleFSList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			path = home
		} else {
			path = ""
		}
	}

	if path == "" {
		s.writeFSRoots(w)
		return
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	info, err := os.Stat(abs)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "folder not found: " + abs})
		return
	}
	if !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "that path is a file, not a folder"})
		return
	}

	entries, err := listDirectories(abs)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "could not read folder: " + err.Error()})
		return
	}

	parent := ""
	if d := filepath.Dir(abs); d != abs {
		parent = d
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"path":    abs,
		"parent":  parent,
		"entries": entries,
	})
}

func (s *Server) writeFSRoots(w http.ResponseWriter) {
	entries, err := listVolumeRoots()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	home, _ := os.UserHomeDir()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"path":    "",
		"parent":  "",
		"home":    home,
		"isRoot":  true,
		"entries": entries,
	})
}

// listDirectories returns the subdirectories of dir, sorted case-insensitively.
func listDirectories(dir string) ([]fsEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	names, err := f.Readdirnames(-1)
	if err != nil {
		return nil, err
	}

	entries := make([]fsEntry, 0, len(names))
	for _, name := range names {
		child := filepath.Join(dir, name)
		info, err := os.Stat(child) // follows symlinks so linked dirs are browsable
		if err != nil || !info.IsDir() {
			continue
		}
		entries = append(entries, fsEntry{Name: name, Path: child, Dir: true})
	}
	sort.Slice(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries, nil
}

// listVolumeRoots returns the top-level browse targets: drive letters on
// Windows, "/" on Unix-like systems.
func listVolumeRoots() ([]fsEntry, error) {
	if runtime.GOOS != "windows" {
		return []fsEntry{{Name: "/", Path: "/", Dir: true}}, nil
	}
	var entries []fsEntry
	for _, letter := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		root := string(letter) + ":\\"
		if _, err := os.Stat(root); err == nil {
			entries = append(entries, fsEntry{Name: string(letter) + ":", Path: root, Dir: true})
		}
	}
	return entries, nil
}
