package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

//go:embed art.js
var artJS string

// KitDrawing is one of the page's drawings: an icon, a logo, an
// illustration or a texture, as an SVG file that looks the same on its own.
type KitDrawing struct {
	File        string   `json:"file"` // its path in the kit: icons/…, drawings/…, logos/…
	Kind        string   `json:"kind"` // icon, drawing, logo, texture
	Key         string   `json:"key"`
	Set         string   `json:"set"`  // the icon set its class or data names, e.g. Lucide
	Icon        string   `json:"icon"` // its name in that set
	Colour      string   `json:"colour"`
	Markup      string   `json:"markup"`
	ViewBox     string   `json:"viewBox"`
	Shapes      int      `json:"shapes"`
	Fills       []string `json:"fills"`
	Strokes     []string `json:"strokes"`
	StrokeWidth float64  `json:"strokeWidth"`
	Caps        string   `json:"caps"`
	Joins       string   `json:"joins"`
	Moves       bool     `json:"moves"` // it has SMIL animation in it
	Grain       bool     `json:"grain"` // a filter in it draws grain or paper
	Count       int      `json:"count"`
	Seen        bool     `json:"seen"` // false when it's in a menu that wasn't open
	Sizes       []string `json:"sizes"`
	Places      []string `json:"places"`
	Beside      []string `json:"beside"` // the words it's next to
	Tilt        float64  `json:"tilt"`
	// Data is the file when it isn't inline SVG: an image file used as an icon.
	Data []byte `json:"-"`
	From string `json:"-"` // that file's path in the copy
}

// KitGlyphs are the icons one icon font draws.
type KitGlyphs struct {
	Font    string   `json:"font"`
	Count   int      `json:"count"`
	Names   []string `json:"names"`
	Sizes   []string `json:"sizes"`
	Colours []string `json:"colours"`
	Places  []string `json:"places"`
}

// KitPicture is a picture as the page shows it.
type KitPicture struct {
	Src       string   `json:"src"`
	Role      string   `json:"role"` // picture, portrait, background, texture, video, drawing, icon, logo
	Tag       string   `json:"tag"`
	Width     float64  `json:"width"`
	Height    float64  `json:"height"`
	Shape     string   `json:"shape"` // its proportions, e.g. 3:2
	Natural   string   `json:"natural"`
	Alt       string   `json:"alt"`
	Treatment []string `json:"treatment"` // how it's shown: crop, corners, frame, tilt, filter, what's laid over it
	Caption   string   `json:"caption"`
	Where     string   `json:"where"`
	Name      string   `json:"name"`
	Loop      bool     `json:"loop"`
	File      string   `json:"-"` // its path in the copy, or in the kit (icons/…)
}

// KitDetail is something that gives the page its character, which its
// colours, type and spacing alone don't show.
type KitDetail struct {
	Kind  string `json:"kind"`
	Text  string `json:"text"`
	Count int    `json:"count"`
	Where string `json:"where"`
	// Samples are some of the words it's on.
	Samples []string `json:"samples"`
}

// KitReaction is what changes on an element under the pointer, pressed, or
// with keyboard focus.
type KitReaction struct {
	State      string   // hover, pressed, focus
	Target     string   `json:"target"`
	Text       string   `json:"text"`
	Where      string   `json:"where"`
	Count      int      `json:"count"`
	Transition string   `json:"transition"`
	Changes    []string // "background-color #fff → #eee", "svg.arrow: transform none → translate(4px, 0px)"

	Mark  string `json:"mark"`
	Press bool   `json:"press"`
}

