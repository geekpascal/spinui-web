package tools

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"spinui/internal/browser"
)

// iconPackages are the packages of the icon sets sites use, by the name
// the kit gives the set.
var iconPackages = map[string]string{
	"Lucide":                "lucide-react (lucide-vue-next, lucide-svelte, lucide-static)",
	"Tabler Icons":          "@tabler/icons-react (@tabler/icons)",
	"Feather":               "feather-icons (react-feather)",
	"Bootstrap Icons":       "bootstrap-icons",
	"Font Awesome":          "@fortawesome/fontawesome-free",
	"Phosphor":              "@phosphor-icons/react (@phosphor-icons/web)",
	"Octicons":              "@primer/octicons-react",
	"Iconoir":               "iconoir-react (iconoir)",
	"Remix Icon":            "remixicon (@remixicon/react)",
	"Heroicons":             "@heroicons/react (heroicons)",
	"Ionicons":              "ionicons",
	"Material Design Icons": "@mdi/font (@mdi/js)",
	"Material Icons (MUI)":  "@mui/icons-material",
	"Ant Design Icons":      "@ant-design/icons",
	"Hugeicons":             "@hugeicons/react",
}

// kitArt is what the site is illustrated with and what gives it its
// character: icons, pictures, drawings, what happens under the pointer, and
// the details its colours and type don't show.
func kitArt(kit *browser.DesignKit, full bool) string {
	var b strings.Builder
	kitIcons(&b, kit, full)
	kitPictures(&b, kit, full)
	kitDrawings(&b, kit, full)
	kitReactions(&b, kit, full)
	kitDetails(&b, kit, full)
	return b.String()
}

func drawingsOf(kit *browser.DesignKit, kinds ...string) []browser.KitDrawing {
	var out []browser.KitDrawing
	for _, d := range kit.Drawings {
		if hasString(kinds, d.Kind) {
			out = append(out, d)
		}
	}
	return out
}

func kitIcons(b *strings.Builder, kit *browser.DesignKit, full bool) {
	icons := drawingsOf(kit, "icon")
	if len(icons) == 0 && len(kit.Glyphs) == 0 {
		return
	}
	b.WriteString("\nIcons\n")
	if len(icons) > 0 {
		fmt.Fprintf(b, "- %d %s, each a file in icons/ that looks as it does on the page (currentColor where it follows the text's colour); icons.jpg shows those drawn in the page side by side\n", len(icons), pick(len(icons), "icon", "icons"))
		if s := iconStyle(icons); s != "" {
			fmt.Fprintf(b, "- how they're drawn: %s\n", s)
		}
		sets := map[string]int{}
		for _, d := range icons {
			if d.Set != "" {
				sets[d.Set]++
			}
		}
		for _, c := range sortedCounts(sets) {
			pkg := iconPackages[c.name]
			if pkg != "" {
				pkg = ": the package " + pkg
			}
			fmt.Fprintf(b, "- %d of them are from %s, by the page's own class names%s\n", c.n, c.name, pkg)
		}
		if len(sets) == 0 {
			if g := likelySet(icons); g != "" {
				fmt.Fprintf(b, "- closest well-known set, guessed from their grid and line: %s\n", g)
			}
		}
	}
	for _, g := range kit.Glyphs {
		names := firstN(g.Names, map[bool]int{true: 60, false: 14}[full])
		fmt.Fprintf(b, "- an icon font, %q, draws %d: %s; at %s, in %s (%s)\n", g.Font, g.Count, strings.Join(names, ", "), strings.Join(g.Sizes, ", "), strings.Join(g.Colours, ", "), strings.Join(firstN(g.Places, 3), "; "))
	}
	if !full {
		var names []string
		for _, d := range icons {
			names = append(names, strings.TrimPrefix(d.File, "icons/"))
		}
		if len(names) > 0 {
			fmt.Fprintf(b, "- in icons/: %s (kit.md says where each is used)\n", strings.Join(firstN(names, 24), ", "))
		}
		return
	}
	for _, d := range icons {
		fmt.Fprintf(b, "- %s\n", drawingLine(d))
	}
}

