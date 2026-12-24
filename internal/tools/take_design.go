package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"spinui/internal/browser"
	"spinui/internal/steps"
)

// designRefDir, in a project, holds design kits taken from websites. It
// keeps a .gitignore of its own: a kit is a reference, not part of the app.
const designRefDir = ".spinui/reference"

func (r *Registry) takeDesignTool() Tool {
	return Tool{
		Name: "take_design",
		Description: "Take a public website's design apart, to build the user's own app or site in its style: its fonts (the real " +
			"font files), colours and CSS variables (light and dark), type, spacing, corner radius, shadows, motion (keyframes, " +
			"transitions, what moves as the page loads, scrolls and with the pointer, the animation libraries its scripts use), its icons " +
			"(each as an SVG file, and the set they're from), how it shows its pictures (size, crop, corners, frame, tilt, filter), its " +
			"drawings and textures, what changes on hover, the details that set it apart, breakpoints, and " +
			"how every section is laid out, element by element, with the styles that matter, at desktop and phone size. It saves " +
			"a kit in the project at .spinui/reference/<site>/: kit.md (start there), tokens.css, motion.css, outline-desktop.md, " +
			"outline-phone.md, fonts/, icons/, drawings/, a picture of each section in sections/, and the site's own files in site/. Use it when the user wants their project to look and feel " +
			"like a website (\"give my app the look of https://…\", \"style my Next.js site like linear.app\", \"use this site's " +
			"design\"): build from the kit, in the project's own framework, not from memory, then check with compare_design. " +
			"For an exact copy of a site use clone_site; for a quick look at a site's colours and type, look_at_site. Public websites only.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{
					"type":        "string",
					"description": "The site's address, e.g. https://ileri.wtf",
				},
				"into": map[string]any{
					"type":        "string",
					"description": "The project to keep the kit in (default: the open project)",
				},
				"pages": map[string]any{
					"type":        "integer",
					"description": "How many of the site's pages to keep files from, following its links (default 1). The outlines are of the first page",
				},
			},
			"required": []string{"url"},
		},
		ExecuteContext: func(ctx context.Context, args map[string]any) Result {
			return r.runTakeDesign(ctx, args)
		},
		Execute: func(args map[string]any) Result {
			return r.runTakeDesign(context.Background(), args)
		},
	}
}

func (r *Registry) runTakeDesign(ctx context.Context, args map[string]any) Result {
	raw := strings.TrimSpace(argString(args, "url"))
	if raw == "" {
		return Result{Error: "url is required: the website whose design to take, e.g. https://example.com"}
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	if err := siteAccess.check(raw); err != nil {
		return Result{Error: fmt.Sprintf("can't open %s: %v. take_design reads public websites only", raw, err)}
	}
	if browser.Find() == "" {
		return Result{Error: "can't read the site: " + browser.ErrNotFound.Error()}
	}
	project := strings.Trim(filepath.ToSlash(strings.TrimSpace(argString(args, "into"))), "/")
	if project == "" || project == "." {
		project = r.ActiveProjectName()
	}
	if project == "" {
		return Result{Error: "no project is open: pass into, the project whose design this is for"}
	}
	if err := r.checkProjectScope(project + "/" + designRefDir + "/kit.md"); err != nil {
		return Result{Error: err.Error()}
	}

	ctx, cancel := context.WithTimeout(ctx, 8*time.Minute)
	defer cancel()
	kit, err := browser.TakeDesign(ctx, raw, browser.DesignKitOptions{Dial: siteAccess.dial, MaxPages: intArg(args, "pages", 1)})
	if err != nil {
		return Result{Error: fmt.Sprintf("couldn't read %s: %v", raw, err)}
	}
	host := folderForSite(kit.Mirror.URL)
	folder := project + "/" + designRefDir + "/" + host

	step := steps.Start(ctx, "Writing the design kit")
	files, fontPaths := kitFiles(kit, time.Now())
	dir, written, notWritten := r.writeFiles(folder, files)
	if dir == "" {
		return Result{Error: fmt.Sprintf("couldn't write the design kit for %s: %s", raw, strings.Join(firstN(notWritten, 5), "; "))}
	}
	r.keepOutOfGit(strings.TrimSuffix(dir, "/"+host))
	r.recordClone(dir+"/site", kit.Mirror.URL)
	step.Done("Wrote the design kit", "")

	var b strings.Builder
	fmt.Fprintf(&b, "Took the design of %s apart into %s/ (%d files). Start with %s/kit.md; it's summed up here.\n", kit.Mirror.URL, dir, len(written), dir)
	if len(notWritten) > 0 {
		fmt.Fprintf(&b, "Couldn't write %d %s: %s.\n", len(notWritten), pick(len(notWritten), "file", "files"), strings.Join(firstN(notWritten, 6), "; "))
	}
	b.WriteString("\n")
	b.WriteString(kitSummary(kit, fontPaths, false))
	b.WriteString(howToBuild(kit, dir))

	res := Result{Output: b.String()}
	for _, vp := range []browser.Viewport{browser.Desktop, browser.Phone} {
		if jpeg := kit.Screens[vp.Name]; len(jpeg) > 0 {
			res.Images = append(res.Images, Image{Path: fmt.Sprintf("%s at %s size, first screen", kit.Mirror.URL, vp.Name),
				MimeType: "image/jpeg", DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)})
		}
	}
	for i, jpeg := range kit.Rest {
		res.Images = append(res.Images, Image{Path: fmt.Sprintf("%s at desktop size, further down (%d of %d)", kit.Mirror.URL, i+1, len(kit.Rest)),
			MimeType: "image/jpeg", DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)})
	}
	if len(kit.Sheet) > 0 {
		res.Images = append(res.Images, Image{Path: "its icons and drawings, by file name",
			MimeType: "image/jpeg", DataURL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(kit.Sheet)})
	}
	return res
}

