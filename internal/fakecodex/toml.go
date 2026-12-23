package fakecodex

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// decodeTOML reads the two kinds of TOML value hat hands Codex: a basic
// string, and a list of basic strings. It is as strict as TOML 1.0 about what
// a basic string may hold, so a value hat encoded wrongly comes back as not
// TOML, the way Codex would treat it.
func decodeTOML(text string) (value any, isTOML bool) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "[") {
		return decodeList(text)
	}
	decoded, rest, ok := decodeBasicString(text)
	if !ok || rest != "" {
		return nil, false
	}
	return decoded, true
}

func decodeList(text string) (any, bool) {
	items := []string{}
	rest := strings.TrimSpace(text[1:])
	for !strings.HasPrefix(rest, "]") {
		item, after, ok := decodeBasicString(rest)
		if !ok {
			return nil, false
		}
		items = append(items, item)
		rest = strings.TrimSpace(after)
		if strings.HasPrefix(rest, ",") {
			rest = strings.TrimSpace(rest[1:])
		} else if !strings.HasPrefix(rest, "]") {
			return nil, false
		}
	}
	if rest != "]" {
		return nil, false
	}
	return items, true
}

var simpleEscapes = map[byte]string{'b': "\b", 't': "\t", 'n': "\n", 'f': "\f", 'r': "\r", '"': `"`, '\\': `\`}

// decodeBasicString reads one "..." from the front of text and returns what
// follows it.
func decodeBasicString(text string) (decoded, rest string, ok bool) {
	if !strings.HasPrefix(text, `"`) || !utf8.ValidString(text) {
		return "", "", false
	}
	var out strings.Builder
	for i := 1; i < len(text); i++ {
		switch c := text[i]; {
		case c == '"':
			return out.String(), text[i+1:], true
		case c == '\\':
			if i+1 == len(text) {
				return "", "", false
			}
			i++
			if plain, simple := simpleEscapes[text[i]]; simple {
				out.WriteString(plain)
				continue
			}
			digits := map[byte]int{'u': 4, 'U': 8}[text[i]]
			if digits == 0 || i+digits >= len(text) {
				return "", "", false
			}
			code, err := strconv.ParseUint(text[i+1:i+1+digits], 16, 32)
			if err != nil || !utf8.ValidRune(rune(code)) {
				return "", "", false
			}
			out.WriteRune(rune(code))
			i += digits
		case c < 0x20 && c != '\t', c == 0x7f:
			return "", "", false
		default:
			out.WriteByte(c)
		}
	}
	return "", "", false
}
