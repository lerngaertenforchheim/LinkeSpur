package mods

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"linkespur/internal/game"
)

// Found ist etwas, das sich aus einem Archiv oder Ordner importieren lässt.
type Found struct {
	Key  string `json:"key"` // kind:id
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	Have bool   `json:"have"` // liegt schon im Spiel
	Full bool   `json:"full"` // ganzer Mod, sonst nur eine Ergänzung
}

func key(kind, id string) string { return kind + ":" + strings.ToLower(id) }

// Inspect sieht nach, was in einem Archiv oder Ordner steckt, ohne etwas zu
// installieren.
func Inspect(ctx context.Context, file, root string) ([]Found, error) {
	return inspect(ctx, file, root, 0)
}

func inspect(ctx context.Context, file, root string, depth int) ([]Found, error) {
	var items []item
	if err := walk(file, true, func(it item, _ func() (io.ReadCloser, error)) error {
		items = append(items, it)
		return ctx.Err()
	}); err != nil {
		return nil, err
	}
	if dir, ok := patchIn(items); ok { // Programmcode, der kommt nur auf ausdrücklichen Klick ins Spiel
		v, size := siehPatch(file, dir)
		if v == "" {
			return nil, errHalb
		}
		return []Found{{Key: key("patch", v), Kind: "patch", ID: v, Name: patchTitel + v, Size: size, Full: true, Have: true}}, nil
	}
	targets := analyze(items, file)
	if len(targets) == 0 {
		targets = loseFilter(file, items)
	}
	if len(targets) == 0 {
		if depth > 0 {
			return nil, ErrNothing
		}
		return inspectNested(ctx, file, items, root)
	}
	names := map[string]string{}
	if f := format(file); f == ".zip" || f == "dir" { // nur hier geht das Lesen einzelner Dateien schnell
		walk(file, false, func(it item, open func() (io.ReadCloser, error)) error {
			low := strings.ToLower(path.Base(it.Name))
			if it.Dir || low != "ui_car.json" && low != "ui_track.json" || it.Size > 1<<20 {
				return ctx.Err()
			}
			for _, t := range targets {
				if _, ok := under(it.Name, t.prefix); ok && names[t.prefix] == "" {
					if r, err := open(); err == nil {
						raw, _ := io.ReadAll(io.LimitReader(r, 1<<20))
						r.Close()
						names[t.prefix] = uiName(raw)
					}
				}
			}
			return ctx.Err()
		})
	}
	out := []Found{}
	for _, t := range targets {
		f := Found{Key: key(t.Kind, t.ID), Kind: t.Kind, ID: t.ID, Name: names[t.prefix], Size: t.Size, Full: t.Full}
		if t.Kind == "car" || t.Kind == "track" {
			if game.IsKunosCar(t.ID) && t.Kind == "car" && t.Full || game.IsKunosTrack(t.ID) && t.Kind == "track" && t.Full {
				continue // Originalinhalte kommen vom Spiel selbst
			}
			_, err := os.Stat(filepath.Join(root, "content", t.Kind+"s", t.ID))
			f.Have = err == nil
			if !f.Full && !f.Have && !hasSpline(targets, t.ID) {
				continue // Ergänzung zu etwas, das es hier nicht gibt
			}
		}
		if t.Kind == "grafik" {
			f.Name, f.Have = t.Name, t.have(root)
		}
		if f.Name == "" {
			f.Name = t.ID
		}
		if f.Kind == "spline" && f.Name == "" {
			f.Name = path.Base(t.prefix)
		}
		if i := slices.IndexFunc(out, func(x Found) bool { return x.Key == f.Key }); i >= 0 {
			out[i].Size += f.Size
			continue
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, ErrNothing
	}
	return out, nil
}

// inspectNested schaut in Archive, die in einem Archiv stecken.
func inspectNested(ctx context.Context, file string, items []item, root string) ([]Found, error) {
	files, tmp, err := unpackInner(ctx, file, items, root)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	out := []Found{}
	for _, f := range files {
		list, err := inspect(ctx, f, root, 1)
		if errors.Is(err, ErrNothing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, list...)
	}
	if len(out) == 0 {
		return nil, ErrNothing
	}
	return out, nil
}

var uiNameRe = regexp.MustCompile(`"name"\s*:\s*"((?:[^"\\]|\\.)*)"`)

// uiName nimmt nur den Namen heraus. Viele Mods haben ungültiges JSON.
func uiName(raw []byte) string {
	m := uiNameRe.FindSubmatch(raw)
	if m == nil {
		return ""
	}
	var s string
	if json.Unmarshal([]byte(`"`+string(m[1])+`"`), &s) != nil {
		s = string(m[1])
	}
	if s = strings.TrimSpace(s); len([]rune(s)) > 90 {
		s = string([]rune(s)[:90])
	}
	return s
}

// walkDir liest einen Ordner so, als wäre er ein Archiv. Der Ordnername selbst
// gehört dazu, weil er bei Autos und Maps die Kennung ist.
func walkDir(dir string, fn func(it item, open func() (io.ReadCloser, error)) error) error {
	dir = filepath.Clean(dir)
	base, whole := filepath.Base(dir), game.Valid(dir)
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == dir {
				return errors.New("der Ordner lässt sich nicht lesen")
			}
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() && d.Name() == work {
			return fs.SkipDir
		}
		if whole { // eine ganze Installation: nur eigene Mods, nichts vom Spiel
			seg := strings.Split(strings.ToLower(rel), "/")
			skip := seg[0] != "content" || len(seg) > 1 && seg[1] != "cars" && seg[1] != "tracks"
			if len(seg) == 3 && !skip {
				skip = seg[1] == "cars" && game.IsKunosCar(d.Name()) || seg[1] == "tracks" && game.IsKunosTrack(d.Name())
			}
			if skip && d.IsDir() {
				return fs.SkipDir
			}
			if skip || len(seg) < 4 && !d.IsDir() {
				return nil
			}
		}
		it := item{Name: base + "/" + rel, Dir: d.IsDir()}
		if !it.Dir {
			info, err := d.Info()
			if err != nil {
				return nil
			}
			it.Size = info.Size()
		}
		return fn(it, func() (io.ReadCloser, error) { return os.Open(p) })
	})
}

