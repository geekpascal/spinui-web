package browser

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"

	"spinui/internal/steps"
)

//go:embed kit.js
var kitJS string

//go:embed motion.js
var motionJS string

// DesignKit is a site's design taken apart, to build something else in its
// style: the site's own files, and what its pages are set in, styled and
// animated with, read from its stylesheets and scripts and from its first
// page in a browser at desktop and phone size.
type DesignKit struct {
	Mirror *Mirror
	// Design is the first page's colours, type, shapes and parts, as
	// look_at_site reads them, at desktop size.
	Design *Design
	// Outlines are, per viewport name, the first page's main parts: their
	// elements, one a line, with the styles that matter for building them.
	Outlines map[string]string
	// Screens are, per viewport name, a JPEG of the first screen of the page.
	Screens map[string][]byte

	Fonts       []KitFont
	Vars        []KitVars      // custom properties, by the rule that sets them
	Keyframes   []KitKeyframes // the @keyframes rules
	Transitions []Count        // the transition values the stylesheets use most
	Animations  []KitAnimation // the animation declarations, with what they're on
	Motion      []KitMotion    // what moved while the page loaded and was scrolled
	Libraries   []KitLibrary   // animation, scrolling and drawing libraries the scripts use
	Breakpoints []Count        // the widths @media rules switch at, by how many rules

	Drawings  []KitDrawing  // the icons, drawings and logos, each as a file
	Glyphs    []KitGlyphs   // icons drawn by a font
	Pictures  []KitPicture  // the first page's pictures, as it shows them
	Details   []KitDetail   // what gives the page its character
	Reactions []KitReaction // what changes under the pointer, pressed and with focus
	Sections  []KitSection  // the first page's main parts, with a picture of each
	Rest      [][]byte      // the page below its first screen at desktop size, in up to 3 JPEGs
	Sheet     []byte        // the icons and drawings on one JPEG

	Assets []*MirrorFile // the images, icons and media, largest first

	live []liveSheet // stylesheets scripts put in the page
}

// KitFont is one @font-face rule.
type KitFont struct {
	Family string
	Weight string
	Style  string
	Files  []string // its files' paths in the copy; none when they're inside the stylesheet
	Rule   string   // the rule as written in the copy
	Sheet  string   // the stylesheet it's in
	Used   bool     // the page's text is set in this family
}

// KitVars are the custom properties one rule sets.
type KitVars struct {
	Where    string      // the selector, after any @media it's in
	Inside   []string    // the @media, @layer… it's in
	Selector string      // its selector
	Vars     [][2]string // name and value, in order
}

// KitKeyframes is one @keyframes rule.
type KitKeyframes struct {
	Name  string
	CSS   string
	Sheet string
}

// KitAnimation is one animation declaration and what it's on.
type KitAnimation struct {
	Value    string
	Selector string
}

// KitMotion is something that moved while the page was looked at.
type KitMotion struct {
	Kind       string `json:"kind"` // animation, transition, script animation, moved by a script
	Name       string `json:"name"` // the animation's name, the property, the keyframes
	Target     string `json:"target"`
	Duration   string `json:"duration"`
	Easing     string `json:"easing"`
	Iterations string `json:"iterations"`
	Delay      string `json:"delay"`
	Count      int    `json:"count"`
	// When it moved: load (or by itself), scroll, pointer.
	When []string `json:"when"`
}

// KitLibrary is a library the site's scripts use.
type KitLibrary struct {
	Name string
	File string
}

// DesignKitOptions say how DesignKit reaches the site.
type DesignKitOptions struct {
	// Dial makes every connection; it must refuse this computer and private
	// networks. Required.
	Dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// MaxPages is how many of the site's pages to keep (default 1).
	MaxPages int
}

// kitMaxElements caps the elements an outline writes.
const kitMaxElements = 1500

