package tools

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"spinui/internal/browser"
)

// siteAccess decides what look_at_site may open: check vets the address
// asked for, and dial makes every connection the page opens, refusing this
// computer and the local network. Tests swap it.
var siteAccess = struct {
	check func(raw string) error
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
}{check: validateFetchURL, dial: publicDial}

// publicDial connects only to public addresses, as fetch_url does, and tells
// the browser's proxy which refusals were for a private address.
func publicDial(ctx context.Context, network, addr string) (net.Conn, error) {
	c, err := safeFetchDialContext(ctx, network, addr)
	var private notPublicError
	if errors.As(err, &private) {
		return nil, fmt.Errorf("%w: %s", browser.ErrBlocked, addr)
	}
	return c, err
}

func (r *Registry) lookAtSiteTool() Tool {
	return Tool{
		Name: "look_at_site",
		Description: "Open a public website in a real browser to use as a design reference: see it at desktop (1280×800) and phone (390×844) size, " +
			"and get its real fonts and type sizes, text and background colours, corner radius, shadows, buttons, CSS variables, " +
			"and its parts top to bottom (header, sections, footer), each with a selector. " +
			"To look closely at any one part, a button, the nav bar, the hero, a pricing card, a grid of features, a form or the footer, " +
			"pass its selector (from that list) or its visible text: you get its exact styles and layout (grid or flex, columns, gap, max width), what's inside it, how it changes on hover, and a close-up. " +
			"Use it when the user names a site to take inspiration from, or asks for any part \"like the one on stripe.com\", before you write the CSS. " +
			"Public websites only: never this computer or a local network (use check_page for pages you built). " +
			"It only looks: it doesn't click, type, sign in or submit anything. " +
			"Take style values and layout ideas from it; don't copy the site's logo, images or text.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{
					"type":        "string",
					"description": "The website, e.g. https://stripe.com or linear.app/pricing",
				},
				"text": map[string]any{
					"type":        "string",
					"description": "The visible text of one element to look at closely, e.g. Get started. Buttons and links are tried first; for a section, card or nav bar, pass selector instead",
				},
				"selector": map[string]any{
					"type":        "string",
					"description": "Instead of text: a CSS selector for the part to look at closely, e.g. header, #pricing or .feature-grid. Looking at the site once without one lists its parts with selectors",
				},
				"size": map[string]any{
					"type":        "string",
					"enum":        []string{"both", "desktop", "phone"},
					"description": "Screen sizes to look at it (default both). The element is looked at in the first",
				},
			},
			"required": []string{"url"},
		},
		ExecuteContext: func(ctx context.Context, args map[string]any) Result {
			return runLookAtSite(ctx, args)
		},
		Execute: func(args map[string]any) Result {
			return runLookAtSite(context.Background(), args)
		},
	}
}

