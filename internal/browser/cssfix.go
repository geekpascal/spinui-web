package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// The fixes audit.js suggests name a value that works ("color: #6b6b6b",
// "min-height: 40px"). Here they get a place too: the rule that sets the
// property, in which file and on which line, found the way DevTools'
// Styles panel finds it.

// cssFix is a change audit.js asks for on one element.
type cssFix struct {
	At      string   `json:"at"`      // a selector for the element
	El      string   `json:"el"`      // the element in words, e.g. p.lead
	Up      []string `json:"up"`      // its parents in words, nearest first
	Scope   string   `json:"scope"`   // a selector for a new rule for it, e.g. nav.social a
	Props   []string `json:"props"`   // the properties to look for, e.g. ["height", "block-size"]
	Set     string   `json:"set"`     // what to write, e.g. "min-height: 40px"
	Beside  bool     `json:"beside"`  // write it next to the declaration found, not in its place
	Add     bool     `json:"add"`     // when nothing sets props, add it to the element's own rule
	Inherit bool     `json:"inherit"` // props are inherited, so a parent's rule may set them
	Rem     string   `json:"rem"`     // Set in rem, for a declaration written in rem
	Note    string   `json:"note"`    // said after it, e.g. "4.6:1 on #ffffff"
}

// auditProblem is a problem from audit.js, with the fixes to place.
type auditProblem struct {
	Problem
	Fixes []cssFix `json:"fixes"`
}

// sheet is where a stylesheet lives.
type sheet struct {
	file   string // css/style.css, or index.html for a <style> in the page; "" for one a script made
	own    bool   // the site's own, not a CDN's
	inline bool   // a <style> in the page
	line0  int    // the line of the page it starts on (a <style>), from 0
}

// decl is the declaration that gives an element a property.
type decl struct {
	name, text string // as written: "margin", "margin: -20px 0 0"
	value      string
	target     string // the property of the fix it covers: margin-top for margin
	sh         *sheet // nil for a style attribute or the browser's own
	line       int    // from 1
	sel        string // the rule's selector
	ua         bool   // the browser's default, not the page's
	style      bool   // a style attribute
	parent     int    // 0 on the element; 1 its parent, and so on
}

// shorthandsOf lists the shorthands that also set a property.
var shorthandsOf = map[string][]string{
	"font-size":           {"font"},
	"margin-top":          {"margin", "margin-block"},
	"margin-block-start":  {"margin", "margin-block"},
	"padding-top":         {"padding", "padding-block"},
	"padding-block-start": {"padding", "padding-block"},
	"text-wrap-mode":      {"white-space", "text-wrap"},
	"background-color":    {"background"},
}

type cdpProp struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Text      string `json:"text"`
	Important bool   `json:"important"`
	Disabled  bool   `json:"disabled"`
	ParsedOk  *bool  `json:"parsedOk"`
	Range     *struct {
		StartLine int `json:"startLine"`
	} `json:"range"`
}

type cdpStyle struct {
	Props []cdpProp `json:"cssProperties"`
}

type cdpRule struct {
	Rule struct {
		SheetID   string `json:"styleSheetId"`
		Origin    string `json:"origin"`
		Selectors struct {
			List []struct {
				Text  string `json:"text"`
				Range *struct {
					StartLine int `json:"startLine"`
				} `json:"range"`
			} `json:"selectors"`
			Text string `json:"text"`
		} `json:"selectorList"`
		Style cdpStyle `json:"style"`
	} `json:"rule"`
	Matching []int `json:"matchingSelectors"`
}

type cdpMatched struct {
	Inline    *cdpStyle `json:"inlineStyle"`
	Rules     []cdpRule `json:"matchedCSSRules"`
	Inherited []struct {
		Inline *cdpStyle `json:"inlineStyle"`
		Rules  []cdpRule `json:"matchedCSSRules"`
	} `json:"inherited"`
}

// selector is the part of the rule's selector that matched, and its line.
func (r cdpRule) selector() (string, int) {
	list := r.Rule.Selectors.List
	i := 0
	if len(r.Matching) > 0 && r.Matching[0] < len(list) {
		i = r.Matching[0]
	}
	if i < len(list) {
		line := -1
		if list[i].Range != nil {
			line = list[i].Range.StartLine
		}
		return list[i].Text, line
	}
	return r.Rule.Selectors.Text, -1
}

// locator finds rules in one open page.
type locator struct {
	ctx    context.Context
	p      *Page
	host   string
	mu     sync.Mutex
	sheets map[string]*sheet
	order  []*sheet // in the order the page added them
	root   int
}

