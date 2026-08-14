package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"spinui/internal/tools"
)

// fileOpRequest is the JSON body for file operations (rename, copy, move).
type fileOpRequest struct {
	SessionID string `json:"sessionId"`
	Project   string `json:"project"`
	Path      string `json:"path"`
	NewPath   string `json:"newPath,omitempty"` // rename/move target
	NewName   string `json:"newName,omitempty"` // rename within same dir
}

// handleFileDelete deletes a file or folder inside a project.
func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		methodNotAllowed(w)
		return
	}

	var req fileOpRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	abs, err := resolveProjectFilePath(req.SessionID, req.Project, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	info, err := os.Stat(abs)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}

	if info.IsDir() {
		if err := removeAllBestEffort(abs); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("failed to delete folder: %v", err)})
			return
		}
	} else {
		_ = os.Chmod(abs, 0o666)
		if err := os.Remove(abs); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("failed to delete file: %v", err)})
			return
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "path": req.Path})
}

// handleFileRename renames a file or folder inside a project.
func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		methodNotAllowed(w)
		return
	}

	var req fileOpRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if req.NewName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "newName is required"})
		return
	}

	abs, err := resolveProjectFilePath(req.SessionID, req.Project, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if _, err := os.Stat(abs); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}

	newAbs := filepath.Join(filepath.Dir(abs), req.NewName)
	if _, err := os.Stat(newAbs); err == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("%q already exists", req.NewName)})
		return
	}

	if err := os.Rename(abs, newAbs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("rename failed: %v", err)})
		return
	}

	// Build the new relative path
	relDir := filepath.Dir(req.Path)
	var newRelPath string
	if relDir == "." {
		newRelPath = req.NewName
	} else {
		newRelPath = relDir + "/" + req.NewName
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "renamed", "path": newRelPath})
}

// handleFileCopy copies a file or folder inside a project.
func (s *Server) handleFileCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req fileOpRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	abs, err := resolveProjectFilePath(req.SessionID, req.Project, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if _, err := os.Stat(abs); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}

	var newRel string
	if req.NewPath != "" {
		newRel = req.NewPath
	} else {
		ext := filepath.Ext(req.Path)
		base := strings.TrimSuffix(req.Path, ext)
		if base == "" {
			base = req.Path
		}
		newRel = base + " - Copy" + ext
	}

	newAbs, err := resolveProjectFilePath(req.SessionID, req.Project, newRel)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Avoid self-copy
	if strings.HasPrefix(newAbs, abs) && len(newAbs) > len(abs) && os.IsPathSeparator(newAbs[len(abs)]) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot copy into a subdirectory of itself"})
		return
	}

	if err := copyRecursive(abs, newAbs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("copy failed: %v", err)})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "copied", "path": newRel})
}

// handleFileMove moves/renames a file or folder inside a project.
func (s *Server) handleFileMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req fileOpRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	if req.NewPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "newPath is required"})
		return
	}

	abs, err := resolveProjectFilePath(req.SessionID, req.Project, req.Path)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	if _, err := os.Stat(abs); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file not found"})
		return
	}

	newAbs, err := resolveProjectFilePath(req.SessionID, req.Project, req.NewPath)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	// Ensure parent dir exists
	if err := os.MkdirAll(filepath.Dir(newAbs), 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("cannot create target directory: %v", err)})
		return
	}

	if _, err := os.Stat(newAbs); err == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": fmt.Sprintf("%q already exists", req.NewPath)})
		return
	}

	if err := os.Rename(abs, newAbs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("move failed: %v", err)})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "moved", "path": req.NewPath})
}

// resolveProjectFilePath resolves a project-relative path to an absolute path on disk.
func resolveProjectFilePath(sessionID, project, relPath string) (string, error) {
	if sessionID == "" {
		sessionID = "default"
	}
	ws, err := tools.NewWorkspace(sessionID)
	if err != nil {
		return "", fmt.Errorf("workspace error: %v", err)
	}

	fullPath := project
	if relPath != "" {
		fullPath = project + "/" + relPath
	}
	return ws.Resolve(fullPath)
}

func copyRecursive(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := os.MkdirAll(dst, info.Mode()); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyRecursive(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	return copyFile(src, dst)
}

// copyFile copies a file from src to dst.
func copyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	dstFile, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return err
	}

	// Preserve permissions
	info, err := srcFile.Stat()
	if err != nil {
		return err
	}
	return os.Chmod(dst, info.Mode())
}
