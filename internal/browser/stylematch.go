package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"spinui/internal/steps"
)

//go:embed match.js
var matchJS string

// PartPair is a part of a reference site and the part of a page meant to
// look like it, each a CSS selector ("" for the whole page).
type PartPair struct {
	Name      string `json:"name,omitempty"`
	Reference string `json:"reference"`
	Page      string `json:"page"`
}

// MatchOptions says how to reach the reference and at which sizes to look.
type MatchOptions struct {
	// Dial makes the reference's connections; it must refuse this computer
	// and private networks. The page, on this computer, is opened without it.
	Dial  func(ctx context.Context, network, addr string) (net.Conn, error)
	Views []Viewport // default desktop and phone
}

// StyleMatch is how a page's parts are styled next to a reference's.
type StyleMatch struct {
	Reference string
	Page      string
	Views     []MatchView
	// Unseen are the reference's main parts that no pair covers.
	Unseen []KitSection
}

// MatchView is the parts at one screen size.
type MatchView struct {
	Viewport Viewport
	Parts    []PartMatch
}

// PartMatch is one part of both pages.
type PartMatch struct {
	Pair    PartPair
	Problem string   // why the part couldn't be compared
	Same    []string // what matches, one line a kind
	Diffs   []string // what doesn't, one line a kind, reference → page
	Notes   []string // what the reference has that the page's content may not call for
	// The part's first screenful on each, as JPEG.
	ReferenceShot, PageShot []byte
}

// Differences counts the differences, and the parts that couldn't be
// compared, at every size.
func (m *StyleMatch) Differences() int {
	n := 0
	for _, v := range m.Views {
		for _, p := range v.Parts {
			n += len(p.Diffs)
			if p.Problem != "" {
				n++
			}
		}
	}
	return n
}

// MatchStyles opens a reference site and a page side by side at each
// screen size, and compares each pair of parts: the fonts the browser
// really drew their text with, type sizes, weights, line heights and
// letter spacing by role, colours, the box (width, padding, background,
// corners, shadow, border, grid), the first button, what moves, and what
// it's illustrated with: icons, pictures, drawings, textures, what changes
// under the pointer, and the details that set it apart.
func MatchStyles(ctx context.Context, referenceURL, pageURL string, pairs []PartPair, opts MatchOptions) (*StyleMatch, error) {
	if opts.Dial == nil {
		return nil, errors.New("MatchStyles needs a Dial")
	}
	views := opts.Views
	if len(views) == 0 {
		views = []Viewport{Desktop, Phone}
	}
	if len(pairs) == 0 {
		pairs = []PartPair{{Name: "the whole page"}}
	}
	comparing := func(vp Viewport) *steps.Step { return steps.Start(ctx, "Comparing them at "+vp.Name+" size") }
	step := comparing(views[0])

	var (
		ref, page       *Browser
		g               *guard
		refErr, pageErr error
		wg              sync.WaitGroup
	)
	wg.Add(2)
	go func() { defer wg.Done(); ref, g, refErr = launchGuarded(ctx, opts.Dial) }()
	go func() { defer wg.Done(); page, pageErr = launchForCheck(ctx) }()
	wg.Wait()
	if ref != nil {
		defer g.close()
		defer ref.Close()
	}
	if page != nil {
		defer page.Close()
	}
	if refErr != nil {
		return nil, refErr
	}
	if pageErr != nil {
		return nil, pageErr
	}

	out := &StyleMatch{Reference: referenceURL, Page: pageURL}
	for i, vp := range views {
		if i > 0 {
			step = comparing(vp)
		}
		var (
			rs, ps         []measured
			unseen         []KitSection
			rErr, pErr     error
			wgv            sync.WaitGroup
			refSel, pgSels []string
		)
		for _, pr := range pairs {
			refSel = append(refSel, pr.Reference)
			pgSels = append(pgSels, pr.Page)
		}
		wgv.Add(2)
		go func() { defer wgv.Done(); rs, unseen, rErr = measureParts(ctx, ref, g, referenceURL, vp, refSel) }()
		go func() { defer wgv.Done(); ps, _, pErr = measureParts(ctx, page, nil, pageURL, vp, pgSels) }()
		wgv.Wait()
		if rErr != nil {
			return nil, fmt.Errorf("couldn't open the reference: %w", rErr)
		}
		if pErr != nil {
			return nil, fmt.Errorf("couldn't open the page: %w", pErr)
		}
		view := MatchView{Viewport: vp}
		for i, pr := range pairs {
			pm := PartMatch{Pair: pr, ReferenceShot: rs[i].shot, PageShot: ps[i].shot}
			switch {
			case rs[i].style.Error != "":
				pm.Problem = "on the reference, " + rs[i].style.Error
			case ps[i].style.Error != "":
				pm.Problem = "on the page, " + ps[i].style.Error
			default:
				pm.Same, pm.Diffs, pm.Notes = compareParts(&rs[i].style, &ps[i].style)
				if rs[i].art != nil && ps[i].art != nil {
					same, diffs, notes := compareArt(rs[i].art, ps[i].art)
					pm.Same, pm.Diffs, pm.Notes = append(pm.Same, same...), append(pm.Diffs, diffs...), append(pm.Notes, notes...)
				}
			}
			view.Parts = append(view.Parts, pm)
		}
		out.Views = append(out.Views, view)
		if !vp.Mobile || len(views) == 1 {
			out.Unseen = unseen
		}
		n := 0
		for _, pm := range view.Parts {
			n += len(pm.Diffs)
		}
		step.Done("Compared them at "+vp.Name+" size", countOf(n, "difference", "differences"))
	}
	return out, nil
}

