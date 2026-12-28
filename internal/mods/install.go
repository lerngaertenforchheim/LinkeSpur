package mods

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"linkespur/internal/game"
)

// Done beschreibt, was mit einem gefundenen Mod passiert ist.
type Done struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Result string `json:"result"` // new | replaced | added | exists | incomplete | unassigned
}

type Options struct {
	Root     string
	Splines  string
	Replace  bool
	Only     map[string]bool // nur diese "kind:id" anfassen, nil = alles
	Progress func(done, total int64)
	Level    *Level       // Detailgrad, nil = alles bleibt wie im Archiv
	Shrink   func()       // läuft, bevor verkleinert wird
	Saved    *Saving      // Ergebnis des Verkleinerns
	Frei     func() error // darf der Shaders Patch jetzt getauscht werden
}

func (o Options) wants(kind, id string) bool {
	return o.Only == nil || o.Only[key(kind, id)]
}

const work = ".linkespur" // Arbeitsordner im Spielverzeichnis, gleiches Laufwerk

func tempDir(root string) (string, error) {
	b := make([]byte, 6)
	rand.Read(b)
	d := filepath.Join(root, work, "tmp", hex.EncodeToString(b))
	return d, os.MkdirAll(d, 0o755)
}

// CleanTemp räumt Reste abgebrochener Installationen weg.
func CleanTemp(root string) { os.RemoveAll(filepath.Join(root, work, "tmp")) }

var ErrNothing = errors.New("darin steckt kein Auto, keine Map und kein Filter für Assetto Corsa")

// Install packt ein Archiv aus und legt alles an die richtige Stelle.
// Vorhandene Mods bleiben unangetastet, solange Replace nicht gesetzt ist.
func Install(ctx context.Context, archive string, o Options) ([]Done, int, error) {
	return install(ctx, archive, o, 0)
}

func install(ctx context.Context, archive string, o Options, depth int) (res []Done, skipped int, err error) {
	var items []item
	if err := walk(archive, true, func(it item, _ func() (io.ReadCloser, error)) error {
		items = append(items, it)
		return ctx.Err()
	}); err != nil {
		return nil, 0, err
	}
	if dir, ok := patchIn(items); ok {
		res, err := installPatch(ctx, archive, dir, o)
		return res, 0, err
	}
	targets := analyze(items, archive)
	if len(targets) == 0 {
		targets = loseFilter(archive, items)
	}
	if len(targets) == 0 {
		if depth == 0 {
			return nested(ctx, archive, items, o)
		}
		return nil, 0, ErrNothing
	}
	tmp, err := tempDir(o.Root)
	if err != nil {
		return nil, 0, fmt.Errorf("im Spielordner darf nicht geschrieben werden: %w", err)
	}
	defer os.RemoveAll(tmp)

	content := func(t *target) string {
		return filepath.Join(o.Root, "content", t.Kind+"s", t.ID)
	}
	active := map[*target]string{} // Ziel im Zwischenordner
	var total int64
	for i, t := range targets {
		if !o.wants(t.Kind, t.ID) {
			continue
		}
		switch t.Kind {
		case "car", "track":
			_, statErr := os.Stat(content(t))
			if statErr == nil && t.Full && !o.Replace {
				res = append(res, Done{t.Kind, t.ID, t.ID, "exists"})
				continue
			}
			if statErr != nil && !t.Full {
				// Nur Skins oder Extras, aber das Auto selbst fehlt.
				if !hasSpline(targets, t.ID) {
					res = append(res, Done{t.Kind, t.ID, t.ID, "incomplete"})
				}
				continue
			}
		case "grafik":
			if t.have(o.Root) && !o.Replace {
				res = append(res, Done{t.Kind, t.ID, t.Name, "exists"})
				continue
			}
		}
		active[t] = filepath.Join(tmp, fmt.Sprint(i))
		total += t.Size
	}
	if len(active) == 0 {
		return res, 0, nil
	}
	if free, ok := freeSpace(o.Root); ok && total > 0 && uint64(total)+500<<20 > free {
		return nil, 0, fmt.Errorf("zu wenig Platz: gebraucht werden %s, frei sind %s", human(total), human(int64(free)))
	}
	// Traffic-Linien zuerst: Eine Linie innerhalb eines Map-Ordners gehört in den
	// Launcher und nicht ins Spiel.
	var claim []*target
	for _, spline := range []bool{true, false} {
		for _, t := range targets {
			if (t.Kind == "spline") == spline {
				claim = append(claim, t)
			}
		}
	}
	var done int64
	last := time.Time{}
	err = walk(archive, false, func(it item, open func() (io.ReadCloser, error)) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if it.Dir {
			return nil
		}
		for _, t := range claim {
			dir, ok := active[t]
			if !ok {
				continue
			}
			var rel string
			if t.Kind == "spline" {
				if it.Name != t.prefix {
					continue
				}
				rel = path.Base(it.Name)
			} else {
				var ok bool
				if rel, ok = t.rel(it.Name); !ok {
					continue
				}
				if t.Kind == "config" && !strings.EqualFold(path.Ext(rel), ".ini") {
					continue
				}
			}
			if blockedFile(rel) {
				skipped++
				return nil
			}
			if rel = safeRel(rel); rel == "" {
				skipped++
				return nil
			}
			r, err := open()
			if err != nil {
				return err
			}
			err = write(filepath.Join(dir, filepath.FromSlash(rel)), &limited{r: r, left: it.Size + 1<<20, tick: func(n int) {
				done += int64(n)
				if o.Progress != nil && time.Since(last) > 200*time.Millisecond {
					last = time.Now()
					o.Progress(done, total)
				}
			}})
			r.Close()
			return err
		}
		return nil
	})
	if err != nil {
		return nil, skipped, err
	}
	if o.Level != nil {
		var cars, all []string
		for t, dir := range active {
			if t.Full && (t.Kind == "car" || t.Kind == "track") {
				all = append(all, dir)
				if t.Kind == "car" {
					cars = append(cars, dir)
				}
			}
		}
		if len(all) > 0 {
			if o.Shrink != nil {
				o.Shrink()
			}
			s, err := slim(ctx, cars, all, *o.Level, o.Progress)
			if err != nil {
				return nil, skipped, err
			}
			if o.Saved != nil {
				o.Saved.Before += s.Before
				o.Saved.After += s.After
				o.Saved.Skins += s.Skins
			}
		}
	}
	for _, t := range targets {
		dir, ok := active[t]
		if !ok {
			continue
		}
		d, err := t.place(dir, content(t), o)
		if err != nil {
			return res, skipped, err
		}
		if d != nil {
			res = append(res, *d)
		}
	}
	return res, skipped, nil
}

