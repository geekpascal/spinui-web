// Package brain manages a project's .spinui/ "Project Brain" — structured
// markdown documents that capture context, research, design DNA, asset DNA,
// architecture, best practices, deliverables, and project notes. Every one of
// them serves SpinUI's purpose: spinning up great UI, and keeping it great as
// the project grows.
//
// All documents live in <project>/.spinui/<file> so they persist across
// sessions, stay gitignored by default, and work identically across the web
// IDE, terminal UI, and `spinui run` CLI.
package brain

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// DirName is the hidden project-brain folder inside every project.
const DirName = ".spinui"

// DocSpec describes one canonical document in .spinui/.
type DocSpec struct {
	Key         string   `json:"key"`
	Filename    string   `json:"filename"`
	Title       string   `json:"title"`
	Summary     string   `json:"summary"`
	Priority    int      `json:"priority"`    // lower = higher default priority in digest
	Keywords    []string `json:"-"`           // task words that boost this doc
	Aliases     []string `json:"-"`           // accepted alternative keys
	Legacy      []string `json:"-"`           // filenames the doc had before; moved to Filename on first use
	UIEssential bool     `json:"uiEssential"` // strongly recommended for UI builds
}

// Doc is a single .spinui/ document along with its on-disk metadata.
type Doc struct {
	Spec           DocSpec  `json:"spec"`
	Exists         bool     `json:"exists"`
	Content        string   `json:"content,omitempty"`
	Bytes          int      `json:"bytes"`
	Lines          int      `json:"lines"`
	Headings       []string `json:"headings,omitempty"`
	ChecklistDone  int      `json:"checklistDone,omitempty"`
	ChecklistTotal int      `json:"checklistTotal,omitempty"`
	UpdatedAt      string   `json:"updatedAt,omitempty"`
}

var docSpecs = []DocSpec{
	{
		Key:         "context",
		Filename:    "context.md",
		Title:       "Project Context",
		Summary:     "Product brief, goals, target audience, domain glossary, and constraints",
		Priority:    3,
		Keywords:    []string{"context", "brief", "goal", "product", "audience", "scope", "requirement", "requirements", "overview", "user", "persona"},
		Aliases:     []string{"brief", "overview", "product"},
		UIEssential: true,
	},
	{
		Key:         "research",
		Filename:    "research.md",
		Title:       "Research & References",
		Summary:     "Product/brand research, competitor UX patterns, verified docs, and reference URLs",
		Priority:    6,
		Keywords:    []string{"research", "reference", "clone", "like", "similar", "brand", "competitor", "inspiration", "api", "docs", "library", "benchmark"},
		Aliases:     []string{"references", "refs", "findings"},
		UIEssential: true,
	},
	{
		Key:         "design",
		Filename:    "design.md",
		Title:       "Design & UI DNA",
		Summary:     "Palette (HSL/OKLCH, light & dark), typography, spacing, motion, components, and visual vibe",
		Priority:    1,
		Keywords:    []string{"design", "ui", "ux", "css", "style", "styling", "theme", "dark", "light", "color", "colour", "palette", "font", "typography", "layout", "redesign", "button", "card", "responsive", "animation", "visual", "token", "tokens", "hero", "landing", "dashboard"},
		Aliases:     []string{"ui", "design-system", "tokens", "style"},
		UIEssential: true,
	},
	{
		Key:         "assets",
		Filename:    "assets.md",
		Legacy:      []string{"icons.md"},
		Title:       "Asset DNA",
		Summary:     "Every asset the UI shows (logo, icons, images, illustrations, fonts): their rules, and an inventory of the asset files SpinUI keeps current",
		Priority:    2,
		Keywords:    []string{"icon", "icons", "svg", "image", "images", "avatar", "avatars", "photo", "photos", "asset", "assets", "logo", "favicon", "illustration", "illustrations", "wallpaper", "texture", "font", "fonts", "brand", "video", "media", "lucide", "phosphor", "tabler", "heroicons"},
		Aliases:     []string{"icons", "icon", "asset", "asset-dna", "media", "visuals"},
		UIEssential: true,
	},
	{
		Key:         "arch",
		Filename:    "arch.md",
		Title:       "Architecture",
		Summary:     "Tech stack, file/folder map, routes/pages, state flow, data models, and API contracts",
		Priority:    2,
		Keywords:    []string{"arch", "architecture", "stack", "structure", "schema", "database", "model", "models", "api", "endpoint", "route", "routes", "state", "backend", "frontend", "refactor", "module", "folder"},
		Aliases:     []string{"architecture", "system", "stack"},
		UIEssential: true,
	},
	{
		Key:         "practices",
		Filename:    "practices.md",
		Title:       "Best Practices",
		Summary:     "Stack conventions, accessibility, contrast, responsiveness, security, and performance guardrails",
		Priority:    5,
		Keywords:    []string{"practice", "practices", "best", "standard", "standards", "a11y", "accessibility", "wcag", "contrast", "security", "performance", "seo", "responsive", "convention", "conventions", "quality", "audit", "lint"},
		Aliases:     []string{"best-practices", "bestpractices", "standards", "guidelines"},
		UIEssential: true,
	},
	{
		Key:         "deliverables",
		Filename:    "deliverables.md",
		Title:       "Deliverables & QA",
		Summary:     "Concrete screens, interactive flows, edge states, and acceptance checklist",
		Priority:    4,
		Keywords:    []string{"deliverable", "deliverables", "screen", "screens", "page", "pages", "feature", "features", "acceptance", "checklist", "milestone", "done", "verify", "qa", "test", "ship", "release"},
		Aliases:     []string{"deliverable", "checklist", "acceptance", "milestones"},
		UIEssential: true,
	},
	{
		Key:         "notes",
		Filename:    "notes.md",
		Title:       "Project Notes & Decisions",
		Summary:     "Working engineering/design notes, decision records (ADRs), trade-offs, and open questions",
		Priority:    7,
		Keywords:    []string{"note", "notes", "decision", "decisions", "adr", "tradeoff", "question", "questions", "todo", "idea", "ideas", "log", "journal"},
		Aliases:     []string{"note", "decisions", "adr", "journal"},
		UIEssential: false,
	},
}