// Sources zerlegt einen gewählten Ordner: der Ordner selbst und alle Archive,
// die darin liegen, neueste zuerst.
func Sources(dir string) []string {
	type file struct {
		path string
		mod  time.Time
	}
	var list []file
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			if strings.Count(filepath.ToSlash(rel), "/") >= 3 || d.Name() == work || strings.EqualFold(d.Name(), "content") {
				return fs.SkipDir
			}
			return nil
		}
		if m := partRe.FindStringSubmatch(d.Name()); IsArchive(d.Name()) && (m == nil || m[2] == "1") {
			if i, err := d.Info(); err == nil {
				list = append(list, file{p, i.ModTime()})
			}
		}
		return nil
	})
	sort.Slice(list, func(a, b int) bool { return list[a].mod.After(list[b].mod) })
	var out []string
	for _, f := range list[:min(len(list), 100)] {
		out = append(out, f.path)
	}
	return out
}

// hasMods sagt schnell, ob in einem Ordner ausgepackte Mods liegen.
func hasMods(dir string) bool {
	hit := errors.New("gefunden")
	return errors.Is(walkDir(dir, func(it item, _ func() (io.ReadCloser, error)) error {
		if n := strings.ToLower(path.Base(it.Name)); n == "ui_car.json" || n == "ui_track.json" || strings.HasSuffix(n, ".aip") {
			return hit
		}
		if _, _, ok := wurzel(it.Name); ok {
			return hit
		}
		return nil
	}), hit)
}

// Import stellt Dateien und Ordner zur Auswahl. all zeigt auch an, wenn in
// einem Archiv nichts Brauchbares steckt.
func (m *Manager) Import(paths []string, all bool) error {
	n := 0
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if !IsArchive(p) {
				if len(paths) == 1 {
					f, err := os.Open(p)
					if err != nil {
						return errors.New("Die Datei lässt sich nicht öffnen.")
					}
					defer f.Close()
					return m.Save(filepath.Base(p), f)
				}
				continue
			}
			n++
			m.add(&Job{Title: filepath.Base(p), file: p, ask: true, fromUser: all})
			continue
		}
		if a, b := filepath.Clean(p), filepath.Clean(m.Root()); strings.EqualFold(a, b) || strings.HasPrefix(strings.ToLower(a)+string(filepath.Separator), strings.ToLower(filepath.Join(b, "content"))+string(filepath.Separator)) {
			return errors.New("Das ist dein eigener Spielordner. Was dort liegt, kennt der Launcher schon.")
		}
		if hasMods(p) {
			n++
			m.add(&Job{Title: folderName(p), file: p, ask: true, fromUser: true})
		}
		for _, f := range Sources(p) {
			n++
			m.add(&Job{Title: filepath.Base(f), file: f, ask: true})
		}
	}
	if n == 0 {
		return errors.New("Da ist kein Auto, keine Map und kein ZIP, RAR oder 7z drin.")
	}
	return nil
}