// DesignReferences lists the sites whose design kits a project holds, by
// their folders in .spinui/reference/ (e.g. "ileri.wtf").
func (r *Registry) DesignReferences(project string) []string {
	abs, err := r.ProjectAbsPath(project)
	if err != nil {
		return nil
	}
	dir := filepath.Join(abs, filepath.FromSlash(designRefDir))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "kit.md")); err == nil {
			out = append(out, e.Name())
		}
	}
	return out
}

// keepOutOfGit puts a .gitignore that ignores everything in folder dir (a
// workspace path), if it has none.
func (r *Registry) keepOutOfGit(dir string) {
	abs, err := r.workspace.Resolve(dir)
	if err != nil {
		return
	}
	p := filepath.Join(abs, ".gitignore")
	if _, err := os.Stat(p); err == nil {
		return
	}
	_ = writeFileAtomic(p, []byte("# Design kits taken from websites by SpinUI's take_design: references, not part of the app.\n*\n"), 0o644)
}

// kitFiles lays a kit out as files: the summary, tokens, motion, outlines,
// screens, fonts and the site's own files. It returns them and, for each
// font file's path in the copy, its path in the kit.
func kitFiles(kit *browser.DesignKit, at time.Time) ([]*browser.MirrorFile, map[string]string) {
	var files []*browser.MirrorFile
	add := func(p, typ string, data []byte) {
		files = append(files, &browser.MirrorFile{Path: p, Type: typ, Data: data})
	}
	byPath := map[string]*browser.MirrorFile{}
	for _, f := range kit.Mirror.Files {
		byPath[f.Path] = f
	}

	fontPaths := map[string]string{}
	taken := map[string]bool{}
	for _, font := range kit.Fonts {
		for _, p := range font.Files {
			if fontPaths[p] != "" || byPath[p] == nil {
				continue
			}
			name := safeFontName(path.Base(p))
			for i := 2; taken[name]; i++ {
				name = fmt.Sprintf("%d-%s", i, safeFontName(path.Base(p)))
			}
			taken[name] = true
			fontPaths[p] = "fonts/" + name
			add(fontPaths[p], byPath[p].Type, byPath[p].Data)
		}
	}

	date := at.UTC().Format("2006-01-02")
	add("kit.md", "text/markdown", []byte(kitMarkdown(kit, fontPaths, date)))
	add("tokens.css", "text/css", []byte(kitTokens(kit, fontPaths, date)))
	add("motion.css", "text/css", []byte(kitMotionCSS(kit, date)))
	for _, vp := range []browser.Viewport{browser.Desktop, browser.Phone} {
		if o := kit.Outlines[vp.Name]; o != "" {
			head := fmt.Sprintf("# %s at %s size (%d×%d): every element shown on the page\n\n"+
				"Each line is an element: its tag, id and classes (made-up ones left out), its own text in quotes, its size in CSS pixels, "+
				"and the styles that matter for building it. Text styles show where they change. Colours are hex (#rrggbbaa when see-through). "+
				"\"## \" starts a section; \"… N more x\" stands for more elements built like the ones before it.\n\n",
				kit.Mirror.URL, vp.Name, vp.Width, vp.Height)
			add("outline-"+vp.Name+".md", "text/markdown", []byte(head+o))
		}
		if jpeg := kit.Screens[vp.Name]; len(jpeg) > 0 {
			add(vp.Name+".jpg", "image/jpeg", jpeg)
		}
	}
	files = append(files, artFiles(kit)...)
	for _, f := range kit.Mirror.Files {
		files = append(files, &browser.MirrorFile{URL: f.URL, Path: "site/" + f.Path, Type: f.Type, Data: f.Data})
	}
	return files, fontPaths
}

var unsafeFontChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func safeFontName(name string) string {
	name = unsafeFontChars.ReplaceAllString(name, "-")
	if name == "" || name == "." || name == ".." {
		return "font"
	}
	return name
}

// kitSummary is what a kit holds, for the tool's result (brief) or kit.md.
func kitSummary(kit *browser.DesignKit, fontPaths map[string]string, full bool) string {
	var b strings.Builder
	n := func(short, long int) int {
		if full {
			return long
		}
		return short
	}
	if d := kit.Design; d != nil {
		b.WriteString("Type\n")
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
	}
	if fams := fontFamilies(kit, fontPaths); len(fams) > 0 {
		b.WriteString("- font files (@font-face rules in tokens.css):\n")
		for _, f := range fams {
			fmt.Fprintf(&b, "  - %s\n", f)
		}
	}
	if d := kit.Design; d != nil {
		b.WriteString("\nColours\n")
		writeShares(&b, "text, by share of the text", d.Text)
		writeShares(&b, "backgrounds, by share of the page", d.Backgrounds)
		writeCounts(&b, "borders", d.Borders)
		if len(d.Radii)+len(d.Shadows) > 0 {
			b.WriteString("\nShapes\n")
			writeCounts(&b, "corner radius", d.Radii)
			writeCounts(&b, "shadows", d.Shadows)
		}
		if len(d.Buttons) > 0 {
			b.WriteString("\nButtons\n")
			for _, btn := range d.Buttons {
				fmt.Fprintf(&b, "- %s %q: %s\n", btn.Tag, btn.Text, buttonLine(btn.Styles))
			}
		}
	}
	if len(kit.Vars) > 0 {
		b.WriteString("\nTokens (CSS variables; all of them are in tokens.css)\n")
		for _, v := range kit.Vars {
			var vals []string
			for _, kv := range firstVars(v.Vars, n(12, 400)) {
				vals = append(vals, kv[0]+": "+kv[1])
			}
			more := ""
			if len(v.Vars) > n(12, 400) {
				more = fmt.Sprintf("; and %d more", len(v.Vars)-n(12, 400))
			}
			fmt.Fprintf(&b, "- %s: %s%s\n", v.Where, strings.Join(vals, "; "), more)
		}
	}

	b.WriteString(kitArt(kit, full))

	b.WriteString("\nMotion\n")
	moved := false
	if len(kit.Libraries) > 0 {
		var libs []string
		for _, l := range kit.Libraries {
			libs = append(libs, fmt.Sprintf("%s (in site/%s)", l.Name, l.File))
		}
		fmt.Fprintf(&b, "- its scripts use: %s\n", strings.Join(libs, "; "))
		moved = true
	}
	if len(kit.Motion) > 0 {
		fmt.Fprintf(&b, "- what moved as the page loaded, was scrolled through and had the pointer over it:\n")
		for _, m := range firstMotion(kit.Motion, n(14, 80)) {
			fmt.Fprintf(&b, "  - %s\n", motionLine(m))
		}
		if len(kit.Motion) > n(14, 80) {
			fmt.Fprintf(&b, "  - and %d more (kit.md has more)\n", len(kit.Motion)-n(14, 80))
		}
		moved = true
	}
	if len(kit.Animations) > 0 {
		b.WriteString("- animations in its stylesheets (keyframes in motion.css):\n")
		for _, a := range firstN(animLines(kit.Animations), n(10, 80)) {
			fmt.Fprintf(&b, "  - %s\n", a)
		}
		moved = true
	}
	if len(kit.Transitions) > 0 {
		writeCounts(&b, "transitions used most", kit.Transitions[:min(len(kit.Transitions), n(6, 12))])
		moved = true
	}
	if !moved {
		b.WriteString("- nothing moved, and its stylesheets have no animations or transitions\n")
	}

	b.WriteString("\nLayout\n")
	if len(kit.Breakpoints) > 0 {
		writeCounts(&b, "breakpoints, by how many rules switch there", kit.Breakpoints)
	}
	shots := sectionShots(kit)
	if secs := outlineSections(kit.Outlines["desktop"]); len(secs) > 0 && (full || len(shots) == 0) {
		fmt.Fprintf(&b, "- sections, top to bottom (outline-desktop.md): %s\n", strings.Join(firstN(secs, n(16, 60)), "; "))
	}
	if len(shots) > 0 {
		fmt.Fprintf(&b, "- its parts, top to bottom, each with its picture (their layout is in outline-desktop.md): %s\n", strings.Join(shots, "; "))
	}

	if full && len(kit.Assets) > 0 {
		b.WriteString("\nImage and media files (the owner's; for when the user asks for the site's own)\n")
		for _, f := range firstAssets(kit.Assets, n(8, 60)) {
			fmt.Fprintf(&b, "- site/%s (%s)\n", f.Path, humanBytes(int64(len(f.Data))))
		}
		if len(kit.Assets) > n(8, 60) {
			fmt.Fprintf(&b, "- and %d more\n", len(kit.Assets)-n(8, 60))
		}
	}
	return b.String()
}

