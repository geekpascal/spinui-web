package tools

import (
	"path/filepath"
	"strings"
	"testing"

	"spinui/internal/browser"
)

func TestCheckOptions(t *testing.T) {
	opts, err := checkOptions(map[string]any{
		"dark":     "true",
		"selector": " #pricing ",
		"actions": []any{
			map[string]any{"do": "tap", "selector": ".menu-toggle"},
			map[string]any{"do": "Fill", "selector": "#email", "text": "ana@example.com"},
			map[string]any{"do": "choose", "selector": "#class", "text": "Yoga"},
			map[string]any{"do": "key", "text": "esc"},
			map[string]any{"do": "wait", "ms": 60000},
			map[string]any{"do": "scroll", "selector": "footer"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Dark || opts.Selector != "#pricing" {
		t.Errorf("dark and selector: %+v", opts)
	}
	want := []browser.Action{
		{Do: "click", Selector: ".menu-toggle"},
		{Do: "type", Selector: "#email", Text: "ana@example.com"},
		{Do: "select", Selector: "#class", Text: "Yoga"},
		{Do: "press", Text: "Escape"},
		{Do: "wait", Ms: 5000},
		{Do: "scroll_to", Selector: "footer"},
	}
	for i, a := range opts.Actions {
		if a != want[i] {
			t.Errorf("action %d = %+v, want %+v", i+1, a, want[i])
		}
	}

	// A model that sends the list as JSON text.
	if opts, err := checkOptions(map[string]any{"actions": `[{"do":"hover","selector":".card"}]`}); err != nil || len(opts.Actions) != 1 {
		t.Errorf("actions as text: %+v, %v", opts, err)
	}

	for args, wantErr := range map[string]string{
		`[{"do":"click"}]`:                                                          "action 1 (click) needs selector",
		`[{"do":"type","selector":"#q"}]`:                                           "action 1 (type) needs text",
		`[{"do":"select","text":"Yoga"}]`:                                           "action 1 (select) needs selector",
		`[{"do":"select","selector":"#q","text":" "}]`:                              "action 1 (select) needs text: the option to choose",
		`[{"do":"press","text":"F13 key"}]`:                                         "action 1 (press) needs text: the key to press",
		`[{"do":"drag","selector":"#a"}]`:                                           `do must be click, hover, type, select, press, scroll_to or wait (got "drag")`,
		`{"do":"click","selector":".menu"}`:                                         "actions must be a list of steps",
		`[{"do":"wait"},` + strings.Repeat(`{"do":"wait"},`, 10) + `{"do":"wait"}]`: "at most 10 actions",
	} {
		if _, err := checkOptions(map[string]any{"actions": args}); err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("actions %s: got %v, want an error with %q", args, err, wantErr)
		}
	}
}

func TestCheckPageWithActionsAndDarkMode(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), pageHead+`<style>
		.menu{position:absolute;top:60px;left:0;width:600px;background:#f4f4f4}
		@media (prefers-color-scheme: dark){body{background:#111;color:#eee}}
		</style></head><body><h1>Kitebird</h1><button class="menu-toggle">Menu</button>
		<nav class="menu" hidden><a href="#">Trips</a> <a href="#">About</a></nav>
		<script>document.querySelector(".menu-toggle").addEventListener("click", () => {
		  document.querySelector(".menu").hidden = false; document.querySelector(".menu-close").focus(); });</script>
		</body></html>`)

	res := run(t, r, "check_page", map[string]any{
		"size":     "phone",
		"dark":     true,
		"selector": "nav.menu",
		"actions":  []any{map[string]any{"do": "click", "selector": ".menu-toggle"}},
	})
	if res.Error != "" {
		t.Fatalf("check_page failed: %s", res.Error)
	}
	for _, want := range []string{
		"Opened index.html in a browser at phone (390×844).\nDark mode was on (prefers-color-scheme: dark).\n" +
			"Before checking it did, in order: click .menu-toggle. The screenshots and problems are of the page after that.\n" +
			"The screenshots show only nav.menu.",
		"[js-error] TypeError: Cannot read properties of null (reading 'focus')",
		"[overflow] The page is",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("report is missing %q:\n%s", want, res.Output)
		}
	}
	if len(res.Images) != 1 || res.Images[0].Path != "index.html (nav.menu) at phone size" {
		t.Errorf("want one cropped phone screenshot, got %+v", res.Images)
	}

	res = run(t, r, "check_page", map[string]any{"pages": "all", "actions": []any{map[string]any{"do": "click", "selector": ".menu-toggle"}}})
	if !strings.Contains(res.Error, `actions and selector are for one page`) {
		t.Errorf("actions with pages all should be refused, got %q", res.Error)
	}
}

