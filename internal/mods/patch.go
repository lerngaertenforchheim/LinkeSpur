package mods

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Fassung ist eine offizielle, kostenlose Ausgabe des Custom Shaders Patch.
// Geladen wird nur beim Ersteller, und nur genau diese Datei wird angenommen.
type Fassung struct {
	Version string `json:"version"`
	Build   int    `json:"build"`
	Size    int64  `json:"size"`
	Text    string `json:"text"`
	summe   string
}

var Fassungen = []Fassung{
	{"0.3.1", 4302, 147534836, "Die neueste. Der Ersteller nennt sie noch ungetestet.", "f7b157edeacaaa4ff89af3b416af0acf5216fcee40631425ce5c7cf263e3f5a1"},
	{"0.2.11", 3465, 124854406, "Empfiehlt der Ersteller. Für alle, die Ruhe wollen.", "0729ccaebb403a7a6d1c40516990da8116cb5f56eea4c1fe0bdd29863a5a6ffb"},
}

const patchSeite = "https://acstuff.club/patch/?get="

const errHalb = nichts("das ist kein vollständiger Custom Shaders Patch")

// patchIn erkennt den Custom Shaders Patch und sagt, in welchem Ordner er steckt.
func patchIn(items []item) (dir string, ok bool) {
	for _, it := range items {
		if it.Dir || !strings.EqualFold(path.Base(it.Name), "dwrite.dll") {
			continue
		}
		if dir = path.Dir(it.Name); dir == "." {
			dir = ""
		}
		if slices.ContainsFunc(items, func(x item) bool { return len(zumPatch(x.Name, dir)) > len("dwrite.dll") }) {
			return dir, true
		}
	}
	return "", false
}

const manifest = "extension/config/data_manifest.ini"

// zumPatch nennt den Platz einer Datei im Spielordner. Alles andere aus dem
// Archiv bleibt draußen.
func zumPatch(name, dir string) string {
	rel, ok := under(name, dir)
	if low := strings.ToLower(rel); !ok || low != "dwrite.dll" && !strings.HasPrefix(low, "extension/") {
		return ""
	}
	if strings.EqualFold(rel, manifest) {
		return manifest
	}
	return rel
}

var patchZeile = regexp.MustCompile(`(?m)^\s*SHADERS_PATCH\s*=\s*([^\s;]+)`)

func patchName(raw []byte) string {
	if m := patchZeile.FindSubmatch(raw); m != nil && len(m[1]) <= 40 {
		return string(m[1])
	}
	return "unbekannt"
}

func patchDa(root string) string {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(manifest)))
	if err != nil || !isFile(filepath.Join(root, "dwrite.dll")) {
		return ""
	}
	return patchName(raw)
}

func isFile(p string) bool { i, err := os.Stat(p); return err == nil && i.Mode().IsRegular() }

// siehPatch liest aus dem Archiv, welche Fassung es ist und wie groß. Ohne
// Fassung fehlt etwas.
func siehPatch(archive, dir string) (version string, size int64) {
	walk(archive, false, func(it item, open func() (io.ReadCloser, error)) error {
		rel := zumPatch(it.Name, dir)
		if it.Dir || rel == "" {
			return nil
		}
		if size += it.Size; rel == manifest {
			if r, err := open(); err == nil {
				raw, _ := io.ReadAll(io.LimitReader(r, 1<<20))
				r.Close()
				version = patchName(raw)
			}
		}
		return nil
	})
	return version, size
}

const patchTitel = "Custom Shaders Patch "

// Eine Sicherung ist ein Ordner mit den verdrängten Dateien und einem Zettel,
// auf dem steht, wie es zurückgeht. Der Zettel liegt vor dem ersten Handgriff
// da, damit der Weg zurück auch nach einem Absturz offen ist.
type zettel struct {
	Von string   `json:"von"` // diese Fassung liegt in der Sicherung, leer: vorher gab es keine
	Neu []string `json:"neu"` // das kam erst mit der anderen dazu
}

const (
	zettelName = "zettel.json"
	zettelDing = "spiel" // darin liegen die Dateien
)

func patchLager(root string) string { return filepath.Join(root, work, "sicherung", "patch") }

