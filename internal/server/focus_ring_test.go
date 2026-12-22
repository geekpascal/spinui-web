package server

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

var (
	cssCommentRE = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRuleRE    = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	// A button's fill, or a colour that no theme changes.
	notAFocusColourRE = regexp.MustCompile(`var\(--(accent|primary|blue)\s*[,)]|#[0-9a-fA-F]{3,8}\b|\b(rgba?|hsla?)\(`)
)

// What shows where the keyboard is, an outline, a border or a ring, is drawn
// in --focus-ring, which stands out in every colour theme. --accent is each
// theme's button fill, a dark grey in Dracula and One Dark Pro, where a
// focused field looked like any other; a fixed blue ignores the theme.
func TestFocusStylesUseTheFocusRing(t *testing.T) {
	t.Parallel()
	files, err := fs.Glob(webFS, "web/css/*.css")
	if err != nil || len(files) == 0 {
		t.Fatalf("no stylesheets to read: %v", err)
	}
	drawn := 0
	for _, file := range files {
		data, err := webFS.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// Comments go, their lines stay, so the line numbers are the file's.
		css := cssCommentRE.ReplaceAllStringFunc(string(data), func(c string) string {
			return strings.Repeat("\n", strings.Count(c, "\n"))
		})
		for _, m := range cssRuleRE.FindAllStringSubmatchIndex(css, -1) {
			selector := strings.Join(strings.Fields(css[m[2]:m[3]]), " ")
			if !strings.Contains(selector, ":focus") {
				continue
			}
			at := m[4]
			for _, decl := range strings.SplitAfter(css[m[4]:m[5]], ";") {
				start := at + len(decl) - len(strings.TrimLeft(decl, " \t\r\n"))
				at += len(decl)
				property, value, ok := strings.Cut(strings.TrimRight(strings.TrimSpace(decl), ";"), ":")
				if !ok || !marksFocus(strings.TrimSpace(property), selector) {
					continue
				}
				if strings.Contains(value, "var(--focus-ring)") {
					drawn++
				}
				if notAFocusColourRE.MatchString(value) {
					t.Errorf("%s:%d: %s has %s:%s, want var(--focus-ring)",
						strings.TrimPrefix(file, "web/"), 1+strings.Count(css[:start], "\n"), selector, strings.TrimSpace(property), value)
				}
			}
		}
	}
	if drawn == 0 {
		t.Error("no focus style uses --focus-ring: the stylesheets weren't read as they should be")
	}
}

// marksFocus reports whether property is one a focus style shows itself
// with. A drag handle has no outline: its line is a background.
func marksFocus(property, selector string) bool {
	return property == "outline" || property == "outline-color" || property == "box-shadow" ||
		strings.HasPrefix(property, "border") ||
		strings.HasPrefix(property, "background") && strings.Contains(selector, "::after")
}
