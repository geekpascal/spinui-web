package browser

import (
	"strings"
)

// cssRule is one rule of a stylesheet: a style rule (its selectors and
// declarations) or an at-rule with a block (@font-face, @keyframes…), with
// the conditional at-rules it sits inside (@media, @supports, @layer…).
type cssRule struct {
	At      string   // "" for a style rule, else the at-keyword, lower case: "font-face", "keyframes"
	Prelude string   // the selectors, or what follows the at-keyword
	Body    string   // what's between the braces
	Inside  []string // the enclosing conditional at-rules, outermost first, e.g. "@media (max-width: 600px)"
}

// groupAtRules hold other rules; their contents are read as rules too.
var groupAtRules = map[string]bool{
	"media": true, "supports": true, "layer": true, "container": true, "document": true,
	"-moz-document": true, "scope": true, "starting-style": true,
}

// parseCSS reads a stylesheet's rules. It is forgiving, as browsers are:
// an unclosed block runs to the end, and what it can't read is skipped.
func parseCSS(text string) []cssRule {
	return parseCSSIn(stripCSSComments(text), nil)
}

func parseCSSIn(text string, inside []string) []cssRule {
	var rules []cssRule
	i := 0
	for i < len(text) {
		start := i
		end, stop := scanCSS(text, i, "{;}")
		prelude := strings.TrimSpace(text[start:end])
		if end >= len(text) {
			break
		}
		if stop != '{' {
			i = end + 1 // a statement (@import, @charset, @layer a, b;) or a stray "}"
			continue
		}
		close := matchBrace(text, end)
		body := text[end+1 : min(close, len(text))]
		i = close + 1
		if prelude == "" {
			continue
		}
		if strings.HasPrefix(prelude, "@") {
			kw, rest, _ := strings.Cut(prelude[1:], " ")
			if j := strings.IndexAny(kw, "({"); j >= 0 { // "@media(…"
				rest, kw = kw[j:]+" "+rest, kw[:j]
			}
			kw = strings.ToLower(kw)
			if groupAtRules[kw] {
				in := append(append([]string{}, inside...), "@"+kw+" "+strings.TrimSpace(rest))
				rules = append(rules, parseCSSIn(body, in)...)
				continue
			}
			rules = append(rules, cssRule{At: kw, Prelude: strings.TrimSpace(rest), Body: body, Inside: inside})
			continue
		}
		rules = append(rules, cssRule{Prelude: prelude, Body: body, Inside: inside})
		// Nested rules (CSS nesting) inside a style rule: "& .x { … }".
		for _, nested := range parseCSSIn(nestedOnly(body), inside) {
			if nested.At == "" {
				nested.Prelude = nestSelector(prelude, nested.Prelude)
			}
			rules = append(rules, nested)
		}
	}
	return rules
}

// scanCSS finds the first of stops at or after i, outside strings and
// brackets, and returns its index (len(text) when there is none) and it.
func scanCSS(text string, i int, stops string) (int, byte) {
	depth := 0
	for i < len(text) {
		c := text[i]
		switch {
		case c == '"' || c == '\'':
			i = skipCSSString(text, i)
			continue
		case c == '\\':
			i += 2
			continue
		case c == '(' || c == '[':
			depth++
		case (c == ')' || c == ']') && depth > 0:
			depth--
		case depth == 0 && strings.IndexByte(stops, c) >= 0:
			return i, c
		}
		i++
	}
	return len(text), 0
}

// matchBrace returns the index of the "}" closing the "{" at open, or
// len(text) when it isn't closed.
func matchBrace(text string, open int) int {
	depth := 0
	for i := open; i < len(text); {
		c := text[i]
		switch c {
		case '"', '\'':
			i = skipCSSString(text, i)
			continue
		case '\\':
			i += 2
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return len(text)
}

func skipCSSString(text string, i int) int {
	q := text[i]
	for i++; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case q, '\n':
			return i + 1
		}
	}
	return len(text)
}

func stripCSSComments(text string) string {
	if !strings.Contains(text, "/*") {
		return text
	}
	var b strings.Builder
	for i := 0; i < len(text); {
		switch c := text[i]; {
		case c == '"' || c == '\'':
			j := skipCSSString(text, i)
			b.WriteString(text[i:j])
			i = j
		case c == '/' && i+1 < len(text) && text[i+1] == '*':
			j := strings.Index(text[i+2:], "*/")
			if j < 0 {
				return b.String()
			}
			i += j + 4
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// cssDecls reads a block's declarations, name (lower case) and value, in
// order, skipping nested rules.
func cssDecls(body string) [][2]string {
	var out [][2]string
	i := 0
	for i < len(body) {
		end, stop := scanCSS(body, i, ";{")
		seg := strings.TrimSpace(body[i:end])
		if stop == '{' {
			i = matchBrace(body, end) + 1
			continue
		}
		i = end + 1
		name, value, ok := strings.Cut(seg, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if !strings.HasPrefix(name, "--") {
			name = strings.ToLower(name)
		}
		if name == "" || strings.ContainsAny(name, " \t\n") {
			continue
		}
		out = append(out, [2]string{name, strings.TrimSpace(value)})
	}
	return out
}

// nestedOnly keeps a block's nested rules and drops its declarations.
func nestedOnly(body string) string {
	if !strings.Contains(body, "{") {
		return ""
	}
	var b strings.Builder
	i := 0
	for i < len(body) {
		end, stop := scanCSS(body, i, ";{")
		if stop != '{' {
			i = end + 1
			continue
		}
		close := matchBrace(body, end)
		b.WriteString(body[i:min(close+1, len(body))])
		b.WriteByte('\n')
		i = close + 1
	}
	return b.String()
}

// nestSelector writes a nested selector out in full: "a" in ".card" is
// ".card a", "&:hover" is ".card:hover".
func nestSelector(parent, child string) string {
	var out []string
	for _, c := range strings.Split(child, ",") {
		c = strings.TrimSpace(c)
		if strings.Contains(c, "&") {
			out = append(out, strings.ReplaceAll(c, "&", parent))
		} else {
			out = append(out, parent+" "+c)
		}
	}
	return strings.Join(out, ", ")
}

// cssURLs returns the url(…) references in a value, in order.
func cssURLs(value string) []string {
	var out []string
	rest := value
	for {
		i := strings.Index(strings.ToLower(rest), "url(")
		if i < 0 {
			return out
		}
		rest = rest[i+4:]
		j := strings.IndexByte(rest, ')')
		if j < 0 {
			return out
		}
		ref := strings.Trim(strings.TrimSpace(rest[:j]), `"'`)
		if ref != "" {
			out = append(out, ref)
		}
		rest = rest[j+1:]
	}
}
