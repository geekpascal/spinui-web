package agent

import (
	"strings"
	"unicode/utf8"
)

// salvageWriteArgs extracts path and partial content from truncated write/append tool JSON.
func salvageWriteArgs(args string) (path, content string, ok bool) {
	path = extractPathFromArgs(args)
	if path == "" {
		return "", "", false
	}
	content = extractPartialContentFromArgs(args)
	if content == "" {
		return "", "", false
	}
	return path, content, true
}

func extractPartialContentFromArgs(args string) string {
	idx := strings.Index(args, `"content"`)
	if idx < 0 {
		return ""
	}
	rest := args[idx:]
	colon := strings.Index(rest, ":")
	if colon < 0 {
		return ""
	}
	rest = strings.TrimSpace(rest[colon+1:])
	if len(rest) == 0 || rest[0] != '"' {
		return ""
	}
	rest = rest[1:]

	var b strings.Builder
	for i := 0; i < len(rest); {
		c, width := utf8.DecodeRuneInString(rest[i:])
		if c == utf8.RuneError && width == 1 {
			b.WriteByte(rest[i])
			i++
			continue
		}
		if c == '"' {
			break
		}
		if c == '\\' {
			if i+width >= len(rest) {
				break
			}
			next := rest[i+width]
			switch next {
			case '"', '\\', '/':
				b.WriteByte(next)
				i += width + 1
			case 'n':
				b.WriteByte('\n')
				i += width + 1
			case 'r':
				b.WriteByte('\r')
				i += width + 1
			case 't':
				b.WriteByte('\t')
				i += width + 1
			case 'u':
				if i+width+4 < len(rest) {
					hex := rest[i+width : i+width+4]
					var runeVal rune
					for _, h := range hex {
						runeVal <<= 4
						switch {
						case h >= '0' && h <= '9':
							runeVal |= rune(h - '0')
						case h >= 'a' && h <= 'f':
							runeVal |= rune(h - 'a' + 10)
						case h >= 'A' && h <= 'F':
							runeVal |= rune(h - 'A' + 10)
						default:
							runeVal = utf8.RuneError
						}
					}
					b.WriteRune(runeVal)
					i += width + 5
				} else {
					i = len(rest)
				}
			default:
				b.WriteRune(c)
				i += width
			}
			continue
		}
		b.WriteRune(c)
		i += width
	}
	return b.String()
}