// fontFamilies are the kit's fonts by family: its weights and styles, the
// files in the kit, and whether the page's text is set in it.
func fontFamilies(kit *browser.DesignKit, fontPaths map[string]string) []string {
	type fam struct {
		weights, files []string
		used           bool
	}
	byName := map[string]*fam{}
	var order []string
	for _, f := range kit.Fonts {
		x := byName[f.Family]
		if x == nil {
			x = &fam{}
			byName[f.Family] = x
			order = append(order, f.Family)
		}
		w := f.Weight
		if f.Style != "normal" && f.Style != "" {
			w += " " + f.Style
		}
		if !hasString(x.weights, w) {
			x.weights = append(x.weights, w)
		}
		for _, p := range f.Files {
			if kp := fontPaths[p]; kp != "" && !hasString(x.files, kp) {
				x.files = append(x.files, kp)
			}
		}
		x.used = x.used || f.Used
	}
	var out []string
	for _, name := range order {
		x := byName[name]
		s := fmt.Sprintf("%q, weights %s", name, strings.Join(x.weights, ", "))
		if len(x.files) > 0 {
			sort.SliceStable(x.files, func(i, j int) bool { return latinFirst(x.files[i]) && !latinFirst(x.files[j]) })
			s += ": " + strings.Join(firstN(x.files, 4), ", ")
		} else {
			s += ": inside the stylesheet (a data: URL) or on another host"
		}
		if !x.used {
			s += " (loaded, but not seen in the page's text)"
		}
		out = append(out, s)
	}
	return out
}

// latinFirst puts a font's latin file, the one most text needs, first.
func latinFirst(p string) bool {
	b := strings.ToLower(path.Base(p))
	return strings.Contains(b, "latin") && !strings.Contains(b, "latin-ext")
}

func hasString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var (
	brandVarRE  = regexp.MustCompile(`brand|primary|accent`)
	shapeVarRE  = regexp.MustCompile(`font|radius|shadow|ease|duration|spacing|leading|tracking`)
	colourVarRE = regexp.MustCompile(`(^|-)(bg|background|surface|fg|foreground|text|ink|paper|border|muted|color)(-|$)`)
)

