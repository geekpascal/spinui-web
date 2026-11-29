package tools

import (
	"fmt"
	"strings"

	"spinui/internal/skills"
)

// activeProjectAbs is the open project's folder, or "".
func (r *Registry) activeProjectAbs() string {
	if active := r.ActiveProjectName(); active != "" {
		if abs, err := r.ProjectAbsPath(active); err == nil {
			return abs
		}
	}
	return ""
}

// SkillsDigest is the system-prompt section naming the available skills, and
// their names. Only names and descriptions go in; use_skill loads the rest.
func (r *Registry) SkillsDigest() (string, []string) {
	list := skills.Discover(r.activeProjectAbs())
	if len(list) == 0 {
		return "", nil
	}
	var b strings.Builder
	b.WriteString("## Skills\n")
	b.WriteString("These skills are installed. Each packages instructions for one kind of task. When a request matches a skill's description, call use_skill with its name BEFORE starting, then follow what it says.\n")
	names := make([]string, 0, len(list))
	for _, sk := range list {
		fmt.Fprintf(&b, "- %s: %s\n", sk.Name, oneLineText(sk.Description))
		names = append(names, sk.Name)
	}
	return b.String(), names
}

func oneLineText(s string) string { return strings.Join(strings.Fields(s), " ") }

func (r *Registry) useSkillTool() Tool {
	return Tool{
		Name: "use_skill",
		Description: "Load an installed skill — packaged instructions for a kind of task — by name. The skills are listed in your instructions under Skills. " +
			"Call it before starting a task a skill covers and follow the instructions it returns. Pass file to read one of the skill's bundled files.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{"type": "string", "description": "The skill's name, e.g. pdf-forms"},
				"file": map[string]any{"type": "string", "description": "Optional: a bundled file to read, as listed when the skill loads, e.g. reference/forms.md"},
			},
			"required": []string{"name"},
		},
		Execute: func(args map[string]any) Result {
			name, _ := args["name"].(string)
			file, _ := args["file"].(string)
			sk, ok := skills.Find(r.activeProjectAbs(), strings.TrimSpace(name))
			if !ok {
				var names []string
				for _, s := range skills.Discover(r.activeProjectAbs()) {
					names = append(names, s.Name)
				}
				return Result{Error: fmt.Sprintf("no skill named %q (available: %s)", name, strings.Join(names, ", "))}
			}
			if strings.TrimSpace(file) != "" {
				text, err := skills.ReadFile(sk, file)
				if err != nil {
					return Result{Error: err.Error()}
				}
				return Result{Output: text}
			}
			body, err := skills.Instructions(sk)
			if err != nil {
				return Result{Error: err.Error()}
			}
			out := fmt.Sprintf("# Skill: %s\n\n%s", sk.Name, body)
			if len(sk.Files) > 0 {
				out += "\n\n---\nBundled files (read one with use_skill name=" + sk.Name + " file=<path>):\n- " + strings.Join(sk.Files, "\n- ")
			}
			return Result{Output: out}
		},
	}
}
