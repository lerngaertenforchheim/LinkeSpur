package mods

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Ein Grafik-Paket ist ein Filter für die Nachbearbeitung oder ein Himmel für
// den Custom Shaders Patch. So ein Paket gehört direkt in den Spielordner und
// darf dort nur hier etwas anlegen.
var erlaubt = []string{"system/cfg/ppfilters/", "extension/", "apps/lua/", "apps/python/", "content/gui/", "content/texture/", "content/weather/", "content/fonts/"}

type nichts string

func (n nichts) Error() string      { return string(n) }
func (nichts) Is(target error) bool { return target == ErrNothing }

// wurzel sucht im Pfad einer Datei die Stelle, die dem Spielordner entspricht.
func wurzel(name string) (root, label string, ok bool) {
	seg := strings.Split(name, "/")
	n := len(seg)
	is := func(back int, want string) bool { return n >= back && strings.EqualFold(seg[n-back], want) }
	switch {
	case is(4, "system") && is(3, "cfg") && is(2, "ppfilters") && strings.EqualFold(path.Ext(seg[n-1]), ".ini"):
		return strings.Join(seg[:n-4], "/"), "Filter " + strings.TrimSuffix(seg[n-1], path.Ext(seg[n-1])), true
	case is(4, "extension") && is(3, "weather") && is(1, "weather.lua"):
		return strings.Join(seg[:n-4], "/"), "Himmel " + seg[n-2], true
	}
	return "", "", false
}

// pakete findet Grafik-Pakete, egal wie tief sie im Archiv stecken.
func pakete(items []item) []*target {
	by := map[string]*target{}
	for _, it := range items {
		if it.Dir {
			continue
		}
		if root, label, ok := wurzel(it.Name); ok {
			t := by[strings.ToLower(root)]
			if t == nil {
				t = &target{Kind: "grafik", prefix: root, Full: true}
				by[strings.ToLower(root)] = t
			}
			rel, _ := under(it.Name, root)
			t.marks, t.labels = append(t.marks, rel), append(t.labels, label)
			continue
		}
		// Nur der Ordner ppfilters, ohne system/cfg davor. Skripte liegen in Ordnern darunter.
		seg := strings.Split(it.Name, "/")
		at := slices.IndexFunc(seg[:len(seg)-1], func(s string) bool { return strings.EqualFold(s, "ppfilters") })
		if ext := strings.ToLower(path.Ext(it.Name)); at >= 0 && (ext == ".ini" || ext == ".lua") && !(at >= 2 && strings.EqualFold(seg[at-1], "cfg") && strings.EqualFold(seg[at-2], "system")) {
			loose(by, it, strings.Join(seg[:at+1], "/"))
		}
	}
	for k, t := range by {
		if len(t.marks) == 0 {
			delete(by, k)
		}
	}
	return order(by, items)
}

func loose(by map[string]*target, it item, dir string) {
	t := by["lose:"+dir]
	if t == nil {
		t = &target{Kind: "grafik", prefix: dir, Full: true, pick: map[string]string{}}
		by["lose:"+dir] = t
	}
	rel, _ := under(it.Name, dir)
	t.pick[it.Name] = "system/cfg/ppfilters/" + rel
	if ext := path.Ext(rel); !strings.Contains(rel, "/") && strings.EqualFold(ext, ".ini") {
		t.marks, t.labels = append(t.marks, t.pick[it.Name]), append(t.labels, "Filter "+strings.TrimSuffix(rel, ext))
	}
}

func order(by map[string]*target, items []item) (out []*target) {
	for _, t := range by {
		for _, it := range items {
			if _, ok := t.rel(it.Name); ok && !it.Dir {
				t.Files++
				t.Size += it.Size
			}
		}
		t.name()
		out = append(out, t)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].prefix < out[b].prefix })
	seen := map[string]bool{}
	for _, t := range out {
		if k := strings.ToLower(t.ID); seen[k] { // zum Beispiel eine Fassung für Sol und eine für Pure
			t.ID = path.Base(t.prefix) + "/" + t.ID
			t.Name += " (" + path.Base(t.prefix) + ")"
		}
		seen[strings.ToLower(t.ID)] = true
	}
	return out
}

// name nennt den Himmel vor den Filtern und höchstens drei davon.
func (t *target) name() {
	sort.SliceStable(t.labels, func(a, b int) bool { return t.labels[a][0] == 'H' && t.labels[b][0] != 'H' })
	t.ID = t.labels[0]
	var parts []string
	last := ""
	for _, l := range t.labels[:min(3, len(t.labels))] {
		word, name, _ := strings.Cut(l, " ")
		if name = strings.TrimSpace(strings.ReplaceAll(name, "_", " ")); word != last {
			name = word + " " + name
		}
		parts, last = append(parts, name), word
	}
	t.Name = strings.Join(parts, ", ")
	if n := len(t.labels) - 3; n > 0 {
		t.Name += fmt.Sprintf(" und %d weitere", n)
	}
}

