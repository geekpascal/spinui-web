package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"spinui/internal/paths"
)

// handleImageUpload accepts base64 images and stores them for vision model use.
func (s *Server) handleImageUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	var req struct {
		SessionID string `json:"sessionId"`
		Data      string `json:"data"`     // base64-encoded image data
		MimeType  string `json:"mimeType"` // e.g. "image/png"
		Name      string `json:"name"`     // optional filename
	}
	// Bound the body before decoding. The 5 MB check further down only sees
	// the image after base64-decoding it, by which point an oversized upload
	// has already been held in memory twice over.
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxImageUploadBytes)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": decodeErrorMessage(err, maxImageUploadBytes)})
		return
	}

	if req.Data == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "data is required (base64)"})
		return
	}

	if req.MimeType == "" {
		req.MimeType = "image/png"
	}

	// Validate mime type
	if !strings.HasPrefix(req.MimeType, "image/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only image types are supported"})
		return
	}

	sessionID := firstNonEmpty(req.SessionID, "default")

	uploadsDir, err := paths.UploadsDir(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	// Generate unique filename
	ext := ".png"
	switch req.MimeType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/gif":
		ext = ".gif"
	case "image/webp":
		ext = ".webp"
	case "image/svg+xml":
		ext = ".svg"
	}

	filename := fmt.Sprintf("%d%s", time.Now().UnixNano(), ext)
	if req.Name != "" {
		if base := safeImageFilename(req.Name); base != "" {
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			if stem == "" {
				stem = base
			}
			filename = stem + ext
		}
	}

	filePath := filepath.Join(uploadsDir, filename)

	// Decode base64
	// Strip data URL prefix if present
	data := req.Data
	if idx := strings.Index(data, ","); idx >= 0 && strings.HasPrefix(data, "data:") {
		data = data[idx+1:]
	}

	decoded, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid base64 data"})
		return
	}

	// Limit size to 5MB
	if len(decoded) > 5*1024*1024 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "image too large (max 5MB)"})
		return
	}

	if err := os.WriteFile(filePath, decoded, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	serveURL := fmt.Sprintf(
		"/api/image/serve?session=%s&filename=%s",
		url.QueryEscape(sessionID),
		url.QueryEscape(filename),
	)

	// Return the stored image info
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     filePath,
		"filename": filename,
		"mimeType": req.MimeType,
		"size":     len(decoded),
		"url":      serveURL,
	})
}

// handleImageServe serves uploaded images.
func (s *Server) handleImageServe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}

	sessionID := firstNonEmpty(r.URL.Query().Get("session"), "default")
	filename := safeImageFilename(r.URL.Query().Get("filename"))
	if filename == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "filename is required"})
		return
	}

	uploadsDir, err := paths.UploadsDir(sessionID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	filePath := filepath.Join(uploadsDir, filename)
	data, err := os.ReadFile(filePath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "image not found"})
		return
	}

	ext := strings.ToLower(filepath.Ext(filename))
	contentType := "image/png"
	switch ext {
	case ".jpg", ".jpeg":
		contentType = "image/jpeg"
	case ".gif":
		contentType = "image/gif"
	case ".webp":
		contentType = "image/webp"
	case ".svg":
		contentType = "image/svg+xml"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

// safeImageFilename keeps only a basename with safe characters (dots allowed for extensions).
func safeImageFilename(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || strings.Contains(name, "..") {
		return ""
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			return ""
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" {
		return ""
	}
	return out
}
