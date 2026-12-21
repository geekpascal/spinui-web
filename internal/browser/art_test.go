package browser

import "testing"

func TestHoverBase(t *testing.T) {
	for sel, want := range map[string]string{
		".card:hover":                                        ".card",
		"a:hover":                                            "a",
		".card:hover .arrow":                                 ".card",
		".list > .card:hover::after":                         ".list > .card",
		"nav a:not(.on):hover":                               "nav a:not(.on)",
		".btn:hover:not(:disabled)":                          ".btn:not(:disabled)",
		`.hover\:bg-white:hover`:                             `.hover\:bg-white`,
		`.group:hover .group-hover\:underline`:               ".group",
		`.group-hover\:underline:is(:where(.group):hover *)`: ":where(.group)",
		".btn:is(:hover, :focus-visible)":                    ".btn",
		".btn:is(:focus-visible, :hover) svg":                ".btn",
		".menu a:where(:hover)":                              ".menu a",
		".card:not(:hover)":                                  "",
		":hover":                                             "",
		".a > :hover":                                        "",
		`[data-x="a:hover"]:hover`:                           `[data-x="a:hover"]`,
		".x":                                                 "",
		".card::before:hover":                                ".card",
		"button.primary:focus-visible:hover + .tip":          "button.primary:focus-visible",
	} {
		if got := hoverBase(sel); got != want {
			t.Errorf("hoverBase(%q) = %q, want %q", sel, got, want)
		}
	}
}
