package tools

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	chunkSize    = 6000
	maxFileBytes = 2 * 1024 * 1024
)

// WriteFileAuto writes content to a path, splitting into safe chunks when large.
func (r *Registry) WriteFileAuto(path, content string) Result {
	if path == "" {
		return Result{Error: "path is required"}
	}
	if len(content) > maxFileBytes {
		return Result{Error: fmt.Sprintf("content is %d bytes (max %d per file)", len(content), maxFileBytes)}
	}

	path, renameNote, err := r.mapProjectPath(path)
	if err != nil {
		return Result{Error: err.Error()}
	}
	if err := checkWritablePath(path); err != nil {
		return Result{Error: err.Error()}
	}
	abs, err := r.workspace.Resolve(path)
	if err != nil {
		return Result{Error: fmt.Sprintf("cannot write %s: %v", path, err)}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return Result{Error: fmt.Sprintf("cannot create folder for %s: %v", path, err)}
	}

	chunks := splitIntoChunks(content, chunkSize)
	if err := os.WriteFile(abs, []byte(chunks[0]), 0o644); err != nil {
		return Result{Error: fmt.Sprintf("cannot write %s: %v", path, err)}
	}
	written := len(chunks[0])

	for i := 1; i < len(chunks); i++ {
		n, err := appendChunk(abs, chunks[i])
		if err != nil {
			return Result{
				Error:  fmt.Sprintf("partial write to %s failed after %d bytes: %v", path, written, err),
				Output: fmt.Sprintf("Wrote %d bytes before failure", written),
			}
		}
		written += n
	}

	msg := fmt.Sprintf("Wrote %d bytes to %s%s", written, path, renameNote)
	if len(chunks) > 1 {
		msg += fmt.Sprintf(" (auto-split into %d chunks)", len(chunks))
	}
	return Result{Output: msg}
}

// AppendFileAuto appends content to a path, splitting into safe chunks when large.
func (r *Registry) AppendFileAuto(path, content string) Result {
	if path == "" {
		return Result{Error: "path is required"}
	}
	if len(content) > maxFileBytes {
		return Result{Error: fmt.Sprintf("content is %d bytes (max %d per append)", len(content), maxFileBytes)}
	}

	path, renameNote, err := r.mapProjectPath(path)
	if err != nil {
		return Result{Error: err.Error()}
	}
	if err := checkWritablePath(path); err != nil {
		return Result{Error: err.Error()}
	}
	abs, err := r.workspace.Resolve(path)
	if err != nil {
		return Result{Error: fmt.Sprintf("cannot append to %s: %v", path, err)}
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return Result{Error: fmt.Sprintf("cannot create folder for %s: %v", path, err)}
	}

	chunks := splitIntoChunks(content, chunkSize)
	written := 0
	for _, chunk := range chunks {
		n, err := appendChunk(abs, chunk)
		if err != nil {
			return Result{
				Error:  fmt.Sprintf("partial append to %s failed after %d bytes: %v", path, written, err),
				Output: fmt.Sprintf("Appended %d bytes before failure", written),
			}
		}
		written += n
	}

	msg := fmt.Sprintf("Appended %d bytes to %s%s", written, path, renameNote)
	if len(chunks) > 1 {
		msg += fmt.Sprintf(" (auto-split into %d chunks)", len(chunks))
	}
	return Result{Output: msg}
}

func appendChunk(abs, chunk string) (int, error) {
	f, err := os.OpenFile(abs, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	n, err := f.WriteString(chunk)
	return n, err
}

func splitIntoChunks(s string, max int) []string {
	if max <= 0 || len(s) <= max {
		return []string{s}
	}

	chunks := make([]string, 0, (len(s)/max)+1)
	rest := s
	for len(rest) > 0 {
		if len(rest) <= max {
			chunks = append(chunks, rest)
			break
		}
		cut := max
		if idx := strings.LastIndex(rest[:cut], "\n"); idx >= max/3 {
			cut = idx + 1
		}
		chunks = append(chunks, rest[:cut])
		rest = rest[cut:]
	}
	return chunks
}
