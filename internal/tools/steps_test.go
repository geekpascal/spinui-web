package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"spinui/internal/steps"
)

// A tool that takes a minute or more says what it's doing as it works, so
// the chat and the terminal have more to show than a spinner.
func TestLongToolsReportTheirSteps(t *testing.T) {
	needPageBrowser(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := func(body string) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><title>Kiln</title><meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="/site.css"></head><body>%s</body></html>`, body)
		}
		switch r.URL.Path {
		case "/":
			page(`<section class="hero"><h1>Kiln</h1><p>Cups, made by hand.</p><a href="/shop">Shop</a></section><section class="work"><h2>Work</h2></section>`)
		case "/shop":
			page(`<section class="hero"><h1>Shop</h1></section>`)
		case "/site.css":
			w.Header().Set("Content-Type", "text/css")
			// The page doesn't load the picture: only following the
			// stylesheet finds it.
			fmt.Fprint(w, `body { margin: 0; font: 17px/1.6 Georgia, serif } section { padding: 60px 24px; min-height: 600px } h1 { font-size: 56px }
a { color: #222 } a:hover { color: #e2470d } .sold-out { background: url("/sold-out.svg") }`)
		case "/sold-out.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) }))
	t.Cleanup(broken.Close)
	cloneAsPublic(t, site, broken)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), `<!doctype html><title>Ada</title><section id="top"><h1>Hi, I'm Ada</h1></section>`)

	cases := []struct {
		name, tool string
		args       map[string]any
		fails      bool
		want       []string
	}{
		{"design", "take_design", map[string]any{"url": site.URL}, false, []string{
			`Scrolled through it at desktop size \(2 files\)`,
			`Read its colours, fonts, sizes and icons`,
			`Took pictures of its sections`,
			`Found 1 part that reacts to the pointer`,
			`Scrolled through it at phone size \(2 files\)`,
			`Downloaded the rest \(3 files\)`,
			`Wrote the design kit`,
		}},
		{"copy", "clone_site", map[string]any{"url": site.URL, "into": "app/copy", "pages": 2}, false, []string{
			`Scrolled through it at desktop size \(2 files\)`,
			`Scrolled through it at phone size \(2 files\)`,
			`Opened its other pages \(2 pages, 3 files\)`,
			`Downloaded the rest \(4 files\)`,
			`Wrote the copy \(4 files\)`,
			`Compared the copy with the original at desktop size`,
			`Compared the copy with the original at phone size`,
		}},
		{"compare", "compare_design", map[string]any{"reference": site.URL, "path": "index.html"}, false, []string{
			`Compared them at desktop size \(\d+ differences?\)`,
			`Compared them at phone size \(\d+ differences?\)`,
		}},
		// One that fails ends on the step it was at.
		{"broken", "take_design", map[string]any{"url": broken.URL}, true, []string{`Scrolling through it at desktop size`}},
	}
	var wg sync.WaitGroup
	for _, c := range cases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var done []string
			doing := "" // what the step going on last said
			ctx, end := steps.Listen(context.Background(), func(u steps.Update) {
				if u.Going {
					doing = u.Text
					return
				}
				if doing == "" {
					t.Errorf("%s: %q ended without having begun", c.name, u.Text)
				}
				doing = ""
				line := u.Text
				if u.Count != "" {
					line += " (" + u.Count + ")"
				}
				done = append(done, line)
			})
			args, _ := json.Marshal(c.args)
			res := r.RunContext(ctx, c.tool, string(args))
			end()
			if (res.Error != "") != c.fails {
				t.Errorf("%s: error %q", c.name, res.Error)
			}
			if !slices.EqualFunc(done, c.want, func(got, want string) bool { return regexp.MustCompile("^" + want + "$").MatchString(got) }) {
				t.Errorf("%s reported the steps\n  %s\nwant\n  %s", c.name, strings.Join(done, "\n  "), strings.Join(c.want, "\n  "))
			}
		}()
	}
	wg.Wait()
}
