package game

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Viele Mods liefern kaputtes JSON: Zeilenumbrüche mitten im Text, BOM,
// Windows-1252 statt UTF-8, Kommas am Ende. parseLoose repariert das, was
// geht, und fischt im Notfall die wichtigsten Felder einzeln heraus.
func parseLoose(raw []byte) map[string]any {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(raw) > 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		var b strings.Builder
		for i := 2; i+1 < len(raw); i += 2 {
			b.WriteRune(rune(raw[i]) | rune(raw[i+1])<<8)
		}
		raw = []byte(b.String())
	}
	if !utf8.Valid(raw) {
		var b strings.Builder
		for _, c := range raw {
			b.WriteRune(rune(c))
		}
		raw = []byte(b.String())
	}
	out := map[string]any{}
	if json.Unmarshal(raw, &out) == nil {
		return out
	}
	out = map[string]any{}
	if json.Unmarshal(repair(raw), &out) == nil {
		return out
	}
	out = map[string]any{}
	for _, m := range fieldRe.FindAllSubmatch(raw, -1) {
		key := strings.ToLower(string(m[1]))
		if _, seen := out[key]; !seen {
			out[key] = strings.TrimSpace(string(m[2]))
		}
	}
	return out
}

var fieldRe = regexp.MustCompile(`"(\w+)"\s*:\s*"([^"\r\n]*)"`)

func repair(raw []byte) []byte {
	out := make([]byte, 0, len(raw)+16)
	inStr, esc := false, false
	for _, c := range raw {
		if inStr {
			switch {
			case esc:
				esc = false
				if !bytes.ContainsRune([]byte(`"\/bfnrtu`), rune(c)) {
					out = append(out, '\\')
				}
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			case c == '\n':
				out = append(out, '\\', 'n')
				continue
			case c == '\r':
				continue
			case c == '\t':
				out = append(out, ' ')
				continue
			case c < 0x20:
				continue
			}
			out = append(out, c)
			continue
		}
		if c == '"' {
			inStr = true
		}
		if c == '}' || c == ']' {
			t := bytes.TrimRight(out, " \t\r\n")
			if len(t) > 0 && t[len(t)-1] == ',' {
				out = t[:len(t)-1]
			}
		}
		out = append(out, c)
	}
	return out
}

func str(m map[string]any, key string) string {
	switch v := m[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		b, _ := json.Marshal(v)
		return string(b)
	}
	return ""
}

func tags(m map[string]any) []string {
	var out []string
	if list, ok := m["tags"].([]any); ok {
		for _, t := range list {
			if s, ok := t.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	}
	return out
}
