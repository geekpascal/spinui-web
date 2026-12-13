package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"spinui/internal/browser"
)

// compareDesignShots caps the screenshots compare_design sends.
const compareDesignShots = 8

func (r *Registry) compareDesignTool() Tool {
	return Tool{
		Name: "compare_design",
		Description: "Check a page you built in the style of a website against that website, part by part, in two real browsers side by side " +
			"at desktop and phone size. For each pair of parts (its hero and yours, its project list and yours…) it compares the fonts the " +
			"browser really drew the text with (a font that failed to load shows), type size, weight, line height and letter spacing for " +
			"headings, body, small text, links and buttons, the colours used, the part's width, padding, background, corners, shadow, border " +
			"and grid, the first button, what moves (animations, transitions, easing curves), its icons (how many, size, lines or solid, " +
			"line thickness), its pictures (size, proportions, corners, frame, tilt, filter), drawings and textures, what changes under the " +
			"pointer, and the details that set it apart (something tilted, a blend mode, words set apart…). It also names the reference's " +
			"main parts you haven't compared. Different words are fine: it compares styles, not content. Use it after building from a take_design kit, on each main part, and fix what differs before saying it's done. " +
			"Your page must be on this computer (a project page, or a dev server's url); the reference, a public website.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"reference": map[string]any{
					"type":        "string",
					"description": "The website whose design this is, e.g. https://ileri.wtf",
				},
				"path": map[string]any{
					"type":        "string",
					"description": "Your page in the project, e.g. index.html or dist/index.html. Leave out for the main page",
				},
				"url": map[string]any{
					"type":        "string",
					"description": "Instead of path: your page served on this computer, e.g. http://localhost:3000/",
				},
				"parts": map[string]any{
					"type": "array",
					"description": "The parts to compare, each a CSS selector on the reference and one on your page. The reference's are in " +
						"the kit's outline-desktop.md (the \"## \" lines). Leave out to compare the whole pages. At most 8",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"name":      map[string]any{"type": "string", "description": "What the part is, e.g. hero"},
							"reference": map[string]any{"type": "string", "description": "CSS selector on the reference, e.g. section.unfold"},
							"page":      map[string]any{"type": "string", "description": "CSS selector on your page, e.g. #hero"},
						},
						"required": []string{"reference", "page"},
					},
				},
				"size": map[string]any{
					"type":        "string",
					"enum":        []string{"both", "desktop", "phone"},
					"description": "Screen sizes to compare at (default both)",
				},
			},
			"required": []string{"reference"},
		},
		ExecuteContext: func(ctx context.Context, args map[string]any) Result {
			return r.runCompareDesign(ctx, args)
		},
		Execute: func(args map[string]any) Result {
			return r.runCompareDesign(context.Background(), args)
		},
	}
}

func (r *Registry) runCompareDesign(ctx context.Context, args map[string]any) Result {
	ref := strings.TrimSpace(argString(args, "reference"))
	if ref == "" {
		return Result{Error: "reference is required: the website whose design this is, e.g. https://example.com"}
	}
	if !strings.Contains(ref, "://") {
		ref = "https://" + ref
	}
	if err := siteAccess.check(ref); err != nil {
		return Result{Error: fmt.Sprintf("can't open %s: %v. The reference must be a public website", ref, err)}
	}
	if browser.Find() == "" {
		return Result{Error: "can't compare: " + browser.ErrNotFound.Error()}
	}
	views, err := checkViews(argString(args, "size"))
	if err != nil {
		return Result{Error: err.Error()}
	}
	pairs, err := partPairs(args["parts"])
	if err != nil {
		return Result{Error: err.Error()}
	}
	target, label, stop, err := r.pageTarget(argString(args, "path"), argString(args, "url"))
	if err != nil {
		return Result{Error: err.Error()}
	}
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	m, err := browser.MatchStyles(ctx, ref, target, pairs, browser.MatchOptions{Dial: siteAccess.dial, Views: views})
	if err != nil {
		return Result{Error: fmt.Sprintf("couldn't compare %s with %s: %v", label, ref, err)}
	}
	return compareDesignResult(m, label)
}

