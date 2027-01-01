package app

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/grafik"
	"linkespur/internal/spiel"
)

//go:embed beispiel.jpg
var beispiel []byte // selbst gerechnete Autobahn, falls es noch keinen Screenshot gibt

// Messung ist die letzte Fahrt mit einer Grafikstufe.
type Messung struct {
	spiel.Fahrt
	Track string `json:"track"`
	FSR   int    `json:"fsr"`
	When  int64  `json:"when"`
}

// Rat ist, was nach der letzten Fahrt am meisten bringt.
type Rat struct {
	Text  string `json:"text"`
	Good  bool   `json:"good"`
	Stufe string `json:"stufe"` // Vorschlag zum Anklicken
	FSR   int    `json:"fsr"`   // dazu passende Hochrechnung, -1 lässt sie stehen
}

// Bild ist alles, was der Bereich „Grafik“ zeigt.
type Bild struct {
	grafik.Stand
	Patch   bool               `json:"patch"`
	Wahl    grafik.Wahl        `json:"wahl"`
	Stufen  []grafik.Stufe     `json:"stufen"`
	Looks   []grafik.Look      `json:"looks"`
	PC      grafik.PC          `json:"pc"`
	Passt   string             `json:"passt"`
	Drives  map[string]Messung `json:"drives"`
	Rat     Rat                `json:"rat"`
	Shots   []string           `json:"shots"`
	Shader  string             `json:"shader"`
	Running bool               `json:"running"`
	Regal   grafik.Regal       `json:"regal"` // Filter und Himmel im Spielordner
	Tipps   []Tipp             `json:"tipps"`
	Saetze  []Satz             `json:"saetze"`
	CSP     CSP                `json:"csp"`
	DLSS    DLSS               `json:"dlss"`
}

// DLSS sagt, was für DLSS 5 noch fehlt.
type DLSS struct {
	Karte bool `json:"karte"` // eine RTX 50
	Patch bool `json:"patch"` // der eingebaute Patch kann es
	Datei bool `json:"datei"` // NVIDIAs Datei ist da
	Sucht bool `json:"sucht"`
}

func eigen(stufe string) string {
	if stufe == "" {
		return "eigen"
	}
	return stufe
}

func (a *App) Bild() Bild {
	c := a.store.get()
	a.mu.Lock()
	setup, running, root := a.setup, a.game.Running, a.root
	a.mu.Unlock()
	c.Grafik.Prune(root)
	pc := grafik.Rechner()
	b := Bild{
		Stand: a.look.Look(), Patch: setup.CSP != "", Wahl: c.Grafik, Stufen: grafik.Stufen, Looks: grafik.Looks, PC: pc, Passt: pc.Passt(),
		Drives: c.Drives, Shots: []string{}, Shader: grafik.Shader(), Running: running, Regal: a.look.Regal(root),
	}
	b.Tipps, b.Saetze, b.CSP = Tipps(b.Regal), saetze(b.Regal, setup.CSP), csp(setup, root)
	b.DLSS = a.dlssStand(pc, root)
	if b.Drives == nil {
		b.Drives = map[string]Messung{}
	}
	for _, s := range shots(8) {
		b.Shots = append(b.Shots, filepath.Base(s))
	}
	if m, ok := b.Drives[eigen(c.Grafik.Stufe)]; ok {
		b.Rat = rate(m, c.Grafik, b.Anzeige, b.Passt, c.Settings.Light)
	}
	return b
}

// rate schaut auf die letzte Fahrt mit dieser Stufe und sagt, was als Nächstes
// lohnt. Zählen tun die vollen Stellen, nicht der Schnitt.
func rate(m Messung, c grafik.Wahl, show grafik.Anzeige, fits string, light bool) Rat {
	r := Rat{FSR: -1}
	at := slices.IndexFunc(grafik.Stufen, func(s grafik.Stufe) bool { return s.ID == c.Stufe })
	name := func(id string) string {
		return grafik.Stufen[slices.IndexFunc(grafik.Stufen, func(s grafik.Stufe) bool { return s.ID == id })].Name
	}
	limit := show.FPS
	if limit == 0 && show.VSync {
		limit = m.Avg // mit VSync gibt der Bildschirm den Takt vor
	}
	switch {
	case m.FSR != show.FSR:
		r.Good, r.Text = true, "Seitdem hast du umgestellt. Nach der nächsten Fahrt steht hier, was es gebracht hat."
	case limit > 0 && m.Low*100 >= limit*92 && m.Low >= 45:
		r.Good, r.Text = true, "Läuft gleichmäßig an deiner Grenze. So lassen."
	case m.Low < 50 && at < 0:
		if r.Stufe = fits; r.Stufe == "schoen" {
			r.Stufe = "schnell"
		}
		r.Text = fmt.Sprintf("Das ruckelt an vollen Stellen. Nimm „%s“.", name(r.Stufe))
	case m.Low < 50 && at > 0:
		r.Stufe = grafik.Stufen[at-1].ID
		r.Text = fmt.Sprintf("Das ruckelt an vollen Stellen. Mit „%s“ läuft es ruhiger.", name(r.Stufe))
	case m.Low < 50 && m.FSR != 50 && show.Mode == "DEFAULT":
		r.Stufe, r.FSR = c.Stufe, 50
		r.Text = "Das ruckelt noch. Rechne das Bild kleiner und lass es hochrechnen."
	case m.Low < 50 && !light:
		r.Text = "Hier bremst der Prozessor, nicht die Grafik. Der Sparmodus unter „Einstellungen“, „Allgemein“ nimmt Bots und schwere Autos raus."
	case m.Low < 50:
		r.Text = "Weniger Grafik hilft hier nicht mehr. Fahrt mit weniger Bots, das entlastet den Prozessor."
	case m.Low >= 100 && limit == 0 && at >= 0 && at < 2:
		r.Good, r.Stufe = true, grafik.Stufen[at+1].ID
		r.Text = fmt.Sprintf("Da ist Luft nach oben. „%s“ sollte drin sein.", name(r.Stufe))
	default:
		r.Good, r.Text = true, "Läuft rund."
	}
	return r
}