type measured struct {
	style partStyle
	art   *partArt
	shot  []byte
}

// partStyle is what match.js measures of a part.
type partStyle struct {
	Error string
	Found bool
	Box   struct {
		X, Y, Width, Height float64
		Padding             []float64
		Background          string
		Image               bool
		Radius              float64
		Shadow              bool
		Border              string
		Display, Direction  string
		Gap                 float64
		Columns             int
	}
	Chars   int
	Text    map[string]*textStyle
	Fonts   []*fontShare
	Colours struct {
		Text, Backgrounds []colourShare
	}
	Button *buttonStyle
	Motion struct {
		Animated, Transitions int
		Names, Easings        []string
	}
}

type textStyle struct {
	Family                                  string
	Size, Weight, LineHeight, LetterSpacing float64
	Color, Transform                        string
	Italic                                  bool
	Share                                   int
	Sample, Mark                            string
	Rendered                                string // the font the browser drew it with
}

type fontShare struct {
	Family   string
	Share    int
	Mark     string
	Rendered string
}

type colourShare struct {
	Color string
	Share float64
}

type buttonStyle struct {
	Text, Background, Color, Border string
	Image                           bool
	Radius, Size, Weight            float64
	Padding                         []float64
}

// measureParts opens a page at one size and measures each part. It also
// returns the page's main parts that none of sels covers.
func measureParts(parent context.Context, b *Browser, g *guard, pageURL string, vp Viewport, sels []string) ([]measured, []KitSection, error) {
	ctx, cancel := context.WithTimeout(parent, 150*time.Second)
	defer cancel()
	p, w, _, err := openPage(ctx, b, g, pageURL, vp, false, nil)
	if err != nil {
		return nil, nil, err
	}
	defer p.Close()
	defer w.stop()
	world, err := isolatedWorld(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	// What appears as it's scrolled to, appears; fonts load.
	_, _ = evaluateIn(ctx, p, world, scrollThroughJS)
	_, _ = evaluateIn(ctx, p, world, "document.fonts ? document.fonts.ready.then(() => true) : true")
	if _, err := evaluateIn(ctx, p, world, "globalThis.__spinuiMatch = "+strings.TrimSpace(matchJS)+"; globalThis.__spinuiArt = "+strings.TrimSpace(artJS)+"; true"); err != nil {
		return nil, nil, err
	}
	// Nothing is under a finger, so only a pointer's size is checked for it.
	var sheets []string
	if !vp.Mobile {
		sheets = pageSheets(ctx, p)
	}
	out := make([]measured, len(sels))
	for i, sel := range sels {
		q, _ := json.Marshal(sel)
		_, _ = evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiMatch.reveal(%s)", q))
		_, _ = evaluateIn(ctx, p, world, settleJS)
		raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiMatch.measure(%s)", q))
		if err != nil {
			out[i].style.Error = err.Error()
			continue
		}
		if err := json.Unmarshal(raw, &out[i].style); err != nil {
			out[i].style.Error = err.Error()
			continue
		}
		st := &out[i].style
		if st.Error != "" {
			continue
		}
		var marks []string
		for _, t := range st.Text {
			marks = append(marks, t.Mark)
		}
		for _, f := range st.Fonts {
			marks = append(marks, f.Mark)
		}
		drawn := platformFonts(ctx, p, marks)
		for _, t := range st.Text {
			t.Rendered = drawn[t.Mark]
		}
		for _, f := range st.Fonts {
			f.Rendered = drawn[f.Mark]
		}
		if st.Box.Width >= 1 && st.Box.Height >= 1 {
			out[i].shot = screenshot(ctx, p, map[string]any{
				"x": st.Box.X, "y": st.Box.Y, "width": math.Min(st.Box.Width, float64(vp.Width)),
				"height": math.Min(st.Box.Height, float64(vp.Height)), "scale": 1,
			}, 70)
		}
		_, _ = evaluateIn(ctx, p, world, "__spinuiMatch.unmark()")
		out[i].art = measureArt(ctx, p, world, sel, sheets)
	}
	var unseen []KitSection
	if len(sels) > 0 && sels[0] != "" {
		q, _ := json.Marshal(sels)
		if raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiArt.unseen(%s)", q)); err == nil {
			_ = json.Unmarshal(raw, &unseen)
		}
	}
	return out, unseen, nil
}

