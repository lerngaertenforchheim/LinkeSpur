// Package grafik stellt die Grafik des Spiels ein: fertige Stufen für jeden PC,
// dazu ein eigener Bildlook. Alles lässt sich mit einem Klick zurücknehmen.
package grafik

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Wahl ist das, was der Spieler im Launcher ausgesucht hat.
type Wahl struct {
	Stufe   string `json:"stufe"`   // leer: die eigenen Einstellungen bleiben
	Look    string `json:"look"`    // leer: kein Look
	Staerke int    `json:"staerke"` // 0 bis 100
	FSR     int    `json:"fsr"`     // Prozent der Auflösung, 0 aus, -1 bleibt wie es ist
	FPS     int    `json:"fps"`     // Grenze, 0 ohne, -1 bleibt wie es ist
	Filter  string `json:"filter"`  // Filter aus der Community, leer: bleibt wie es ist
	Himmel  string `json:"himmel"`  // Wetter-Mod oder HimmelID, leer: bleibt wie es ist
	Kamera  Kamera `json:"kamera"`
	DLSS    bool   `json:"dlss"` // DLSS 5, nur mit RTX 50 und NVIDIAs Datei
	// Große Maps werden von selbst etwas gespart, außer der Spieler will das nicht.
	OhneSchoner bool `json:"ohneSchoner"`
}

// Nichts lässt alles, wie es ist.
func Nichts() Wahl {
	return Wahl{Staerke: 80, FSR: -1, FPS: -1, Kamera: Kamera{Wisch: 100, Nass: "regen"}}
}

func (c *Wahl) Normalize() {
	if !slices.ContainsFunc(Stufen, func(s Stufe) bool { return s.ID == c.Stufe }) {
		c.Stufe = ""
	}
	if findLook(c.Look) == nil {
		c.Look = ""
	}
	c.Staerke = max(10, min(100, c.Staerke))
	if c.FSR != -1 && c.FSR != 0 {
		c.FSR = max(50, min(87, c.FSR))
	}
	if c.FPS != -1 && c.FPS != 0 {
		c.FPS = max(20, min(360, c.FPS))
	}
	if !brauchbar(c.Filter) {
		c.Filter = ""
	}
	if !brauchbar(c.Himmel) {
		c.Himmel = ""
	}
	c.Kamera.normalize()
}

// Anzeige ist das, was der Launcher nie ändert.
type Anzeige struct {
	Mode   string `json:"mode"` // DEFAULT, TRIPLE, OCULUS oder OPENVR
	Width  int    `json:"width"`
	Height int    `json:"height"`
	VSync  bool   `json:"vsync"`
	FPS    int    `json:"fps"` // eingestellte Grenze, 0 ohne
	FSR    int    `json:"fsr"` // Prozent der Auflösung, 0 aus
}

// Stand beschreibt die Lage für die Oberfläche.
type Stand struct {
	Ready   bool    `json:"ready"`
	Why     string  `json:"why"` // warum es hier nicht geht
	Anzeige Anzeige `json:"anzeige"`
	Undo    bool    `json:"undo"`    // es gibt etwas zurückzunehmen
	Changed int     `json:"changed"` // so viele Werte stehen anders als vorher
	Wolken  string  `json:"wolken"`  // warum der eigene Himmel im Spiel ausgefallen ist
	Linse   string  `json:"linse"`   // und warum die eigene Kamera
}

// eintrag merkt sich einen geänderten Wert. nil heißt: gab es nicht.
type eintrag struct {
	File string  `json:"file"`
	Sec  string  `json:"sec"`
	Key  string  `json:"key"`
	Old  *string `json:"old"`
	New  *string `json:"new"`
}

type merkzettel struct {
	Keys []eintrag `json:"keys"`
	Made []string  `json:"made"` // Dateien, die es vorher nicht gab
	// Was für die Map der laufenden Fahrt gesenkt ist, siehe Schone.
	Karte []eintrag `json:"karte,omitempty"`
}

// Grafik arbeitet am Ordner cfg des Spiels und merkt sich in note, was vorher
// dort stand.
type Grafik struct {
	mu   sync.Mutex
	docs func() string // Ordner „Assetto Corsa“ in den Dokumenten
	note string

	Datei func() string // NVIDIAs Datei für DLSS 5, leer: keine
	PC    func() PC
}

func New(docs func() string, note string) *Grafik {
	return &Grafik{docs: docs, note: note, PC: Rechner}
}

