package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// partArt is what one part of a page is illustrated with, how it reacts to
// the pointer, and the details that set it apart.
type partArt struct {
	Icons struct {
		Count  int       `json:"count"`
		Sizes  []float64 `json:"sizes"`
		Lines  int       `json:"lines"`
		Solid  int       `json:"solid"`
		Widths []float64 `json:"widths"`
		Names  []string  `json:"names"`
	} `json:"icons"`
	Logos    int          `json:"logos"`
	Drawings int          `json:"drawings"`
	Textures []string     `json:"textures"`
	Pictures []KitPicture `json:"pictures"`
	Details  []KitDetail  `json:"details"`

	Reactions []KitReaction `json:"-"`
	hovered   bool          // whether reactions were looked for
}

// measureArt reads a part's art. sheets are the page's stylesheets, to find
// what reacts to the pointer; without them that isn't looked at.
func measureArt(ctx context.Context, p *Page, world int, sel string, sheets []string) *partArt {
	q, _ := json.Marshal(sel)
	raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiArt.part(%s)", q))
	var a *partArt
	if err != nil || json.Unmarshal(raw, &a) != nil || a == nil {
		return nil
	}
	if sheets != nil {
		a.hovered = true
		a.Reactions = takeReactions(ctx, p, world, sheets, firstNonEmpty(sel, "body"), 14)
	}
	return a
}