// Specs returns all canonical Project Brain document specs in display order.
func Specs() []DocSpec {
	out := make([]DocSpec, len(docSpecs))
	copy(out, docSpecs)
	return out
}

// NormalizeKey resolves a doc key, filename, or alias to its canonical key.
func NormalizeKey(raw string) (string, bool) {
	k := strings.ToLower(strings.TrimSpace(raw))
	k = strings.TrimPrefix(k, ".spinui/")
	k = strings.TrimPrefix(k, "spinui/")
	k = strings.TrimSuffix(k, ".md")
	k = strings.ReplaceAll(k, "_", "-")
	for _, s := range docSpecs {
		if k == s.Key {
			return s.Key, true
		}
		for _, a := range s.Aliases {
			if k == a {
				return s.Key, true
			}
		}
	}
	return "", false
}

// FindSpec looks up a DocSpec by canonical key, filename, or alias.
func FindSpec(raw string) (DocSpec, bool) {
	key, ok := NormalizeKey(raw)
	if !ok {
		return DocSpec{}, false
	}
	for _, s := range docSpecs {
		if s.Key == key {
			return s, true
		}
	}
	return DocSpec{}, false
}

// ValidKeys returns the canonical document keys in order.
func ValidKeys() []string {
	keys := make([]string, len(docSpecs))
	for i, s := range docSpecs {
		keys[i] = s.Key
	}
	return keys
}

// DocPath returns the absolute path for a canonical brain document inside projectAbs.
func DocPath(projectAbs string, spec DocSpec) string {
	return filepath.Join(projectAbs, DirName, spec.Filename)
}

// docPath is DocPath for reading and writing: a doc still kept under an old
// name (icons.md before assets.md) moves to its current name first.
func docPath(projectAbs string, spec DocSpec) string {
	abs := DocPath(projectAbs, spec)
	for _, old := range spec.Legacy {
		if _, err := os.Stat(abs); err == nil {
			break
		}
		oldAbs := filepath.Join(projectAbs, DirName, old)
		if info, err := os.Stat(oldAbs); err == nil && !info.IsDir() {
			_ = os.Rename(oldAbs, abs)
		}
	}
	return abs
}

var (
	headingRe  = regexp.MustCompile(`(?m)^#{1,3}\s+(.+)$`)
	checkboxRe = regexp.MustCompile(`(?m)^\s*[-*]\s+\[([ xX])\]\s+`)
)

func inspectDoc(spec DocSpec, abs string) Doc {
	d := Doc{Spec: spec}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		return d
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return d
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return d
	}
	d.Exists = true
	d.Content = text
	d.Bytes = len(data)
	d.Lines = strings.Count(text, "\n") + 1
	d.UpdatedAt = info.ModTime().UTC().Format(time.RFC3339)

	for _, m := range headingRe.FindAllStringSubmatch(text, 8) {
		h := strings.TrimSpace(m[1])
		if h != "" {
			d.Headings = append(d.Headings, h)
		}
	}
	for _, m := range checkboxRe.FindAllStringSubmatch(text, -1) {
		d.ChecklistTotal++
		if m[1] == "x" || m[1] == "X" {
			d.ChecklistDone++
		}
	}
	return d
}