// KitSection is one of the page's main parts, with a picture of it.
type KitSection struct {
	Name    string  `json:"name"`
	Heading string  `json:"heading"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	File    string  `json:"-"`
	Shot    []byte  `json:"-"`
}

const (
	kitMaxHover    = 44   // elements whose hover is tried
	kitSectionTall = 2200 // how much of a section its picture shows, in px
)

// takeArt reads what a page is illustrated with into the kit: at desktop
// size all of it, at phone size what only shows there. It comes before the
// outline, which names the drawings' files.
func (k *DesignKit) takeArt(ctx context.Context, p *Page, world int, vp Viewport) {
	first := len(k.Drawings) == 0 && len(k.Pictures) == 0
	known, _ := json.Marshal(k.Drawings)
	if k.Drawings == nil {
		known = []byte("[]")
	}
	var drawings []KitDrawing
	if raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiArt.drawings(%s)", known)); err == nil && json.Unmarshal(raw, &drawings) == nil && len(drawings) >= len(k.Drawings) {
		k.Drawings = drawings
	}
	if !first {
		return
	}
	read := func(expr string, into any) {
		if raw, err := evaluateIn(ctx, p, world, expr); err == nil {
			_ = json.Unmarshal(raw, into)
		}
	}
	read("__spinuiArt.glyphs()", &k.Glyphs)
	read("__spinuiArt.pictures(document.documentElement)", &k.Pictures)
	read("__spinuiArt.details(document.documentElement)", &k.Details)
	var live []struct{ Own, CSS string }
	read("__spinuiArt.styleText()", &live)
	for _, s := range live {
		k.live = append(k.live, liveSheet{own: s.Own, css: s.CSS})
	}
}

// liveSheet is a stylesheet a script put in the page: own is the start of
// its <style> element's text, if it has any.
type liveSheet struct{ own, css string }

// takeShots takes a picture of each main part of the page, and of the page
// below the first screen in a few pieces.
func (k *DesignKit) takeShots(ctx context.Context, p *Page, world int, vp Viewport) {
	raw, err := evaluateIn(ctx, p, world, "__spinuiArt.sections()")
	if err != nil || json.Unmarshal(raw, &k.Sections) != nil {
		return
	}
	for i := range k.Sections {
		s := &k.Sections[i]
		// What shows as it's scrolled to, shows; what ends, ends.
		_, _ = evaluateIn(ctx, p, world, fmt.Sprintf("scrollTo({ top: %d, behavior: 'instant' }); new Promise((r) => setTimeout(() => r(true), 350))", int(math.Max(0, s.Y-40))))
		s.Shot = screenshot(ctx, p, map[string]any{"x": s.X, "y": s.Y, "width": math.Max(1, s.Width), "height": math.Max(1, math.Min(s.Height, kitSectionTall)), "scale": 1}, 72)
		s.File = fmt.Sprintf("sections/%02d-%s.jpg", i+1, kitSlug(firstNonEmpty(s.Heading, s.Name), "part"))
	}
	_, _ = evaluateIn(ctx, p, world, "scrollTo({ top: 0, behavior: 'instant' }); new Promise((r) => setTimeout(() => r(true), 250))")
	var tall float64
	if raw, err := evaluateIn(ctx, p, world, "(document.scrollingElement || document.documentElement).scrollHeight"); err == nil {
		_ = json.Unmarshal(raw, &tall)
	}
	top := float64(vp.Height)
	rest := math.Min(tall-top, 3*4600)
	if rest < 200 {
		return
	}
	n := int(math.Min(3, math.Ceil(rest/2600)))
	for i := 0; i < n; i++ {
		h := rest / float64(n)
		shot := screenshot(ctx, p, map[string]any{"x": 0, "y": top + float64(i)*h, "width": vp.Width, "height": h, "scale": math.Min(1, 1500/h)}, 72)
		if len(shot) > 0 {
			k.Rest = append(k.Rest, shot)
		}
	}
}

// movePointer moves the pointer over the first screen, for what follows it:
// a cursor of the page's own, parallax, tilting cards.
func movePointer(ctx context.Context, p *Page, vp Viewport) {
	for i := 0; i <= 16; i++ {
		t := float64(i) / 16
		x := float64(vp.Width) * (0.12 + 0.76*t)
		y := float64(vp.Height) * (0.5 + 0.32*math.Sin(t*2*math.Pi))
		if _, err := p.Call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": x, "y": y}); err != nil {
			return
		}
		time.Sleep(45 * time.Millisecond)
	}
	time.Sleep(250 * time.Millisecond)
	_, _ = p.Call(ctx, "Input.dispatchMouseEvent", map[string]any{"type": "mouseMoved", "x": 0, "y": 0})
}

// takeReactions finds what changes under the pointer, pressed and with
// keyboard focus: it looks up what the stylesheets' :hover rules are on,
// holds each kind of element in that state, and compares its styles and its
// children's with before. inside is a CSS selector to keep to, or "".
func takeReactions(ctx context.Context, p *Page, world int, sheets []string, inside string, max int) []KitReaction {
	sels := hoverSelectors(sheets)
	if len(sels) == 0 {
		return nil
	}
	list, _ := json.Marshal(sels)
	root := "null"
	if inside != "" {
		q, _ := json.Marshal(inside)
		root = fmt.Sprintf("document.querySelector(%s)", q)
	}
	var targets []KitReaction
	raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiArt.hoverTargets(%s, %s, %d)", list, root, max))
	if err != nil || json.Unmarshal(raw, &targets) != nil || len(targets) == 0 {
		return nil
	}
	defer func() { _, _ = evaluateIn(ctx, p, world, "__spinuiArt.hoverDone()") }()
	for _, m := range []string{"DOM.enable", "CSS.enable"} {
		if _, err := p.Call(ctx, m, nil); err != nil {
			return nil
		}
	}
	defer func() {
		_, _ = p.Call(ctx, "CSS.disable", nil)
		_, _ = p.Call(ctx, "DOM.disable", nil)
	}()
	raw, err = p.Call(ctx, "DOM.getDocument", map[string]any{"depth": 0})
	var doc struct {
		Root struct {
			NodeID int `json:"nodeId"`
		} `json:"root"`
	}
	if err != nil || json.Unmarshal(raw, &doc) != nil || doc.Root.NodeID == 0 {
		return nil
	}
	var out []KitReaction
	pressed := 0
	for i, t := range targets {
		raw, err := p.Call(ctx, "DOM.querySelector", map[string]any{"nodeId": doc.Root.NodeID, "selector": `[data-spinui-hover="` + t.Mark + `"]`})
		var node struct {
			NodeID int `json:"nodeId"`
		}
		if err != nil || json.Unmarshal(raw, &node) != nil || node.NodeID == 0 {
			continue
		}
		try := func(state string, forced ...string) {
			_, _ = evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiArt.hoverBefore(%d)", i))
			if _, err := p.Call(ctx, "CSS.forcePseudoState", map[string]any{"nodeId": node.NodeID, "forcedPseudoClasses": forced}); err != nil {
				return
			}
			var changes []string
			if raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiArt.hoverAfter(%d)", i)); err == nil {
				_ = json.Unmarshal(raw, &changes)
			}
			_, _ = p.Call(ctx, "CSS.forcePseudoState", map[string]any{"nodeId": node.NodeID, "forcedPseudoClasses": []string{}})
			if len(changes) > 0 {
				r := t
				r.State, r.Changes = state, changes
				out = append(out, r)
			}
		}
		try("hover", "hover")
		if t.Press && pressed < 6 && inside == "" {
			pressed++
			try("pressed", "active")
			try("focus", "focus", "focus-visible")
		}
	}
	return out
}

// hoverSelectors are the selectors of what the stylesheets' :hover rules
// react on: ".card" for ".card:hover .arrow".
func hoverSelectors(sheets []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, text := range sheets {
		if !strings.Contains(text, ":hover") {
			continue
		}
		for _, r := range parseCSS(text) {
			if r.At != "" || !strings.Contains(r.Prelude, ":hover") {
				continue
			}
			for _, sel := range splitTopLevel(r.Prelude, ',') {
				base := hoverBase(sel)
				if base == "" || seen[base] {
					continue
				}
				seen[base] = true
				if out = append(out, base); len(out) >= 900 {
					return out
				}
			}
		}
	}
	return out
}

var (
	pseudoElementRE = regexp.MustCompile(`::[\w-]+(\([^)]*\))?|:(before|after|first-line|first-letter)\b`)
	stateRE         = regexp.MustCompile(`:(hover|active|focus-visible|focus-within|focus)\b`)
)

// hoverBase is what has to be hovered for a selector to match, without the
// :hover: the compound it's on and what comes before it. "" when it can't
// be told.
func hoverBase(sel string) string {
	i := -1
	for from := 0; ; {
		j := strings.Index(sel[from:], ":hover")
		if j < 0 {
			break
		}
		j += from
		if (j == 0 || sel[j-1] != '\\') && strings.Count(sel[:j], "[") == strings.Count(sel[:j], "]") {
			i = j
			break
		}
		from = j + 1
	}
	if i < 0 {
		return ""
	}
	// Back to the start of the selector it's in: the whole one, or one
	// inside :is(…) or :where(…).
	depth, start, open := 0, 0, -1
	for j := i - 1; j >= 0; j-- {
		if j > 0 && sel[j-1] == '\\' {
			continue
		}
		switch sel[j] {
		case ')', ']':
			depth++
		case '(', '[':
			if depth == 0 {
				open = j
			} else {
				depth--
			}
		case ',':
			if depth == 0 {
				start = j + 1
			}
		}
		if open >= 0 || start > 0 {
			break
		}
	}
	if open >= 0 {
		start = open + 1
	}
	before := strings.TrimSpace(sel[start:i])
	if before == "" && start > 0 {
		// a:is(:hover, :focus): it's the element outside the brackets.
		if open < 0 {
			if open = strings.LastIndex(sel[:i], "("); open < 0 {
				return ""
			}
		}
		name := strings.LastIndex(sel[:open], ":")
		if name < 0 || strings.HasPrefix(sel[name:], ":not(") {
			return ""
		}
		end, depth := open, 0
		for ; end < len(sel); end++ {
			if sel[end] == '(' {
				depth++
			} else if sel[end] == ')' {
				if depth--; depth == 0 {
					break
				}
			}
		}
		return hoverBase(sel[:name] + ":hover" + sel[min(end+1, len(sel)):])
	}
	if open >= 4 && strings.HasSuffix(sel[:open], ":not") {
		return ""
	}
	// On to the end of the compound.
	end := i + len(":hover")
	depth = 0
scan:
	for ; end < len(sel); end++ {
		switch c := sel[end]; {
		case c == '\\':
			end++
		case c == '(' || c == '[':
			depth++
		case c == ']' || c == ')' && depth > 0:
			depth--
		case c == ')', depth == 0 && (c == ' ' || c == ',' || c == '>' || c == '+' || c == '~'):
			break scan
		}
	}
	base := before + stateRE.ReplaceAllString(sel[i+len(":hover"):min(end, len(sel))], "")
	base = strings.TrimSpace(pseudoElementRE.ReplaceAllString(base, ""))
	if base == "" || strings.HasSuffix(base, ">") || strings.HasSuffix(base, "+") || strings.HasSuffix(base, "~") {
		return ""
	}
	if strings.HasSuffix(before, " ") {
		return ""
	}
	return base
}

// splitTopLevel splits s at sep outside strings and brackets.
func splitTopLevel(s string, sep byte) []string {
	var out []string
	for i := 0; i <= len(s); {
		end, _ := scanCSS(s, i, string(sep))
		if part := strings.TrimSpace(s[i:end]); part != "" {
			out = append(out, part)
		}
		i = end + 1
	}
	return out
}

// sheetTexts are the stylesheets among files, the pages' <style> elements
// and what scripts put in the page.
func sheetTexts(files []*MirrorFile, live []liveSheet) []string {
	var out []string
	for _, f := range files {
		switch kindOf(f) {
		case "css":
			out = append(out, string(f.Data))
		case "html":
			out = append(out, styleBlocks(f.Data)...)
		}
	}
	for _, s := range live {
		out = append(out, s.css)
	}
	return out
}

var slugRE = regexp.MustCompile(`[^a-z0-9]+`)

func kitSlug(s, fallback string) string {
	s = strings.Trim(slugRE.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 36 {
		s = strings.Trim(s[:36], "-")
	}
	if s == "" {
		return fallback
	}
	return s
}

// settleArt finds each picture's file in the copy, and keeps the image
// files used as icons and drawings with the rest of them, in the kit's
// icons/ and drawings/.
func (k *DesignKit) settleArt() {
	byPath := map[string]*MirrorFile{}
	for _, f := range k.Mirror.Files {
		byPath[f.Path] = f
	}
	names := map[string]bool{}
	for _, d := range k.Drawings {
		names[d.File] = true
	}
	kept := map[string]int{} // by source, the drawing it became
	for i := range k.Pictures {
		pic := &k.Pictures[i]
		src := pic.Src
		var data []byte
		var typ, base string
		if strings.HasPrefix(src, "data:") {
			typ, data = dataURL(src)
			base = kitSlug(firstNonEmpty(pic.Alt, strings.TrimPrefix(path.Ext(pic.Name), ".")), "")
		} else {
			if u, err := url.Parse(src); err == nil {
				u.Fragment = ""
				src = u.String()
				base = kitSlug(strings.TrimSuffix(path.Base(u.Path), path.Ext(u.Path)), "")
			}
			if p := k.Mirror.paths[src]; p != "" && byPath[p] != nil {
				pic.File = "site/" + p
				typ, data = byPath[p].Type, byPath[p].Data
			}
		}
		dir := map[string]string{"icon": "icons/", "drawing": "drawings/", "logo": "logos/", "texture": "drawings/"}[pic.Role]
		vector := strings.Contains(typ, "svg")
		if dir == "" || len(data) == 0 {
			continue
		}
		if j, ok := kept[src+pic.Role]; ok {
			d := &k.Drawings[j]
			d.Count++
			d.Places = addOne(d.Places, pic.Where, 6)
			d.Sizes = addOne(d.Sizes, fmt.Sprintf("%g×%g", pic.Width, pic.Height), 5)
			pic.File = d.File
			continue
		}
		ext := firstNonEmpty(extFor(typ), ".img")
		file := dir + firstNonEmpty(base, pic.Role) + ext
		for n := 2; names[file]; n++ {
			file = fmt.Sprintf("%s%s-%d%s", dir, firstNonEmpty(base, pic.Role), n, ext)
		}
		if len(data) > 3<<20 && pic.File != "" {
			file, data = pic.File, nil // big: it stays where it is in the copy
		}
		names[file] = true
		d := KitDrawing{File: file, Kind: pic.Role, Count: 1, Seen: true, Data: data, From: strings.TrimPrefix(pic.File, "site/"),
			Sizes: []string{fmt.Sprintf("%g×%g", pic.Width, pic.Height)}, Places: []string{pic.Where}}
		if vector && data != nil {
			d.Markup = string(data)
			if m := viewBoxRE.FindStringSubmatch(d.Markup); m != nil {
				d.ViewBox = m[1]
			}
		}
		if pic.Alt != "" {
			d.Beside = []string{pic.Alt}
		}
		pic.File = file
		kept[src+pic.Role] = len(k.Drawings)
		k.Drawings = append(k.Drawings, d)
	}
}

var viewBoxRE = regexp.MustCompile(`viewBox=["']([^"']+)["']`)

func addOne(list []string, s string, max int) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	if s == "" || len(list) >= max {
		return list
	}
	return append(list, s)
}

// dataURL is a data: address's type and contents.
func dataURL(s string) (string, []byte) {
	head, body, ok := strings.Cut(strings.TrimPrefix(s, "data:"), ",")
	if !ok {
		return "", nil
	}
	typ, _, _ := strings.Cut(head, ";")
	if strings.Contains(head, ";base64") {
		data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(body))
		if err != nil {
			return typ, nil
		}
		return typ, data
	}
	if t, err := url.PathUnescape(body); err == nil {
		body = t
	}
	return typ, []byte(body)
}

// groundFor is the colour to show a drawing on so it's seen: the page's own
// when it can be.
func groundFor(d *KitDrawing, ink, paper string) string {
	colours := append(append([]string{}, d.Fills...), d.Strokes...)
	if len(colours) == 0 {
		colours = []string{ink}
	}
	best, most := paper, -1
	for _, ground := range []string{paper, "#ffffff", "#17171a"} {
		seen := 0
		for _, c := range colours {
			if c == "gradient" || colourDistance(c, ground) >= 30 {
				seen++
			}
		}
		if seen > most {
			best, most = ground, seen
		}
	}
	return best
}

// drawSheet draws the icons and drawings on one picture, to see their style
// at a glance. It leaves the page it's given.
func (k *DesignKit) drawSheet(ctx context.Context, p *Page) {
	paper := "#ffffff"
	if k.Design != nil && len(k.Design.Backgrounds) > 0 {
		paper = k.Design.Backgrounds[0].Value
	}
	var icons, drawings strings.Builder
	ni, nd := 0, 0
	cell := func(b *strings.Builder, d *KitDrawing, max string) {
		ink := firstNonEmpty(d.Colour, "#222222")
		ground := groundFor(d, ink, paper)
		fmt.Fprintf(b, `<figure><div style="background:%s;color:%s;%s">%s</div><figcaption>%s</figcaption></figure>`,
			html.EscapeString(ground), html.EscapeString(ink), max, d.Markup, html.EscapeString(strings.TrimSuffix(path.Base(d.File), path.Ext(d.File))))
	}
	for i := range k.Drawings {
		d := &k.Drawings[i]
		switch {
		case d.Markup == "" || len(d.Markup) > 200000:
		case d.Kind == "icon" && ni < 84:
			ni++
			cell(&icons, d, "")
		case d.Kind == "drawing" && nd < 12:
			nd++
			cell(&drawings, d, "")
		}
	}
	if ni+nd == 0 {
		return
	}
	if _, err := p.Call(ctx, "Page.navigate", map[string]any{"url": "about:blank"}); err != nil {
		return
	}
	time.Sleep(150 * time.Millisecond)
	_, _ = p.Call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{"width": 1120, "height": 800, "deviceScaleFactor": 1, "mobile": false})
	page := `<!doctype html><meta charset="utf-8"><style>
