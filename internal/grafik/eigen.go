package grafik

import (
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// HimmelID ist der Ordner des eigenen Himmels unter extension/weather.
const HimmelID = "linkespur"

const rauschDatei = "rauschen3D.dds"

//go:embed himmel
var himmelDateien embed.FS

var (
	errHimmel  = errors.New("Für den eigenen Himmel fehlt das Standardwetter des Custom Shaders Patch. Bringe den Patch auf 0.2.11 oder neuer.")
	errAblegen = errors.New("Der Himmel lässt sich nicht in den Spielordner legen. Läuft das Spiel noch, oder ist der Ordner schreibgeschützt?")
)

// kuppelStufe sagt, wie fein die Wolken gerechnet werden.
type kuppelStufe struct {
	groesse, schritte, licht int
	dauer                    float64 // Sekunden je Himmelsbild
	fein, schatten           bool
}

func (k kuppelStufe) lua(kamera kameraStufe) string {
	return fmt.Sprintf("-- Schreibt der Launcher je nach Grafikstufe\nreturn {groesse = %d, schritte = %d, licht = %d, dauer = %g, fein = %t, schatten = %t,\n  kamera = %s}\n",
		k.groesse, k.schritte, k.licht, k.dauer, k.fein, k.schatten, kamera.lua())
}

// kuppel nennt die Stufe, nach der sich die Wolken richten. Wer seine eigenen
// Einstellungen behält, bekommt, was zu seinem PC passt.
func (c Wahl) kuppel() string { return cmp.Or(c.Stufe, Rechner().Passt()) }

func kuppelFuer(stufe string) kuppelStufe {
	switch stufe {
	case "sparsam":
		return kuppelStufe{640, 80, 4, 4, false, false}
	case "schoen":
		return kuppelStufe{1408, 120, 6, 2.6, true, true}
	case "foto":
		return kuppelStufe{2048, 144, 6, 2.6, true, true}
	}
	return kuppelStufe{960, 104, 5, 3, true, false}
}

// Hinter der letzten dieser Zeilen kennt das Standardwetter alle Teile, die der
// Himmel braucht, und benutzt sie noch nicht.
var einbau = regexp.MustCompile(`(?m)^require 'src/[^']+'[^\r\n]*\r?\n`)

const einbauZeile = `
-- Linke Spur: Volumen-Wolken und Kamera. Klappt eins nicht, macht das Spiel es selbst.
for _, teil in ipairs({'linkespur/himmel', 'linkespur/kamera'}) do
  local ok, e = pcall(require, teil)
  if not ok then ac.log('Linke Spur: ' .. tostring(e)) end
end
`

var macheRauschen = func() []byte { return dds(rauschSeite, rauschen(rauschSeite)) }

func base(root string) string { return filepath.Join(styles(root), "base") }

// HimmelGeht sagt, ob es den eigenen Himmel hier geben kann.
func HimmelGeht(root string) bool {
	if root == "" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(base(root), "weather.lua"))
	return err == nil && himmelPasst(raw)
}

func himmelPasst(weather []byte) bool {
	t := string(weather)
	for _, s := range []string{"LINEAR_COLOR_SPACE", "ApplyFakeExposure(dt)", "ApplyThunder(", "callback = UpdateClouds", "UpdateCloudLayers(dt)", "ApplyLight()"} {
		if !strings.Contains(t, s) {
			return false
		}
	}
	return einbau.MatchString(t)
}

