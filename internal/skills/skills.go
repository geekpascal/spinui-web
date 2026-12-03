// Package skills finds and installs agent skills: folders holding a SKILL.md
// (YAML front matter with a name and a description, then instructions) plus
// any files the instructions refer to — the open Agent Skills format.
//
// The agent sees only each skill's name and description; it loads the full
// instructions with the use_skill tool when a task calls for them, so an
// installed skill costs almost nothing until it is used.
//
// Skills live in ~/.config/spinui/skills/<name>/ (everywhere) and in
// <project>/.spinui/skills/<name>/ (that project only, and it wins on a name
// clash).
package skills

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"spinui/internal/config"
)

// Skill is one installed skill.
type Skill struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Triggers    []string `json:"triggers,omitempty"` // optional keywords/tags from front matter
	Scope       string   `json:"scope"`              // "global" or "project"
	Dir         string   `json:"-"`
	Files       []string `json:"files,omitempty"` // bundled files besides SKILL.md
}

const (
	maxSkillMD    = 256 << 10
	maxBundled    = 64 << 10
	maxInstallLen = 20 << 20
)

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ValidName reports whether name follows the format's rule: lowercase
// letters, digits and hyphens, up to 64 characters.
func ValidName(name string) bool { return nameRE.MatchString(name) }

// GlobalDir is where `spinui skills add` installs skills.
func GlobalDir() (string, error) { return config.Path("skills") }

// ProjectDir is a project's own skills folder.
func ProjectDir(projectAbs string) string {
	return filepath.Join(projectAbs, ".spinui", "skills")
}

// Parse reads a SKILL.md: its front matter and the instructions after it.
func Parse(path string) (Skill, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return Skill{}, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSkillMD+1))
	if err != nil {
		return Skill{}, "", err
	}
	if len(data) > maxSkillMD {
		return Skill{}, "", errors.New("SKILL.md is too large")
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return Skill{}, "", errors.New("SKILL.md must start with --- front matter (name, description)")
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return Skill{}, "", errors.New("SKILL.md front matter is not closed with ---")
	}
	front, body := text[4:4+end], text[4+end+4:]
	body = strings.TrimLeft(body, "-\n")

	var sk Skill
	var descLines []string
	var descBlockStyle string // "", ">", "|"
	var activeKey string
	sc := bufio.NewScanner(strings.NewReader(front))
	for sc.Scan() {
		raw := sc.Text()
		trimmed := strings.TrimSpace(raw)
		isIndented := strings.HasPrefix(raw, " ") || strings.HasPrefix(raw, "\t")

		if isIndented {
			switch activeKey {
			case "description":
				if trimmed == "" {
					if descBlockStyle == "|" {
						descLines = append(descLines, "")
					}
					continue
				}
				descLines = append(descLines, trimmed)
			case "triggers", "tags", "keywords":
				if strings.HasPrefix(trimmed, "- ") {
					item := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), `"'`)
					if item != "" {
						sk.Triggers = append(sk.Triggers, item)
					}
				}
			}
			continue
		}

		activeKey = ""
		descBlockStyle = ""
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, value, ok := strings.Cut(raw, ":")
		if !ok {
			continue
		}
		k := strings.TrimSpace(key)
		v := strings.TrimSpace(value)
		switch k {
		case "name":
			sk.Name = strings.Trim(v, `"'`)
		case "description":
			activeKey = "description"
			switch v {
			case ">", ">-", ">+":
				descBlockStyle = ">"
			case "|", "|-", "|+":
				descBlockStyle = "|"
			case "":
				descBlockStyle = ">"
			default:
				descLines = []string{strings.Trim(v, `"'`)}
			}
		case "triggers", "tags", "keywords":
			activeKey = k
			sk.Triggers = append(sk.Triggers, parseInlineList(v)...)
		}
	}
	if len(descLines) > 0 {
		sk.Description = strings.TrimSpace(strings.Join(descLines, " "))
		sk.Description = strings.Trim(sk.Description, `"'`)
	}
	if sk.Name == "" {
		sk.Name = filepath.Base(filepath.Dir(path))
	}
	if !ValidName(sk.Name) {
		return Skill{}, "", fmt.Errorf("skill name %q: use lowercase letters, digits and hyphens", sk.Name)
	}
	if strings.TrimSpace(sk.Description) == "" {
		return Skill{}, "", fmt.Errorf("skill %s has no description — the agent needs it to know when to use the skill", sk.Name)
	}
	if len(sk.Description) > 1024 {
		sk.Description = sk.Description[:1024]
	}
	sk.Dir = filepath.Dir(path)
	return sk, strings.TrimSpace(body), nil
}