// Paint stellt Grafik und Look um. Der Look wirkt auch mitten in der Fahrt.
func (a *App) Paint(w grafik.Wahl) (Bild, error) {
	w.Normalize()
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	w.Prune(root)
	if w.Himmel == grafik.HimmelID && a.store.get().Grafik.Himmel != w.Himmel {
		a.look.Nochmal()
	}
	if err := a.look.Apply(w, root); err != nil {
		return Bild{}, err
	}
	a.store.edit(func(c *Config) { c.Grafik = w })
	a.zeigeOptik() // Mitfahrer sehen, was sich geändert hat
	return a.Bild(), nil
}

// dlssStand schaut, was da ist, und sucht NVIDIAs Datei einmal von selbst.
func (a *App) dlssStand(pc grafik.PC, root string) DLSS {
	d := DLSS{Karte: pc.RTX() == 50, Patch: grafik.KannDLSS(root), Datei: a.neuralDatei() != ""}
	a.mu.Lock()
	defer a.mu.Unlock()
	if d.Karte && d.Patch && !d.Datei && a.suche == 0 {
		a.suche = 1
		go func() {
			found := grafik.FindNeural(neuralOrte(root), time.Now().Add(20*time.Second))
			switch rel, err := filepath.Rel(filepath.Join(root, "extension"), found); {
			case found == "":
			case err == nil && filepath.IsLocal(rel): // dorthin kopiert der Patch selbst, er braucht eine andere Quelle
				if f, err := os.Open(found); err == nil {
					a.nimmDLSS(f)
					f.Close()
				}
			default:
				a.store.edit(func(c *Config) { c.NeuralDLL = found })
			}
			a.mu.Lock()
			a.suche = 2
			a.mu.Unlock()
		}()
	}
	d.Sucht = a.suche == 1
	return d
}

// neuralOrte: wo NVIDIAs Datei liegen kann, die schnellen Orte zuerst.
func neuralOrte(root string) []string {
	out := []string{filepath.Join(root, "extension", "binaries")}
	if dir := os.Getenv("ProgramData"); dir != "" {
		out = append(out, filepath.Join(dir, "NVIDIA"), filepath.Join(dir, "NVIDIA Corporation"))
	}
	if dir := os.Getenv("SystemRoot"); dir != "" {
		driver, _ := filepath.Glob(filepath.Join(dir, "System32", "DriverStore", "FileRepository", "nv*"))
		out = append(out, driver...)
	}
	if dir := os.Getenv("ProgramFiles"); dir != "" {
		out = append(out, filepath.Join(dir, "NVIDIA Corporation"))
	}
	// andere Spiele, die DLSS 5 mitbringen: die eigene Bibliothek zuerst
	spiele := []string{filepath.Dir(root)}
	for _, l := range game.Libraries() {
		if !slices.ContainsFunc(spiele, func(x string) bool { return strings.EqualFold(filepath.Clean(x), filepath.Clean(l)) }) {
			spiele = append(spiele, l)
		}
	}
	return append(out, spiele...)
}

// neuralDatei nennt NVIDIAs Datei für DLSS 5, solange sie noch da ist.
func (a *App) neuralDatei() string {
	if p := a.store.get().NeuralDLL; grafik.NeuralPfad(p) {
		return p
	}
	return ""
}