var (
	errNie   = errors.New("Starte Assetto Corsa einmal von Hand. Danach gibt es seine Grafikdatei, und der Launcher kann sie einstellen.")
	errPatch = errors.New("Für Looks fehlt der Custom Shaders Patch.")
)

func gesperrt(file string) error {
	return fmt.Errorf("„%s“ lässt sich nicht ändern. Ist die Datei schreibgeschützt oder gerade geöffnet?", filepath.Base(file))
}

func (g *Grafik) cfg() (string, error) {
	d := g.docs()
	if d == "" {
		return "", errNie
	}
	d = filepath.Join(d, "cfg")
	if _, err := os.Stat(filepath.Join(d, video)); err != nil {
		return "", errNie
	}
	return d, nil
}

func (g *Grafik) notes() (m merkzettel) {
	if raw, err := os.ReadFile(g.note); err == nil {
		json.Unmarshal(raw, &m)
	}
	return m
}

func display(v, a *blatt) Anzeige {
	n := func(b *blatt, sec, key string) float64 {
		s, _ := b.get(sec, key)
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	out := Anzeige{Width: int(n(v, "VIDEO", "WIDTH")), Height: int(n(v, "VIDEO", "HEIGHT")), VSync: n(v, "VIDEO", "VSYNC") != 0}
	if out.Mode, _ = v.get("CAMERA", "MODE"); out.Mode == "" {
		out.Mode = "DEFAULT"
	}
	if ms := n(v, "VIDEO", "FPS_CAP_MS"); ms > 0.1 {
		out.FPS = int(math.Round(1000 / ms))
	}
	if n(a, "FSR", "ACTIVE") != 0 {
		out.FSR = 77
		if art := int(n(a, "FSR", "OLD_IMPLEMENTATION")); art >= 0 && art < len(guete) {
			if q := n(a, "FSR", guete[art]); q > 0 {
				out.FSR = int(math.Round(q * 100))
			}
		}
	}
	return out
}

// Look sagt der Oberfläche, wie es gerade eingestellt ist.
func (g *Grafik) Look() Stand {
	g.mu.Lock()
	defer g.mu.Unlock()
	dir, err := g.cfg()
	if err != nil {
		return Stand{Why: err.Error()}
	}
	v, _ := os.ReadFile(filepath.Join(dir, video))
	a, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(adjust)))
	n := g.notes()
	return Stand{Ready: true, Anzeige: display(lies(v), lies(a)), Undo: len(n.Keys)+len(n.Karte) > 0, Changed: len(n.Keys) + len(n.Karte),
		Wolken: ausfall(dir, "himmel", "Der Himmel", "zeigt das Spiel die normalen Wolken"), Linse: ausfall(dir, "kamera", "Die Kamera", "färbt nur der einfache Filter")}
}

type satz struct {
	dir  string
	open map[string]*blatt
	was  map[string]string
	miss map[string]bool
}

func (s *satz) sheet(file string) (*blatt, error) {
	if b := s.open[file]; b != nil {
		return b, nil
	}
	raw, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(file)))
	if errors.Is(err, fs.ErrNotExist) {
		s.miss[file] = true
	} else if err != nil {
		return nil, gesperrt(file)
	}
	b := lies(raw)
	s.open[file], s.was[file] = b, string(raw)
	return b, nil
}

func neuerSatz(dir string) *satz {
	return &satz{dir, map[string]*blatt{}, map[string]string{}, map[string]bool{}}
}

// zurueck nimmt zurück, was in keys steht, das Neueste zuerst. Werte, die der
// Spieler seitdem selbst geändert hat, bleiben.
func (s *satz) zurueck(keys []eintrag) error {
	for i := len(keys) - 1; i >= 0; i-- {
		e := keys[i]
		b, err := s.sheet(e.File)
		if err != nil {
			return err
		}
		now, ok := b.get(e.Sec, e.Key)
		if e.New == nil && ok || e.New != nil && (!ok || now != *e.New) {
			continue
		}
		if e.Old == nil {
			b.drop(e.Sec, e.Key)
		} else {
			b.set(e.Sec, e.Key, *e.Old)
		}
	}
	return nil
}

// Apply stellt die Grafik auf c. Erst kommt zurück, was die letzte Wahl
// geändert hat, dann das Neue. Werte, die der Spieler seitdem selbst geändert
// hat, gelten als seine eigenen und bleiben.
func (g *Grafik) Apply(c Wahl, root string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.apply(c, root)
}

