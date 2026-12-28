package grafik

import (
	"bytes"
	"strings"
)

// blatt ist eine INI-Datei, Zeile für Zeile. Was der Launcher nicht anfasst,
// bleibt genau so stehen, auch Kommentare und die Reihenfolge.
type blatt struct {
	lines []string
	bom   bool
	lf    bool // Zeilen enden ohne CR
}

func lies(raw []byte) *blatt {
	b := &blatt{}
	raw, b.bom = bytes.CutPrefix(raw, []byte("\xef\xbb\xbf"))
	if s := string(raw); strings.TrimSpace(s) != "" {
		b.lf = strings.Contains(s, "\n") && !strings.Contains(s, "\r\n")
		s = strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
		b.lines = strings.Split(s, "\n")
	}
	return b
}

func (b *blatt) bytes() []byte {
	end := "\r\n"
	if b.lf {
		end = "\n"
	}
	s := strings.Join(b.lines, end)
	if s != "" {
		s += end
	}
	if b.bom {
		s = "\xef\xbb\xbf" + s
	}
	return []byte(s)
}

// kopf liest den Namen eines Abschnitts aus einer Zeile.
func kopf(l string) (string, bool) {
	l = strings.TrimSpace(l)
	if !strings.HasPrefix(l, "[") {
		return "", false
	}
	name, _, ok := strings.Cut(l[1:], "]")
	return strings.TrimSpace(name), ok
}

func zuweisung(l string) (k, v string, ok bool) {
	if k, v, ok = strings.Cut(l, "="); !ok {
		return "", "", false
	}
	k = strings.TrimSpace(k)
	if k == "" || k[0] == ';' || k[0] == '#' || k[0] == '/' {
		return "", "", false
	}
	if at := strings.Index(v, ";"); at >= 0 {
		v = v[:at]
	}
	return k, strings.TrimSpace(v), true
}

// find nennt alle Zeilen, in denen der Schlüssel steht. Doppelt vorhandene
// Abschnitte zählen zusammen.
func (b *blatt) find(sec, key string) (at []int) {
	in := false
	for i, l := range b.lines {
		if n, ok := kopf(l); ok {
			in = n == sec
		} else if in {
			if k, _, ok := zuweisung(l); ok && k == key {
				at = append(at, i)
			}
		}
	}
	return at
}

func (b *blatt) get(sec, key string) (string, bool) {
	at := b.find(sec, key)
	if len(at) == 0 {
		return "", false
	}
	_, v, _ := zuweisung(b.lines[at[len(at)-1]])
	return v, true
}

func (b *blatt) set(sec, key, val string) {
	line := key + "=" + val
	if at := b.find(sec, key); len(at) > 0 {
		b.lines[at[len(at)-1]] = line
		return
	}
	end := -1 // hinter der letzten gefüllten Zeile des Abschnitts
	for i, l := range b.lines {
		if n, ok := kopf(l); ok {
			if end >= 0 {
				break
			}
			if n == sec {
				end = i + 1
			}
		} else if end >= 0 && strings.TrimSpace(l) != "" {
			end = i + 1
		}
	}
	if end < 0 {
		if n := len(b.lines); n > 0 && strings.TrimSpace(b.lines[n-1]) != "" {
			b.lines = append(b.lines, "")
		}
		b.lines = append(b.lines, "["+sec+"]", line)
		return
	}
	b.lines = append(b.lines[:end], append([]string{line}, b.lines[end:]...)...)
}

// drop nimmt einen Schlüssel heraus. Bleibt der Abschnitt leer zurück, geht er mit.
func (b *blatt) drop(sec, key string) {
	at := b.find(sec, key)
	for i := len(at) - 1; i >= 0; i-- {
		b.lines = append(b.lines[:at[i]], b.lines[at[i]+1:]...)
	}
	if len(at) == 0 {
		return
	}
	for i := 0; i < len(b.lines); i++ {
		if n, ok := kopf(b.lines[i]); !ok || n != sec {
			continue
		}
		end := i + 1
		for end < len(b.lines) && strings.TrimSpace(b.lines[end]) == "" {
			end++
		}
		if end == len(b.lines) || isKopf(b.lines[end]) {
			b.lines = append(b.lines[:i], b.lines[end:]...)
			i--
		}
	}
	for n := len(b.lines); n > 0 && strings.TrimSpace(b.lines[n-1]) == ""; n-- {
		b.lines = b.lines[:n-1]
	}
}

func isKopf(l string) bool { _, ok := kopf(l); return ok }
