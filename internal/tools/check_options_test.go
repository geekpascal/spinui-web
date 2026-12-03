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
		`[{"do":"click"}]`:                  "action 1 (click) needs selector",
		`[{"do":"type","selector":"#q"}]`:   "action 1 (type) needs text",
		`[{"do":"press","text":"F13 key"}]`: "action 1 (press) needs text: the key to press",
		`[{"do":"drag","selector":"#a"}]`:   `do must be click, hover, type, press, scroll_to or wait (got "drag")`,
		`{"do":"click","selector":".menu"}`: "actions must be a list of steps",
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
