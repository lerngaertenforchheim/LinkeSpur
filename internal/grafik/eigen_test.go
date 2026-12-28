package grafik

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Das Rauschen dauert, einmal je Testlauf reicht.
func init() {
	einmal := sync.OnceValue(func() []byte { return dds(rauschSeite, rauschen(rauschSeite)) })
	macheRauschen = einmal
}

const wetterLua = `ScriptSettings = ac.INIConfig.scriptSettings():mapConfig({ LINEAR_COLOR_SPACE = {} })
require 'src/consts'
require 'src/render_sky' -- Himmel
require 'src/render_meteor'

local ruClouds = RareUpdate:new{ callback = UpdateClouds, phase = 2 }
function rareUpdate1(dt) UpdateCloudLayers(dt) ApplyLight() end
function script.update(dt) if ApplyThunder(gameDT) then end ApplyFakeExposure(dt) end
`

// wetter legt ein Standardwetter in den Spielordner.
func (w *welt) wetter() {
	for n, text := range map[string]string{
		"weather.lua": wetterLua, "manifest.ini": "[ABOUT]\nNAME=Default\nAUTHOR=x4fab\n\n[CORE]\nKEEP=1\n", "src/consts.lua": "-- nichts\n",
		"settings.ini": "[LINEAR_COLOR_SPACE]\nENABLED=1 ; x\n[POSTPROCESSING]\nLIGHTWEIGHT_REPLACEMENT=0 ; x\n[EXTRA_EFFECTS]\nFOG_VOLUMETRIC=0 ; x\n",
	} {
		to := filepath.Join(base(w.root), filepath.FromSlash(n))
		os.MkdirAll(filepath.Dir(to), 0o755)
		os.WriteFile(to, []byte(text), 0o644)
	}
}

func (w *welt) stil(name string) string {
	raw, _ := os.ReadFile(filepath.Join(styles(w.root), HimmelID, filepath.FromSlash(name)))
	return string(raw)
}