func parseInlineList(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	var out []string
	for _, part := range strings.Split(v, ",") {
		item := strings.Trim(strings.TrimSpace(part), `"'`)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

// skillStopWords are common English/prompt glue words ignored during task-to-skill
// matching so generic phrasing doesn't trigger false-positive matches.
var skillStopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true, "this": true,
	"from": true, "into": true, "your": true, "our": true, "use": true, "using": true,
	"when": true, "where": true, "what": true, "how": true, "can": true, "will": true,
	"make": true, "build": true, "create": true, "add": true, "update": true, "change": true,
	"fix": true, "please": true, "need": true, "want": true, "help": true, "should": true,
	"task": true, "user": true, "asks": true, "about": true, "have": true, "has": true,
	"are": true, "was": true, "were": true, "not": true, "but": true, "all": true,
	"any": true, "new": true, "app": true, "project": true, "file": true, "files": true,
	"code": true, "work": true, "good": true, "great": true, "best": true, "like": true,
}

func skillTokens(s string) map[string]bool {
	out := map[string]bool{}
	s = strings.ToLower(s)
	var b strings.Builder
	flush := func() {
		w := b.String()
		b.Reset()
		if len(w) < 2 || skillStopWords[w] {
			return
		}
		out[w] = true
		// Lightweight plural normalization ("components" -> "component", "forms" -> "form").
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			out[strings.TrimSuffix(w, "s")] = true
		}
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

// MatchForTask ranks installed skills relevant to task and returns the top
// matches (up to 5). A skill matches when the task mentions its name, explicit
// triggers, or enough meaningful domain terms from its description.
func MatchForTask(list []Skill, task string) []Skill {
	task = strings.TrimSpace(task)
	if len(list) == 0 || task == "" {
		return nil
	}
	lowerTask := strings.ToLower(task)
	taskToks := skillTokens(task)
	if len(taskToks) == 0 {
		return nil
	}

	type scored struct {
		sk    Skill
		score int
	}
	var matches []scored
	for _, sk := range list {
		score := 0
		nameLower := strings.ToLower(sk.Name)

		// Direct mention of the skill name (e.g. "frontend-design" or "pdf forms").
		if strings.Contains(lowerTask, nameLower) || strings.Contains(lowerTask, strings.ReplaceAll(nameLower, "-", " ")) {
			score += 20
		}
		// Token overlap on skill name parts.
		nameToks := skillTokens(strings.ReplaceAll(nameLower, "-", " "))
		nameHits := 0
		for tok := range nameToks {
			if taskToks[tok] {
				nameHits++
				score += 6
			}
		}
		// Explicit triggers/tags/keywords.
		for _, tr := range sk.Triggers {
			tl := strings.ToLower(strings.TrimSpace(tr))
			if tl == "" {
				continue
			}
			if strings.Contains(lowerTask, tl) {
				score += 10
				continue
			}
			for tok := range skillTokens(tl) {
				if taskToks[tok] {
					score += 5
				}
			}
		}
		// Description keyword overlap.
		descToks := skillTokens(sk.Description)
		descHits := 0
		for tok := range descToks {
			if taskToks[tok] {
				descHits++
			}
		}
		score += descHits * 3

		// Bundled file names (e.g. "charts.md", "tailwind.md").
		for _, f := range sk.Files {
			base := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			for tok := range skillTokens(base) {
				if taskToks[tok] {
					score += 2
				}
			}
		}

		// Require a meaningful signal: direct/name/trigger hit OR >=2 description tokens.
		if score >= 6 || (nameHits >= 1 && score >= 6) || descHits >= 2 {
			if sk.Scope == "project" {
				score += 2 // slight preference for project-local skills
			}
			matches = append(matches, scored{sk: sk, score: score})
		}
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].sk.Name < matches[j].sk.Name
	})
	if len(matches) > 5 {
		matches = matches[:5]
	}
	out := make([]Skill, len(matches))
	for i, m := range matches {
		out[i] = m.sk
	}
	return out
}

