package app

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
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
	return a.Bild(), nil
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