// FindDLSS ist der Knopf: die Datei selbst wählen oder nochmal suchen.
func (a *App) FindDLSS(pick bool) (Bild, error) {
	if !pick {
		a.mu.Lock()
		if a.suche == 2 {
			a.suche = 0
		}
		a.mu.Unlock()
		return a.Bild(), nil
	}
	list := pickFiles("NVIDIA-Datei für DLSS 5 wählen", "nvngx_dlssnr.dll|nvngx_dlssnr.dll", false)
	if len(list) == 0 {
		return a.Bild(), nil
	}
	f, err := os.Open(list[0])
	if err != nil {
		return Bild{}, errors.New("Die Datei lässt sich nicht lesen.")
	}
	defer f.Close()
	return a.DLSSDatei(f)
}

// DLSSDatei nimmt NVIDIAs Datei an und schaltet DLSS 5 gleich ein.
func (a *App) DLSSDatei(r io.Reader) (Bild, error) {
	if err := a.nimmDLSS(r); err != nil {
		return Bild{}, err
	}
	w := a.store.get().Grafik
	w.DLSS = true
	return a.Paint(w)
}

const groessteDLL = 1 << 30

// nimmDLSS prüft die Datei und legt eine Kopie beim Launcher ab. So bleibt sie
// da, auch wenn der Download wegfällt.
func (a *App) nimmDLSS(r io.Reader) error {
	dir := filepath.Join(a.data, "dlss")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.New("Die Datei ließ sich nicht speichern.")
	}
	f, err := os.CreateTemp(dir, "neu-*.dll")
	if err != nil {
		return errors.New("Die Datei ließ sich nicht speichern.")
	}
	defer os.Remove(f.Name())
	n, err := io.Copy(f, io.LimitReader(r, groessteDLL+1))
	if cerr := f.Close(); err != nil || cerr != nil {
		return errors.New("Die Datei ließ sich nicht speichern. Ist die Platte voll?")
	}
	if n > groessteDLL || !grafik.Original(f.Name()) {
		return errors.New("Das ist nicht NVIDIAs Original. Es geht nur die unveränderte Datei nvngx_dlssnr.dll.")
	}
	ziel := filepath.Join(dir, grafik.NeuralName)
	if err := os.Rename(f.Name(), ziel); err != nil {
		return errors.New("Die alte Datei ist noch in Benutzung. Beende erst das Spiel.")
	}
	if !grafik.NeuralPfad(ziel) {
		return errors.New("Das Spiel kann den Ordner des Launchers nicht lesen: " + dir)
	}
	a.store.edit(func(c *Config) { c.NeuralDLL = ziel })
	return nil
}

// NewSky gibt dem eigenen Himmel nach einem Ausfall eine neue Chance.
func (a *App) NewSky() (Bild, error) {
	a.look.Nochmal()
	return a.Paint(a.store.get().Grafik)
}

// drove merkt sich, wie flüssig die Fahrt lief. Kurze Runden sagen nichts aus.
func (a *App) drove(f spiel.Fahrt, track string, w grafik.Wahl, fsr int) {
	if f.Seconds < 60 {
		return
	}
	a.store.edit(func(c *Config) {
		c.Drives = maps.Clone(c.Drives)
		if c.Drives == nil {
			c.Drives = map[string]Messung{}
		}
		c.Drives[eigen(w.Stufe)] = Messung{f, track, fsr, time.Now().Unix()}
	})
}

// shots nennt die neuesten Screenshots aus dem Spiel, die neuesten zuerst.
func shots(n int) []string {
	dir := filepath.Join(game.Docs(), "screens")
	if game.Docs() == "" {
		return nil
	}
	ents, _ := os.ReadDir(dir)
	type file struct {
		path string
		at   time.Time
	}
	var list []file
	for _, e := range ents {
		if x := strings.ToLower(filepath.Ext(e.Name())); e.IsDir() || x != ".jpg" && x != ".jpeg" && x != ".png" {
			continue
		}
		if i, err := e.Info(); err == nil && i.Size() > 10_000 {
			list = append(list, file{filepath.Join(dir, e.Name()), i.ModTime()})
		}
	}
	slices.SortFunc(list, func(x, y file) int { return y.at.Compare(x.at) })
	var out []string
	for _, f := range list[:min(n, len(list))] {
		out = append(out, f.path)
	}
	return out
}

// shot liefert einen Screenshot oder, ohne Namen, das Beispielfoto.
func (a *App) shot(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		a.thumb(w, r, "beispiel|1", plain, func(context.Context) ([]byte, error) { return beispiel, nil })
		return
	}
	list := shots(60)
	i := slices.IndexFunc(list, func(p string) bool { return filepath.Base(p) == name })
	if i < 0 {
		http.NotFound(w, r)
		return
	}
	a.thumb(w, r, fileKey(list[i]), plain, func(context.Context) ([]byte, error) {
		if s, err := os.Stat(list[i]); err != nil || s.Size() > 80<<20 {
			return nil, errors.New("zu groß")
		}
		return os.ReadFile(list[i])
	})
}