func TestOwnSkyIsBuiltFromTheInstalledOne(t *testing.T) {
	w := neu(t, map[string]string{video: strings.Replace(videoIni, "[POST_PROCESS]\r\nENABLED=1", "[POST_PROCESS]\r\nENABLED=0", 1)})
	c := Nichts()
	c.Himmel, c.Stufe = HimmelID, "foto"
	if w.g.Regal(w.root).Eigen {
		t.Error("Ohne Standardwetter gibt es keinen eigenen Himmel.")
	}
	w.wetter()
	if r := w.g.Regal(w.root); !r.Eigen || len(r.Himmel) != 1 {
		t.Errorf("Regal: %+v", r)
	}
	before := w.all()
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	if r := w.g.Regal(w.root); r.HimmelAn != HimmelID || len(r.Himmel) != 1 {
		t.Errorf("Regal danach: %+v", r)
	}
	lua := w.stil("weather.lua")
	if a, b, c := strings.Index(lua, "render_meteor"), strings.Index(lua, "linkespur/himmel"), strings.Index(lua, "callback = UpdateClouds"); a < 0 || b < a || c < b {
		t.Errorf("Der Himmel ist an der falschen Stelle eingehängt: %d %d %d", a, b, c)
	}
	if strings.Replace(lua, einbauZeile, "", 1) != wetterLua {
		t.Error("Vom Standardwetter fehlt etwas.")
	}
	value(t, w.stil("manifest.ini"), "ABOUT", "NAME", "Linke Spur")
	value(t, w.stil("manifest.ini"), "CORE", "KEEP", "1")
	if s := w.stil("linkespur/" + rauschDatei); len(s) != 128+rauschSeite*rauschSeite*rauschSeite*4 || s[:4] != "DDS " {
		t.Errorf("Rauschen: %d Bytes", len(s))
	}
	if s := w.stil("linkespur/werte.lua"); !strings.Contains(s, "groesse = 2048") || !strings.Contains(s, "schatten = true") {
		t.Errorf("Werte: %s", s)
	}
	settings := w.read(stilOrdner + HimmelID + stilEnde)
	value(t, settings, "EXTRA_EFFECTS", "FOG_VOLUMETRIC", "1")
	value(t, settings, "LINEAR_COLOR_SPACE", "ENABLED", "") // steht schon ab Werk so
	value(t, w.read(video), "POST_PROCESS", "ENABLED", "1")
	value(t, w.read(weather), "BASIC", "IMPLEMENTATION", HimmelID)

	// Andere Stufe: nur die Werte ändern sich.
	os.WriteFile(filepath.Join(styles(w.root), HimmelID, "marke"), nil, 0o644)
	c.Stufe = "sparsam"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.stil("linkespur/werte.lua"), "groesse = 640") {
		t.Error("Die Stufe kommt bei den Wolken nicht an.")
	}
	value(t, w.read(stilOrdner+HimmelID+stilEnde), "POSTPROCESSING", "LIGHTWEIGHT_REPLACEMENT", "1")
	if !isFile(filepath.Join(styles(w.root), HimmelID, "marke")) {
		t.Error("Der Himmel wurde ohne Grund neu gebaut.")
	}

	// Der Patch bringt ein neues Standardwetter mit: vor dem Start neu bauen.
	os.WriteFile(filepath.Join(base(w.root), "src", "consts.lua"), []byte("-- neuer\n"), 0o644)
	w.merk("fehler alt")
	w.g.Refresh(c, w.root)
	if w.stil("src/consts.lua") != "-- neuer\n" || isFile(filepath.Join(styles(w.root), HimmelID, "marke")) {
		t.Error("Nach dem Update fehlt der neue Himmel.")
	}
	if w.g.Look().Wolken != "" {
		t.Error("Der neue Himmel verdient eine neue Chance.")
	}

	if err := w.g.Undo(w.root); err != nil {
		t.Fatal(err)
	}
	equal(t, before, w.all(), "nach dem Zurücknehmen")
	w.g.Refresh(Nichts(), w.root)
	if _, err := os.Stat(filepath.Join(styles(w.root), HimmelID)); err == nil {
		t.Error("Der Ordner des Himmels bleibt liegen.")
	}
	if left, _ := filepath.Glob(filepath.Join(styles(w.root), "*.neu")); len(left) > 0 {
		t.Errorf("Reste: %v", left)
	}
}

func (w *welt) merk(text string) {
	to := merkDatei(filepath.Join(w.docs, "cfg"), "himmel")
	os.MkdirAll(filepath.Dir(to), 0o755)
	os.WriteFile(to, []byte(text), 0o644)
}

func TestOwnSkyKnowsWhenItCannot(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	w.regal()
	c := Nichts()
	c.Himmel = HimmelID
	if err := w.g.Apply(c, w.root); err != nil { // ohne Standardwetter gilt die Wahl nicht
		t.Fatal(err)
	}
	value(t, w.read(weather), "BASIC", "IMPLEMENTATION", "")
	w.wetter()
	for _, weg := range []string{"callback = UpdateClouds", "ApplyFakeExposure(dt)", "LINEAR_COLOR_SPACE", "require 'src/"} { // ein altes oder fremdes
		os.WriteFile(filepath.Join(base(w.root), "weather.lua"), []byte(strings.ReplaceAll(wetterLua, weg, "x")), 0o644)
		if HimmelGeht(w.root) {
			t.Errorf("Ohne „%s“ geht es nicht.", weg)
		}
		if _, err := legeHimmel(w.root, "foto"); err != errHimmel {
			t.Errorf("Ohne „%s“: %v", weg, err)
		}
	}
	w.wetter()
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	// Patch weg oder uralt, Himmel weg: Das Spiel darf keinen suchen, den es nicht gibt.
	os.RemoveAll(base(w.root))
	w.g.Refresh(c, w.root)
	value(t, w.read(weather), "BASIC", "IMPLEMENTATION", HimmelID) // der gebaute läuft noch
	os.RemoveAll(filepath.Join(styles(w.root), HimmelID))
	w.g.Refresh(c, w.root)
	value(t, w.read(weather), "BASIC", "IMPLEMENTATION", "")

	for text, want := range map[string]string{"": "", "ok": "", "probe 1": "", "probe 2": "zweimal", "fehler himmel:12: boom": "boom"} {
		w.merk(text)
		if s := w.g.Look().Wolken; (s == "") != (want == "") || !strings.Contains(s, want) {
			t.Errorf("%q → %q", text, s)
		}
	}
	w.g.Nochmal()
	if w.g.Look().Wolken != "" {
		t.Error("„Nochmal“ wirkt nicht.")
	}
}