func TestCheckPageSelectsFromDropdowns(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), pageHead+`</head><body><h1>Book a class</h1>
		<form><select id="class" aria-label="Class"><option value="">Choose a class</option><option value="yoga">Yoga</option><option disabled>Boxing</option></select>
		<select id="time" aria-label="Time" disabled></select> <button id="book">Book</button></form>
		<script>
		const cls = document.querySelector("#class"), time = document.querySelector("#time");
		cls.addEventListener("change", () => { time.innerHTML = "<option>07:00</option><option>08:30</option>"; time.disabled = false; });
		document.querySelector("form").addEventListener("submit", (e) => {
		  e.preventDefault(); document.querySelector("h1").textContent = "Booked " + cls.value + " at " + time.value; });
		</script></body></html>`)
	check := func(class string) string {
		t.Helper()
		res := run(t, r, "check_page", map[string]any{"size": "desktop", "actions": []any{
			map[string]any{"do": "select", "selector": "#class", "text": class},
			map[string]any{"do": "select", "selector": "#time", "text": "08:30"},
			map[string]any{"do": "click", "selector": "#book"},
		}})
		if res.Error != "" {
			t.Fatalf("check_page failed: %s", res.Error)
		}
		return res.Output
	}

	for class, wants := range map[string][]string{
		"Yoga": {
			`Before checking it did, in order: select "Yoga" in #class; then select "08:30" in #time; then click #book.`,
			"h1: Booked yoga at 08:30",
			"No problems found",
		},
		"Pilates": {`[action] Step 1 (select "Pilates" in #class) couldn't be done: #class has no option "Pilates", only "Choose a class", "Yoga" and "Boxing" (disabled), so steps 2–3 weren't either`},
		"Boxing":  {`[action] Step 1 (select "Boxing" in #class) couldn't be done: the option "Boxing" in #class is disabled, so steps 2–3 weren't either`},
	} {
		out := check(class)
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s: the report is missing %q:\n%s", class, want, out)
			}
		}
	}
}

func TestCheckPageReportsDialogs(t *testing.T) {
	needPageBrowser(t)
	_, r := outsideSetup(t)
	root, _ := r.ProjectAbsPath("app")
	put(t, filepath.Join(root, "index.html"), pageHead+`</head><body><h1>Trips</h1><button id="delete">Delete</button>
		<script>document.querySelector("#delete").onclick = () => {
		  if (confirm("Delete this trip?")) { document.querySelector("h1").textContent = "Trip deleted"; alert("Deleted"); } };</script></body></html>`)

	res := run(t, r, "check_page", map[string]any{"actions": []any{map[string]any{"do": "click", "selector": "#delete"}}})
	for _, want := range []string{
		"Before checking it did, in order: click #delete. The screenshots and problems are of the page after that.\n" +
			`The page opened 2 dialogs, answered with OK and not in the screenshots: confirm "Delete this trip?"; then alert "Deleted".` + "\n",
		"h1: Trip deleted",
		"No problems found",
	} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("the report is missing %q:\n%s%s", want, res.Error, res.Output)
		}
	}

	res = run(t, r, "check_page", nil)
	if res.Error != "" || strings.Contains(res.Output, "dialog") {
		t.Errorf("no dialog opened, so the report shouldn't mention one:\n%s%s", res.Error, res.Output)
	}

	res = run(t, r, "check_page", map[string]any{"pages": "all"})
	if strings.Contains(res.Output, "dialog") {
		t.Errorf("no page opened a dialog:\n%s", res.Output)
	}
	put(t, filepath.Join(root, "index.html"), pageHead+`</head><body><h1>Trips</h1><script>alert("Welcome")</script></body></html>`)
	res = run(t, r, "check_page", map[string]any{"pages": "all"})
	if want := "\n  The page opened a dialog, answered with OK and not in the screenshots: alert \"Welcome\".\n"; !strings.Contains(res.Output, want) {
		t.Errorf("a whole-site report is missing %q:\n%s%s", want, res.Error, res.Output)
	}
}

func TestDialogNote(t *testing.T) {
	view := func(ds ...browser.Dialog) browser.View { return browser.View{Dialogs: ds} }
	tick := browser.Dialog{Kind: "alert", Message: "Tick"}
	for want, views := range map[string][]browser.View{
		"": {view(), view()},
		`The page opened 3 dialogs, answered with OK and not in the screenshots: alert "Tick", 3 times.`:                                                              {view(tick, tick, tick), view(tick)},
		`The page opened 2 dialogs, answered with OK and not in the screenshots: prompt "Name?" (answered "Ana"); then the browser asking whether to leave the page.`: {view(browser.Dialog{Kind: "prompt", Message: "Name?", Answer: "Ana"}), view(browser.Dialog{Kind: "beforeunload"})},
		`The page opened a dialog, answered with OK and not in the screenshots: prompt "Two\nlines" (left empty).`:                                                    {view(browser.Dialog{Kind: "prompt", Message: "Two\nlines"})},
	} {
		if got := dialogNote(views); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}
