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
	return r.SkillsDigestForTask("")
}

// SkillsDigestForTask builds the system-prompt Skills section with task-aware
// matching so installed skills relevant to the current request are highlighted
// prominently and actually invoked before planning or coding.
func (r *Registry) SkillsDigestForTask(task string) (string, []string) {
	list := skills.Discover(r.activeProjectAbs())
	if len(list) == 0 {
		return "", nil
	}

	matched := skills.MatchForTask(list, task)
	matchedSet := make(map[string]bool, len(matched))
	for _, sk := range matched {
		matchedSet[sk.Name] = true
	}

	var b strings.Builder
	b.WriteString("## Installed Skills (use_skill)\n")
	b.WriteString("Skills are installed playbooks with domain instructions and bundled references. ")
	b.WriteString("IMPORTANT: Check this list FIRST. Whenever the user's request overlaps with a skill's description (or if a skill is recommended below), ")
	b.WriteString("call `use_skill(name=\"<name>\")` BEFORE planning or writing code — you may call multiple `use_skill` calls in parallel — and follow the instructions it returns over generic defaults.\n")

	if len(matched) > 0 {
		b.WriteString("\n### Matched for this request (load BEFORE starting)\n")
		for _, sk := range matched {
			writeSkillDigestLine(&b, sk, matchedDescChars)
		}
	}

	b.WriteString("\n### All installed skills\n")
	names := make([]string, 0, len(list))
	for _, sk := range list {
		names = append(names, sk.Name)
		if matchedSet[sk.Name] {
			continue
		}
		writeSkillDigestLine(&b, sk, listedDescChars)
	}
	if len(matched) == len(list) {
		b.WriteString("(All installed skills are listed under Matched above.)\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n", names
}

// How much of a skill's description goes in the digest, which every request
// carries. Some run to a page; use_skill loads the rest.
const (
	matchedDescChars = 500
	listedDescChars  = 200
)

func writeSkillDigestLine(b *strings.Builder, sk skills.Skill, descChars int) {
	scope := ""
	if sk.Scope == "project" {
		scope = " [project]"
	}
	extra := ""
	if len(sk.Files) > 0 {
		noun := "bundled file"
		if len(sk.Files) > 1 {
			noun = "bundled files"
		}
		extra = fmt.Sprintf(" (%d %s)", len(sk.Files), noun)
	}
	fmt.Fprintf(b, "- `%s`%s%s: %s\n", sk.Name, scope, extra, shortText(oneLineText(sk.Description), descChars))
}

func oneLineText(s string) string { return strings.Join(strings.Fields(s), " ") }

// shortText cuts s to about max characters, at the end of a word.
func shortText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndexByte(cut, ' '); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:—-") + "…"
}

func (r *Registry) useSkillTool() Tool {
	return Tool{
		Name: "use_skill",
		Description: "Load an installed skill — packaged domain instructions and bundled references — by name. Installed skills are listed in your instructions under Installed Skills. " +
			"Call this BEFORE planning or writing code whenever a skill matches the user's task, then follow its instructions closely. Pass file to read one of the skill's bundled files.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name": map[string]any{"type": "string", "description": "The skill's name, e.g. frontend-design or pdf-forms"},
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
			out := fmt.Sprintf("# Skill: %s (%s)\n\nFollow these instructions for this task:\n\n%s", sk.Name, sk.Scope, body)
			if len(sk.Files) > 0 {
				out += "\n\n---\nBundled files (load any relevant file with `use_skill(name=\"" + sk.Name + "\", file=\"<path>\")`):\n- " + strings.Join(sk.Files, "\n- ")
			}
			return Result{Output: out}
		},
	}
}