// platformFonts asks the browser which font drew the text of each element
// marked data-spinui-match: the font a page names may not be the one it
// got, when its file didn't load.
func platformFonts(ctx context.Context, p *Page, marks []string) map[string]string {
	out := map[string]string{}
	if len(marks) == 0 {
		return out
	}
	for _, m := range []string{"DOM.enable", "CSS.enable"} {
		if _, err := p.Call(ctx, m, nil); err != nil {
			return out
		}
	}
	defer func() {
		_, _ = p.Call(ctx, "CSS.disable", nil)
		_, _ = p.Call(ctx, "DOM.disable", nil)
	}()
	raw, err := p.Call(ctx, "DOM.getDocument", map[string]any{"depth": 0})
	var doc struct {
		Root struct {
			NodeID int `json:"nodeId"`
		} `json:"root"`
	}
	if err != nil || json.Unmarshal(raw, &doc) != nil || doc.Root.NodeID == 0 {
		return out
	}
	for _, m := range marks {
		if _, done := out[m]; done || m == "" {
			continue
		}
		raw, err := p.Call(ctx, "DOM.querySelector", map[string]any{"nodeId": doc.Root.NodeID, "selector": `[data-spinui-match="` + m + `"]`})
		var node struct {
			NodeID int `json:"nodeId"`
		}
		if err != nil || json.Unmarshal(raw, &node) != nil || node.NodeID == 0 {
			continue
		}
		raw, err = p.Call(ctx, "CSS.getPlatformFontsForNode", map[string]any{"nodeId": node.NodeID})
		var fonts struct {
			Fonts []struct {
				FamilyName string `json:"familyName"`
				GlyphCount int    `json:"glyphCount"`
			} `json:"fonts"`
		}
		if err != nil || json.Unmarshal(raw, &fonts) != nil {
			continue
		}
		best := 0
		for _, f := range fonts.Fonts {
			if f.GlyphCount > best {
				best, out[m] = f.GlyphCount, f.FamilyName
			}
		}
	}
	return out
}