// firstVars puts brand, colour, type and shape variables first.
func firstVars(vars [][2]string, n int) [][2]string {
	rank := func(name string) int {
		l := strings.ToLower(name)
		switch {
		case brandVarRE.MatchString(l):
			return 0
		case shapeVarRE.MatchString(l):
			return 1
		case colourVarRE.MatchString(l):
			return 2
		}
		return 3
	}
	out := append([][2]string{}, vars...)
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i][0]) < rank(out[j][0]) })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// firstMotion puts what moved on its own (load animations, loops) before
// what a scroll or hover set off, the busiest first.
func firstMotion(list []browser.KitMotion, n int) []browser.KitMotion {
	out := append([]browser.KitMotion{}, list...)
	order := map[string]int{"animation": 0, "script animation": 1, "moved by a script": 2, "transition": 3}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Kind] < order[out[j].Kind] })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func motionLine(m browser.KitMotion) string {
	var s string
	switch m.Kind {
	case "animation":
		s = fmt.Sprintf("animation %s on %s", m.Name, m.Target)
	case "transition":
		s = fmt.Sprintf("transition of %s on %s", m.Name, m.Target)
	case "script animation":
		s = fmt.Sprintf("script animation (element.animate) on %s: %s", m.Target, clip(m.Name, 160))
	case "moved by a script":
		s = fmt.Sprintf("%s moved by a script (%s), frame by frame", m.Target, m.Name)
	default:
		s = m.Kind + " " + m.Name + " on " + m.Target
	}
	var timing []string
	for _, t := range []string{m.Duration, m.Easing, m.Delay} {
		if t != "" && t != "0s" && t != "auto" {
			timing = append(timing, t)
		}
	}
	switch m.Iterations {
	case "", "1":
	case "infinite", "Infinity":
		timing = append(timing, "looping")
	default:
		timing = append(timing, m.Iterations+" times")
	}
	if len(timing) > 0 {
		s += ": " + strings.Join(timing, " ")
	}
	if m.Count > 1 {
		s += fmt.Sprintf(" (×%d)", m.Count)
	}
	if w := whenText(m.When); w != "" && w != "by itself" {
		s += ", " + w
	}
	return s
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func animLines(list []browser.KitAnimation) []string {
	var out []string
	for _, a := range list {
		out = append(out, fmt.Sprintf("%s: %s", clip(a.Selector, 80), a.Value))
	}
	return out
}

func firstAssets(list []*browser.MirrorFile, n int) []*browser.MirrorFile {
	if len(list) > n {
		return list[:n]
	}
	return list
}

// outlineSections are the "## " headings of an outline.
func outlineSections(outline string) []string {
	var out []string
	for _, line := range strings.Split(outline, "\n") {
		if strings.HasPrefix(line, "## ") {
			out = append(out, strings.TrimPrefix(line, "## "))
		}
	}
	return out
}

func kitMarkdown(kit *browser.DesignKit, fontPaths map[string]string, date string) string {
	host := kit.Mirror.URL
	if u, err := url.Parse(kit.Mirror.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Design kit: %s\n\n", host)
	fmt.Fprintf(&b, "Taken from %s on %s by SpinUI's take_design, to build in this site's style. Build from these values, in the "+
		"project's own framework, rather than guessing them. The look is all of it together: type, colours, icons, pictures, drawings, "+
		"motion and the details at the end, not the first two alone. The site's logo, photos, drawings and text belong to its owner: "+
		"the project gets its own, made to the same look, unless the user asks for the site's.\n\n", kit.Mirror.URL, date)
	b.WriteString("What's here:\n" +
		"- kit.md: this summary\n" +
		"- tokens.css: the site's CSS variables, light and dark, and its @font-face rules, pointing at fonts/\n" +
		"- motion.css: its @keyframes\n" +
		"- outline-desktop.md, outline-phone.md: every element of the page with the styles that matter, by section\n" +
		"- desktop.jpg, phone.jpg: the first screen; desktop-2.jpg and on: the rest of the page\n" +
		"- sections/: a picture of each part of the page, to look at while building it\n" +
		"- fonts/: its font files\n" +
		"- icons/, drawings/, logos/: its icons, drawings and logos, each a file; icons.jpg shows the icons and drawings together\n" +
		fmt.Sprintf("- site/: the site's own files as it serves them (its built output, %d files), to read or search\n\n", len(kit.Mirror.Files)))
	b.WriteString(markdownHeadings(kitSummary(kit, fontPaths, true)))
	return b.String()
}

// markdownHeadings turns the summary's one-word section lines into "## ".
func markdownHeadings(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" && !strings.HasPrefix(l, "-") && !strings.HasPrefix(l, " ") && !strings.Contains(l, ":") {
			lines[i] = "## " + l
		}
	}
	return strings.Join(lines, "\n")
}

