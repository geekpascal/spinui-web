package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"spinui/internal/steps"
)

// The count of files goes up while a slow page opens and while the rest is
// downloaded, and never past what the copy ends up with: a file named under
// two addresses counts once.
func TestMirrorCountsItsFilesAsTheyCome(t *testing.T) {
	needBrowser(t)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		svg := func(after time.Duration) {
			time.Sleep(after)
			w.Header().Set("Content-Type", "image/svg+xml")
			fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><title>%s</title></svg>`, r.URL.Path)
		}
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<!doctype html><title>Slow</title><link rel="stylesheet" href="/site.css"><h1>Slow</h1><img src="/slow.svg">`)
		case "/site.css":
			w.Header().Set("Content-Type", "text/css")
			fmt.Fprint(w, `.a { background: url("/a.svg?v=1") } .b { background: url("/a.svg?v=2") } .c { background: url("/a.svg?v=3") } .d { background: url("/d.svg") }`)
		case "/slow.svg":
			svg(3 * time.Second)
		case "/a.svg":
			svg(1200 * time.Millisecond)
		case "/d.svg":
			svg(2400 * time.Millisecond)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(site.Close)

	var said []string
	most := 0 // the step's highest count so far
	ctx, end := steps.Listen(t.Context(), func(u steps.Update) {
		n := 0
		fmt.Sscanf(u.Count, "%d file", &n)
		if n < most {
			t.Errorf("%q: %d files after %d", u.Text, n, most)
		}
		most = n
		if !u.Going {
			most = 0
		}
		if u.Count != "" {
			said = append(said, fmt.Sprintf("%s: %s", u.Text, u.Count))
		}
	})
	m, err := MirrorSite(ctx, site.URL+"/", MirrorOptions{Dial: dialOnly(site)})
	end()
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 5 {
		t.Fatalf("the copy has %d files, want 5", len(m.Files))
	}
	got := strings.Join(said, "\n")
	for _, want := range []string{
		"Opening it at desktop size: 2 files",
		"Scrolled through it at desktop size: 3 files",
		"Downloading the rest: 4 files",
		"Downloaded the rest: 5 files",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("it never said %q; it said\n%s", want, got)
		}
	}
}