// Discover lists the skills available to a project (projectAbs may be "").
func Discover(projectAbs string) []Skill {
	byName := map[string]Skill{}
	if dir, err := GlobalDir(); err == nil {
		for _, sk := range scan(dir, "global") {
			byName[sk.Name] = sk
		}
	}
	if projectAbs != "" {
		for _, sk := range scan(ProjectDir(projectAbs), "project") {
			byName[sk.Name] = sk
		}
	}
	out := make([]Skill, 0, len(byName))
	for _, sk := range byName {
		out = append(out, sk)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func scan(root, scope string) []Skill {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []Skill
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sk, _, err := Parse(filepath.Join(root, e.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		sk.Scope = scope
		sk.Files = bundledFiles(sk.Dir)
		out = append(out, sk)
	}
	return out
}

func bundledFiles(dir string) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || len(files) >= 50 {
			return filepath.SkipDir
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(dir, path)
			if rel != "SKILL.md" {
				files = append(files, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	return files
}

// Find looks a skill up by name.
func Find(projectAbs, name string) (Skill, bool) {
	for _, sk := range Discover(projectAbs) {
		if sk.Name == name {
			return sk, true
		}
	}
	return Skill{}, false
}

// Instructions returns a skill's SKILL.md body.
func Instructions(sk Skill) (string, error) {
	_, body, err := Parse(filepath.Join(sk.Dir, "SKILL.md"))
	return body, err
}

// ReadFile returns one of a skill's bundled text files.
func ReadFile(sk Skill, rel string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", errors.New("file must be inside the skill folder")
	}
	abs := filepath.Join(sk.Dir, clean)
	if real, err := filepath.EvalSymlinks(abs); err != nil || !strings.HasPrefix(real, mustReal(sk.Dir)+string(os.PathSeparator)) {
		return "", fmt.Errorf("%s is not a file in skill %s", rel, sk.Name)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	if len(data) > maxBundled {
		return "", fmt.Errorf("%s is too large to read (%d bytes)", rel, len(data))
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%s is not a text file", rel)
	}
	return string(data), nil
}

func mustReal(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}

// Install copies the skill(s) at src — a folder, or a git repository URL —
// into the global skills folder, replacing same-named skills. Nothing in the
// skill is run.
func Install(src string) ([]Skill, error) {
	dest, err := GlobalDir()
	if err != nil {
		return nil, err
	}
	return installInto(src, dest, "global")
}

// InstallProject copies the skill(s) at src into <projectAbs>/.spinui/skills/,
// scoping them to that project only (where they override same-named global skills).
func InstallProject(projectAbs, src string) ([]Skill, error) {
	projectAbs = strings.TrimSpace(projectAbs)
	if projectAbs == "" {
		return nil, errors.New("no active project for project-scoped skill")
	}
	return installInto(src, ProjectDir(projectAbs), "project")
}

func installInto(src, dest, scope string) ([]Skill, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, errors.New("give a skill folder or a git repository URL")
	}
	root := src
	if strings.HasPrefix(src, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			root = filepath.Join(home, src[2:])
		}
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		if !isGitURL(src) {
			return nil, fmt.Errorf("%s is not a folder or a git URL (https://… or git@…)", src)
		}
		tmp, err := os.MkdirTemp("", "spinui-skill-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		cmd := exec.Command("git", "clone", "--depth", "1", "--", src, tmp)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("git clone failed: %s", strings.TrimSpace(string(out)))
		}
		root = tmp
	}

	var found []string
	if _, err := os.Stat(filepath.Join(root, "SKILL.md")); err == nil {
		found = []string{root}
	} else {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules" || strings.Count(strings.TrimPrefix(path, root), string(os.PathSeparator)) > 3) {
				return filepath.SkipDir
			}
			if !d.IsDir() && d.Name() == "SKILL.md" {
				found = append(found, filepath.Dir(path))
			}
			return nil
		})
	}
	if len(found) == 0 {
		return nil, errors.New("no SKILL.md found there")
	}

	var installed []Skill
	for _, dir := range found {
		sk, _, err := Parse(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			return installed, err
		}
		target := filepath.Join(dest, sk.Name)
		if err := os.RemoveAll(target); err != nil {
			return installed, err
		}
		if err := copyTree(dir, target); err != nil {
			return installed, err
		}
		sk.Dir, sk.Scope, sk.Files = target, scope, bundledFiles(target)
		installed = append(installed, sk)
	}
	return installed, nil
}

// FormatSKILLMD renders a valid SKILL.md file with YAML front matter and body.
func FormatSKILLMD(name, description string, triggers []string, body string) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "name: %s\n", strings.TrimSpace(name))
	desc := strings.TrimSpace(strings.ReplaceAll(description, "\r\n", "\n"))
	if strings.ContainsAny(desc, "\n:#\"'") {
		b.WriteString("description: >\n")
		for _, line := range strings.Split(desc, "\n") {
			b.WriteString("  " + strings.TrimSpace(line) + "\n")
		}
	} else {
		fmt.Fprintf(&b, "description: %s\n", desc)
	}
	var cleanTriggers []string
	for _, t := range triggers {
		if t = strings.TrimSpace(t); t != "" {
			cleanTriggers = append(cleanTriggers, t)
		}
	}
	if len(cleanTriggers) > 0 {
		b.WriteString("triggers:\n")
		for _, t := range cleanTriggers {
			fmt.Fprintf(&b, "  - %s\n", t)
		}
	}
	b.WriteString("---\n\n")
	b.WriteString(strings.TrimSpace(body))
	b.WriteString("\n")
	return b.String()
}