// drawingLine is one icon or drawing: its file, size, and where it's used.
func drawingLine(d browser.KitDrawing) string {
	s := d.File
	if d.Count > 1 {
		s += fmt.Sprintf(" ×%d", d.Count)
	}
	if len(d.Sizes) > 0 {
		s += ", " + strings.Join(firstN(d.Sizes, 3), " and ")
	}
	if d.Colour != "" && d.Kind != "drawing" {
		s += " in " + d.Colour
	}
	if d.Tilt != 0 {
		s += fmt.Sprintf(", turned %gdeg", d.Tilt)
	}
	if d.Set != "" && d.Icon != "" {
		s += fmt.Sprintf(" (%s: %s)", d.Set, d.Icon)
	}
	if d.Grain {
		s += ", with grain or paper drawn into it by a filter"
	}
	if d.Moves {
		s += ", moves by itself (animation inside the file)"
	}
	if len(d.Beside) > 0 {
		s += fmt.Sprintf(", by %q", d.Beside[0])
	}
	if len(d.Places) > 0 {
		s += ": " + strings.Join(firstN(d.Places, 2), "; ")
	}
	if !d.Seen {
		s += " (in a menu or panel that wasn't open)"
	}
	return s
}

// iconStyle says how most of the icons are drawn: lines or solid, how
// thick, on what grid, at what sizes.
func iconStyle(icons []browser.KitDrawing) string {
	lines, solid := 0, 0
	widths, grids, sizes, colours, caps := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	for _, d := range icons {
		if d.Data != nil {
			continue
		}
		if d.StrokeWidth > 0 && len(d.Strokes) > 0 {
			lines++
			widths[fmt.Sprintf("%gpx", d.StrokeWidth)]++
			caps[d.Caps]++
		} else {
			solid++
		}
		if g := grid(d.ViewBox); g != "" {
			grids[g]++
		}
		for i, s := range d.Sizes {
			if i == 0 {
				sizes[s] += d.Count
			}
		}
		if d.Colour != "" {
			colours[d.Colour] += d.Count
		}
	}
	if lines+solid == 0 {
		return ""
	}
	var parts []string
	switch {
	case lines == 0:
		parts = append(parts, "filled shapes")
	case solid == 0 || lines >= solid*3:
		parts = append(parts, fmt.Sprintf("lines %s thick with %s ends", topName(widths), topName(caps)))
	default:
		parts = append(parts, fmt.Sprintf("%d filled shapes and %d in lines (%s thick, %s ends)", solid, lines, topName(widths), topName(caps)))
	}
	if g := topName(grids); g != "" {
		parts = append(parts, "on a "+g+" grid")
	}
	var at []string
	for _, c := range sortedCounts(sizes) {
		at = append(at, c.name)
	}
	if len(at) > 0 {
		parts = append(parts, "shown at "+strings.Join(firstN(at, 4), ", "))
	}
	var in []string
	for _, c := range sortedCounts(colours) {
		in = append(in, c.name)
	}
	if len(in) > 0 {
		parts = append(parts, "in "+strings.Join(firstN(in, 4), ", "))
	}
	return strings.Join(parts, ", ")
}

// grid is the size an icon is drawn on, from its viewBox: "24", "16".
func grid(viewBox string) string {
	f := strings.Fields(strings.ReplaceAll(viewBox, ",", " "))
	if len(f) != 4 || f[2] != f[3] {
		return ""
	}
	return f[2]
}

