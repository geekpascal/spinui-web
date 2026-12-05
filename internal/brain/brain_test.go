package brain

import (
	"strings"
	"testing"
)

func TestNormalizeKeyAndFindSpec(t *testing.T) {
	cases := map[string]string{
		"context":         "context",
		".spinui/arch.md": "arch",
		"architecture":    "arch",
		"best-practices":  "practices",
		"best_practices":  "practices",
		"design-system":   "design",
		"assets":          "assets",
		"icons":           "assets",
		"icons.md":        "assets",
		"deliverable":     "deliverables",
		"decisions":       "notes",
		"references":      "research",
	}
	for in, want := range cases {
		got, ok := NormalizeKey(in)
		if !ok || got != want {
			t.Errorf("NormalizeKey(%q) = (%q, %v), want (%q, true)", in, got, ok, want)
		}
		spec, ok := FindSpec(in)
		if !ok || spec.Key != want {
			t.Errorf("FindSpec(%q) = (%+v, %v), want key %q", in, spec, ok, want)
		}
	}
	if _, ok := NormalizeKey("nonexistent"); ok {
		t.Error("expected nonexistent key to fail normalization")
	}
}

func TestWriteReadAppendDeleteAndChecklists(t *testing.T) {
	dir := t.TempDir()

	// Empty project produces empty digest.
	if got := Digest(dir, "build a dashboard"); got != "" {
		t.Fatalf("expected empty digest for empty project, got %q", got)
	}

	content := "# Deliverables\n\n## Screens\n- [x] Landing page\n- [ ] Settings modal\n- [x] Dark mode\n"
	doc, err := Write(dir, "deliverables", content)
	if err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if !doc.Exists || doc.ChecklistDone != 2 || doc.ChecklistTotal != 3 {
		t.Fatalf("unexpected doc metadata: %+v", doc)
	}
	if len(doc.Headings) < 2 {
		t.Fatalf("expected headings extracted, got %v", doc.Headings)
	}

	appended, err := Append(dir, "deliverables", "- [ ] Mobile drawer")
	if err != nil {
		t.Fatalf("Append failed: %v", err)
	}
	if appended.ChecklistDone != 2 || appended.ChecklistTotal != 4 {
		t.Fatalf("expected 2/4 checklist items after append, got %d/%d", appended.ChecklistDone, appended.ChecklistTotal)
	}

	readBack, err := Read(dir, "deliverables")
	if err != nil || !readBack.Exists || !strings.Contains(readBack.Content, "Mobile drawer") {
		t.Fatalf("Read mismatch: %+v, %v", readBack, err)
	}

	if err := Delete(dir, "deliverables"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	afterDel, err := Read(dir, "deliverables")
	if err != nil || afterDel.Exists {
		t.Fatalf("expected doc deleted, got exists=%v err=%v", afterDel.Exists, err)
	}
}

func TestDigestPrioritizesTaskAndCapsBudget(t *testing.T) {
	dir := t.TempDir()

	if _, err := Write(dir, "design", "# Design DNA\n- Primary: 221 83% 53%\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := Write(dir, "icons", "# Icons\n- Library: Phosphor\n- Home: ph-house\n"); err != nil {
		t.Fatal(err)
	}
	// Oversized research doc to exercise truncation and task-boosting.
	bigResearch := "# Research\n" + strings.Repeat("Verified API endpoint and UX benchmark detail line.\n", 200)
	if _, err := Write(dir, "research", bigResearch); err != nil {
		t.Fatal(err)
	}

	// Asking about icons should boost icons ahead of research and include the index.
	digest := Digest(dir, "fix broken icons and avatar images")
	if !strings.Contains(digest, "## Project Brain (.spinui/)") {
		t.Fatalf("missing brain header:\n%s", digest)
	}
	if !strings.Contains(digest, ".spinui/assets.md") || !strings.Contains(digest, "Phosphor") {
		t.Fatalf("missing icons content:\n%s", digest)
	}
	if !strings.Contains(digest, "[truncated — call `project_brain(action=\"read\", doc=\"research\")`") {
		t.Fatalf("expected oversized research doc to be truncated with read hint:\n%s", digest)
	}
	if len(digest) > maxDigestBytes+512 {
		t.Fatalf("digest exceeded budget: %d bytes", len(digest))
	}

	// Asking specifically about research should place research before icons.
	researchDigest := Digest(dir, "review competitor research and brand references")
	idxResearch := strings.Index(researchDigest, "### .spinui/research.md")
	idxIcons := strings.Index(researchDigest, "### .spinui/assets.md")
	if idxResearch < 0 || idxIcons < 0 || idxResearch > idxIcons {
		t.Fatalf("expected research boosted ahead of icons (research=%d, icons=%d)", idxResearch, idxIcons)
	}
}

func TestTemplatesAndScaffoldGuide(t *testing.T) {
	for _, spec := range Specs() {
		tmpl, err := Template(spec.Key)
		if err != nil || strings.TrimSpace(tmpl) == "" {
			t.Errorf("Template(%q) failed: %v", spec.Key, err)
		}
	}
	all, err := Template("all")
	if err != nil || !strings.Contains(all, "Design & UI DNA") || !strings.Contains(all, "# Asset DNA —") || !strings.Contains(all, "## Icon System") {
		t.Fatalf("Template(all) missing expected sections: %v", err)
	}

	dir := t.TempDir()
	_, _ = Write(dir, "design", "# Design\nLocked palette")
	guide := ScaffoldGuide(dir, "Pulse", "web-ui")
	if !strings.Contains(guide, "[x] **`.spinui/design.md`**") || !strings.Contains(guide, "[ ] **`.spinui/assets.md`**") {
		t.Fatalf("unexpected scaffold guide:\n%s", guide)
	}
	status := StatusMarkdown(dir, []string{"brand-kit"})
	if !strings.Contains(status, "1 of 8 brain docs present") || !strings.Contains(status, "brand-kit") {
		t.Fatalf("unexpected status:\n%s", status)
	}
}