// compareParts lists what matches and what differs between a reference's
// part and a page's.
func compareParts(r, p *partStyle) (same, diffs, notes []string) {
	for _, role := range []string{"heading", "body", "small", "link", "button"} {
		rt, pt := r.Text[role], p.Text[role]
		if rt == nil {
			continue
		}
		label := role + " text"
		if pt == nil {
			if role == "heading" || role == "body" {
				diffs = append(diffs, fmt.Sprintf("%s: the reference's is %s; the page's part has none", label, rt.describe()))
			} else {
				notes = append(notes, fmt.Sprintf("%s: the reference's is %s; the page's part has none", label, rt.describe()))
			}
			continue
		}
		var d []string
		if !sameFont(rt.font(), pt.font()) {
			d = append(d, fmt.Sprintf("font %s → %s", rt.font(), pt.font()))
		}
		if !near(rt.Size, pt.Size, 1, 0.06) {
			d = append(d, fmt.Sprintf("size %s → %s", pxs(rt.Size), pxs(pt.Size)))
		}
		if math.Abs(rt.Weight-pt.Weight) > 50 {
			d = append(d, fmt.Sprintf("weight %s → %s", num(rt.Weight), num(pt.Weight)))
		}
		if rt.Size > 0 && pt.Size > 0 && math.Abs(rt.LineHeight/rt.Size-pt.LineHeight/pt.Size) > 0.08 {
			d = append(d, fmt.Sprintf("line height %s → %s", ratio(rt.LineHeight/rt.Size), ratio(pt.LineHeight/pt.Size)))
		}
		if rt.Size > 0 && pt.Size > 0 && math.Abs(rt.LetterSpacing/rt.Size-pt.LetterSpacing/pt.Size) > 0.012 {
			d = append(d, fmt.Sprintf("letter spacing %s → %s", pxs(rt.LetterSpacing), pxs(pt.LetterSpacing)))
		}
		if colourDistance(rt.Color, pt.Color) > 6 {
			d = append(d, fmt.Sprintf("colour %s → %s", rt.Color, pt.Color))
		}
		if rt.Transform != pt.Transform {
			d = append(d, fmt.Sprintf("case %s → %s", rt.Transform, pt.Transform))
		}
		if rt.Italic != pt.Italic {
			d = append(d, fmt.Sprintf("italic %v → %v", rt.Italic, pt.Italic))
		}
		if len(d) == 0 {
			same = append(same, fmt.Sprintf("%s: %s", label, rt.describe()))
		} else {
			diffs = append(diffs, fmt.Sprintf("%s (%q → %q): %s", label, clip(rt.Sample, 28), clip(pt.Sample, 28), strings.Join(d, "; ")))
		}
	}

	// Fonts: what the reference sets a good share of its text in, the
	// page should use too.
	var fontsOK, fontsMissing []string
	for _, rf := range r.Fonts {
		if rf.Share < 5 {
			continue
		}
		name := firstNonEmpty(rf.Rendered, rf.Family)
		found := false
		for _, pf := range p.Fonts {
			if sameFont(name, firstNonEmpty(pf.Rendered, pf.Family)) {
				found = true
				fontsOK = append(fontsOK, fmt.Sprintf("%s %d%% → %d%%", name, rf.Share, pf.Share))
				break
			}
		}
		if !found {
			fontsMissing = append(fontsMissing, fmt.Sprintf("%s (%d%% of the reference's text)", name, rf.Share))
		}
	}
	if len(fontsMissing) > 0 {
		diffs = append(diffs, "fonts the page doesn't draw any text in: "+strings.Join(fontsMissing, ", "))
	} else if len(fontsOK) > 0 {
		same = append(same, "fonts, by share of the text: "+strings.Join(fontsOK, ", "))
	}

	// Colours.
	var colourGaps []string
	check := func(list []colourShare, against [][]colourShare, min float64, what string) {
		for _, c := range list {
			if c.Share < min || c.Color == "" || c.Color == "transparent" {
				continue
			}
			best, bestD := "", math.Inf(1)
			for _, l := range against {
				for _, o := range l {
					if d := colourDistance(c.Color, o.Color); d < bestD {
						best, bestD = o.Color, d
					}
				}
			}
			if bestD > 6 {
				s := fmt.Sprintf("%s (%s%% of the %s)", c.Color, num(c.Share), what)
				if best != "" {
					s += ", nearest " + best
				}
				colourGaps = append(colourGaps, s)
			}
		}
	}
	both := [][]colourShare{p.Colours.Text, p.Colours.Backgrounds}
	check(r.Colours.Text, both, 1, "text")
	check(r.Colours.Backgrounds, both, 3, "background")
	if len(colourGaps) > 0 {
		diffs = append(diffs, "the reference's colours the page doesn't use: "+strings.Join(colourGaps, "; "))
	} else {
		same = append(same, "colours: every colour the reference's part uses is on the page's")
	}

	// The box.
	var box, boxSame []string
	rb, pb := r.Box, p.Box
	if colourDistance(rb.Background, pb.Background) > 5 {
		box = append(box, fmt.Sprintf("background %s → %s", rb.Background, pb.Background))
	} else {
		boxSame = append(boxSame, "background "+rb.Background)
	}
	if rb.Image && !pb.Image {
		box = append(box, "the reference's has a background image or gradient, the page's none")
	}
	if !near(rb.Width, pb.Width, 8, 0.1) {
		box = append(box, fmt.Sprintf("width %s → %s", pxs(rb.Width), pxs(pb.Width)))
	} else {
		boxSame = append(boxSame, "width "+pxs(rb.Width))
	}
	if len(rb.Padding) == 4 && len(pb.Padding) == 4 {
		ok := true
		for i := range rb.Padding {
			if !near(rb.Padding[i], pb.Padding[i], 4, 0.2) {
				ok = false
			}
		}
		if !ok {
			box = append(box, fmt.Sprintf("padding %s → %s", sidesString(rb.Padding), sidesString(pb.Padding)))
		} else if rb.Padding[0]+rb.Padding[1]+rb.Padding[2]+rb.Padding[3] > 0 {
			boxSame = append(boxSame, "padding "+sidesString(rb.Padding))
		}
	}
	if !near(rb.Radius, pb.Radius, 2, 0.15) {
		box = append(box, fmt.Sprintf("corner radius %s → %s", pxs(rb.Radius), pxs(pb.Radius)))
	}
	if rb.Shadow != pb.Shadow {
		box = append(box, fmt.Sprintf("shadow %s → %s", yesNo(rb.Shadow), yesNo(pb.Shadow)))
	}
	if (rb.Border == "") != (pb.Border == "") {
		box = append(box, fmt.Sprintf("border %s → %s", firstNonEmpty(rb.Border, "none"), firstNonEmpty(pb.Border, "none")))
	}
	if rb.Columns > 1 && rb.Columns != pb.Columns {
		box = append(box, fmt.Sprintf("grid columns %d → %d", rb.Columns, pb.Columns))
	}
	if strings.Contains(rb.Display, "flex") && !strings.Contains(pb.Display, "flex") && !strings.Contains(pb.Display, "grid") {
		box = append(box, fmt.Sprintf("layout %s → %s", rb.Display, pb.Display))
	}
	if rb.Gap > 0 && !near(rb.Gap, pb.Gap, 4, 0.2) {
		box = append(box, fmt.Sprintf("gap %s → %s", pxs(rb.Gap), pxs(pb.Gap)))
	}
	if len(box) > 0 {
		diffs = append(diffs, "the part's box: "+strings.Join(box, "; "))
	} else if len(boxSame) > 0 {
		same = append(same, "the part's box: "+strings.Join(boxSame, ", "))
	}

	// The first button.
	if r.Button != nil && p.Button == nil {
		notes = append(notes, fmt.Sprintf("the reference's part has a button (%q: %s); the page's has none", clip(r.Button.Text, 24), r.Button.describe()))
	} else if r.Button != nil {
		rb, pb := r.Button, p.Button
		var d []string
		if colourDistance(rb.Background, pb.Background) > 6 || rb.Image != pb.Image {
			d = append(d, fmt.Sprintf("background %s → %s", rb.Background, pb.Background))
		}
		if colourDistance(rb.Color, pb.Color) > 6 {
			d = append(d, fmt.Sprintf("text %s → %s", rb.Color, pb.Color))
		}
		if !near(rb.Radius, pb.Radius, 2, 0.15) && !(rb.Radius >= 99 && pb.Radius >= 99) {
			d = append(d, fmt.Sprintf("corner radius %s → %s", pxs(rb.Radius), pxs(pb.Radius)))
		}
		if len(rb.Padding) == 4 && len(pb.Padding) == 4 && (!near(rb.Padding[0], pb.Padding[0], 3, 0.25) || !near(rb.Padding[1], pb.Padding[1], 3, 0.25)) {
			d = append(d, fmt.Sprintf("padding %s → %s", sidesString(rb.Padding), sidesString(pb.Padding)))
		}
		if !near(rb.Size, pb.Size, 1, 0.08) {
			d = append(d, fmt.Sprintf("text size %s → %s", pxs(rb.Size), pxs(pb.Size)))
		}
		if (rb.Border == "") != (pb.Border == "") {
			d = append(d, fmt.Sprintf("border %s → %s", firstNonEmpty(rb.Border, "none"), firstNonEmpty(pb.Border, "none")))
		}
		if len(d) > 0 {
			diffs = append(diffs, fmt.Sprintf("button (%q → %q): %s", clip(rb.Text, 20), clip(pb.Text, 20), strings.Join(d, "; ")))
		} else {
			same = append(same, "button: "+rb.describe())
		}
	}

	// Motion.
	var motion []string
	rm, pmo := r.Motion, p.Motion
	if rm.Animated > 0 && pmo.Animated == 0 {
		motion = append(motion, fmt.Sprintf("nothing animates on the page's part; on the reference's %d %s (%s)", rm.Animated, plural(rm.Animated, "element does", "elements do"), strings.Join(firstOf(rm.Names, 4), ", ")))
	}
	if rm.Transitions > 0 && pmo.Transitions == 0 {
		motion = append(motion, fmt.Sprintf("nothing on the page's part has a transition; on the reference's %d %s", rm.Transitions, plural(rm.Transitions, "element has", "elements have")))
	}
	var missingCurves []string
	for _, e := range firstOf(rm.Easings, 3) {
		if e == "ease" || e == "linear" {
			continue
		}
		found := false
		for _, pe := range pmo.Easings {
			if pe == e {
				found = true
			}
		}
		if !found {
			missingCurves = append(missingCurves, e)
		}
	}
	if len(missingCurves) > 0 && len(motion) == 0 {
		motion = append(motion, "the reference's easing the page's part doesn't use: "+strings.Join(missingCurves, ", "))
	}
	if len(motion) > 0 {
		diffs = append(diffs, "motion: "+strings.Join(motion, "; "))
	} else if rm.Animated+rm.Transitions > 0 {
		same = append(same, fmt.Sprintf("motion: %d animated and %d with transitions → %d and %d, easing %s", rm.Animated, rm.Transitions, pmo.Animated, pmo.Transitions, strings.Join(firstOf(rm.Easings, 2), ", ")))
	}
	return same, diffs, notes
}