// locateFixes puts each problem's fixes in its message, at the rule to
// change. A fix it can't place leaves the message as audit.js wrote it.
func locateFixes(ctx context.Context, p *Page, host string, found []auditProblem) []Problem {
	out := make([]Problem, len(found))
	want := false
	for i, pr := range found {
		out[i] = pr.Problem
		want = want || len(pr.Fixes) > 0
	}
	if !want {
		return out
	}
	l := &locator{ctx: ctx, p: p, host: host, sheets: map[string]*sheet{}}
	off := p.On("CSS.styleSheetAdded", l.added)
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
	raw, err := p.Call(ctx, "DOM.getDocument", map[string]any{"depth": 0})
	var doc struct {
		Root struct {
			NodeID int `json:"nodeId"`
		} `json:"root"`
	}
	if err != nil || json.Unmarshal(raw, &doc) != nil || doc.Root.NodeID == 0 {
		return out
	}
	l.root = doc.Root.NodeID

	lookups := 0
	for i, pr := range found {
		var said []string
		for _, f := range pr.Fixes {
			if lookups >= 16 {
				break
			}
			lookups++
			if s := l.place(f); s != "" && !slices.Contains(said, s) {
				said = append(said, s)
			}
		}
		if len(said) == 0 {
			continue
		}
		msg := pr.Message
		if j := strings.LastIndex(msg, "Fix: "); j >= 0 {
			msg = msg[:j]
		} else {
			msg += ". "
		}
		out[i].Message = msg + "Fix: " + strings.Join(said, "; ")
	}
	return out
}

func (l *locator) added(raw json.RawMessage) {
	var ev struct {
		Header struct {
			ID          string `json:"styleSheetId"`
			SourceURL   string `json:"sourceURL"`
			Origin      string `json:"origin"`
			IsInline    bool   `json:"isInline"`
			Constructed bool   `json:"isConstructed"`
			StartLine   int    `json:"startLine"`
		} `json:"header"`
	}
	if json.Unmarshal(raw, &ev) != nil || ev.Header.Origin != "regular" {
		return
	}
	h := ev.Header
	s := &sheet{inline: h.IsInline, line0: h.StartLine}
	if u, err := url.Parse(h.SourceURL); err == nil && h.SourceURL != "" && !h.Constructed && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "file") {
		s.own = u.Host == l.host
		if s.own {
			s.file = strings.TrimPrefix(u.Path, "/")
			if s.file == "" || strings.HasSuffix(s.file, "/") {
				s.file += "index.html"
			}
		} else {
			s.file = u.Host + u.Path
		}
	}
	if !h.IsInline {
		s.line0 = 0
	}
	l.mu.Lock()
	l.sheets[h.ID] = s
	l.order = append(l.order, s)
	l.mu.Unlock()
}

func (l *locator) sheet(id string) *sheet {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sheets[id]
}

// place finds where f's change goes and says it, or "".
func (l *locator) place(f cssFix) string {
	raw, err := l.p.Call(l.ctx, "DOM.querySelector", map[string]any{"nodeId": l.root, "selector": f.At})
	var node struct {
		NodeID int `json:"nodeId"`
	}
	if err != nil || json.Unmarshal(raw, &node) != nil || node.NodeID == 0 {
		return ""
	}
	raw, err = l.p.Call(l.ctx, "CSS.getMatchedStylesForNode", map[string]any{"nodeId": node.NodeID})
	var m cdpMatched
	if err != nil || json.Unmarshal(raw, &m) != nil {
		return ""
	}

	var d *decl
	if len(f.Props) > 0 {
		d = l.winner(f, m.Rules, m.Inline, 0)
		if d == nil && f.Inherit {
			for i, in := range m.Inherited {
				if d = l.winner(f, in.Rules, in.Inline, i+1); d != nil {
					break
				}
			}
		}
	}
	set, note := f.Set, ""
	if f.Note != "" {
		note = " (" + f.Note + ")"
	}
	if d != nil && f.Rem != "" && strings.Contains(d.value, "rem") {
		set = f.Rem
	}

	switch {
	case d == nil || d.ua:
		if !f.Add {
			return ""
		}
		return l.addTo(f, m, set) + note
	case d.style:
		whose := f.El
		if d.parent > 0 {
			whose = "a parent of " + f.El
			if d.parent <= len(f.Up) {
				whose = f.Up[d.parent-1] + " (a parent of " + f.El + ")"
			}
		}
		return "in the style attribute of " + whose + ", " + d.change(f, set) + note
	case d.sh == nil || d.sh.file == "":
		if cls, ok := oneClass(d.sel); ok {
			return fmt.Sprintf("the %s class sets %s (in styles a script adds): use a class or style that gives %s instead", cls, d.text, set) + note
		}
		return fmt.Sprintf("%s sets %s in styles a script adds: %s", d.sel, d.text, l.override(d.sel, set)) + note
	case !d.sh.own:
		return fmt.Sprintf("%s in %s sets %s: %s", d.sel, d.sh.file, d.text, l.override(d.sel, set)) + note
	}
	where := d.sel
	if d.parent > 0 {
		where += ", inherited by " + f.El
	}
	return fmt.Sprintf("in %s (%s), %s", d.at(), where, d.change(f, set)) + note
}