// likelySet guesses which well-known icon set most icons look like.
func likelySet(icons []browser.KitDrawing) string {
	votes := map[string]int{}
	for _, d := range icons {
		lines := d.StrokeWidth > 0 && len(d.Strokes) > 0
		set := ""
		switch {
		case d.ViewBox == "0 -960 960 960":
			set = "Material Symbols"
		case d.ViewBox == "0 0 256 256":
			set = "Phosphor"
		case strings.HasSuffix(d.ViewBox, " 512") && strings.HasPrefix(d.ViewBox, "0 0 "):
			set = "Font Awesome"
		case d.ViewBox == "0 0 15 15":
			set = "Radix Icons"
		case d.ViewBox == "0 0 24 24" && lines && d.Caps == "round" && d.StrokeWidth >= 1.9 && d.StrokeWidth <= 2.1:
			set = "Lucide (or Feather, Tabler: all three are 2px round lines on a 24 grid)"
		case d.ViewBox == "0 0 24 24" && lines && d.Caps == "round" && d.StrokeWidth >= 1.4 && d.StrokeWidth <= 1.6:
			set = "Heroicons outline (or Lucide at 1.5px)"
		case d.ViewBox == "0 0 20 20" && !lines:
			set = "Heroicons solid, 20px"
		}
		if set != "" {
			votes[set]++
		}
	}
	top := sortedCounts(votes)
	if len(top) == 0 || top[0].n*2 < len(icons) || top[0].n < 3 {
		return ""
	}
	return top[0].name
}

type nameCount struct {
	name string
	n    int
}

func sortedCounts(m map[string]int) []nameCount {
	var out []nameCount
	for k, n := range m {
		out = append(out, nameCount{k, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].n != out[j].n {
			return out[i].n > out[j].n
		}
		return out[i].name < out[j].name
	})
	return out
}

func topName(m map[string]int) string {
	if c := sortedCounts(m); len(c) > 0 {
		return c[0].name
	}
	return ""
}

// kitPictures says how the site shows its pictures: those shown alike, in
// one place, are one line.
func kitPictures(b *strings.Builder, kit *browser.DesignKit, full bool) {
	type group struct {
		pic          browser.KitPicture
		n            int
		files        []string
		alts         []string
		minW, maxW   float64
		minH, maxH   float64
		shapes, caps []string
	}
	var groups []*group
	byKey := map[string]*group{}
	for _, p := range kit.Pictures {
		switch p.Role {
		case "picture", "portrait", "background", "video":
		default:
			continue
		}
		key := p.Role + "|" + p.Where + "|" + strings.Join(p.Treatment, "|") + "|" + p.Tag
		g := byKey[key]
		if g == nil {
			g = &group{pic: p, minW: p.Width, maxW: p.Width, minH: p.Height, maxH: p.Height}
			byKey[key] = g
			groups = append(groups, g)
		}
		g.n++
		g.minW, g.maxW = min(g.minW, p.Width), max(g.maxW, p.Width)
		g.minH, g.maxH = min(g.minH, p.Height), max(g.maxH, p.Height)
		if p.File != "" && !hasString(g.files, p.File) {
			g.files = append(g.files, p.File)
		}
		if p.Alt != "" && !hasString(g.alts, p.Alt) {
			g.alts = append(g.alts, p.Alt)
		}
		if !hasString(g.shapes, p.Shape) {
			g.shapes = append(g.shapes, p.Shape)
		}
		if p.Caption != "" && !hasString(g.caps, p.Caption) {
			g.caps = append(g.caps, p.Caption)
		}
	}
	if len(groups) == 0 {
		return
	}
	b.WriteString("\nPictures\n")
	// The big ones first: they're what the page is seen by.
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i].maxW*groups[i].maxH*float64(groups[i].n) > groups[j].maxW*groups[j].maxH*float64(groups[j].n)
	})
	limit := map[bool]int{true: 60, false: 12}[full]
	for i, g := range groups {
		if i >= limit {
			fmt.Fprintf(b, "- and %d more kinds (kit.md has them)\n", len(groups)-limit)
			break
		}
		what := g.pic.Role
		if g.pic.Role == "video" && g.pic.Loop {
			what = "looping video"
		}
		if g.n > 1 {
			what = fmt.Sprintf("%d %ss", g.n, what)
		}
		size := rangeText(g.minW, g.maxW) + "×" + rangeText(g.minH, g.maxH)
		s := fmt.Sprintf("- %s, %s (%s)", what, size, strings.Join(firstN(g.shapes, 3), ", "))
		if len(g.pic.Treatment) > 0 {
			list := g.pic.Treatment
			if !full {
				list = nil
				for _, t := range g.pic.Treatment {
					list = append(list, clip(t, 110))
				}
			}
			s += ": " + strings.Join(list, ", ")
		}
		if len(g.caps) > 0 {
			s += "; " + g.caps[0]
		}
		s += ". In " + g.pic.Where
		if len(g.alts) > 0 {
			s += ", showing " + quoted(g.alts, 3)
		}
		if len(g.files) > 0 {
			s += ". The site's: " + strings.Join(firstN(g.files, map[bool]int{true: 8, false: 1}[full]), ", ")
		}
		b.WriteString(s + "\n")
	}
}