func hasSpline(targets []*target, id string) bool {
	for _, t := range targets {
		if t.Kind == "spline" && strings.HasPrefix(t.ID, id+"@") {
			return true
		}
	}
	return false
}

// place schiebt den ausgepackten Mod an seinen endgültigen Platz.
func (t *target) place(dir, final string, o Options) (*Done, error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, nil // nichts Brauchbares ausgepackt
	}
	switch t.Kind {
	case "spline":
		return placeSpline(t, dir, o)
	case "config":
		n, err := merge(dir, filepath.Join(o.Root, "extension", "config"))
		if err != nil || n == 0 {
			return nil, err
		}
		return &Done{"config", t.ID, t.ID, "added"}, nil
	case "grafik":
		return t.overlay(dir, o.Root)
	}
	if !t.Full {
		_, err := merge(dir, final)
		return &Done{t.Kind, t.ID, t.ID, "added"}, err
	}
	result := "new"
	if _, err := os.Stat(final); err == nil {
		// Die alte Version bleibt als Sicherung liegen.
		bak := filepath.Join(o.Root, work, "sicherung", t.Kind+"s", t.ID+"-"+time.Now().Format("20060102-150405"))
		if err := os.MkdirAll(filepath.Dir(bak), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(final, bak); err != nil {
			return nil, fmt.Errorf("„%s“ ist gerade in Benutzung, bitte Assetto Corsa und Content Manager schließen", t.ID)
		}
		if err := os.Rename(dir, final); err != nil {
			os.Rename(bak, final)
			return nil, err
		}
		return &Done{t.Kind, t.ID, t.ID, "replaced"}, nil
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o755); err != nil {
		return nil, err
	}
	if err := os.Rename(dir, final); err != nil {
		return nil, err
	}
	return &Done{t.Kind, t.ID, t.ID, result}, nil
}

var trackLine = regexp.MustCompile(`(?mi)^\s*Track:\s*['"]?([^'"\r\n#]+)`)