func (t *textStyle) font() string { return firstNonEmpty(t.Rendered, t.Family) }

func (t *textStyle) describe() string {
	s := fmt.Sprintf("%s %s/%s %s", t.font(), pxs(t.Size), pxs(t.LineHeight), num(t.Weight))
	if t.LetterSpacing != 0 {
		s += ", letter spacing " + pxs(t.LetterSpacing)
	}
	if t.Transform != "" && t.Transform != "none" {
		s += ", " + t.Transform
	}
	if t.Italic {
		s += ", italic"
	}
	return s + ", " + t.Color
}

func (b *buttonStyle) describe() string {
	bg := b.Background
	if b.Image {
		bg += " with a gradient or image"
	}
	s := fmt.Sprintf("%s on %s, %s %s, corner radius %s, padding %s", b.Color, bg, pxs(b.Size), num(b.Weight), pxs(b.Radius), sidesString(b.Padding))
	if b.Border != "" {
		s += ", border " + b.Border
	}
	return s
}

// sameFont compares font family names, leaving out case, quotes and the
// words "Variable" and "VF" that variable fonts add to a name.
func sameFont(a, b string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.Trim(strings.TrimSpace(s), `"'`))
		for _, w := range []string{" variable", " vf"} {
			s = strings.TrimSuffix(s, w)
		}
		return strings.TrimSpace(s)
	}
	return norm(a) == norm(b)
}

