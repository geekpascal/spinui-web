package tools

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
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
	// Files written by older versions hold raw command lines and failed edit
	// anchors; turn them into clean commands once. This writes the file only
	// when it changes anything.
	_, _ = store.Rewrite(func(lessons []memory.Lesson) []memory.Lesson {
		return convertLegacyLessons(project, lessons)
	})
	store.SetEmbedder(memory.NewEmbedder())
	return store, nil
}

// noteKinds are the kinds of note the agent and the user write. Commands are
// remembered by SpinUI itself (memory_commands.go).
var noteKinds = []string{"preference", "convention", "gotcha", "decision", "note"}

// secretLikeRe matches strings that look like credentials, which must never
// be written to memory: memory.json sits in the project and its notes go into
// every prompt.
var secretLikeRe = regexp.MustCompile(`(?i)(\bsk-[a-z0-9_-]{16,}|\bsk_(live|test)_[a-z0-9]{16,}|\bghp_[a-z0-9]{20,}|\bgithub_pat_[a-z0-9_]{20,}|\bxox[abprs]-[a-z0-9-]{10,}|\bAKIA[0-9A-Z]{16}\b|\bAIza[0-9A-Za-z_-]{30,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)

// LooksSecret reports whether text appears to contain a credential.
func LooksSecret(text string) bool { return secretLikeRe.MatchString(text) }

// NormalizeNoteKind maps a kind to one of noteKinds ("note" if unknown).
func NormalizeNoteKind(kind string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	for _, k := range noteKinds {
		if kind == k || kind == k+"s" {
			return k
		}
	}
	switch kind {
	case "pref", "user-preference", "style":
		return "preference"
	case "rule", "pattern":
		return "convention"
	case "pitfall", "warning", "caveat", "bug":
		return "gotcha"
	}
	return "note"
}

func (r *Registry) rememberTool() Tool {
	return Tool{
		Name: "remember",
		Description: "Save something worth knowing in later sessions to this project's memory, as one clear, self-contained sentence. " +
			"Remember: the user's preferences and corrections (\"the user wants plain CSS, no Tailwind\"), project conventions, " +
			"gotchas you found the hard way, and decisions with their reason. Don't remember task progress, what the code or README " +
			"already says, or anything secret. Commands that work (tests, build, lint) are remembered automatically. " +
			"To correct a note, remember it again with the same key.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"kind": map[string]any{
					"type":        "string",
					"enum":        noteKinds,
					"description": "preference (what the user wants), convention (how this project does things), gotcha (a trap and how to avoid it), decision (a choice and why), or note",
				},
				"text": map[string]any{
					"type":        "string",
					"description": "The fact, as one complete sentence someone new to the project would understand.",
				},
				"key": map[string]any{
					"type":        "string",
					"description": "Optional short id such as \"css-framework\". Remembering again with the same key replaces that note instead of adding another.",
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
			key, _ := args["key"].(string)
			text = strings.TrimSpace(text)
			if strings.TrimSpace(kind) == "" || text == "" {
				return Result{Error: "kind and text are required"}
			}
			if LooksSecret(text) {
				return Result{Error: "that looks like it contains a credential; memory is saved in the project and shown to the model every run, so secrets can't go there"}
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
			lesson := memory.Lesson{
				Kind:    NormalizeNoteKind(kind),
				Key:     noteKey(key),
				Text:    text,
				Tags:    tags,
				Project: r.ActiveProjectName(),
				Source:  memory.SourceAgent,
			}
			before := len(store.All())
			saved, err := store.Put(lesson)
			if err != nil {
				return Result{Error: err.Error()}
			}
			verb := "Remembered"
			if len(store.All()) == before {
				verb = "Updated"
			}
			return Result{Output: verb + " [" + saved.Kind + "] " + saved.Text}
		},
	}
}

// noteKey normalizes a note key the agent chose; "" stays "".
func noteKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return ""
	}
	key = strings.Join(strings.FieldsFunc(key, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.')
	}), "-")
	if key == "" {
		return ""
	}
	return "note:" + key
}

func (r *Registry) recallTool() Tool {
	return Tool{
		Name:        "recall",
		Description: "Search this project's memory: commands that worked, the user's preferences, conventions, gotchas and decisions.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "What to search for, e.g. 'test command' or 'styling preference'.",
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

// MemoryDigest returns the system-prompt section for the active project's
// memory, or "" when there is nothing in it: the commands that work, then the
// user's own and pinned notes (always), then the notes most relevant to the
// task.
func (r *Registry) MemoryDigest(query string, limit int) string {
	if r == nil {
		return ""
	}
	store, err := r.memoryStore()
	if err != nil {
		return ""
	}
	if limit <= 0 {
		limit = memoryMaxLessons
	}
	all := store.All() // newest first

	var commands, always []memory.Lesson
	for _, l := range all {
		switch {
		case l.Kind == memory.KindCommand:
			commands = append(commands, l)
		case l.Pinned || l.Source == memory.SourceYou:
			always = append(always, l)
		}
	}
	sort.SliceStable(commands, func(i, j int) bool {
		return CommandRoleOrder(roleOf(commands[i])) < CommandRoleOrder(roleOf(commands[j]))
	})
	if len(commands) > 10 {
		commands = commands[:10]
	}
	if len(always) > 12 {
		always = always[:12]
	}
	seen := map[string]bool{}
	for _, l := range always {
		seen[l.ID] = true
	}
	var relevant []memory.Lesson
	for _, l := range store.Search(query, limit*2) {
		if len(relevant) >= limit {
			break
		}
		if l.Kind == memory.KindCommand || seen[l.ID] {
			continue
		}
		relevant = append(relevant, l)
	}
	if len(commands)+len(always)+len(relevant) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("## Project memory (.spinui/memory.json)\n")
	b.WriteString("What earlier sessions learned about this project. Use it instead of rediscovering it, and save new lessons with `remember`.\n")
	if len(commands) > 0 {
		b.WriteString("\nCommands that worked here:\n")
		for _, l := range commands {
			line := "- " + roleOf(l) + ": `" + l.Command + "`"
			if l.Cwd != "" {
				line += " (in " + l.Cwd + ")"
			}
			b.WriteString(line + "\n")
		}
	}
	if len(always) > 0 {
		b.WriteString("\nThe user's notes (always follow these):\n")
		for _, l := range always {
			b.WriteString("- [" + l.Kind + "] " + l.Text + "\n")
		}
	}
	if len(relevant) > 0 {
		b.WriteString("\nNotes relevant to this task:\n")
		for _, l := range relevant {
			b.WriteString("- [" + l.Kind + "] " + l.Text + "\n")
		}
	}
	return b.String()
}

// roleOf is a command lesson's role: "test" for "command:test@sub".
func roleOf(l memory.Lesson) string {
	role := strings.TrimPrefix(l.Key, "command:")
	role, _, _ = strings.Cut(role, "@")
	if role == "" && len(l.Tags) > 0 {
		role = l.Tags[0]
	}
	return role
}