func placeSpline(t *target, dir string, o Options) (*Done, error) {
	ents, err := os.ReadDir(dir)
	if err != nil || len(ents) == 0 {
		return nil, err
	}
	src := filepath.Join(dir, ents[0].Name())
	id := t.ID
	if id == "" {
		if tr := AIPTrack(src); tr != "" {
			id = tr + "@"
		}
	}
	ext := strings.ToLower(filepath.Ext(src))
	name := id
	res := "new"
	if track, _, _ := strings.Cut(id, "@"); !game.ValidID(track) {
		// Der Launcher fragt nach, zu welcher Map die Linie gehört.
		name, res, id = "_offen", "unassigned", ""
	}
	if err := os.MkdirAll(o.Splines, 0o755); err != nil {
		return nil, err
	}
	game.ForgetLine(o.Splines, name)
	if err := move(src, filepath.Join(o.Splines, name+ext)); err != nil {
		return nil, err
	}
	track, _, _ := strings.Cut(id, "@")
	return &Done{"spline", id, track, res}, nil
}

// AIPTrack liest aus einer .aip-Datei, für welche Map sie gemacht ist.
func AIPTrack(file string) string {
	z, err := zip.OpenReader(file)
	if err != nil {
		return ""
	}
	defer z.Close()
	for _, f := range z.File {
		if strings.EqualFold(f.Name, "config.yml") {
			r, err := f.Open()
			if err != nil {
				return ""
			}
			defer r.Close()
			raw, _ := io.ReadAll(io.LimitReader(r, 1<<20))
			if m := trackLine.FindSubmatch(raw); m != nil {
				return strings.TrimSpace(string(m[1]))
			}
		}
	}
	return ""
}

// AssignSpline ordnet eine offene Traffic-Linie einer Map zu.
func AssignSpline(splines, track, layout string) error {
	if !game.ValidID(track) || (layout != "" && !game.ValidID(layout)) {
		return errors.New("unbekannte Map")
	}
	for _, e := range []string{".ai", ".aip"} {
		from := filepath.Join(splines, "_offen"+e)
		if _, err := os.Stat(from); err == nil {
			game.ForgetLine(splines, track+"@"+layout)
			return os.Rename(from, filepath.Join(splines, track+"@"+layout+e))
		}
	}
	return errors.New("es wartet keine Traffic-Linie")
}

// nested holt Archive aus dem Archiv. Das ist bei Mod-Paketen üblich.
func nested(ctx context.Context, archive string, items []item, o Options) ([]Done, int, error) {
	files, tmp, err := unpackInner(ctx, archive, items, o.Root)
	if err != nil {
		return nil, 0, err
	}
	defer os.RemoveAll(tmp)
	var res []Done
	skipped, hit := 0, false
	for _, f := range files {
		d, s, err := install(ctx, f, o, 1)
		skipped += s
		if errors.Is(err, ErrNothing) {
			continue
		}
		if err != nil {
			return res, skipped, err
		}
		hit = true
		res = append(res, d...)
	}
	if !hit {
		return nil, skipped, ErrNothing
	}
	return res, skipped, nil
}

// limited bricht ab, wenn eine Datei größer ist, als das Archiv behauptet.
type limited struct {
	r    io.Reader
	left int64
	tick func(int)
}

func (l *limited) Read(b []byte) (int, error) {
	n, err := l.r.Read(b)
	l.left -= int64(n)
	if l.left < 0 {
		return n, errors.New("das Archiv ist manipuliert (Dateigröße stimmt nicht)")
	}
	if l.tick != nil && n > 0 {
		l.tick(n)
	}
	return n, err
}

func write(to string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	buf := make([]byte, 1<<20)
	if _, err := io.CopyBuffer(struct{ io.Writer }{f}, r, buf); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// merge ergänzt fehlende Dateien und überschreibt nichts.
func merge(from, to string) (int, error) {
	n := 0
	err := filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if _, err := os.Stat(dst); err == nil {
			return nil
		}
		n++
		return move(p, dst)
	})
	return n, err
}

func move(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if os.Rename(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	err = write(to, in)
	in.Close()
	if err == nil {
		os.Remove(from)
	}
	return err
}

func human(n int64) string {
	if n >= 1<<30 {
		return strings.Replace(fmt.Sprintf("%.1f GB", float64(n)/(1<<30)), ".", ",", 1)
	}
	return fmt.Sprintf("%d MB", n>>20)
}