// installPatch legt den Patch in den Spielordner. Die alte Fassung kommt in die
// Sicherung, davon gibt es immer nur eine.
func installPatch(ctx context.Context, archive, dir string, o Options) ([]Done, error) {
	version, total := siehPatch(archive, dir)
	if version == "" {
		return nil, errHalb
	}
	d := Done{"patch", version, patchTitel + version, "exists"}
	if !o.Replace || !o.wants(d.Kind, d.ID) {
		return []Done{d}, nil
	}
	frei := func() error {
		if o.Frei == nil {
			return nil
		}
		return o.Frei()
	}
	if err := frei(); err != nil {
		return nil, err
	}
	if free, ok := freeSpace(o.Root); ok && uint64(total)+500<<20 > free {
		return nil, fmt.Errorf("zu wenig Platz: gebraucht werden %s, frei sind %s", human(total), human(int64(free)))
	}
	tmp, err := tempDir(o.Root)
	if err != nil {
		return nil, fmt.Errorf("im Spielordner darf nicht geschrieben werden: %w", err)
	}
	defer os.RemoveAll(tmp)
	var done int64
	last := time.Time{}
	err = walk(archive, false, func(it item, open func() (io.ReadCloser, error)) error {
		rel := zumPatch(it.Name, dir)
		if it.Dir || rel == "" {
			return ctx.Err()
		}
		if rel = safeRel(rel); rel == "" {
			return errors.New("das Archiv ist beschädigt")
		}
		r, err := open()
		if err != nil {
			return err
		}
		defer r.Close()
		return write(filepath.Join(tmp, filepath.FromSlash(rel)), &limited{r: r, left: it.Size + 1<<20, tick: func(n int) {
			if done += int64(n); o.Progress != nil && time.Since(last) > 200*time.Millisecond {
				last = time.Now()
				o.Progress(done, total)
			}
		}})
	})
	if err == nil {
		err = cmp.Or(ctx.Err(), frei())
	}
	if err != nil {
		return nil, err
	}
	von := patchDa(o.Root)
	if d.Result = "replaced"; von == "" {
		d.Result = "new"
	}
	if err := tauschPatch(o.Root, tmp, von, vomManager(o.Root)); err != nil {
		return nil, err
	}
	if !isFile(filepath.Join(o.Root, "dwrite.dll")) {
		return nil, errors.New("der Virenschutz hat die Datei dwrite.dll wieder entfernt. Erlaube sie dort, dann noch einmal")
	}
	return []Done{d}, nil
}

// vomManager nennt, was der Content Manager mit der bisherigen Fassung
// installiert hat. Er führt darüber Buch und räumt beim Wechsel genauso auf.
func vomManager(root string) (list []string) {
	const buch = "extension/installed.log"
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(buch)))
	if err != nil {
		return nil
	}
	for line := range strings.Lines(string(raw)) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), ":")
		if k == "chunk" {
			break // danach kommen Daten, die nicht zur Fassung gehören
		}
		f := strings.Split(v, ":") // Name, Prüfsumme, Größe, Zeit
		if k != "file" || len(f) != 4 {
			continue
		}
		rel := "extension/" + strings.TrimSpace(slash(f[0]))
		if i, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil && fmt.Sprint(i.Size()) == strings.TrimSpace(f[2]) {
			list = append(list, rel)
		}
	}
	return append(list, buch)
}