// TakeDesign copies a site as MirrorSite does and takes its design apart.
func TakeDesign(ctx context.Context, pageURL string, opts DesignKitOptions) (*DesignKit, error) {
	kit := &DesignKit{Outlines: map[string]string{}, Screens: map[string][]byte{}}
	var mu sync.Mutex
	motion := map[string]*KitMotion{}
	var motionOrder []string
	addMotion := func(list []KitMotion) {
		mu.Lock()
		defer mu.Unlock()
		for _, mo := range list {
			if mo.Kind == "script animation" && (mo.Name == "[]" || mo.Name == "" || mo.Duration == "" || mo.Duration == "0" || mo.Duration == "0s") {
				continue
			}
			key := mo.Kind + "|" + mo.Name + "|" + mo.Target
			if mo.Kind == "script animation" {
				key = mo.Kind + "|" + mo.Target // seen as it started, and again still running
			}
			if had := motion[key]; had != nil {
				had.Count += mo.Count
				for _, w := range mo.When {
					had.When = addOne(had.When, w, 3)
				}
				continue
			}
			mo := mo
			motion[key] = &mo
			motionOrder = append(motionOrder, key)
		}
	}
	mo := MirrorOptions{Dial: opts.Dial, MaxPages: opts.MaxPages, MaxBytes: 150 << 20, visitTime: 4 * time.Minute}
	mo.prepare = func(ctx context.Context, p *Page) error {
		_, err := p.Call(ctx, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": motionJS})
		return err
	}
	mo.inspect = func(ctx context.Context, p *Page, vp Viewport, first bool, files []*MirrorFile) {
		takeMotion := func() {
			if raw, err := evaluate(ctx, p, "window.__spinuiMotion ? window.__spinuiMotion.take() : []"); err == nil {
				var seen []KitMotion
				if json.Unmarshal(raw, &seen) == nil {
					addMotion(seen)
				}
			}
		}
		if !first {
			takeMotion()
			return
		}
		var step *steps.Step
		if !vp.Mobile {
			step = steps.Start(ctx, "Reading its colours, fonts, sizes and icons")
		}
		world, err := isolatedWorld(ctx, p)
		if err != nil {
			takeMotion()
			return
		}
		if _, err := evaluateIn(ctx, p, world, "globalThis.__spinui = "+strings.TrimSpace(lookJS)+"; globalThis.__spinuiArt = "+strings.TrimSpace(artJS)+
			"; globalThis.__spinuiKit = "+strings.TrimSpace(kitJS)+"; document.fonts ? document.fonts.ready.then(() => true) : true"); err != nil {
			takeMotion()
			return
		}
		if kit.Design == nil {
			if raw, err := evaluateIn(ctx, p, world, "__spinui.design()"); err == nil {
				d := &Design{}
				if json.Unmarshal(raw, d) == nil {
					kit.Design = d
				}
			}
		}
		k := kit
		k.takeArt(ctx, p, world, vp)
		if raw, err := evaluateIn(ctx, p, world, fmt.Sprintf("__spinuiKit.outline(%d)", kitMaxElements)); err == nil {
			var text string
			if json.Unmarshal(raw, &text) == nil {
				kit.Outlines[vp.Name] = text
			}
		}
		kit.Screens[vp.Name] = screenshot(ctx, p, map[string]any{"x": 0, "y": 0, "width": vp.Width, "height": vp.Height, "scale": 1}, 72)
		if vp.Mobile {
			takeMotion()
			k.drawSheet(ctx, p) // the last look at the first page
			return
		}
		step.Done("Read its colours, fonts, sizes and icons", "")
		step = steps.Start(ctx, "Taking pictures of its sections")
		k.takeShots(ctx, p, world, vp)
		step.Done("Took pictures of its sections", "")
		step = steps.Start(ctx, "Trying what reacts to the pointer")
		movePointer(ctx, p, vp)
		takeMotion()
		k.Reactions = takeReactions(ctx, p, world, sheetTexts(files, k.live), "", kitMaxHover)
		parts := map[string]bool{} // one can react to the pointer over it and to a press
		for _, r := range k.Reactions {
			parts[r.Mark] = true
		}
		if n := len(parts); n > 0 {
			step.Done("Found "+countOf(n, "part that reacts", "parts that react")+" to the pointer", "")
		} else {
			step.Done("Found nothing that reacts to the pointer", "")
		}
	}

	m, err := MirrorSite(ctx, pageURL, mo)
	if err != nil {
		return nil, err
	}
	kit.Mirror = m
	for _, key := range motionOrder {
		kit.Motion = append(kit.Motion, *motion[key])
	}
	kit.settleArt()
	kit.read()
	return kit, nil
}

// read takes the stylesheets and scripts of the copy apart.
func (k *DesignKit) read() {
	byPath := map[string]*MirrorFile{}
	for _, f := range k.Mirror.Files {
		byPath[f.Path] = f
	}
	used := map[string]bool{}
	if k.Design != nil {
		for _, f := range k.Design.Fonts {
			used[normFamily(f.Value)] = true
		}
	}

	transitions := map[string]int{}
	breakpoints := map[string]int{}
	seenFrames := map[string]bool{}
	seenFonts := map[string]bool{}
	seenAnims := map[string]bool{}
	vars := map[string]*KitVars{}
	var varOrder []string

	readSheet := func(sheet, text string) {
		for _, r := range parseCSS(text) {
			for _, in := range r.Inside {
				if strings.HasPrefix(in, "@media") {
					for _, w := range mediaWidthRE.FindAllStringSubmatch(in, -1) {
						breakpoints[w[1]]++
					}
				}
			}
			switch r.At {
			case "font-face":
				font := KitFont{Weight: "normal", Style: "normal", Sheet: sheet}
				for _, d := range cssDecls(r.Body) {
					switch d[0] {
					case "font-family":
						font.Family = strings.Trim(d[1], `"' `)
					case "font-weight":
						font.Weight = d[1]
					case "font-style":
						font.Style = d[1]
					case "src":
						for _, ref := range cssURLs(d[1]) {
							if strings.HasPrefix(ref, "data:") {
								continue
							}
							if p := sheetRef(sheet, ref, byPath); p != "" {
								font.Files = append(font.Files, p)
							}
						}
					}
				}
				font.Rule = "@font-face {" + r.Body + "}"
				key := font.Family + "|" + font.Weight + "|" + font.Style + "|" + strings.Join(font.Files, ",")
				if font.Family == "" || seenFonts[key] {
					continue
				}
				seenFonts[key] = true
				font.Used = used[normFamily(font.Family)]
				k.Fonts = append(k.Fonts, font)
			case "keyframes", "-webkit-keyframes", "-moz-keyframes":
				name := strings.Trim(r.Prelude, `"' `)
				css := "@keyframes " + name + " {" + r.Body + "}"
				if seenFrames[css] {
					continue
				}
				seenFrames[css] = true
				k.Keyframes = append(k.Keyframes, KitKeyframes{Name: name, CSS: css, Sheet: sheet})
			case "":
				k.readPseudo(r)
				for _, d := range cssDecls(r.Body) {
					switch {
					case strings.HasPrefix(d[0], "--") && !toolVar(d[0]) && rootish(r.Prelude):
						where := strings.TrimSpace(strings.Join(append(append([]string{}, r.Inside...), r.Prelude), " "))
						kv := vars[where]
						if kv == nil {
							kv = &KitVars{Where: where, Inside: r.Inside, Selector: r.Prelude}
							vars[where] = kv
							varOrder = append(varOrder, where)
						}
						kv.Vars = append(kv.Vars, d)
					case d[0] == "transition" && d[1] != "none" && d[1] != "all 0s ease 0s":
						transitions[d[1]]++
					case d[0] == "animation" || d[0] == "animation-name":
						if d[1] == "none" || d[1] == "" {
							continue
						}
						key := d[1] + "|" + r.Prelude
						if !seenAnims[key] && len(k.Animations) < 80 {
							seenAnims[key] = true
							k.Animations = append(k.Animations, KitAnimation{Value: d[1], Selector: r.Prelude})
						}
					}
				}
			}
		}
	}

	for _, f := range k.Mirror.Files {
		switch kindOf(f) {
		case "css":
			readSheet(f.Path, string(f.Data))
		case "html":
			for i, css := range styleBlocks(f.Data) {
				readSheet(fmt.Sprintf("%s (<style> %d)", f.Path, i+1), css)
			}
		case "js":
			k.findLibraries(f)
		}
	}
	// Styles a script put in the page (styled-components, Emotion) are in no file.
	pages := ""
	for _, p := range k.Mirror.Pages {
		if f := byPath[p]; f != nil {
			pages += strings.Join(strings.Fields(string(f.Data)), " ")
		}
	}
	for i, s := range k.live {
		if s.own == "" || !strings.Contains(pages, s.own) {
			readSheet(fmt.Sprintf("index.html (<style> a script made, %d)", i+1), s.css)
		}
	}
	for _, w := range varOrder {
		k.Vars = append(k.Vars, *vars[w])
	}
	k.Transitions = topCounts(transitions, 12)
	k.Breakpoints = topCounts(breakpoints, 12)
	sort.SliceStable(k.Breakpoints, func(i, j int) bool { return cssLength(k.Breakpoints[i].Value) < cssLength(k.Breakpoints[j].Value) })
	sort.SliceStable(k.Fonts, func(i, j int) bool { return k.Fonts[i].Used && !k.Fonts[j].Used })

	for _, f := range k.Mirror.Files {
		if strings.HasPrefix(f.Type, "image/") || strings.HasPrefix(f.Type, "video/") || strings.HasPrefix(f.Type, "audio/") || assetExtRE.MatchString(f.Path) {
			k.Assets = append(k.Assets, f)
		}
	}
	sort.SliceStable(k.Assets, func(i, j int) bool { return len(k.Assets[i].Data) > len(k.Assets[j].Data) })
}

var assetExtRE = regexp.MustCompile(`(?i)\.(svg|png|jpe?g|gif|webp|avif|ico|mp4|webm|mp3|wav|ogg|lottie)$`)

var mediaWidthRE = regexp.MustCompile(`(?:(?:min|max)-width\s*:\s*|width\s*[<>]=?\s*)([\d.]+(?:px|em|rem))`)

// readPseudo notes the rules for what no element's styles show: selected
// text, the scrollbar, a first letter, list markers.
func (k *DesignKit) readPseudo(r cssRule) {
	for _, x := range [][2]string{{"::selection", "selected text"}, {"::-webkit-scrollbar-thumb", "the scrollbar's handle"}, {"::-webkit-scrollbar-track", "the scrollbar's track"},
		{"::first-letter", "a first letter"}, {"::marker", "list markers"}, {"::placeholder", "placeholder text"}} {
		if !strings.Contains(r.Prelude, x[0]) || len(r.Inside) > 1 {
			continue
		}
		var vals []string
		for _, d := range cssDecls(r.Body) {
			if !strings.HasPrefix(d[0], "--tw-") && len(vals) < 5 {
				vals = append(vals, d[0]+" "+d[1])
			}
		}
		if len(vals) == 0 || len(vals) == 1 && vals[0] == "opacity 1" {
			return
		}
		text := fmt.Sprintf("%s (%s): %s", x[1], clipTo(r.Prelude, 60), strings.Join(vals, ", "))
		n := 0
		for _, d := range k.Details {
			if d.Text == text {
				return
			}
			if d.Kind == "browser parts" {
				n++
			}
		}
		if n < 8 {
			k.Details = append(k.Details, KitDetail{Kind: "browser parts", Text: text, Count: 1})
		}
		return
	}
}

func clipTo(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// rootish reports whether a selector sets the page's own tokens: :root,
// html, body, :host, or a theme's [data-theme] or .dark on them.
func rootish(sel string) bool {
	for _, s := range strings.Split(sel, ",") {
		s = strings.TrimSpace(s)
		if rootSelRE.MatchString(s) {
			return true
		}
	}
	return false
}

var rootSelRE = regexp.MustCompile(`^(:root|html|body|:host)(\[[^\]]*\]|\.[\w-]+|:[\w-]+(\([^)]*\))?)*$|^(\[data-[\w-]*(theme|mode|scheme)[\w-]*[^\]]*\]|\.(dark|light|theme-[\w-]+))$`)

// sheetRef finds the copy's file a stylesheet's url() names, or "".
func sheetRef(sheet, ref string, byPath map[string]*MirrorFile) string {
	if i := strings.IndexAny(ref, "?#"); i >= 0 && !strings.Contains(ref, "://") {
		ref = ref[:i]
	}
	var p string
	switch {
	case strings.Contains(ref, "://"):
		return ""
	case strings.HasPrefix(ref, "/"):
		p = strings.TrimPrefix(ref, "/")
	default:
		base := sheet
		if i := strings.Index(base, " (<style>"); i >= 0 {
			base = base[:i]
		}
		p = path.Join(path.Dir(base), ref)
	}
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	if byPath[p] != nil {
		return p
	}
	return ""
}

// styleBlocks returns a page's <style> elements' contents.
func styleBlocks(page []byte) []string {
	var out []string
	z := html.NewTokenizer(strings.NewReader(string(page)))
	in := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return out
		case html.StartTagToken:
			name, _ := z.TagName()
			in = string(name) == "style"
		case html.TextToken:
			if in {
				out = append(out, string(z.Text()))
			}
		case html.EndTagToken:
			in = false
		}
	}
}