body { margin: 0; padding: 20px; width: 1080px; background: #f1f1f2; font: 10px/1.3 system-ui, sans-serif; color: #444 }
.i, .d { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 14px }
figure { margin: 0; width: 82px } .d figure { width: 262px }
figure div { height: 56px; display: flex; align-items: center; justify-content: center; border-radius: 6px; overflow: hidden } .d figure div { height: 190px }
.i svg { width: auto; height: 28px; max-width: 60px } .d svg { width: auto; height: auto; max-width: 242px; max-height: 170px }
figcaption { margin-top: 3px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: center }
</style><body><div class="i">` + icons.String() + `</div><div class="d">` + drawings.String() + `</div></body>`
	frame := mainFrameID(ctx, p)
	if _, err := p.Call(ctx, "Page.setDocumentContent", map[string]any{"frameId": frame, "html": page}); err != nil {
		return
	}
	time.Sleep(200 * time.Millisecond)
	var h float64
	if raw, err := evaluate(ctx, p, "document.body ? document.body.scrollHeight : 0"); err == nil {
		_ = json.Unmarshal(raw, &h)
	}
	if h < 40 {
		return
	}
	k.Sheet = screenshot(ctx, p, map[string]any{"x": 0, "y": 0, "width": 1120, "height": math.Min(h, 2400), "scale": 1}, 80)
}