// quoted is the first n of list in quotes.
func quoted(list []string, n int) string {
	var out []string
	for i, s := range list {
		if i == n {
			break
		}
		out = append(out, `"`+s+`"`)
	}
	return strings.Join(out, ", ")
}

func rangeText(lo, hi float64) string {
	if hi-lo <= max(2, hi*0.03) {
		return fmt.Sprintf("%.0f", hi)
	}
	return fmt.Sprintf("%.0f–%.0f", lo, hi)
}

func kitDrawings(b *strings.Builder, kit *browser.DesignKit, full bool) {
	drawings, textures, logos := drawingsOf(kit, "drawing"), drawingsOf(kit, "texture"), drawingsOf(kit, "logo")
	var tiled []browser.KitPicture
	for _, p := range kit.Pictures {
		if p.Role == "texture" {
			tiled = append(tiled, p)
		}
	}
	if len(drawings)+len(textures)+len(tiled)+len(logos) == 0 {
		return
	}
	b.WriteString("\nDrawings and textures\n")
	n := map[bool]int{true: 60, false: 12}[full]
	for i, d := range drawings {
		if i >= n {
			fmt.Fprintf(b, "- and %d more drawings (kit.md has them)\n", len(drawings)-n)
			break
		}
		fmt.Fprintf(b, "- %s\n", drawingLine(d))
	}
	seen := map[string]bool{}
	for _, p := range tiled {
		line := fmt.Sprintf("- a texture, %s: %s; in %s", firstNonEmptyString(p.File, "drawn by the page"), strings.Join(p.Treatment, ", "), p.Where)
		if !seen[line] {
			seen[line] = true
			b.WriteString(line + "\n")
		}
	}
	for _, d := range textures {
		if d.Data == nil {
			fmt.Fprintf(b, "- a texture, %s\n", drawingLine(d))
		}
	}
	if len(logos) > 0 {
		var names []string
		for _, d := range logos {
			names = append(names, d.File)
		}
		fmt.Fprintf(b, "- logos, the site's own and others' it shows: %s\n", strings.Join(firstN(names, map[bool]int{true: 40, false: 6}[full]), ", "))
	}
}

var turnRE = regexp.MustCompile(`rotate -?[\d.]+deg → -?[\d.]+deg`)