// pageSheets is the text of every stylesheet on the page, those of other
// sites and those scripts made included. It's never nil.
func pageSheets(ctx context.Context, p *Page) []string {
	out := []string{}
	var mu sync.Mutex
	var ids []string
	off := p.On("CSS.styleSheetAdded", func(raw json.RawMessage) {
		var e struct {
			Header struct {
				ID string `json:"styleSheetId"`
			} `json:"header"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Header.ID != "" {
			mu.Lock()
			ids = append(ids, e.Header.ID)
			mu.Unlock()
		}
	})
	defer off()
	for _, m := range []string{"DOM.enable", "CSS.enable"} {
		if _, err := p.Call(ctx, m, nil); err != nil {
			return out
		}
	}
	defer func() {
		_, _ = p.Call(ctx, "CSS.disable", nil)
		_, _ = p.Call(ctx, "DOM.disable", nil)
	}()
	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	list := append([]string{}, ids...)
	mu.Unlock()
	size := 0
	for _, id := range list {
		raw, err := p.Call(ctx, "CSS.getStyleSheetText", map[string]any{"styleSheetId": id})
		var s struct {
			Text string `json:"text"`
		}
		if err != nil || json.Unmarshal(raw, &s) != nil {
			continue
		}
		if size += len(s.Text); size > 12<<20 {
			break
		}
		out = append(out, s.Text)
	}
	return out
}

// compareArt lists what matches and what differs between what a
// reference's part and a page's part are illustrated with, as compareParts
// does for their styles.
func compareArt(r, p *partArt) (same, diffs, notes []string) {
	// Icons.
	ri, pi := r.Icons, p.Icons
	switch {
	case ri.Count > 0 && pi.Count == 0:
		s := fmt.Sprintf("icons: the reference's part has %d (%s), the page's has none", ri.Count, iconWords(r))
		if len(ri.Names) > 0 {
			s += "; by " + strings.Join(quoteAll(firstOf(ri.Names, 5)), ", ")
		}
		diffs = append(diffs, s)
	case ri.Count > 0:
		var d []string
		if ri.Count >= 4 && pi.Count*3 < ri.Count {
			d = append(d, fmt.Sprintf("how many %d → %d", ri.Count, pi.Count))
		}
		if a, b := median(ri.Sizes), median(pi.Sizes); !near(a, b, 3, 0.22) {
			d = append(d, fmt.Sprintf("size %s → %s", pxs(a), pxs(b)))
		}
		if a, b := drawnIn(r), drawnIn(p); a != "" && b != "" && a != b {
			d = append(d, fmt.Sprintf("drawn as %s → %s", a, b))
		} else if a == "lines" && b == "lines" {
			if a, b := median(ri.Widths), median(pi.Widths); !near(a, b, 0.35, 0.25) {
				d = append(d, fmt.Sprintf("line thickness %spx → %spx", ratio(a), ratio(b)))
			}
		}
		if len(d) > 0 {
			diffs = append(diffs, "icons: "+strings.Join(d, "; "))
		} else {
			same = append(same, "icons: "+iconWords(r))
		}
	}

	// Pictures.
	switch {
	case len(r.Pictures) > 0 && len(p.Pictures) == 0:
		diffs = append(diffs, fmt.Sprintf("pictures: the reference's part shows %d (%s), the page's shows none", len(r.Pictures), pictureWords(largest(r.Pictures))))
	case len(r.Pictures) > 0:
		var d []string
		if len(r.Pictures) >= 4 && len(p.Pictures)*3 < len(r.Pictures) {
			d = append(d, fmt.Sprintf("how many %d → %d", len(r.Pictures), len(p.Pictures)))
		}
		rl, pl := largest(r.Pictures), largest(p.Pictures)
		if a, b := rl.Width/math.Max(1, rl.Height), pl.Width/math.Max(1, pl.Height); !near(a, b, 0.12, 0.2) {
			d = append(d, fmt.Sprintf("the biggest one's proportions %s (%.0f×%.0f) → %s (%.0f×%.0f)", rl.Shape, rl.Width, rl.Height, pl.Shape, pl.Width, pl.Height))
		}
		d = append(d, treatmentDiffs(r.Pictures, p.Pictures)...)
		if len(d) > 0 {
			diffs = append(diffs, "pictures: "+strings.Join(d, "; "))
		} else {
			same = append(same, "pictures: "+pictureWords(rl))
		}
	}

	// Drawings and textures.
	if r.Drawings > 0 && p.Drawings == 0 {
		diffs = append(diffs, fmt.Sprintf("drawings: the reference's part has %d (illustrations, stickers, doodles, charts), the page's has none", r.Drawings))
	} else if r.Drawings > 0 {
		same = append(same, fmt.Sprintf("drawings: %d → %d", r.Drawings, p.Drawings))
	}
	if len(r.Textures) > 0 && len(p.Textures) == 0 {
		diffs = append(diffs, fmt.Sprintf("texture: the reference's part has one on %s, the page's has none", strings.Join(firstOf(r.Textures, 3), ", ")))
	}
	if r.Logos >= 3 && p.Logos == 0 {
		notes = append(notes, fmt.Sprintf("the reference's part shows %d logos; the page's shows none", r.Logos))
	}

	// The details that set it apart: a kind of them the page has none of.
	has := map[string]bool{}
	for _, d := range p.Details {
		has[d.Kind] = true
	}
	var kinds []string
	first, more := map[string]string{}, map[string]int{}
	for _, d := range r.Details {
		if has[d.Kind] {
			continue
		}
		if first[d.Kind] == "" {
			first[d.Kind] = d.Text
			kinds = append(kinds, d.Kind)
			continue
		}
		more[d.Kind]++
	}
	for _, kind := range kinds {
		s := clip(first[kind], 200)
		if more[kind] > 0 {
			s += fmt.Sprintf(" (and %d more like it)", more[kind])
		}
		what, ok := detailWords[kind]
		if !ok {
			continue
		}
		if kind == "mark" || kind == "emoji" || kind == "video" {
			notes = append(notes, fmt.Sprintf("%s on the reference's part, not on the page's: %s", what, s))
			continue
		}
		diffs = append(diffs, fmt.Sprintf("missing detail, %s: %s", what, s))
	}

	// Under the pointer.
	if r.hovered && p.hovered && len(r.Reactions) > 0 {
		if len(p.Reactions) == 0 {
			diffs = append(diffs, "under the pointer: nothing on the page's part changes; on the reference's, "+strings.Join(reactionWords(r.Reactions, 3), "; "))
		} else {
			rk, pk := reactionKinds(r.Reactions), reactionKinds(p.Reactions)
			var missing []string
			for _, k := range reactionOrder {
				if ex, ok := rk[k]; ok {
					if _, ok := pk[k]; !ok {
						missing = append(missing, fmt.Sprintf("%s (%s)", k, ex))
					}
				}
			}
			if len(missing) > 0 {
				diffs = append(diffs, "under the pointer, not on the page's part: "+strings.Join(firstOf(missing, 4), "; "))
			} else {
				same = append(same, "under the pointer: "+strings.Join(reactionWords(r.Reactions, 1), ""))
			}
		}
	}
	return same, diffs, notes
}

// detailWords names each kind of detail.
var detailWords = map[string]string{
	"cursor": "its own pointer", "tilted": "something set at an angle", "overlap": "things that overlap", "phrase": "words set apart from the rest of their line",
	"text": "a text effect", "underline": "its own underline", "emoji": "an emoji or symbol as a picture", "blended": "a blend mode", "glass": "glass (a blurred backdrop)",
	"glow": "a soft glow", "gradient": "a gradient", "pattern": "a repeating pattern", "fade": "a faded edge", "cut": "a cut-out shape", "lines": "dashed or dotted lines",
	"mark": "a small drawn mark", "canvas": "a canvas a script draws on", "video": "a video that plays by itself", "scroll": "something tied to scrolling",
}

func iconWords(a *partArt) string {
	s := drawnIn(a)
	switch s {
	case "lines":
		if w := median(a.Icons.Widths); w > 0 {
			s += " " + ratio(w) + "px thick"
		}
	case "":
		s = "lines and solid"
	}
	return s + ", " + pxs(median(a.Icons.Sizes))
}

// drawnIn is "lines" or "solid" when most of a part's icons are.
func drawnIn(a *partArt) string {
	n := a.Icons.Lines + a.Icons.Solid
	switch {
	case n == 0:
		return ""
	case a.Icons.Lines*10 >= n*7:
		return "lines"
	case a.Icons.Solid*10 >= n*7:
		return "solid"
	}
	return ""
}

func median(list []float64) float64 {
	if len(list) == 0 {
		return 0
	}
	l := append([]float64{}, list...)
	sort.Float64s(l)
	return l[len(l)/2]
}

func quoteAll(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = strconv.Quote(s)
	}
	return out
}

func largest(list []KitPicture) KitPicture {
	best := list[0]
	for _, p := range list {
		if p.Width*p.Height > best.Width*best.Height {
			best = p
		}
	}
	return best
}

func pictureWords(p KitPicture) string {
	s := fmt.Sprintf("%.0f×%.0f, %s", p.Width, p.Height, p.Shape)
	if len(p.Treatment) > 0 {
		s += ", " + clip(strings.Join(p.Treatment, ", "), 160)
	}
	return s
}

// treatmentKinds are the ways a picture is shown that can be told apart,
// by how KitPicture.Treatment says them.
var treatmentKinds = []string{"corner radius", "fully round", "border", "shadow", "filter", "mix-blend-mode", "in a frame", "tilted", "clip-path", "fades out", "overlaid", "cut to a shape"}

func treatmentsOf(list []KitPicture) map[string][]string {
	out := map[string][]string{}
	for _, p := range list {
		for _, t := range p.Treatment {
			for _, k := range treatmentKinds {
				if strings.HasPrefix(t, k) {
					out[k] = append(out[k], t)
					break
				}
			}
		}
	}
	return out
}

// treatmentDiffs is what's done to at least half of the reference's
// pictures and not to the page's, and corners that differ.
func treatmentDiffs(r, p []KitPicture) []string {
	var d []string
	rt, pt := treatmentsOf(r), treatmentsOf(p)
	for _, k := range treatmentKinds {
		ex := rt[k]
		if len(ex)*2 < len(r) {
			continue
		}
		if len(pt[k]) == 0 {
			if k == "corner radius" && len(pt["fully round"]) > 0 || k == "fully round" && len(pt["corner radius"]) > 0 {
				d = append(d, fmt.Sprintf("corners: %s → %s", ex[0], firstNonEmpty(append(append([]string{}, pt["fully round"]...), pt["corner radius"]...)[0])))
				continue
			}
			d = append(d, clip(ex[0], 130)+" → none")
			continue
		}
		if k == "corner radius" {
			if a, b := firstNumber(ex[0]), firstNumber(pt[k][0]); !near(a, b, 2, 0.2) {
				d = append(d, fmt.Sprintf("%s → %s", ex[0], pxs(b)))
			}
		}
	}
	return d
}

// firstNumber is the first number in s.
func firstNumber(s string) float64 {
	i := strings.IndexAny(s, "0123456789")
	if i < 0 {
		return 0
	}
	j := i
	for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
		j++
	}
	f, _ := strconv.ParseFloat(s[i:j], 64)
	return f
}

var reactionOrder = []string{"it grows or shrinks", "it moves", "it turns", "something in it shows or hides", "its shadow changes", "its background changes", "its colour changes", "its border changes", "its underline changes"}

// reactionKinds is the ways a part's elements change under the pointer,
// each with one example.
func reactionKinds(list []KitReaction) map[string]string {
	out := map[string]string{}
	for _, r := range list {
		for _, c := range r.Changes {
			props := c
			if i := strings.Index(c, ": "); i >= 0 && !strings.Contains(c[:i], " → ") {
				props = c[i+2:]
			}
			if strings.HasSuffix(c, " appears") {
				props = "opacity"
			}
			for _, change := range strings.Split(props, ", ") {
				kind := ""
				switch name, _, _ := strings.Cut(change, " "); {
				case name == "scale" || name == "transform" && strings.Contains(change, "scale("):
					kind = reactionOrder[0]
				case name == "translate" || name == "transform" && strings.Contains(change, "translate("):
					kind = reactionOrder[1]
				case name == "rotate" || name == "transform" && strings.Contains(change, "rotate("):
					kind = reactionOrder[2]
				case name == "opacity" || name == "visibility" || name == "clip-path" || name == "max-height" || name == "grid-template-rows" || name == "width" || name == "height":
					kind = reactionOrder[3]
				case name == "box-shadow":
					kind = reactionOrder[4]
				case name == "background-color" || name == "background-image" || name == "backdrop-filter":
					kind = reactionOrder[5]
				case name == "color" || name == "fill" || name == "stroke" || name == "filter":
					kind = reactionOrder[6]
				case strings.HasPrefix(name, "border-"):
					kind = reactionOrder[7]
				case strings.HasPrefix(name, "text-decoration") || name == "text-underline-offset" || name == "background-size":
					kind = reactionOrder[8]
				}
				if kind != "" && out[kind] == "" {
					out[kind] = r.Target + ": " + clip(c, 120)
				}
			}
		}
	}
	return out
}

func reactionWords(list []KitReaction, n int) []string {
	var out []string
	for i, r := range list {
		if i == n {
			break
		}
		out = append(out, r.Target+" "+clip(strings.Join(r.Changes, "; "), 160))
	}
	return out
}