func near(a, b, abs, rel float64) bool {
	return math.Abs(a-b) <= math.Max(abs, rel*math.Max(math.Abs(a), math.Abs(b)))
}

func num(f float64) string { return strconv.FormatFloat(math.Round(f*10)/10, 'f', -1, 64) }

func pxs(f float64) string {
	if f == 0 {
		return "0"
	}
	return num(f) + "px"
}

func ratio(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) }

func sidesString(s []float64) string {
	if len(s) != 4 {
		return ""
	}
	if s[0] == s[1] && s[1] == s[2] && s[2] == s[3] {
		return pxs(s[0])
	}
	if s[0] == s[2] && s[1] == s[3] {
		return pxs(s[0]) + " " + pxs(s[1])
	}
	return strings.Join([]string{pxs(s[0]), pxs(s[1]), pxs(s[2]), pxs(s[3])}, " ")
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "none"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// countOf is a number of things: "1 file", "3 files".
func countOf(n int, one, many string) string {
	return fmt.Sprintf("%d %s", n, plural(n, one, many))
}

func firstOf(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	return list
}

// colourDistance is how far apart two colours look (CIE76 ΔE: about 2.3 is
// just noticeable), with a difference in opacity counted in too. Colours it
// can't read are as far apart as can be.
func colourDistance(a, b string) float64 {
	if a == b {
		return 0
	}
	ra, ga, ba, aa, ok1 := parseHex(a)
	rb, gb, bb, ab, ok2 := parseHex(b)
	if !ok1 || !ok2 {
		return 100
	}
	l1, a1, b1 := toLab(ra, ga, ba)
	l2, a2, b2 := toLab(rb, gb, bb)
	return math.Sqrt((l1-l2)*(l1-l2)+(a1-a2)*(a1-a2)+(b1-b2)*(b1-b2)) + 50*math.Abs(aa-ab)
}

func parseHex(s string) (r, g, b, a float64, ok bool) {
	if s == "transparent" {
		return 0, 0, 0, 0, true
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 && len(s) != 8 {
		return 0, 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	a = 1
	if len(s) == 8 {
		a = float64(v&0xff) / 255
		v >>= 8
	}
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255, a, true
}

func toLab(r, g, b float64) (l, a, bb float64) {
	lin := func(c float64) float64 {
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	r, g, b = lin(r), lin(g), lin(b)
	x := (0.4124*r + 0.3576*g + 0.1805*b) / 0.95047
	y := 0.2126*r + 0.7152*g + 0.0722*b
	z := (0.0193*r + 0.1192*g + 0.9505*b) / 1.08883
	f := func(t float64) float64 {
		if t > 0.008856 {
			return math.Cbrt(t)
		}
		return 7.787*t + 16.0/116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}
