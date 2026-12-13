package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// Every request carries the digest, so one skill with a page-long description
// can't take it over.
func TestSkillsDigestShortensLongDescriptions(t *testing.T) {
	config := t.TempDir()
	t.Setenv("SPINUI_CONFIG_DIR", config)
	t.Setenv("SPINUI_DATA_DIR", t.TempDir())
	for name, desc := range map[string]string{
		"tidy": "Tidy a kitchen.",
		"long": "Prune roses — " + strings.Repeat("and then some more words ", 60),
	} {
		dir := filepath.Join(config, "skills", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: "+desc+"\n---\n\nDo it.\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := NewRegistry("digest-test")
	if err != nil {
		t.Fatal(err)
	}
	line := func(digest string) string {
		for _, l := range strings.Split(digest, "\n") {
			if strings.HasPrefix(l, "- `long`") {
				return l
			}
		}
		t.Fatalf("no line for the skill:\n%s", digest)
		return ""
	}

	digest, _ := reg.SkillsDigestForTask("sort the mail")
	if l := line(digest); len(l) > listedDescChars+40 || !strings.HasSuffix(l, "…") || !strings.Contains(l, "Prune roses") {
		t.Errorf("listed skill's line is %d long: %s", len(l), l)
	}
	if !strings.Contains(digest, ": Tidy a kitchen.\n") {
		t.Errorf("a short description was changed:\n%s", digest)
	}
	matched, _ := reg.SkillsDigestForTask("prune the roses")
	if l := line(matched); !strings.Contains(matched, "### Matched") || len(l) <= listedDescChars || len(l) > matchedDescChars+40 {
		t.Errorf("matched skill's line is %d long, want more than a listed one's: %s", len(l), l)
	}
}

func TestShortTextEndsAtAWord(t *testing.T) {
	for _, c := range []struct {
		in   string
		max  int
		want string
	}{
		{"short", 10, "short"},
		{"one two three", 9, "one two…"},
		{"one two, three", 9, "one two…"},
		{strings.Repeat("é", 12), 10, strings.Repeat("é", 10) + "…"},
	} {
		got := shortText(c.in, c.max)
		if got != c.want || !utf8.ValidString(got) {
			t.Errorf("shortText(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}
