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
	Scope       string   `json:"scope"` // "global" or "project"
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
	sc := bufio.NewScanner(strings.NewReader(front))
	for sc.Scan() {
		key, value, ok := strings.Cut(sc.Text(), ":")
		if !ok || strings.HasPrefix(key, " ") || strings.HasPrefix(key, "\t") {
			continue // nested YAML (metadata, allowed-tools) is not needed here
		}
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch strings.TrimSpace(key) {
		case "name":
			sk.Name = value
		case "description":
			sk.Description = value
		}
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

	dest, err := GlobalDir()
	if err != nil {
		return nil, err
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
		sk.Dir, sk.Scope, sk.Files = target, "global", bundledFiles(target)
		installed = append(installed, sk)
	}
	return installed, nil
}

// Remove deletes a globally installed skill.
func Remove(name string) error {
	if !ValidName(name) {
		return fmt.Errorf("%q is not a skill name", name)
	}
	dir, err := GlobalDir()
	if err != nil {
		return err
	}
	target := filepath.Join(dir, name)
	if _, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil {
		return fmt.Errorf("no installed skill named %q", name)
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