func runLookAtSite(ctx context.Context, args map[string]any) Result {
	raw := strings.TrimSpace(argString(args, "url"))
	if raw == "" {
		return Result{Error: "url is required: the website to look at, e.g. https://stripe.com"}
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	if err := siteAccess.check(raw); err != nil {
		return Result{Error: fmt.Sprintf("can't open %s: %v. look_at_site opens public websites only; for a page on this computer, use check_page", raw, err)}
	}
	if browser.Find() == "" {
		return Result{Error: "can't open the site: " + browser.ErrNotFound.Error() +
			". Read its HTML with fetch_url instead, or ask the user for a screenshot to look at with view_image"}
	}
	views := []browser.Viewport{browser.Desktop, browser.Phone}
	switch strings.ToLower(strings.TrimSpace(argString(args, "size"))) {
	case "desktop":
		views = views[:1]
	case "phone", "mobile":
		views = views[1:]
	}
	selector, text := strings.TrimSpace(argString(args, "selector")), strings.TrimSpace(argString(args, "text"))

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	look, err := browser.LookAt(ctx, raw, browser.LookOptions{Dial: siteAccess.dial, Views: views, Selector: selector, Text: text})
	if err != nil {
		return Result{Error: fmt.Sprintf("couldn't look at %s: %v", raw, err)}
	}
	if look.URL == "" {
		look.URL = raw
	}
	return lookResult(look)
}

// styleOrder is the order an element's styles are listed in.
var styleOrder = []string{
	"color", "background-color", "background-image", "font-family", "font-size", "font-weight", "line-height",
	"letter-spacing", "text-transform", "text-decoration", "padding", "border", "border-radius", "box-shadow",
	"outline", "opacity", "transform", "filter", "backdrop-filter", "display", "flex-direction", "flex-wrap",
	"justify-content", "align-items", "grid-template-columns", "gap", "max-width", "margin", "text-align", "position",
	"z-index", "overflow", "cursor", "transition",
}

// lookResult puts what look_at_site saw into words, with its screenshots
// for a model that can see them.
func lookResult(look *browser.Look) Result {
	var b strings.Builder
	host := look.URL
	if u, err := url.Parse(look.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	var sizes []string
	for _, v := range look.Views {
		sizes = append(sizes, fmt.Sprintf("%s (%d×%d)", v.Viewport.Name, v.Viewport.Width, v.Viewport.Height))
	}
	fmt.Fprintf(&b, "Looked at %s", look.URL)
	if d := look.Design; d != nil && d.Title != "" {
		fmt.Fprintf(&b, " (%q)", d.Title)
	}
	fmt.Fprintf(&b, " at %s. Screenshots of it come with this result when your model can see images.\n", strings.Join(sizes, " and "))

	if d := look.Design; d != nil {
		b.WriteString("\nType\n")
		fmt.Fprintf(&b, "- body: %s\n", typeLine(d.Body))
		for _, h := range d.Headings {
			fmt.Fprintf(&b, "- %s %q: %s\n", h.Tag, h.Text, typeLine(h))
		}
		if len(d.Fonts) > 0 {
			var fonts []string
			for _, f := range d.Fonts {
				s := f.Value
				if len(f.Weights) > 0 {
					s += " (" + strings.Join(f.Weights, ", ") + ")"
				}
				fonts = append(fonts, fmt.Sprintf("%s %d%%", s, f.Share))
			}
			fmt.Fprintf(&b, "- fonts, by share of the text: %s\n", strings.Join(fonts, "; "))
		}

		b.WriteString("\nColours\n")
		writeShares(&b, "text, by share of the text", d.Text)
		writeShares(&b, "backgrounds, by share of the page", d.Backgrounds)
		writeCounts(&b, "borders", d.Borders)

		if len(d.Radii)+len(d.Shadows) > 0 {
			b.WriteString("\nShapes\n")
			writeCounts(&b, "corner radius", d.Radii)
			writeCounts(&b, "shadows", d.Shadows)
		}
		if len(d.Parts) > 0 {
			b.WriteString("\nParts of the page, top to bottom (pass a selector to look at one closely)\n")
			for _, pt := range d.Parts {
				fmt.Fprintf(&b, "- %s: %s\n", pt.Selector, partLine(pt))
			}
		}
		if len(d.Buttons) > 0 {
			b.WriteString("\nButtons\n")
			for _, btn := range d.Buttons {
				fmt.Fprintf(&b, "- <%s> %q: %s\n", btn.Tag, btn.Text, buttonLine(btn.Styles))
			}
		}
		if len(d.Vars) > 0 {
			var vars []string
			for _, v := range d.Vars {
				if len(v) == 2 {
					vars = append(vars, v[0]+": "+v[1])
				}
			}
			if d.VarCount > len(vars) {
				fmt.Fprintf(&b, "\nCSS variables on :root (%d of %d: brand, type, shape and colour ones first)\n%s\n", len(vars), d.VarCount, strings.Join(vars, "; "))
			} else {
				fmt.Fprintf(&b, "\nCSS variables on :root\n%s\n", strings.Join(vars, "; "))
			}
		}
	}

	if el := look.Element; el != nil {
		fmt.Fprintf(&b, "\nThe element: <%s> %q (%s), %s\n", el.Tag, el.Text, el.Path, el.Styles["size"])
		if el.Inside != "" {
			fmt.Fprintf(&b, "- inside: %s\n", el.Inside)
		}
		for _, k := range styleOrder {
			if v, ok := el.Styles[k]; ok {
				fmt.Fprintf(&b, "- %s: %s\n", k, v)
			}
		}
		if len(el.Hover) == 0 {
			b.WriteString("On hover: nothing changes.\n")
		} else {
			b.WriteString("On hover:\n")
			for _, k := range append(styleOrder, "size") {
				if ch, ok := el.Hover[k]; ok {
					fmt.Fprintf(&b, "- %s: %s → %s\n", k, ch[0], ch[1])
				}
			}
		}
	} else if look.Missing != "" {
		fmt.Fprintf(&b, "\nCouldn't look at the element: %s. Try a CSS selector, or text that's on the page; the screenshots show what's there.\n", look.Missing)
	}

	if n := len(look.Blocked); n > 0 {
		fmt.Fprintf(&b, "\nThe page tried to reach %d %s on this computer or a private network, and SpinUI blocked %s: %s\n",
			n, pick(n, "address", "addresses"), pick(n, "it", "them"), strings.Join(look.Blocked, ", "))
	}
	b.WriteString("\nUse these for colours, type, spacing and shapes. Don't copy the site's logo, images or text into the user's project.")

	res := Result{Output: b.String()}
	add := func(label string, jpeg []byte) {
		if len(jpeg) > 0 {
			res.Images = append(res.Images, Image{
				Path:     label,
				MimeType: "image/jpeg",
				DataURL:  "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg),
			})
		}
	}
	for _, v := range look.Views {
		add(fmt.Sprintf("%s at %s size", host, v.Viewport.Name), v.Screenshot)
	}
	if el := look.Element; el != nil {
		add("the element up close", el.Shot)
		if len(el.Hover) > 0 {
			add("the element on hover", el.HoverShot)
		}
	}
	return res
}

// typeLine is how a piece of text is set, e.g. "Inter, sans-serif
// 18px/27px, weight 400, #1a1f36 on #f6f9fc".
func typeLine(t browser.Type) string {
	font := t.Font
	if parts := strings.Split(font, ","); len(parts) > 3 {
		font = strings.Join(parts[:3], ",") + ", …"
	}
	s := fmt.Sprintf("%s %s/%s, weight %s", font, t.Size, t.LineHeight, t.Weight)
	if t.LetterSpacing != "" && t.LetterSpacing != "normal" {
		s += ", letter-spacing " + t.LetterSpacing
	}
	if t.Transform != "" && t.Transform != "none" {
		s += ", " + t.Transform
	}
	s += ", " + t.Color
	if t.Background != "" {
		s += " on " + t.Background
	}
	return s
}

// partLine is one part of the page in a line, e.g. "at 0px, 64px tall,
// sticky, #ffffff, flex row, inside: 1 × a.logo, 1 × nav; "Kite"".
func partLine(pt browser.Part) string {
	parts := []string{fmt.Sprintf("at %dpx, %dpx tall", pt.Top, pt.Height)}
	for _, v := range []string{pt.Position, pt.Background, pt.Layout} {
		if v != "" {
			parts = append(parts, v)
		}
	}
	if pt.Inside != "" {
		parts = append(parts, "inside: "+pt.Inside)
	}
	s := strings.Join(parts, ", ")
	if pt.Heading != "" {
		s += fmt.Sprintf("; %q", pt.Heading)
	}
	return s
}

// buttonLine is a button's look in one line.
func buttonLine(st map[string]string) string {
	var parts []string
	if st["color"] != "" {
		bg := st["background-color"]
		if img := st["background-image"]; img != "" {
			bg = img
		}
		parts = append(parts, st["color"]+" on "+bg)
	}
	font := st["font-family"]
	if i := strings.Index(font, ","); i > 0 {
		font = font[:i]
	}
	parts = append(parts, fmt.Sprintf("%s %s weight %s", font, st["font-size"], st["font-weight"]))
	for _, k := range []string{"padding", "border-radius", "border", "box-shadow", "size"} {
		if v := st[k]; v != "" {
			parts = append(parts, strings.TrimPrefix(k, "border-")+" "+v)
		}
	}
	return strings.Join(parts, ", ")
}

func writeShares(b *strings.Builder, what string, list []browser.Share) {
	if len(list) == 0 {
		return
	}
	var out []string
	for _, s := range list {
		out = append(out, fmt.Sprintf("%s %d%%", s.Value, s.Share))
	}
	fmt.Fprintf(b, "- %s: %s\n", what, strings.Join(out, "; "))
}

func writeCounts(b *strings.Builder, what string, list []browser.Count) {
	if len(list) == 0 {
		return
	}
	var out []string
	for _, c := range list {
		out = append(out, fmt.Sprintf("%s ×%d", c.Value, c.Count))
	}
	fmt.Fprintf(b, "- %s: %s\n", what, strings.Join(out, "; "))
}

func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