func (g *Grafik) apply(c Wahl, root string) error {
	c.Normalize()
	dir, err := g.cfg()
	if err != nil {
		return err
	}
	patch := filepath.Join(root, "extension", "config") // Vorgaben des Custom Shaders Patch
	_, err = os.Stat(patch)
	hasPatch := root != "" && err == nil
	c.Prune(root)
	look := findLook(c.Look)
	if look != nil && !hasPatch {
		return errPatch
	}
	if c.Himmel == HimmelID {
		if err := g.lege(c, root, dir); err != nil {
			return err
		}
	}
	old := g.notes()
	s := neuerSatz(dir)
	if err := s.zurueck(old.Karte); err != nil {
		return err
	}
	if err := s.zurueck(old.Keys); err != nil {
		return err
	}
	v, err := s.sheet(video)
	if err != nil {
		return err
	}
	a, err := s.sheet(adjust)
	if err != nil {
		return err
	}
	next := merkzettel{Keys: []eintrag{}, Made: old.Made}
	defaults := map[string]*blatt{}
	werk := func(file, sec, key string) (string, bool) { // so steht es ab Werk
		d := defaults[file]
		if d == nil {
			from := filepath.Join(patch, filepath.Base(file))
			if at := strings.TrimSuffix(strings.TrimPrefix(file, stilOrdner), stilEnde); at != file {
				from = filepath.Join(styles(root), at, "settings.ini")
			}
			raw, _ := os.ReadFile(from)
			d = lies(raw)
			defaults[file] = d
		}
		return d.get(sec, key)
	}
	kann := func(file, sec, key string) bool { _, ok := werk(file, sec, key); return ok }
	wb := s.open[weather]
	if wb == nil { // nur ansehen, nicht vormerken
		raw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(weather)))
		wb = lies(raw)
	}
	impl, ok := wb.get("BASIC", "IMPLEMENTATION")
	if !ok {
		impl, _ = werk(weather, "BASIC", "IMPLEMENTATION")
	}
	k := karte{rtx: g.PC().RTX()}
	if g.Datei != nil {
		k.neural = g.Datei()
	}
	for _, w := range wants(c, display(v, a), impl, kann, k) {
		if w.file != video && !hasPatch {
			continue
		}
		b, err := s.sheet(w.file)
		if err != nil {
			return err
		}
		now, ok := b.get(w.sec, w.key)
		if ok && same(now, w.val) {
			continue
		}
		if !ok && w.file != video { // steht schon ab Werk so
			if own, ok := werk(w.file, w.sec, w.key); ok && same(own, w.val) {
				continue
			}
		}
		e := eintrag{File: w.file, Sec: w.sec, Key: w.key, New: &w.val}
		if ok {
			e.Old = &now
		}
		b.set(w.sec, w.key, w.val)
		next.Keys = append(next.Keys, e)
	}
	// Der Content Manager merkt sich hier eine zweite Schattengröße und würde sie wieder eintragen.
	const twin = "__CM_ORIGINAL_SHADOW_MAP_SIZE"
	if now, ok := v.get("VIDEO", twin); ok && c.Stufe != "" {
		v.drop("VIDEO", twin)
		next.Keys = append(next.Keys, eintrag{File: video, Sec: "VIDEO", Key: twin, Old: &now})
	}
	for name, an := range map[string]bool{"hinten": c.Kamera.Hinten, "kopf": c.Kamera.Kopf} {
		if an && hasPatch && installAnsicht(root, name) != nil {
			return errors.New("Die Ansicht lässt sich nicht in den Spielordner legen.")
		}
	}
	if look == nil { // ein Rest von uns ohne Merkzettel: abschalten
		os.Remove(lookPath(dir)) // sonst macht die Kamera weiter
		if on, _ := a.get("SCRIPTABLE_FILTER", "IMPLEMENTATION"); on == FilterID {
			a.set("SCRIPTABLE_FILTER", "ENABLED", "0")
		}
	} else {
		if err := install(root); err != nil {
			return errors.New("Der Bildfilter lässt sich nicht in den Spielordner legen.")
		}
		if err := SetLook(dir, look, c); err != nil {
			return err
		}
	}
	return g.save(s, old, next)
}

func same(a, b string) bool {
	x, e1 := strconv.ParseFloat(a, 64)
	y, e2 := strconv.ParseFloat(b, 64)
	return a == b || e1 == nil && e2 == nil && math.Abs(x-y) < 1e-6
}

