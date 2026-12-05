package tools

import (
	"strings"
	"testing"
)

// Every kind lists a handful of real sites, each a full https link with
// something to look at, and no word names two kinds.
func TestDesignReferencesCoverEveryKind(t *testing.T) {
	names := map[string]string{}
	for _, k := range designReferenceKinds {
		for _, word := range append([]string{k.Key}, k.Aliases...) {
			if other, taken := names[word]; taken {
				t.Errorf("%q names both %s and %s", word, other, k.Key)
			}
			names[word] = k.Key
		}
		if n := len(k.Sites); n < 3 || n > 6 {
			t.Errorf("%s lists %d sites, want 3 to 6", k.Key, n)
		}
		seen := map[string]bool{}
		for _, s := range k.Sites {
			if !strings.HasPrefix(s.URL, "https://") || strings.ContainsAny(s.URL, " |") {
				t.Errorf("%s: %s has a bad link %q", k.Key, s.Name, s.URL)
			}
			if seen[s.URL] {
				t.Errorf("%s lists %s twice", k.Key, s.URL)
			}
			seen[s.URL] = true
			if strings.TrimSpace(s.Name) == "" || len(s.Look) < 20 || strings.Contains(s.Look, "|") {
				t.Errorf("%s: %q needs a name and something to look at", k.Key, s.URL)
			}
		}
	}
}

func TestDesignReferencesFindTheKind(t *testing.T) {
	for asked, want := range map[string]string{
		"pricing":             "pricing",
		"Pricing":             "pricing",
		"saas pricing page":   "pricing",
		"Sign-in":             "auth",
		"sign up page":        "auth",
		"e-commerce":          "shop",
		"mobile app":          "mobile",
		"design system":       "components",
		"landing page":        "landing",
		"analytics dashboard": "dashboard",
	} {
		k, ok := referenceKindFor(asked)
		if !ok || k.Key != want {
			t.Errorf("%q found %q (%v), want %s", asked, k.Key, ok, want)
		}
	}
	if _, ok := referenceKindFor("spaceship"); ok {
		t.Error("an unknown kind matched a list")
	}
}

// The tool hands out a kind's sites with the steps that turn them into a
// grounded design, and lists every kind when it isn't told which.
func TestDesignToolReturnsReferences(t *testing.T) {
	reg, _ := newDesignProject(t)

	got := runDesignTool(t, reg, `{"aspect":"references","kind":"saas pricing page"}`)
	for _, want := range []string{"# Design references: pricing pages", "https://linear.app/pricing", "look_at_site", "Research table", "Never put their names, logos"} {
		if !strings.Contains(got, want) {
			t.Errorf("pricing references are missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "https://docs.stripe.com") {
		t.Error("pricing references include the docs list")
	}

	all := runDesignTool(t, reg, `{"aspect":"references","kind":"spaceship"}`)
	if !strings.Contains(all, `No list for "spaceship"`) {
		t.Errorf("an unknown kind should say so:\n%s", all)
	}
	for _, k := range designReferenceKinds {
		if !strings.Contains(all, "- "+k.Key+" (") {
			t.Errorf("the full list is missing %s", k.Key)
		}
	}
	if none := runDesignTool(t, reg, `{"aspect":"references"}`); none != designReferences("") {
		t.Error("references with no kind should list every kind")
	}
}

func TestDesignToolAdvertisesReferences(t *testing.T) {
	tool := (&Registry{}).DesignTool()
	if !strings.Contains(tool.Description, "aspect='references'") || !strings.Contains(tool.Description, "look_at_site") {
		t.Error("the tool description should point models at aspect='references' and look_at_site")
	}
	params, _ := tool.Parameters["properties"].(map[string]any)
	if _, ok := params["kind"]; !ok {
		t.Error("design_tool needs a kind parameter for references")
	}
}
