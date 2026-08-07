package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxUndoEntries = 200

// UndoEntry records a file state before a mutation.
type UndoEntry struct {
	Path      string `json:"path"`
	Content   string `json:"content"`
	Timestamp string `json:"timestamp"`
	Action    string `json:"action"` // "write", "append", "delete"
	Exists    bool   `json:"exists"` // false means the file didn't exist before
}

// UndoService manages undo/redo for workspace files.
type UndoService struct {
	mu        sync.Mutex
	stack     []UndoEntry
	redoStack []UndoEntry
	rootDir   string
}

// NewUndoService creates an undo service.
func NewUndoService(rootDir string) *UndoService {
	return &UndoService{
		rootDir: rootDir,
	}
}

// Snapshot saves file state before a mutation.
func (u *UndoService) Snapshot(ws *Workspace, path string) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if path == "" {
		return
	}

	abs, err := ws.Resolve(path)
	if err != nil {
		return
	}

	entry := UndoEntry{
		Path:      path,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	data, err := os.ReadFile(abs)
	if err == nil {
		entry.Content = string(data)
		entry.Exists = true
	} else {
		entry.Content = ""
		entry.Exists = false
	}

	u.stack = append(u.stack, entry)
	if len(u.stack) > maxUndoEntries {
		u.stack = u.stack[len(u.stack)-maxUndoEntries:]
	}

	// Clear redo stack on new action
	u.redoStack = nil
}

// Undo reverts the last file mutation.
func (u *UndoService) Undo(ws *Workspace) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if len(u.stack) == 0 {
		return "", fmt.Errorf("nothing to undo")
	}

	entry := u.stack[len(u.stack)-1]
	u.stack = u.stack[:len(u.stack)-1]

	abs, err := ws.Resolve(entry.Path)
	if err != nil {
		return "", err
	}

	// Save current state for redo
	currentData, currentErr := os.ReadFile(abs)
	redoEntry := UndoEntry{
		Path:      entry.Path,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	if currentErr == nil {
		redoEntry.Content = string(currentData)
		redoEntry.Exists = true
	}
	u.redoStack = append(u.redoStack, redoEntry)

	// Restore previous state
	if !entry.Exists {
		os.Remove(abs)
		return fmt.Sprintf("Undo: removed %s (was newly created)", entry.Path), nil
	}

	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, []byte(entry.Content), 0o644); err != nil {
		return "", err
	}

	return fmt.Sprintf("Undo: restored %s to previous state (%d bytes)", entry.Path, len(entry.Content)), nil
}

// Redo re-applies the last undone change.
func (u *UndoService) Redo(ws *Workspace) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if len(u.redoStack) == 0 {
		return "", fmt.Errorf("nothing to redo")
	}

	entry := u.redoStack[len(u.redoStack)-1]
	u.redoStack = u.redoStack[:len(u.redoStack)-1]

	abs, err := ws.Resolve(entry.Path)
	if err != nil {
		return "", err
	}

	// Push current state back onto undo stack
	currentData, currentErr := os.ReadFile(abs)
	undoEntry := UndoEntry{
		Path:      entry.Path,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	if currentErr == nil {
		undoEntry.Content = string(currentData)
		undoEntry.Exists = true
	}
	u.stack = append(u.stack, undoEntry)

	if !entry.Exists {
		os.Remove(abs)
		return fmt.Sprintf("Redo: removed %s", entry.Path), nil
	}

	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, []byte(entry.Content), 0o644); err != nil {
		return "", err
	}

	return fmt.Sprintf("Redo: restored %s (%d bytes)", entry.Path, len(entry.Content)), nil
}

// UndoTool returns the undo/redo tool for the agent.
func (u *UndoService) UndoTool(ws *Workspace) Tool {
	return Tool{
		Name:        "undo",
		Description: "Undo the last file change (write, append, or delete). Returns what was restored. Useful when the agent makes a mistake and wants to revert the most recent file operation.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type":        "string",
					"description": "Either 'undo' to revert the last change or 'redo' to re-apply a reverted change. Defaults to 'undo'.",
				},
			},
		},
		Execute: func(args map[string]any) Result {
			action, _ := args["action"].(string)
			if action == "redo" {
				msg, err := u.Redo(ws)
				if err != nil {
					return Result{Error: err.Error()}
				}
				return Result{Output: msg}
			}
			msg, err := u.Undo(ws)
			if err != nil {
				return Result{Error: err.Error()}
			}
			return Result{Output: msg}
		},
	}
}

// fileMutation describes a changed file for lint tracking.
type fileMutation struct {
	path      string
	project   string
	timestamp string
}

// LintTracker runs lint on changed files and reports issues.
type LintTracker struct {
	mu             sync.Mutex
	mutations      []fileMutation
	totalMutations int
}

// NewLintTracker creates a lint tracker.
func NewLintTracker() *LintTracker {
	return &LintTracker{}
}

// RecordMutation notes a file that was just written.
func (lt *LintTracker) RecordMutation(path string) {
	lt.mu.Lock()
	defer lt.mu.Unlock()

	project, _, _ := splitProjectRel(path)
	lt.mutations = append(lt.mutations, fileMutation{
		path:      path,
		project:   project,
		timestamp: time.Now().Format(time.RFC3339),
	})
	lt.totalMutations++

	// Keep last 50 mutations
	if len(lt.mutations) > 50 {
		lt.mutations = lt.mutations[len(lt.mutations)-50:]
	}
}

// HasTotalMutations returns true if any mutations have occurred since creation.
func (lt *LintTracker) HasTotalMutations() bool {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	return lt.totalMutations > 0
}

// PopLintTargets returns paths that need linting and clears the queue.
func (lt *LintTracker) PopLintTargets() []fileMutation {
	lt.mu.Lock()
	defer lt.mu.Unlock()

	out := lt.mutations
	lt.mutations = nil
	return out
}

// AutoLintResult contains the results of auto-linting after writes.
type AutoLintResult struct {
	Path   string `json:"path"`
	Errors string `json:"errors,omitempty"`
	Clean  bool   `json:"clean"`
}

// RunLintOnMutations runs lint on all queued mutations.
func RunLintOnMutations(reg *Registry, tracker *LintTracker) []AutoLintResult {
	targets := tracker.PopLintTargets()
	if len(targets) == 0 {
		return nil
	}

	results := make([]AutoLintResult, 0, len(targets))
	seen := make(map[string]bool)

	for _, m := range targets {
		if seen[m.path] {
			continue
		}
		seen[m.path] = true

		// Only lint web-dev files (HTML, CSS, JS, TS, JSON)
		ext := strings.ToLower(filepath.Ext(m.path))
		switch ext {
		case ".html", ".htm", ".css", ".js", ".mjs", ".jsx", ".ts", ".tsx", ".json", ".go":
			// ok
		default:
			continue
		}

		tool, ok := reg.Get("lint_code")
		if !ok {
			continue
		}

		args, _ := json.Marshal(map[string]string{"path": m.path})
		result := tool.Execute(map[string]any{"path": m.path})
		_ = args

		ar := AutoLintResult{
			Path:  m.path,
			Clean: result.Error == "",
		}
		if result.Error != "" {
			ar.Errors = result.Error
		}
		results = append(results, ar)
	}

	return results
}