// SetLook schreibt die Werte, die der Filter auch mitten in der Fahrt liest.
func SetLook(cfg string, l *Look, c Wahl) error {
	to, text := lookPath(cfg), lookSheet(l, c)
	if old, err := os.ReadFile(to); err == nil && string(old) == text {
		return nil
	}
	os.MkdirAll(filepath.Dir(to), 0o755)
	if err := write(to, []byte(text)); err != nil {
		return gesperrt(to)
	}
	return nil
}

// Refresh läuft vor jedem Start: Es legt Filter und Himmel nach, falls ein
// Update des Patches sie entfernt oder das Standardwetter geändert hat.
func (g *Grafik) Refresh(c Wahl, root string) {
	if root == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if findLook(c.Look) != nil {
		install(root)
	}
	if c.Kamera.Hinten {
		installAnsicht(root, "hinten")
	}
	if c.Kamera.Kopf {
		installAnsicht(root, "kopf")
	}
	dir, err := g.cfg()
	if err != nil {
		return
	}
	if c.Himmel == HimmelID {
		if g.lege(c, root, dir) != nil && !isFile(filepath.Join(styles(root), HimmelID, "weather.lua")) {
			c.Himmel = "" // sonst suchte das Spiel einen Himmel, den es nicht gibt
			g.apply(c, root)
		}
	} else if isFile(filepath.Join(styles(root), HimmelID, "linkespur", "stand.txt")) {
		raw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(weather)))
		if now, _ := lies(raw).get("BASIC", "IMPLEMENTATION"); now != HimmelID {
			os.RemoveAll(filepath.Join(styles(root), HimmelID))
		}
	}
}

// lege bringt den eigenen Himmel auf den neuesten Stand. Ein neuer bekommt eine
// neue Chance, auch wenn der alte im Spiel ausgefallen ist.
func (g *Grafik) lege(c Wahl, root, dir string) error {
	neu, err := legeHimmel(root, c.kuppel())
	if neu {
		vergiss(dir)
	}
	return err
}

func isFile(p string) bool { i, err := os.Stat(p); return err == nil && i.Mode().IsRegular() }

// Undo stellt alles wieder so, wie es vor dem ersten Klick war.
func (g *Grafik) Undo(root string) error {
	return g.Apply(Nichts(), root)
}

func (g *Grafik) save(s *satz, old, next merkzettel) error {
	files := make([]string, 0, len(s.open))
	for f := range s.open {
		files = append(files, f)
	}
	slices.Sort(files)
	used := func(f string) bool {
		is := func(e eintrag) bool { return e.File == f }
		return slices.ContainsFunc(next.Keys, is) || slices.ContainsFunc(next.Karte, is)
	}
	for _, f := range files {
		if s.miss[f] && used(f) && !slices.Contains(next.Made, f) {
			next.Made = append(next.Made, f)
		}
	}
	// Erst der Merkzettel, dann die Dateien: Bricht es dazwischen ab, ist nichts
	// verloren, denn zurückgenommen wird nur, was wirklich so in der Datei steht.
	remember := func(m merkzettel) error {
		raw, _ := json.MarshalIndent(m, "", " ")
		os.MkdirAll(filepath.Dir(g.note), 0o755)
		return write(g.note, raw)
	}
	if len(next.Keys)+len(next.Karte) > 0 && remember(next) != nil {
		return errors.New("Der Launcher kann sich die alten Werte nicht merken, deshalb bleibt alles, wie es ist.")
	}
	for n, f := range files {
		to, text := filepath.Join(s.dir, filepath.FromSlash(f)), string(s.open[f].bytes())
		if text == s.was[f] {
			continue
		}
		var err error
		if strings.TrimSpace(text) == "" && slices.Contains(next.Made, f) {
			err = os.Remove(to)
		} else {
			os.MkdirAll(filepath.Dir(to), 0o755)
			err = write(to, []byte(text))
		}
		if err != nil {
			for _, back := range files[:n] { // halb umgestellt hilft niemandem
				if to := filepath.Join(s.dir, filepath.FromSlash(back)); s.miss[back] {
					os.Remove(to)
				} else {
					write(to, []byte(s.was[back]))
				}
			}
			remember(old)
			return gesperrt(f)
		}
	}
	if len(next.Keys)+len(next.Karte) == 0 {
		os.Remove(g.note)
	}
	return nil
}

func write(to string, raw []byte) error {
	tmp := to + ".neu"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, to); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