// normalizeSkillName trims and converts spaces/underscores to hyphens so
// friendly names like "Brand Craft" save cleanly as "brand-craft", while
// still rejecting path separators or invalid characters via ValidName.
func normalizeSkillName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if r == ' ' || r == '_' || r == '\t' || r == '-' {
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
			continue
		}
		b.WriteRune(r)
		prevDash = false
	}
	return strings.Trim(b.String(), "-")
}

// SaveProject creates or updates a project-local skill in
// <projectAbs>/.spinui/skills/<name>/SKILL.md.
func SaveProject(projectAbs, name, description string, triggers []string, body string) (Skill, error) {
	projectAbs = strings.TrimSpace(projectAbs)
	if projectAbs == "" {
		return Skill{}, errors.New("no active project")
	}
	name = normalizeSkillName(name)
	if !ValidName(name) {
		return Skill{}, fmt.Errorf("skill name %q: use lowercase letters, digits and hyphens (max 64 chars)", name)
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return Skill{}, errors.New("description is required so the agent knows when to load this skill")
	}
	if len(description) > 1024 {
		description = description[:1024]
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return Skill{}, errors.New("skill instructions body is required")
	}
	content := FormatSKILLMD(name, description, triggers, body)
	if len(content) > maxSkillMD {
		return Skill{}, errors.New("SKILL.md is too large")
	}

	targetDir := filepath.Join(ProjectDir(projectAbs), name)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return Skill{}, err
	}
	skillPath := filepath.Join(targetDir, "SKILL.md")
	tmp, err := os.CreateTemp(targetDir, ".skill-tmp-*")
	if err != nil {
		return Skill{}, err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return Skill{}, err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return Skill{}, err
	}
	if err := tmp.Close(); err != nil {
		return Skill{}, err
	}
	if err := os.Rename(tmpPath, skillPath); err != nil {
		return Skill{}, err
	}
	cleanup = false

	sk, _, err := Parse(skillPath)
	if err != nil {
		return Skill{}, err
	}
	sk.Scope = "project"
	sk.Files = bundledFiles(targetDir)
	return sk, nil
}

// SaveProjectFile writes a bundled text reference file inside an existing
// project skill folder (<projectAbs>/.spinui/skills/<name>/<rel>).
func SaveProjectFile(projectAbs, name, rel, content string) error {
	projectAbs = strings.TrimSpace(projectAbs)
	if projectAbs == "" {
		return errors.New("no active project")
	}
	name = normalizeSkillName(name)
	if !ValidName(name) {
		return fmt.Errorf("%q is not a valid skill name", name)
	}
	skillDir := filepath.Join(ProjectDir(projectAbs), name)
	if _, err := os.Stat(filepath.Join(skillDir, "SKILL.md")); err != nil {
		return fmt.Errorf("project skill %q does not exist yet — create SKILL.md first", name)
	}
	clean := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel)))
	if clean == "." || clean == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) || strings.EqualFold(clean, "SKILL.md") {
		return errors.New("file must be a relative path inside the skill folder (and not SKILL.md)")
	}
	if len(content) > maxBundled {
		return fmt.Errorf("%s is too large (%d bytes, max %d)", rel, len(content), maxBundled)
	}
	abs := filepath.Join(skillDir, clean)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(abs, []byte(content), 0o644)
}

// Remove deletes a globally installed skill.
func Remove(name string) error {
	dir, err := GlobalDir()
	if err != nil {
		return err
	}
	return removeFrom(dir, name, "installed")
}

// RemoveProject deletes a project-local skill from <projectAbs>/.spinui/skills/.
func RemoveProject(projectAbs, name string) error {
	projectAbs = strings.TrimSpace(projectAbs)
	if projectAbs == "" {
		return errors.New("no active project")
	}
	return removeFrom(ProjectDir(projectAbs), name, "project")
}

func removeFrom(dir, name, label string) error {
	name = strings.TrimSpace(name)
	if !ValidName(name) {
		return fmt.Errorf("%q is not a skill name", name)
	}
	target := filepath.Join(dir, name)
	if _, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil {
		return fmt.Errorf("no %s skill named %q", label, name)
	}
	return os.RemoveAll(target)
}

func isGitURL(s string) bool {
	if strings.HasPrefix(s, "-") {
		return false
	}
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "git@")
}

// copyTree copies regular files only — symlinks and special files are
// skipped, so an installed skill cannot point outside its folder.
func copyTree(src, dst string) error {
	var total int64
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if total += info.Size(); total > maxInstallLen {
			return errors.New("skill is too large to install (over 20 MB)")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		return os.WriteFile(filepath.Join(dst, rel), data, mode)
	})
}