// partPairs reads the parts argument.
func partPairs(v any) ([]browser.PartPair, error) {
	list, _ := v.([]any)
	if len(list) > 8 {
		return nil, fmt.Errorf("parts: at most 8 at a time (got %d)", len(list))
	}
	var out []browser.PartPair
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("parts[%d] should be {\"reference\": selector, \"page\": selector}", i)
		}
		p := browser.PartPair{Name: strings.TrimSpace(argString(m, "name")), Reference: strings.TrimSpace(argString(m, "reference")), Page: strings.TrimSpace(argString(m, "page"))}
		if p.Reference == "" || p.Page == "" {
			return nil, fmt.Errorf("parts[%d] needs both reference and page: a CSS selector on each", i)
		}
		out = append(out, p)
	}
	return out, nil
}

func partLabel(p browser.PartPair) string {
	if p.Reference == "" && p.Page == "" {
		return "the whole page"
	}
	s := fmt.Sprintf("reference %s ↔ page %s", p.Reference, p.Page)
	if p.Name != "" {
		s = p.Name + " (" + s + ")"
	}
	return s
}

func compareDesignResult(m *browser.StyleMatch, label string) Result {
	var b strings.Builder
	var sizes []string
	for _, v := range m.Views {
		sizes = append(sizes, fmt.Sprintf("%s (%d×%d)", v.Viewport.Name, v.Viewport.Width, v.Viewport.Height))
	}
	n := m.Differences()
	fmt.Fprintf(&b, "Compared %s with %s at %s, part by part. ", label, m.Reference, strings.Join(sizes, " and "))
	if n == 0 {
		b.WriteString("The styles match: no differences.\n")
	} else {
		fmt.Fprintf(&b, "%d %s to fix (reference → yours).\n", n, pick(n, "difference", "differences"))
	}
	for _, v := range m.Views {
		fmt.Fprintf(&b, "\n%s\n", strings.ToUpper(v.Viewport.Name[:1])+v.Viewport.Name[1:])
		for _, p := range v.Parts {
			switch {
			case p.Problem != "":
				fmt.Fprintf(&b, "%s: couldn't compare: %s\n", partLabel(p.Pair), p.Problem)
				continue
			case len(p.Diffs) == 0:
				fmt.Fprintf(&b, "%s: matches\n", partLabel(p.Pair))
			default:
				fmt.Fprintf(&b, "%s: %d %s\n", partLabel(p.Pair), len(p.Diffs), pick(len(p.Diffs), "difference", "differences"))
				for _, d := range p.Diffs {
					fmt.Fprintf(&b, "- %s\n", d)
				}
			}
			for _, s := range p.Same {
				fmt.Fprintf(&b, "  same: %s\n", s)
			}
			for _, s := range p.Notes {
				fmt.Fprintf(&b, "  note: %s\n", s)
			}
		}
	}
	if len(m.Unseen) > 0 {
		var parts []string
		for _, s := range m.Unseen {
			t := s.Name
			if s.Heading != "" {
				t += fmt.Sprintf(" (%q)", s.Heading)
			}
			parts = append(parts, t+fmt.Sprintf(" at y %.0f", s.Y))
		}
		fmt.Fprintf(&b, "\nParts of the reference not compared: %s. Compare those the project has a counterpart of, its opening one first; "+
			"say which it leaves out.\n", strings.Join(firstN(parts, 10), "; "))
	}
	if n > 0 {
		b.WriteString("\nFix these in the project's own styling (its tokens, theme or components), from the kit's values, then compare again. " +
			"A difference that comes from the user's own content (a longer heading, no button) can stay: say which and why.\n")
	}

	res := Result{Output: b.String()}
	add := func(v browser.MatchView, p browser.PartMatch) {
		if len(res.Images)+2 > compareDesignShots || len(p.ReferenceShot) == 0 || len(p.PageShot) == 0 {
			return
		}
		name := partLabel(p.Pair)
		res.Images = append(res.Images,
			Image{Path: fmt.Sprintf("the reference, %s, at %s size", name, v.Viewport.Name), MimeType: "image/jpeg", DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(p.ReferenceShot)},
			Image{Path: fmt.Sprintf("your page, %s, at %s size", name, v.Viewport.Name), MimeType: "image/jpeg", DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(p.PageShot)})
	}
	// The parts that differ first, at each size, then the rest at desktop.
	for _, v := range m.Views {
		for _, p := range v.Parts {
			if len(p.Diffs) > 0 {
				add(v, p)
			}
		}
	}
	if len(m.Views) > 0 {
		for _, p := range m.Views[0].Parts {
			if len(p.Diffs) == 0 {
				add(m.Views[0], p)
			}
		}
	}
	return res
}