// motionLibraries are animation, scrolling and drawing libraries, by
// strings their code has.
var motionLibraries = []struct {
	name    string
	needles []string
}{
	{"GSAP", []string{"GreenSock", "gsap.registerPlugin", "_gsScope", "gsap.timeline"}},
	{"GSAP ScrollTrigger", []string{"ScrollTrigger.create", "scrollTrigger:", "ScrollTrigger.refresh"}},
	{"Lenis (smooth scrolling)", []string{"lenis-smooth", "new Lenis", "lenis.raf", "class Lenis"}},
	{"Locomotive Scroll", []string{"locomotive-scroll", "LocomotiveScroll"}},
	{"Motion / Framer Motion", []string{"framer-motion", "motion-dom", "AnimatePresence", "useMotionValue"}},
	{"anime.js", []string{"animejs", "anime.timeline"}},
	{"Lottie", []string{"lottie-web", "bodymovin", "lottie.loadAnimation"}},
	{"three.js (3D)", []string{"WebGLRenderer", "THREE.Scene", "three.module"}},
	{"Swiper (slider)", []string{"swiper-wrapper", "new Swiper"}},
	{"AOS (animate on scroll)", []string{"aos-animate", "AOS.init"}},
	{"Barba.js (page transitions)", []string{"@barba/core", "barba.init"}},
	{"SplitType / Splitting (split text)", []string{"SplitType", "Splitting("}},
	{"Matter.js (physics)", []string{"Matter.Engine", "matter-js"}},
	{"p5.js", []string{"p5.prototype", "p5.Vector"}},
	{"PixiJS", []string{"PIXI.Application", "pixi.js"}},
	{"Rive", []string{"@rive-app", "rive.wasm"}},
	{"Spline (3D)", []string{"@splinetool", ".splinecode"}},
	{"Typed.js", []string{"typed.js", "new Typed("}},
	{"Rough Notation / rough.js (hand-drawn)", []string{"rough-notation", "roughjs", "rough.svg"}},
}