func kitTokens(kit *browser.DesignKit, fontPaths map[string]string, date string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "/* The design tokens of %s, taken by SpinUI's take_design on %s.\n"+
		"   Carry them into the project's own styling setup; the @font-face rules point at this kit's fonts/ folder. */\n\n", kit.Mirror.URL, date)
	byPath := map[string]bool{}
	for _, f := range kit.Mirror.Files {
		byPath[f.Path] = true
	}
	seen := map[string]bool{}
	for _, f := range kit.Fonts {
		rule := f.Rule
		for _, p := range f.Files {
			kp := fontPaths[p]
			if kp == "" {
				continue
			}
			rule = rewriteFontRefs(rule, f.Sheet, p, kp)
		}
		if seen[rule] {
			continue
		}
		seen[rule] = true
		fmt.Fprintf(&b, "/* from site/%s */\n%s\n\n", strings.SplitN(f.Sheet, " (", 2)[0], rule)
	}
	for _, v := range kit.Vars {
		indent := ""
		for _, in := range v.Inside {
			fmt.Fprintf(&b, "%s%s {\n", indent, in)
			indent += "  "
		}
		fmt.Fprintf(&b, "%s%s {\n", indent, v.Selector)
		for _, kv := range v.Vars {
			fmt.Fprintf(&b, "%s  %s: %s;\n", indent, kv[0], kv[1])
		}
		fmt.Fprintf(&b, "%s}\n", indent)
		for range v.Inside {
			indent = indent[2:]
			fmt.Fprintf(&b, "%s}\n", indent)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// rewriteFontRefs points a @font-face rule's url() for the copy's file p at
// the kit's file kp.
func rewriteFontRefs(rule, sheet, p, kp string) string {
	base := strings.SplitN(sheet, " (", 2)[0]
	return fontURLRE.ReplaceAllStringFunc(rule, func(m string) string {
		ref := strings.Trim(strings.TrimSpace(m[4:len(m)-1]), `"'`)
		clean := ref
		if i := strings.IndexAny(clean, "?#"); i >= 0 {
			clean = clean[:i]
		}
		var target string
		if strings.HasPrefix(clean, "/") {
			target = strings.TrimPrefix(clean, "/")
		} else {
			target = path.Join(path.Dir(base), clean)
		}
		if u, err := url.PathUnescape(target); err == nil {
			target = u
		}
		if target != p {
			return m
		}
		return `url("` + kp + `")`
	})
}

var fontURLRE = regexp.MustCompile(`(?i)url\([^)]*\)`)

func kitMotionCSS(kit *browser.DesignKit, date string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "/* The @keyframes of %s, taken by SpinUI's take_design on %s.\n"+
		"   Where each is used, and the transitions, are in kit.md and the outlines. */\n\n", kit.Mirror.URL, date)
	for _, k := range kit.Keyframes {
		fmt.Fprintf(&b, "/* from site/%s */\n%s\n\n", strings.SplitN(k.Sheet, " (", 2)[0], k.CSS)
	}
	if len(kit.Animations) > 0 {
		b.WriteString("/* Where its stylesheets use them:\n")
		for _, a := range animLines(kit.Animations) {
			fmt.Fprintf(&b, "   %s\n", strings.ReplaceAll(a, "*/", "* /"))
		}
		b.WriteString("*/\n")
	}
	return b.String()
}
