package tools

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareDesignComparesTheProjectsPageWithTheSite(t *testing.T) {
	needPageBrowser(t)
	site := designSite(t)
	cloneAsPublic(t, site)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	// The project's own words in the site's style, but with its heading
	// in another font and colour.
	put(t, filepath.Join(root, "index.html"), `<!doctype html><html><head><meta charset="utf-8"><title>Ada</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>body { margin: 0; background: #f6f1e7; color: #222; font: 17px/1.6 Georgia, serif }
#top { padding: 80px 24px } h1 { font: 700 56px/1.6 "Courier New", monospace; margin: 0; color: #1d4ed8 }</style>
</head><body><section id="top"><h1>Hi, I'm Ada</h1><p>I make small tools.</p></section></body></html>`)

	res := run(t, r, "compare_design", map[string]any{
		"reference": site.URL,
		"parts":     []any{map[string]any{"name": "hero", "reference": "section.hero", "page": "#top"}},
		"size":      "desktop",
	})
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	for _, want := range []string{
		"Compared index.html with " + site.URL,
		"hero (reference section.hero ↔ page #top): ",
		"heading text (\"Calm things,\" → \"Hi, I'm Ada\"): font ",
		"colour #222222 → #1d4ed8",
		"same: body text: ",
		"Fix these in the project's own styling",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("the result lacks %q:\n%s", want, res.Output)
		}
	}
	if len(res.Images) != 2 || !strings.HasPrefix(res.Images[0].Path, "the reference, hero") || !strings.HasPrefix(res.Images[1].Path, "your page, hero") {
		t.Errorf("images: %+v", res.Images)
	}
}

func TestCompareDesignChecksItsArguments(t *testing.T) {
	_, r := outsideSetup(t)
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{}, "reference is required"},
		{map[string]any{"reference": "http://127.0.0.1:9/"}, "must be a public website"},
		{map[string]any{"reference": "https://example.com", "parts": []any{map[string]any{"reference": ".hero"}}}, "needs both reference and page"},
	} {
		res := run(t, r, "compare_design", c.args)
		if !strings.Contains(res.Error, c.want) {
			t.Errorf("%v: got %q, want %q", c.args, res.Error, c.want)
		}
	}
}