// rel sagt, wohin im Ziel eine Datei des Archivs gehört.
func (t *target) rel(name string) (string, bool) {
	if t.pick != nil {
		to, ok := t.pick[name]
		return to, ok
	}
	rel, ok := under(name, t.prefix)
	if !ok || t.Kind != "grafik" {
		return rel, ok
	}
	low := strings.ToLower(rel)
	return rel, slices.ContainsFunc(erlaubt, func(p string) bool { return strings.HasPrefix(low, p) })
}

// have sagt, ob das Paket schon im Spiel liegt.
func (t *target) have(root string) bool {
	return slices.ContainsFunc(t.marks, func(m string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(m)))
		return err == nil
	})
}

// loseFilter erkennt Filter, die ganz ohne Ordner verpackt sind, am Inhalt.
func loseFilter(archive string, items []item) []*target {
	try := map[string]item{}
	for _, it := range items {
		if !it.Dir && it.Size < 256<<10 && strings.EqualFold(path.Ext(it.Name), ".ini") && len(try) < 40 {
			try[it.Name] = it
		}
	}
	if len(try) == 0 {
		return nil
	}
	by := map[string]*target{}
	walk(archive, false, func(it item, open func() (io.ReadCloser, error)) error {
		if _, ok := try[it.Name]; !ok {
			return nil
		}
		r, err := open()
		if err != nil {
			return err
		}
		defer r.Close()
		raw, _ := io.ReadAll(io.LimitReader(r, 256<<10))
		if raw = bytes.ToUpper(raw); bytes.Contains(raw, []byte("[TONEMAPPING]")) && (bytes.Contains(raw, []byte("[GLARE]")) || bytes.Contains(raw, []byte("[COLOR]"))) {
			dir := path.Dir(it.Name)
			if dir == "." {
				dir = ""
			}
			loose(by, it, dir)
		}
		return nil
	})
	return order(by, items)
}

func gleich(a, b string) bool {
	i, e1 := os.Stat(a)
	j, e2 := os.Stat(b)
	if e1 != nil || e2 != nil || i.Size() != j.Size() {
		return false
	}
	p, e1 := os.Open(a)
	if e1 != nil {
		return false
	}
	defer p.Close()
	q, e2 := os.Open(b)
	if e2 != nil {
		return false
	}
	defer q.Close()
	x, y := make([]byte, 256<<10), make([]byte, 256<<10)
	for {
		n, e1 := io.ReadFull(p, x)
		m, e2 := io.ReadFull(q, y)
		if n != m || !bytes.Equal(x[:n], y[:m]) {
			return false
		}
		if e1 != nil || e2 != nil {
			ende := func(err error) bool { return err == io.EOF || err == io.ErrUnexpectedEOF }
			return ende(e1) && ende(e2)
		}
	}
}

// overlay legt ein Paket in den Spielordner. Was dort anders war, kommt in die
// Sicherung.
func (t *target) overlay(from, root string) (*Done, error) {
	bak := filepath.Join(root, work, "sicherung", "grafik", strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 0x20 {
			return '_'
		}
		return r
	}, t.ID)+"-"+time.Now().Format("20060102-150405"))
	res := "new"
	if t.have(root) {
		res = "replaced"
	}
	if err := drauf(from, root, bak); err != nil {
		return nil, err
	}
	return &Done{t.Kind, t.ID, t.Name, res}, nil
}

// drauf legt alles aus from über den Spielordner. Andere Fassungen wandern nach
// bak. Geht eine Datei nicht, ist danach alles wieder wie vorher.
func drauf(from, root, bak string) (err error) {
	type zug struct{ src, dst, old string }
	var done []zug
	defer func() {
		if err == nil {
			return
		}
		for _, z := range slices.Backward(done) {
			if isFile(z.src) { // kam nie oder nur halb an
				os.Remove(z.dst)
			} else {
				move(z.dst, z.src)
			}
			if z.old != "" {
				move(z.old, z.dst)
			}
		}
	}()
	return filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		z := zug{src: p, dst: filepath.Join(root, rel)}
		if i, err := os.Stat(z.dst); err == nil {
			if i.IsDir() {
				return errors.New("im Spielordner steht ein Ordner, wo eine Datei hingehört: " + rel)
			}
			if gleich(p, z.dst) {
				return nil
			}
			old := filepath.Join(bak, rel)
			if move(z.dst, old) != nil {
				return belegt(z.dst)
			}
			z.old = old
		}
		done = append(done, z)
		if move(p, z.dst) != nil {
			return belegt(z.dst)
		}
		return nil
	})
}

func belegt(p string) error {
	return fmt.Errorf("„%s“ ist gerade in Benutzung, bitte Assetto Corsa und Content Manager schließen", filepath.Base(p))
}