// kitReactions says what changes under the pointer, pressed, and with
// keyboard focus; elements that change alike are one line.
func kitReactions(b *strings.Builder, kit *browser.DesignKit, full bool) {
	if len(kit.Reactions) == 0 {
		return
	}
	type group struct {
		r    browser.KitReaction
		on   []string
		n    int
		what string
		also []string // the same change, from and to other angles
	}
	byKey := map[string]*group{}
	groups := map[string][]*group{}
	for _, r := range kit.Reactions {
		what := strings.Join(r.Changes, "; ")
		if r.State == "focus" {
			// What it does under the pointer too is said there.
			if i := strings.Index(what, "an outline of "); i >= 0 {
				what, _, _ = strings.Cut(what[i:], ";")
			}
		}
		key := r.State + "|" + turnRE.ReplaceAllString(what, "rotate") + "|" + r.Transition
		g := byKey[key]
		if g == nil {
			g = &group{r: r, what: what}
			byKey[key] = g
			groups[r.State] = append(groups[r.State], g)
		}
		if t := turnRE.FindString(what); t != "" && g.what != what && !hasString(g.also, t) {
			g.also = append(g.also, t)
		}
		on := r.Target
		if r.Text != "" {
			on += fmt.Sprintf(" %q", r.Text)
		}
		g.n += r.Count
		if !hasString(g.on, on) {
			g.on = append(g.on, on)
		}
	}
	b.WriteString("\nUnder the pointer\n")
	for _, st := range []struct {
		state, label string
		n            int
	}{{"hover", "", map[bool]int{true: 60, false: 14}[full]}, {"pressed", "pressed: ", map[bool]int{true: 12, false: 4}[full]}, {"focus", "with keyboard focus: ", map[bool]int{true: 8, false: 2}[full]}} {
		list := groups[st.state]
		for i, g := range list {
			if i >= st.n {
				fmt.Fprintf(b, "- %sand %d more (kit.md has them)\n", st.label, len(list)-st.n)
				break
			}
			s := fmt.Sprintf("- %s%s", st.label, strings.Join(firstN(g.on, 3), ", "))
			if g.n > 1 {
				s += fmt.Sprintf(" (×%d)", g.n)
			}
			s += ": " + clip(g.what, map[bool]int{true: 900, false: 260}[full])
			if len(g.also) > 0 {
				s += " (others " + strings.Join(firstN(g.also, 6), ", ") + ")"
			}
			if g.r.Transition != "" && st.state == "hover" {
				s += "; over " + clip(g.r.Transition, map[bool]int{true: 200, false: 90}[full])
			}
			b.WriteString(s + "\n")
		}
	}
}

// detailKinds orders the details, what's most its own first.
var detailKinds = []string{"cursor", "tilted", "overlap", "phrase", "text", "underline", "emoji", "blended", "glass", "glow", "gradient", "pattern", "fade", "cut", "lines", "mark", "canvas", "video", "scroll", "browser parts"}

func kitDetails(b *strings.Builder, kit *browser.DesignKit, full bool) {
	if len(kit.Details) == 0 {
		return
	}
	b.WriteString("\nDetails that set it apart\n")
	each := map[bool]int{true: 8, false: 3}[full]
	for _, kind := range detailKinds {
		n := 0
		for _, d := range kit.Details {
			if d.Kind != kind {
				continue
			}
			if n++; n > each {
				continue
			}
			s := "- " + d.Text
			if !full {
				s = "- " + clip(d.Text, 200)
			}
			if len(d.Samples) > 0 {
				s += " (" + quoted(d.Samples, 3) + ")"
			}
			if d.Count > 1 {
				s += fmt.Sprintf(" ×%d", d.Count)
			}
			if d.Where != "" {
				s += "; in " + d.Where
			}
			b.WriteString(s + "\n")
		}
		if n > each {
			fmt.Fprintf(b, "- and %d more like those (%s)\n", n-each, kind)
		}
	}
}

// artFiles are the kit's files for all that: icons/, drawings/, logos/,
// sections/ and the pictures of the page.
func artFiles(kit *browser.DesignKit) []*browser.MirrorFile {
	var files []*browser.MirrorFile
	add := func(p, typ string, data []byte) {
		if len(data) > 0 {
			files = append(files, &browser.MirrorFile{Path: p, Type: typ, Data: data})
		}
	}
	for _, d := range kit.Drawings {
		if d.Data != nil {
			add(d.File, "", d.Data)
		} else if d.Markup != "" {
			add(d.File, "image/svg+xml", []byte(d.Markup+"\n"))
		}
	}
	add("icons.jpg", "image/jpeg", kit.Sheet)
	for _, s := range kit.Sections {
		add(s.File, "image/jpeg", s.Shot)
	}
	for i, shot := range kit.Rest {
		add(fmt.Sprintf("desktop-%d.jpg", i+2), "image/jpeg", shot)
	}
	return files
}

// sectionShots lists the pictures of the page's parts.
func sectionShots(kit *browser.DesignKit) []string {
	var out []string
	for _, s := range kit.Sections {
		if len(s.Shot) == 0 {
			continue
		}
		line := fmt.Sprintf("%s: %s, %.0fpx tall", s.File, s.Name, s.Height)
		if s.Heading != "" {
			line += fmt.Sprintf(" (%q)", s.Heading)
		}
		out = append(out, line)
	}
	return out
}