// winner is the declaration of f's props that wins on one element (parent
// levels up), the way the cascade picks it: !important first, then the
// later one. Rules come in cascade order, lowest first; a style attribute
// beats them.
func (l *locator) winner(f cssFix, rules []cdpRule, inline *cdpStyle, parent int) *decl {
	var best *decl
	bestImp := false
	consider := func(d *decl, imp bool) {
		if best == nil || imp || !bestImp {
			best, bestImp = d, imp
		}
	}
	for _, r := range rules {
		ua := r.Rule.Origin != "regular"
		sel, selLine := r.selector()
		sh := l.sheet(r.Rule.SheetID)
		for _, p := range r.Rule.Style.Props {
			target := covers(f.Props, p.Name)
			if target == "" || p.Disabled || (p.ParsedOk != nil && !*p.ParsedOk) {
				continue
			}
			if !ua && p.Range == nil {
				continue // a longhand the browser filled in from a shorthand
			}
			d := &decl{name: p.Name, text: declText(p.Text, p.Name, p.Value), value: p.Value, target: target, sh: sh, sel: sel, ua: ua, parent: parent}
			if sh != nil && p.Range != nil {
				d.line = sh.line0 + p.Range.StartLine + 1
			} else if sh != nil && selLine >= 0 {
				d.line = sh.line0 + selLine + 1
			}
			consider(d, p.Important && !ua)
		}
	}
	if inline != nil {
		for _, p := range inline.Props {
			target := covers(f.Props, p.Name)
			if target == "" || p.Range == nil || p.Disabled {
				continue
			}
			consider(&decl{name: p.Name, text: declText(p.Text, p.Name, p.Value), value: p.Value, target: target, style: true, parent: parent}, p.Important)
		}
	}
	return best
}

// covers says which of props a declaration of name sets: itself, or the
// longhand it's a shorthand of. "" for none.
func covers(props []string, name string) string {
	for _, p := range props {
		if p == name || slices.Contains(shorthandsOf[p], name) {
			return p
		}
	}
	return ""
}

func declText(text, name, value string) string {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(text), ";"))
	if t == "" {
		t = name + ": " + value
	}
	return strings.Join(strings.Fields(t), " ")
}

// at is the file and line of a declaration.
func (d *decl) at() string {
	if d.line > 0 {
		return fmt.Sprintf("%s:%d", d.sh.file, d.line)
	}
	return d.sh.file
}

// change says how to change d into set.
func (d *decl) change(f cssFix, set string) string {
	if f.Beside {
		return fmt.Sprintf("add %s next to %s", set, d.text)
	}
	if d.name != d.target { // a shorthand: change the part that matters
		prop, value, ok := strings.Cut(strings.Split(set, ";")[0], ":")
		if ok {
			return fmt.Sprintf("change %s so its %s is %s", d.text, strings.TrimSpace(prop), strings.TrimSpace(value))
		}
	}
	return fmt.Sprintf("change %s to %s", d.text, set)
}

// addTo says where to add set for an element no rule gives it to: its own
// rule with a class or id in it, its style attribute, a rule for its tag,
// or a new rule.
func (l *locator) addTo(f cssFix, m cdpMatched, set string) string {
	var pick *cdpRule
	pickNamed := false
	for i := range m.Rules {
		r := &m.Rules[i]
		sh := l.sheet(r.Rule.SheetID)
		if r.Rule.Origin != "regular" || sh == nil || !sh.own || sh.file == "" {
			continue
		}
		sel, _ := r.selector()
		if sel == "*" || strings.HasPrefix(sel, "*") {
			continue
		}
		named := strings.ContainsAny(sel, ".#[")
		if pick == nil || named || !pickNamed {
			pick, pickNamed = r, named
		}
	}
	if !pickNamed && m.Inline != nil && slices.ContainsFunc(m.Inline.Props, func(p cdpProp) bool { return p.Range != nil }) {
		return "in the style attribute of " + f.El + ", add " + set
	}
	if pick != nil {
		sel, line := pick.selector()
		sh := l.sheet(pick.Rule.SheetID)
		at := sh.file
		if line >= 0 {
			at = fmt.Sprintf("%s:%d", sh.file, sh.line0+line+1)
		}
		return fmt.Sprintf("in %s (%s), add %s", at, sel, set)
	}
	return "add " + f.Scope + " { " + set + " } to " + l.ownPlace()
}

// override says how to override a rule the page can't change.
func (l *locator) override(sel, set string) string {
	return fmt.Sprintf("override it in %s, loaded after it: %s { %s }", l.ownPlace(), sel, set)
}

// ownPlace is where the page's own CSS is: css/style.css, or the <style>
// in index.html.
func (l *locator) ownPlace() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var inline *sheet
	for i := len(l.order) - 1; i >= 0; i-- {
		s := l.order[i]
		if !s.own || s.file == "" {
			continue
		}
		if !s.inline {
			return s.file
		}
		if inline == nil {
			inline = s
		}
	}
	if inline != nil {
		return "the <style> in " + inline.file
	}
	return "the page's CSS"
}

var oneClassRE = regexp.MustCompile(`^\.((?:[\w-]|\\.)+)$`)

// oneClass reports whether sel is a single class, like a utility class
// (.text-gray-400), and which.
func oneClass(sel string) (string, bool) {
	m := oneClassRE.FindStringSubmatch(strings.TrimSpace(sel))
	if m == nil {
		return "", false
	}
	return strings.ReplaceAll(m[1], `\`, ""), true
}