// folderName nennt bei „content“ oder „cars“ auch den Ordner darüber.
func folderName(p string) string {
	p = filepath.Clean(p)
	switch base := filepath.Base(p); strings.ToLower(base) {
	case "content", "cars", "tracks", "mods":
		return filepath.Join(filepath.Base(filepath.Dir(p)), base)
	default:
		return base
	}
}

// Offer ist ein angesehenes Archiv, das auf die Auswahl wartet.
type Offer struct {
	ID    int     `json:"id"`
	Title string  `json:"title"`
	Found []Found `json:"found"`
}

func (m *Manager) Offers() []Offer {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Offer{}
	for _, j := range m.jobs {
		if j.State == "choose" {
			out = append(out, Offer{j.ID, j.Title, j.Found})
		}
	}
	return out
}

// Choose installiert aus einem angesehenen Archiv nur das Angekreuzte.
func (m *Manager) Choose(id int, keys []string) error {
	m.mu.Lock()
	i := slices.IndexFunc(m.jobs, func(j *Job) bool { return j.ID == id && j.State == "choose" })
	if i < 0 {
		m.mu.Unlock()
		return errors.New("Diese Auswahl gibt es nicht mehr.")
	}
	j, only := m.jobs[i], map[string]bool{}
	for _, f := range j.Found {
		if slices.Contains(keys, f.Key) {
			only[f.Key] = true
		}
	}
	if len(only) == 0 {
		m.mu.Unlock()
		return errors.New("Kreuz mindestens einen Mod an.")
	}
	n := &Job{Title: j.Title, file: j.file, delete: j.delete, only: only, replace: true, fromUser: true}
	j.State = "ignored"
	m.mu.Unlock()
	m.add(n)
	return nil
}

// ask sieht sich ein Archiv an und entscheidet, ob vorher gefragt wird. true
// heißt: Der Job wartet jetzt auf die Auswahl.
func (m *Manager) askFirst(ctx context.Context, j *Job, root string) bool {
	policy := "mehrere"
	if m.Ask != nil {
		policy = m.Ask()
	}
	if j.only != nil || j.fetch != nil || !j.ask && (j.delete && j.direct || policy == "nie") {
		return false
	}
	m.set(j, func() { j.State, j.Text = "working", "Wird angesehen" })
	list, err := Inspect(ctx, j.file, root)
	if err != nil {
		return false // die Installation meldet den Fehler genauer
	}
	have := slices.ContainsFunc(list, func(f Found) bool { return f.Have && f.Full })
	// Ein Grafik-Paket bringt Skripte mit. Taucht es nur so im Downloads-Ordner
	// auf, entscheidet der Spieler.
	have = have || !j.fromUser && slices.ContainsFunc(list, func(f Found) bool { return f.Kind == "grafik" })
	if !j.ask && policy != "immer" && len(list) < 2 && !have {
		return false
	}
	m.set(j, func() {
		if j.State != "ignored" {
			j.State, j.Text, j.Found, j.Count = "choose", "", list, len(list)
		}
	})
	return true
}

// unpackInner legt die Archive aus einem Archiv in einen Zwischenordner.
func unpackInner(ctx context.Context, archive string, items []item, root string) (files []string, tmp string, err error) {
	inner := map[string]bool{}
	for _, it := range items {
		if !it.Dir && IsArchive(it.Name) && len(inner) < 20 {
			inner[it.Name] = true
		}
	}
	if len(inner) == 0 || format(archive) == "dir" {
		return nil, "", ErrNothing
	}
	if tmp, err = tempDir(root); err != nil {
		return nil, "", err
	}
	err = walk(archive, false, func(it item, open func() (io.ReadCloser, error)) error {
		if !inner[it.Name] {
			return ctx.Err()
		}
		base := safeRel(path.Base(it.Name))
		if base == "" {
			return nil
		}
		r, err := open()
		if err != nil {
			return err
		}
		defer r.Close()
		f := filepath.Join(tmp, fmt.Sprint(len(files)), base)
		files = append(files, f)
		return write(f, &limited{r: r, left: it.Size + 1<<20})
	})
	if err != nil {
		os.RemoveAll(tmp)
		return nil, "", err
	}
	return files, tmp, nil
}