func TestNewPatchHasNewNames(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	c := Nichts()
	c.Stufe, c.FSR = "schnell", 67
	neuer := filepath.Join(w.root, "extension", "config", "graphics_adjustments.ini")
	os.WriteFile(neuer, []byte("[COLOR_BUFFER2]\nFULL_RESOLUTION=0\n[FSR]\nACTIVE=0\nQUALITY2=0.77\nQUALITY_SGSR1=0.77\n"), 0o644)
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	a := w.read(adjust)
	value(t, a, "COLOR_BUFFER2", "FULL_RESOLUTION", "1")
	value(t, a, "COLOR_BUFFER", "FULL_RESOLUTION", "")
	value(t, a, "FSR", "OLD_IMPLEMENTATION", "8")
	value(t, a, "FSR", "QUALITY_SGSR1", "0.67")
	if n := w.g.Look().Anzeige.FSR; n != 67 {
		t.Errorf("Hochrechnen steht auf %d", n)
	}
	c.Stufe = "schoen"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(adjust), "FSR", "QUALITY2", "0.67")
	value(t, w.read(adjust), "FSR", "QUALITY_SGSR1", "")
}

func TestLightPostProcessingOnlyForTheDefaultSky(t *testing.T) {
	for himmel, want := range map[string]string{"base": "1", "pure": ""} {
		w := neu(t, map[string]string{video: videoIni, weather: "[BASIC]\r\nIMPLEMENTATION=" + himmel + "\r\n"})
		w.regal()
		w.wetter()
		c := Nichts()
		c.Stufe = "sparsam"
		if err := w.g.Apply(c, w.root); err != nil {
			t.Fatal(err)
		}
		value(t, w.read(stilOrdner+himmel+stilEnde), "POSTPROCESSING", "LIGHTWEIGHT_REPLACEMENT", want)
	}
}

func TestNoiseRepeatsAndIsEven(t *testing.T) {
	const n = 32
	a := rauschen(n)
	if len(a) != n*n*n*4 {
		t.Fatalf("%d Bytes", len(a))
	}
	at := func(x, y, z, c int) int { return int(a[((z%n)*n*n+(y%n)*n+x%n)*4+c]) }
	for c := range 4 {
		innen, rand, unter, zahl := 0, 0, 0, 0
		for y := range n {
			for z := range n {
				for x := range n - 1 {
					innen += max(at(x, y, z, c)-at(x+1, y, z, c), at(x+1, y, z, c)-at(x, y, z, c))
					if at(x, y, z, c) < 128 {
						unter++
					}
					zahl++
				}
				rand += max(at(n-1, y, z, c)-at(0, y, z, c), at(0, y, z, c)-at(n-1, y, z, c))
			}
		}
		if i, r := float64(innen)/float64(n*n*(n-1)), float64(rand)/float64(n*n); r > i*1.35 {
			t.Errorf("Kanal %d hat eine Naht: innen %.1f, am Rand %.1f", c, i, r)
		}
		if p := float64(unter) / float64(zahl); c == 3 && (p < 0.42 || p > 0.58) { // „BGRA“: A steht hinten
			t.Errorf("Das weiche Rauschen ist nicht gleich verteilt: %.2f", p)
		}
	}
}
