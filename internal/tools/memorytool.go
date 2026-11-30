package tools

import (
	"fmt"
	"path/filepath"
	"strings"

	"spinui/internal/memory"
)

const memoryMaxLessons = 8

// memoryStore opens the active project's persistent memory index.
func (r *Registry) memoryStore() (*memory.Store, error) {
	project := r.ActiveProjectName()
	if project == "" {
		return nil, fmt.Errorf("no active project — open a project to use memory")
	}
	return r.MemoryStoreFor(project)
}

// MemoryStoreFor opens a named project's memory index. The HTTP layer uses this
// to list and clear memories for a project the user picked in the UI, which is
// not necessarily the one the agent has active.
func (r *Registry) MemoryStoreFor(project string) (*memory.Store, error) {
	project = strings.TrimSpace(project)
	if project == "" {
		return nil, fmt.Errorf("project is required")
	}
	abs, err := r.ProjectAbsPath(project)
	if err != nil {
		return nil, err
	}
	store, err := memory.Open(filepath.Join(abs, ".spinui", "memory.json"))
	if err != nil {
		return nil, err
	}
	store.SetEmbedder(memory.NewEmbedder())
	return store, nil
}

// captureLesson records a lesson for the active project, silently ignoring
// errors so memory capture never breaks the primary tool result.
func (r *Registry) captureLesson(kind, text string, tags []string) {
	project := r.ActiveProjectName()
	if project == "" {
		return
	}
	store, err := r.memoryStore()
	if err != nil {
		return
	}
	_ = store.Add(memory.Lesson{Kind: kind, Text: text, Tags: tags, Project: project})
}

func (r *Registry) rememberTool() Tool {
	return Tool{
		Name:        "remember",
		Description: "Persist a durable note, lesson, or convention into the active project's memory so it can be recalled in later turns or sessions.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"kind": map[string]any{
					"type":        "string",
					"description": "Category, e.g. convention, build-command, edit-anchor, gotcha, decision",
				},
				"text": map[string]any{
					"type":        "string",
					"description": "The fact to remember, written as a complete, self-contained sentence.",
				},
				"tags": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Optional keywords for retrieval.",
				},
			},
			"required": []string{"kind", "text"},
		},
		Execute: func(args map[string]any) Result {
			kind, _ := args["kind"].(string)
			text, _ := args["text"].(string)
			if strings.TrimSpace(kind) == "" || strings.TrimSpace(text) == "" {
				return Result{Error: "kind and text are required"}
			}
			store, err := r.memoryStore()
			if err != nil {
				return Result{Error: err.Error()}
			}
			var tags []string
			if raw, ok := args["tags"].([]any); ok {
				for _, t := range raw {
					if s, ok := t.(string); ok {
						tags = append(tags, s)
					}
				}
			}
			lesson := memory.Lesson{Kind: strings.TrimSpace(kind), Text: strings.TrimSpace(text), Tags: tags, Project: r.ActiveProjectName()}
			if err := store.Add(lesson); err != nil {
				return Result{Error: err.Error()}
			}
			return Result{Output: "Remembered [" + lesson.Kind + "] " + lesson.Text}
		},
	}
}

func (r *Registry) recallTool() Tool {
	return Tool{
		Name:        "recall",
		Description: "Search the active project's memory for previously remembered lessons (build commands, edit anchors, conventions, decisions).",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "What to search for, e.g. 'build command' or 'edit anchor misses'.",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "Max results to return (default 5).",
				},
			},
			"required": []string{"query"},
		},
		Execute: func(args map[string]any) Result {
			query, _ := args["query"].(string)
			if strings.TrimSpace(query) == "" {
				return Result{Error: "query is required"}
			}
			store, err := r.memoryStore()
			if err != nil {
				return Result{Error: err.Error()}
			}
			limit := 5
			if n, ok := args["limit"].(float64); ok && n > 0 {
				limit = int(n)
			}
			lessons := store.Search(query, limit)
			if len(lessons) == 0 {
				return Result{Output: "No matching memories."}
			}
			var b strings.Builder
			for i, l := range lessons {
				fmt.Fprintf(&b, "%d. [%s] %s\n", i+1, l.Kind, l.Text)
			}
			return Result{Output: b.String()}
		},
	}
}

// MemoryDigest returns a system-prompt fragment with the most relevant lessons
// for the active project, or "" when there is nothing to surface.
func (r *Registry) MemoryDigest(query string, limit int) string {
	if r == nil {
		return ""
	}
	project := r.ActiveProjectName()
	store, err := r.memoryStore()
	if err != nil {
		return ""
	}
	if limit <= 0 {
		limit = memoryMaxLessons
	}

	lessons := store.Search(query, limit*2)
	// Prefer project-scoped lessons first, then fill with any others.
	var picked []memory.Lesson
	for _, l := range lessons {
		if l.Project == project {
			picked = append(picked, l)
		}
	}
	for _, l := range lessons {
		if len(picked) >= limit {
			break
		}
		if l.Project != project {
			picked = append(picked, l)
		}
	}
	if len(picked) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("## Relevant project memory (.spinui/memory.json)\n")
	b.WriteString("These are facts you previously remembered for this project. Use them; do not re-discover them.\n")
	for _, l := range picked {
		b.WriteString("- [" + l.Kind + "] " + l.Text + "\n")
	}
	return b.String()
}

// isBuildLikeCommand reports whether a shell command is a build/test/install
// command whose success is worth remembering.
func isBuildLikeCommand(command string) bool {
	lower := strings.ToLower(strings.TrimSpace(command))
	if lower == "" {
		return false
	}
	if strings.Contains(lower, "pytest") {
		return true
	}
	if strings.HasPrefix(lower, "make") {
		return true
	}

	tool := false
	for _, p := range []string{
		"go ", "npm ", "npx ", "pnpm ", "yarn ", "bun ", "cargo ",
		"pip ", "pip3 ", "cmake ", "gradle", "mvn ", "mvnw ",
	} {
		if strings.HasPrefix(lower, p) {
			tool = true
			break
		}
	}
	if !tool {
		return false
	}
	for _, v := range []string{"build", "test", "vet", "install", "ci", "check", "compile", "run"} {
		if strings.Contains(lower, v) {
			return true
		}
	}
	return false
}