func (k *DesignKit) findLibraries(f *MirrorFile) {
	text := string(f.Data)
	for _, lib := range motionLibraries {
		known := false
		for _, l := range k.Libraries {
			if l.Name == lib.name {
				known = true
				break
			}
		}
		if known {
			continue
		}
		for _, n := range lib.needles {
			if strings.Contains(text, n) {
				k.Libraries = append(k.Libraries, KitLibrary{Name: lib.name, File: f.Path})
				break
			}
		}
	}
}

func normFamily(f string) string {
	f = strings.ToLower(strings.Trim(strings.TrimSpace(strings.Split(f, ",")[0]), `"'`))
	return strings.Join(strings.Fields(f), " ")
}

func topCounts(m map[string]int, n int) []Count {
	var out []Count
	for v, c := range m {
		out = append(out, Count{Value: v, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// cssLength is a length in px, counting em and rem as 16px.
func cssLength(v string) float64 {
	num := strings.TrimRight(v, "pxrem")
	f, _ := strconv.ParseFloat(num, 64)
	if strings.HasSuffix(v, "em") {
		f *= 16
	}
	return f
}

// toolVar is a variable a CSS tool sets for its own use, not a design token.
func toolVar(name string) bool {
	return strings.HasPrefix(name, "--tw-") || strings.HasPrefix(name, "--lightningcss-")
}