// legeHimmel baut den eigenen Himmel aus dem Standardwetter, das der Spieler
// schon hat, und den Wolken des Launchers. Ist alles aktuell, passiert nichts.
// neu sagt, ob andere Skripte im Ordner liegen als vorher.
func legeHimmel(root, stufe string) (neuer bool, _ error) {
	von, nach := base(root), filepath.Join(styles(root), HimmelID)
	teile := map[string][]byte{}
	summe := sha256.New()
	nimm := func(name string, raw []byte) {
		teile[name] = raw
		fmt.Fprintf(summe, "%s %d\n", name, len(raw))
		summe.Write(raw)
	}
	err := filepath.WalkDir(von, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if i, err := d.Info(); err != nil || i.Size() > 64<<20 {
			return errHimmel
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(von, p)
		if err == nil {
			nimm(filepath.ToSlash(rel), raw)
		}
		return err
	})
	if err != nil || !himmelPasst(teile["weather.lua"]) {
		return false, errHimmel
	}
	w := string(teile["weather.lua"])
	alle := einbau.FindAllStringIndex(w, -1)
	at := alle[len(alle)-1][1]
	teile["weather.lua"] = []byte(w[:at] + einbauZeile + w[at:])
	m := lies(teile["manifest.ini"])
	m.set("ABOUT", "NAME", "Linke Spur")
	m.set("ABOUT", "DESCRIPTION", "Standardwetter mit Volumen-Wolken")
	teile["manifest.ini"] = m.bytes()
	eigene, err := himmelDateien.ReadDir("himmel")
	if err != nil {
		return false, err
	}
	for _, f := range eigene {
		raw, err := himmelDateien.ReadFile(path.Join("himmel", f.Name()))
		if err != nil {
			return false, err
		}
		nimm("linkespur/"+f.Name(), raw)
	}
	nimm("einbau", []byte(einbauZeile))
	delete(teile, "einbau")
	stand := hex.EncodeToString(summe.Sum(nil))
	werte := kuppelFuer(stufe).lua(kameraFuer(stufe))
	eigen := filepath.Join(nach, "linkespur")
	rausch := filepath.Join(eigen, rauschDatei)
	gross := func(p string) bool {
		i, err := os.Stat(p)
		return err == nil && i.Size() == int64(128+rauschSeite*rauschSeite*rauschSeite*4)
	}
	if raw, _ := os.ReadFile(filepath.Join(eigen, "stand.txt")); string(raw) == stand && gross(rausch) {
		to := filepath.Join(eigen, "werte.lua")
		if raw, _ := os.ReadFile(to); string(raw) == werte {
			return false, nil
		}
		if write(to, []byte(werte)) != nil {
			return false, errAblegen
		}
		return false, nil
	}

	neu := nach + ".neu"
	os.RemoveAll(neu)
	defer os.RemoveAll(neu)
	leg := func(name string, raw []byte) error {
		to := filepath.Join(neu, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, raw, 0o644)
	}
	for name, raw := range teile {
		if leg(name, raw) != nil {
			return false, errAblegen
		}
	}
	bild, err := os.ReadFile(rausch)
	if err != nil || !gross(rausch) {
		bild = macheRauschen()
	}
	for name, raw := range map[string][]byte{rauschDatei: bild, "werte.lua": []byte(werte), "stand.txt": []byte(stand)} {
		if leg("linkespur/"+name, raw) != nil {
			return false, errAblegen
		}
	}
	alt := nach + ".alt.neu" // erst zur Seite, dann weg: halb gelöscht stürzt das Wetter ab
	os.RemoveAll(alt)
	if err := os.Rename(nach, alt); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, errAblegen
	}
	if os.Rename(neu, nach) != nil {
		os.Rename(alt, nach)
		return false, errAblegen
	}
	os.RemoveAll(alt)
	return true, nil
}

// Himmel und Kamera führen im Spiel je einen Merkzettel, damit sie nach zwei
// Abstürzen von selbst aus bleiben.
func merkDatei(cfg, teil string) string {
	return filepath.Join(cfg, "extension", "state", "linkespur_"+teil+".txt")
}

func ausfall(cfg, teil, wer, statt string) string {
	raw, _ := os.ReadFile(merkDatei(cfg, teil))
	t := strings.TrimSpace(string(raw))
	if n, ok := strings.CutPrefix(t, "probe "); ok && n >= "2" {
		return wer + " kam zweimal nicht hoch, deshalb " + statt + "."
	}
	if grund, ok := strings.CutPrefix(t, "fehler "); ok {
		return wer + " ist im Spiel ausgefallen, seitdem " + statt + ". Grund: " + grund
	}
	return ""
}

func vergiss(cfg string) {
	os.Remove(merkDatei(cfg, "himmel"))
	os.Remove(merkDatei(cfg, "kamera"))
}

// Nochmal gibt dem eigenen Himmel und der Kamera eine neue Chance.
func (g *Grafik) Nochmal() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if dir, err := g.cfg(); err == nil {
		vergiss(dir)
	}
}