// LoadAll returns the current state of every canonical Project Brain doc.
func LoadAll(projectAbs string) []Doc {
	out := make([]Doc, 0, len(docSpecs))
	if strings.TrimSpace(projectAbs) == "" {
		for _, s := range docSpecs {
			out = append(out, Doc{Spec: s})
		}
		return out
	}
	for _, s := range docSpecs {
		out = append(out, inspectDoc(s, docPath(projectAbs, s)))
	}
	return out
}

// Read reads one Project Brain doc by key/alias.
func Read(projectAbs, key string) (Doc, error) {
	spec, ok := FindSpec(key)
	if !ok {
		return Doc{}, fmt.Errorf("unknown project brain doc %q (valid: %s)", key, strings.Join(ValidKeys(), ", "))
	}
	if strings.TrimSpace(projectAbs) == "" {
		return Doc{Spec: spec}, fmt.Errorf("no active project")
	}
	return inspectDoc(spec, docPath(projectAbs, spec)), nil
}

// Write atomically writes a Project Brain document inside <project>/.spinui/.
func Write(projectAbs, key, content string) (Doc, error) {
	spec, ok := FindSpec(key)
	if !ok {
		return Doc{}, fmt.Errorf("unknown project brain doc %q (valid: %s)", key, strings.Join(ValidKeys(), ", "))
	}
	if strings.TrimSpace(projectAbs) == "" {
		return Doc{}, fmt.Errorf("no active project")
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return Doc{}, fmt.Errorf("content cannot be empty")
	}
	content += "\n"

	dir := filepath.Join(projectAbs, DirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Doc{}, err
	}
	abs := docPath(projectAbs, spec)
	tmp, err := os.CreateTemp(dir, ".brain-tmp-*")
	if err != nil {
		return Doc{}, err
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
		return Doc{}, err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return Doc{}, err
	}
	if err := tmp.Close(); err != nil {
		return Doc{}, err
	}
	if err := os.Rename(tmpPath, abs); err != nil {
		return Doc{}, err
	}
	cleanup = false
	return inspectDoc(spec, abs), nil
}

// Append adds markdown content to the end of a Project Brain document (creating
// it if it does not exist yet).
func Append(projectAbs, key, content string) (Doc, error) {
	spec, ok := FindSpec(key)
	if !ok {
		return Doc{}, fmt.Errorf("unknown project brain doc %q (valid: %s)", key, strings.Join(ValidKeys(), ", "))
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return Doc{}, fmt.Errorf("content cannot be empty")
	}
	existing, err := Read(projectAbs, spec.Key)
	if err != nil {
		return Doc{}, err
	}
	combined := content
	if existing.Exists && existing.Content != "" {
		combined = existing.Content + "\n\n" + content
	}
	return Write(projectAbs, spec.Key, combined)
}

