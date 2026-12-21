package browser

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// Pages that open the browser's own dialogs.
var dialogPages = map[string]string{
	"/welcome.html": head + `</head><body><h1>Shop</h1><script>alert("Welcome back"); document.querySelector("h1").textContent = "Open shop";</script></body></html>`,

	"/trips.html": head + `</head><body><h1>Trips</h1>
		<button id="save">Save</button> <button id="delete">Delete</button> <button id="name">Rename</button> <a id="leave" href="/welcome.html">Shop</a>
		<select id="sort" aria-label="Sort"><option>Date</option><option>Price</option></select>
		<script>
		const say = (s) => { document.querySelector("h1").textContent = s; };
		document.querySelector("#save").onclick = () => { alert("Saved"); say("Trip saved"); };
		document.querySelector("#delete").onclick = () => say(confirm("Delete this trip?") ? "Trip deleted" : "Trip kept");
		document.querySelector("#name").onclick = () => say("Now called " + prompt("New name?", "Lisbon"));
		document.querySelector("#sort").onchange = (e) => { alert("Sorted"); say("By " + e.target.value); };
		addEventListener("beforeunload", (e) => e.preventDefault());
		</script></body></html>`,
}

func dialogServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := dialogPages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A dialog nobody answers stops the page: these checks used to fail after a
// minute with "context deadline exceeded".
func TestCheckAnswersDialogs(t *testing.T) {
	needBrowser(t)
	srv := dialogServer(t)
	for _, tc := range []struct {
		name, page string
		action     *Action
		h1         string
		want       []Dialog
	}{
		{"alert on load", "/welcome.html", nil, "Open shop", []Dialog{{Kind: "alert", Message: "Welcome back"}}},
		{"alert from a click", "/trips.html", &Action{Do: "click", Selector: "#save"}, "Trip saved", []Dialog{{Kind: "alert", Message: "Saved"}}},
		{"alert from a choice", "/trips.html", &Action{Do: "select", Selector: "#sort", Text: "Price"}, "By Price", []Dialog{{Kind: "alert", Message: "Sorted"}}},
		{"confirm", "/trips.html", &Action{Do: "click", Selector: "#delete"}, "Trip deleted", []Dialog{{Kind: "confirm", Message: "Delete this trip?"}}},
		{"prompt", "/trips.html", &Action{Do: "click", Selector: "#name"}, "Now called Lisbon", []Dialog{{Kind: "prompt", Message: "New name?", Answer: "Lisbon"}}},
		{"leaving", "/trips.html", &Action{Do: "click", Selector: "#leave"}, "Open shop", []Dialog{{Kind: "beforeunload"}, {Kind: "alert", Message: "Welcome back"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var opts Options
			if tc.action != nil {
				opts.Actions = []Action{*tc.action}
			}
			rep := checkWith(t, srv.URL+tc.page, opts, Desktop)
			v := rep.Views[0]
			if !strings.Contains(v.Outline, "h1: "+tc.h1+";") {
				t.Errorf("the page should go on as if OK was pressed, to %q: %q", tc.h1, v.Outline)
			}
			if !slices.Equal(v.Dialogs, tc.want) {
				t.Errorf("dialogs %+v, want %+v", v.Dialogs, tc.want)
			}
			if len(rep.Problems) != 0 {
				t.Errorf("a dialog isn't a problem, got:%s", dump(rep))
			}
		})
	}
}

// The other tools that open a page wait on a dialog the same way.
func TestLooksShotsAndCopiesAnswerDialogs(t *testing.T) {
	needBrowser(t)
	srv := dialogServer(t)
	t.Run("look", func(t *testing.T) {
		look, err := lookAt(t, srv.URL+"/welcome.html", LookOptions{Dial: dialOnly(srv), Views: []Viewport{Desktop}})
		if err != nil || look.Design == nil || len(look.Design.Headings) == 0 {
			t.Errorf("look: %+v, %v", look, err)
		}
	})
	t.Run("shot", func(t *testing.T) {
		if img, _, err := ElementShot(t.Context(), srv.URL+"/welcome.html", Desktop, "h1", 1, PageLook{}); err != nil || len(img) == 0 {
			t.Errorf("shot: %d bytes, %v", len(img), err)
		}
	})
	t.Run("copy", func(t *testing.T) {
		m, err := MirrorSite(t.Context(), srv.URL+"/welcome.html", MirrorOptions{Dial: dialOnly(srv), MaxPages: 1})
		if err != nil || len(m.Files) == 0 {
			t.Errorf("copy: %+v, %v", m, err)
		}
	})
}