// tauschPatch legt from über das Spiel und nimmt weg, was nur zur bisherigen
// Fassung gehört. Alles Verdrängte wird die neue Sicherung, die alte fällt weg.
func tauschPatch(root, from, von string, weg []string) (err error) {
	vorher, _ := os.ReadDir(patchLager(root))
	bak := filepath.Join(patchLager(root), time.Now().Format("20060102-150405.000"))
	for _, err := os.Stat(bak); err == nil; _, err = os.Stat(bak) { // zweimal in derselben Millisekunde
		bak += "+" // sortiert hinter den Vorgänger
	}
	ding := filepath.Join(bak, zettelDing)
	kommt, neu := map[string]bool{}, []string{}
	err = filepath.WalkDir(from, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if kommt[strings.ToLower(rel)] = true; !isFile(filepath.Join(root, filepath.FromSlash(rel))) {
			neu = append(neu, rel)
		}
		return nil
	})
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(zettel{von, neu})
	if err := write(filepath.Join(bak, zettelName), bytes.NewReader(raw)); err != nil {
		return fmt.Errorf("im Spielordner darf nicht geschrieben werden: %w", err)
	}
	var raus []string
	defer func() {
		if err == nil {
			return
		}
		for _, rel := range raus {
			move(filepath.Join(ding, rel), filepath.Join(root, rel))
		}
		if !voll(ding) { // sonst liegt hier noch etwas, das nicht zurück wollte
			os.RemoveAll(bak)
		}
	}()
	for _, rel := range weg {
		if safeRel(rel) != rel || zumPatch(rel, "") == "" || kommt[strings.ToLower(rel)] {
			continue
		}
		rel = filepath.FromSlash(rel)
		if p := filepath.Join(root, rel); isFile(p) {
			if move(p, filepath.Join(ding, rel)) != nil {
				return belegt(p)
			}
			raus = append(raus, rel)
		}
	}
	if err := drauf(from, root, ding); err != nil {
		return err
	}
	for _, d := range vorher {
		if p := filepath.Join(patchLager(root), d.Name()); !strings.HasPrefix(from, p) {
			os.RemoveAll(p)
		}
	}
	return nil
}

// voll sagt, ob in einem Ordner noch eine Datei liegt.
func voll(dir string) (ja bool) {
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			ja = true
			return filepath.SkipAll
		}
		return nil
	})
	return ja
}

func sicherung(root string) (dir string, z zettel, ok bool) {
	dirs, _ := os.ReadDir(patchLager(root))
	for _, d := range slices.Backward(dirs) {
		dir = filepath.Join(patchLager(root), d.Name())
		if raw, err := os.ReadFile(filepath.Join(dir, zettelName)); err == nil && json.Unmarshal(raw, &z) == nil {
			return dir, z, true
		}
	}
	return "", zettel{}, false
}

// PatchVorher nennt die Fassung in der Sicherung. Leer heißt: Vorher war keine da.
func PatchVorher(root string) (version string, ok bool) {
	_, z, ok := sicherung(root)
	return z.Von, ok
}

// PatchZurueck holt sie wieder. Die jetzige wird dabei zur Sicherung.
func PatchZurueck(root string) error {
	dir, z, ok := sicherung(root)
	if !ok {
		return errors.New("Es gibt keine ältere Fassung zum Zurückholen.")
	}
	from := filepath.Join(dir, zettelDing)
	if err := os.MkdirAll(from, 0o755); err != nil {
		return errors.New(sentence(err))
	}
	if err := tauschPatch(root, from, patchDa(root), z.Neu); err != nil {
		return errors.New(sentence(err))
	}
	os.RemoveAll(dir)
	return nil
}

// AddPatch lädt eine offizielle Fassung und baut sie ein.
func (m *Manager) AddPatch(version string, get func(ctx context.Context, url, to string, progress func(done, total int64)) error) error {
	i := slices.IndexFunc(Fassungen, func(f Fassung) bool { return f.Version == version })
	if i < 0 {
		return errors.New("Diese Fassung gibt es nicht.")
	}
	f := Fassungen[i]
	m.mu.Lock()
	busy := slices.ContainsFunc(m.jobs, func(j *Job) bool {
		return strings.HasPrefix(j.Title, patchTitel) && (j.State == "loading" || j.State == "queued" || j.State == "working")
	})
	m.mu.Unlock()
	if busy {
		return errors.New("Der Patch wird schon geladen.")
	}
	m.add(&Job{Title: patchTitel + f.Version, ext: ".zip", delete: true, fromUser: true, direct: true, replace: true, fetch: func(ctx context.Context, to string, p func(done, total int64)) error {
		// die Seite sagt nicht, wie groß die Datei ist
		if err := get(ctx, patchSeite+f.Version, to, func(done, _ int64) { p(done, f.Size) }); err != nil {
			return err
		}
		r, err := os.Open(to)
		if err != nil {
			return err
		}
		defer r.Close()
		h := sha256.New()
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != f.summe {
			return errors.New("beim Ersteller liegt inzwischen eine andere Datei. Hol den Patch im Content Manager unter Einstellungen, Custom Shaders Patch")
		}
		return nil
	}})
	return nil
}