// Delete removes one Project Brain document if present.
func Delete(projectAbs, key string) error {
	spec, ok := FindSpec(key)
	if !ok {
		return fmt.Errorf("unknown project brain doc %q (valid: %s)", key, strings.Join(ValidKeys(), ", "))
	}
	if strings.TrimSpace(projectAbs) == "" {
		return fmt.Errorf("no active project")
	}
	err := os.Remove(docPath(projectAbs, spec))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// StatusMarkdown formats a human- and agent-readable inventory of .spinui/.
func StatusMarkdown(projectAbs string, skillNames []string) string {
	docs := LoadAll(projectAbs)
	var b strings.Builder
	b.WriteString("# Project Brain (.spinui/)\n\n")
	b.WriteString(purposeLine + "\n\n")
	filled := 0
	for _, d := range docs {
		if d.Exists {
			filled++
		}
	}
	fmt.Fprintf(&b, "%d of %d brain docs present.\n\n", filled, len(docs))
	b.WriteString("| Doc | File | Status | Details |\n")
	b.WriteString("|-----|------|--------|---------|\n")
	for _, d := range docs {
		status := "empty"
		detail := d.Spec.Summary
		if d.Exists {
			status = fmt.Sprintf("ready (%d lines)", d.Lines)
			var parts []string
			if d.ChecklistTotal > 0 {
				parts = append(parts, fmt.Sprintf("%d/%d checked", d.ChecklistDone, d.ChecklistTotal))
			}
			if len(d.Headings) > 0 {
				limit := len(d.Headings)
				if limit > 3 {
					limit = 3
				}
				parts = append(parts, strings.Join(d.Headings[:limit], " · "))
			}
			if len(parts) > 0 {
				detail = strings.Join(parts, " — ")
			}
		}
		fmt.Fprintf(&b, "| `%s` | `.spinui/%s` | %s | %s |\n", d.Spec.Key, d.Spec.Filename, status, detail)
	}
	if len(skillNames) > 0 {
		fmt.Fprintf(&b, "\nProject skills (`.spinui/skills/`): %s\n", strings.Join(skillNames, ", "))
	}
	return strings.TrimRight(b.String(), "\n")
}

// purposeLine says what the brain is for, wherever it's summarised.
const purposeLine = "SpinUI is an agentic harness for spinning up great UI, and every doc in `.spinui/` serves that: the context and research say what to build and for whom, the design DNA and asset DNA say how it looks, and the architecture, practices and deliverables keep it working, accessible and fast."

// Digest budget limits keep the system prompt rich yet compact.
const (
	maxDigestBytes       = 14 * 1024
	defaultDocCapBytes   = 2600
	boostedDocCapBytes   = 4200
	referenceDocCapBytes = 1600
)

// Digest renders a smart, task-aware, token-budgeted system prompt section
// summarizing the project's .spinui/ brain. Returns "" when no brain docs exist.
func Digest(projectAbs, task string) string {
	if strings.TrimSpace(projectAbs) == "" {
		return ""
	}
	docs := LoadAll(projectAbs)
	var present []Doc
	for _, d := range docs {
		if d.Exists {
			present = append(present, d)
		}
	}
	if len(present) == 0 {
		return ""
	}

	taskTokens := tokenize(task)

	type scoredDoc struct {
		doc     Doc
		boosted bool
		score   int
	}
	scored := make([]scoredDoc, 0, len(present))
	for _, d := range present {
		hits := keywordHits(taskTokens, d.Spec.Keywords)
		scored = append(scored, scoredDoc{
			doc:     d,
			boosted: hits > 0,
			score:   hits*10 - d.Spec.Priority,
		})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].boosted != scored[j].boosted {
			return scored[i].boosted
		}
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].doc.Spec.Priority < scored[j].doc.Spec.Priority
	})

	var b strings.Builder
	b.WriteString("## Project Brain (.spinui/)\n")
	b.WriteString(purposeLine + " Follow these locked decisions instead of reinventing them, and keep them updated via `project_brain` as the project evolves.\n\n")

	// Always include a compact index so every doc is discoverable even if truncated.
	b.WriteString("Available docs:\n")
	for _, d := range present {
		line := fmt.Sprintf("- `.spinui/%s` (%s, %d lines", d.Spec.Filename, d.Spec.Title, d.Lines)
		if d.ChecklistTotal > 0 {
			line += fmt.Sprintf(", %d/%d deliverables done", d.ChecklistDone, d.ChecklistTotal)
		}
		line += ")"
		if len(d.Headings) > 0 {
			limit := len(d.Headings)
			if limit > 4 {
				limit = 4
			}
			line += ": " + strings.Join(d.Headings[:limit], " / ")
		}
		b.WriteString(line + "\n")
	}

	remaining := maxDigestBytes - b.Len()
	for _, sd := range scored {
		if remaining < 240 {
			break
		}
		d := sd.doc
		capBytes := defaultDocCapBytes
		if sd.boosted {
			capBytes = boostedDocCapBytes
		} else if d.Spec.Priority >= 6 {
			capBytes = referenceDocCapBytes
		}
		if capBytes > remaining {
			capBytes = remaining
		}
		body := d.Content
		truncated := false
		if len(body) > capBytes {
			cut := capBytes
			if nl := strings.LastIndex(body[:cut], "\n"); nl > capBytes/2 {
				cut = nl
			}
			body = strings.TrimRight(body[:cut], "\n ")
			truncated = true
		}

		header := fmt.Sprintf("\n### .spinui/%s — %s\n", d.Spec.Filename, d.Spec.Title)
		b.WriteString(header)
		b.WriteString(body)
		if truncated {
			fmt.Fprintf(&b, "\n… [truncated — call `project_brain(action=\"read\", doc=%q)` for full text]", d.Spec.Key)
		}
		b.WriteString("\n")
		remaining = maxDigestBytes - b.Len()
	}

	return strings.TrimSpace(b.String())
}

func tokenize(s string) map[string]bool {
	out := map[string]bool{}
	s = strings.ToLower(s)
	word := strings.Builder{}
	flush := func() {
		if word.Len() >= 2 {
			out[word.String()] = true
		}
		word.Reset()
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			word.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

func keywordHits(tokens map[string]bool, keywords []string) int {
	if len(tokens) == 0 {
		return 0
	}
	hits := 0
	for _, kw := range keywords {
		if tokens[kw] {
			hits++
		}
	}
	return hits
}