// howToBuild is what to do with a kit in folder dir: each of the things
// that make the site look as it does, and how it comes over.
func howToBuild(kit *browser.DesignKit, dir string) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, "- "+format+"\n", args...) }
	b.WriteString("\nHow to build from it. The look is all of these together, not just the colours and type; leave one out and it stops looking like the site:\n")
	line("Keep the project's own framework and styling setup (Tailwind theme, CSS modules, a theme object, plain CSS…), and carry the site's "+
		"values into it: the tokens from %[1]s/tokens.css, the type and colours above, and each section's layout and styles from "+
		"%[1]s/outline-desktop.md and outline-phone.md (read the section you're building; grep for it).", dir)
	if len(kit.Sections) > 0 {
		line("Before building a section, open its picture in %s/sections/ with view_image, next to its outline: the outline has the values, the picture shows what they make.", dir)
	}
	line("Fonts: copy the files from %s/fonts/ into the project (public/fonts/ in Next.js, with next/font/local; static/ for Django or Flask) and "+
		"load them as tokens.css does. Many fonts need a licence to publish with: say so once.", dir)
	if len(drawingsOf(kit, "icon"))+len(kit.Glyphs) > 0 {
		line("Icons: put an icon everywhere the site has one, in its style: the same set where it's named above, or else the files in %s/icons/, copied "+
			"into the project and drawn inline so they take the text's colour, at the site's size and line thickness. For something it has no icon for, "+
			"add one that looks like it's from the same set. No emoji or letters in place of icons, and no other set.", dir)
	}
	if hasPictures(kit) {
		line("Pictures: where the site shows one, the project shows one, with the same size, proportions, crop, corners, frame, tilt, shadow, filter and caption. Use the user's " +
			"own; where they have none, real ones that fit their content (design_tool aspect=\"assets\"). Never an empty box, a grey placeholder or a gradient standing in for a picture.")
	}
	if len(drawingsOf(kit, "drawing", "texture")) > 0 || hasRole(kit, "texture") {
		line("Drawings, stickers, doodles and textures: give the project its own in the same hand (line, colours, size, tilt, where they sit), about the user's subject, "+
			"drawn as SVG with the ones in %s/drawings/ open as the model. Grain, paper and patterns come over as they are, blend mode and opacity included.", dir)
	}
	line("Motion: use %s/motion.css's keyframes, the transitions and timing above, what moves by itself, on scroll and with the pointer, and the same library where the site uses one.", dir)
	if len(kit.Reactions) > 0 {
		line("Under the pointer: give every link, button, card and picture the change listed above, over the same time and curve.")
	}
	if len(kit.Details) > 0 {
		line("The details that set it apart: carry over each one, or say why it doesn't suit the project.")
	}
	line("The site's logo, text, photos and drawings belong to its owner: by default the project gets its own, made to the same look. When the user asks for the site's own "+
		"(\"copy their icons and images too\"), copy the files from the kit (%s/icons/, drawings/, site/) as they are, and say once that they're the owner's.", dir)
	line("Then run compare_design on each section you built, the opening one included, at desktop and phone size, and fix what differs.")
	return b.String()
}

func hasRole(kit *browser.DesignKit, roles ...string) bool {
	for _, p := range kit.Pictures {
		if hasString(roles, p.Role) {
			return true
		}
	}
	return false
}

func hasPictures(kit *browser.DesignKit) bool {
	return hasRole(kit, "picture", "portrait", "background", "video")
}

// whenText says when something moved.
func whenText(when []string) string {
	if len(when) == 0 {
		return ""
	}
	words := map[string]string{"load": "by itself", "scroll": "on scroll", "pointer": "with the pointer"}
	if len(when) == 3 {
		return "all the time"
	}
	var out []string
	for _, w := range []string{"load", "scroll", "pointer"} {
		if hasString(when, w) {
			out = append(out, words[w])
		}
	}
	return strings.Join(out, " and ")
}
