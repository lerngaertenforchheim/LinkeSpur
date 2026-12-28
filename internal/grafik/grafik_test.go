package grafik

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const videoIni = "[VIDEO]\r\nWIDTH=1920\r\nHEIGHT=1080\r\nREFRESH=60\r\nINDEX=0\r\nFULLSCREEN=1\r\nVSYNC=0\r\nAASAMPLES=4\r\nANISOTROPIC=16\r\nSHADOW_MAP_SIZE=2048\r\nFPS_CAP_MS=0\r\n\r\n" +
	"[CAMERA]\r\nMODE=DEFAULT\r\n\r\n[ASSETTOCORSA]\r\nHIDE_ARMS=0\r\nWORLD_DETAIL=4\r\n\r\n[EFFECTS]\r\nMOTION_BLUR=6\r\nRENDER_SMOKE_IN_MIRROR=1\r\nSMOKE=4\r\n\r\n" +
	"[POST_PROCESS]\r\nENABLED=1\r\nQUALITY=4\r\nFILTER=pure\r\nGLARE=4\r\nDOF=4\r\nRAYS_OF_GOD=1\r\nHEAT_SHIMMER=1\r\nFXAA=1\r\n\r\n[MIRROR]\r\nHQ=1\r\nSIZE=1024\r\n\r\n[CUBEMAP]\r\nSIZE=1024\r\nFACES_PER_FRAME=3\r\nFARPLANE=600\r\n"

type welt struct {
	docs, root, note string
	g                *Grafik
}

func neu(t *testing.T, files map[string]string) *welt {
	w := &welt{docs: filepath.Join(t.TempDir(), "Assetto Corsa"), root: filepath.Join(t.TempDir(), "spiel")}
	w.note = filepath.Join(t.TempDir(), "grafik.json")
	os.MkdirAll(filepath.Join(w.docs, "cfg"), 0o755)
	os.MkdirAll(filepath.Join(w.root, "extension", "config"), 0o755)
	os.WriteFile(filepath.Join(w.root, "extension", "config", "extra_fx.ini"), []byte("[BASIC]\nENABLED=0 ; Active (set to 0 to disable Extra FX); 1 or 0\n"), 0o644)
	os.WriteFile(filepath.Join(w.root, "extension", "config", "chaser_camera.ini"), []byte("[BASIC]\nENABLED=0 ; Active; 1 or 0\nIMPLEMENTATION=base ; Script\n[BASIC_2]\nENABLED=0\n"), 0o644)
	os.WriteFile(filepath.Join(w.root, "extension", "config", "neck.ini"), []byte("[BASIC]\nENABLED=0 ; Active\n[SCRIPT]\nENABLED=1 ; Active; 1 or 0\nIMPLEMENTATION=default ; Script\n"), 0o644)
	for n, s := range files {
		to := filepath.Join(w.docs, "cfg", filepath.FromSlash(n))
		os.MkdirAll(filepath.Dir(to), 0o755)
		os.WriteFile(to, []byte(s), 0o644)
	}
	w.g = New(func() string { return w.docs }, w.note)
	return w
}

func (w *welt) read(name string) string {
	raw, _ := os.ReadFile(filepath.Join(w.docs, "cfg", filepath.FromSlash(name)))
	return string(raw)
}

// all liest den ganzen Ordner cfg außer dem Look, der stört ohne Filter nicht.
func (w *welt) all() map[string]string {
	out := map[string]string{}
	base := filepath.Join(w.docs, "cfg")
	filepath.WalkDir(base, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() && !strings.Contains(p, "linkespur_look") {
			raw, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(base, p)
			out[filepath.ToSlash(rel)] = string(raw)
		}
		return nil
	})
	return out
}

func value(t *testing.T, text, sec, key, want string) {
	t.Helper()
	if v, _ := lies([]byte(text)).get(sec, key); v != want {
		t.Errorf("[%s] %s = %q, gewollt %q", sec, key, v, want)
	}
}

func equal(t *testing.T, a, b map[string]string, when string) {
	t.Helper()
	for n := range a {
		if a[n] != b[n] {
			t.Errorf("%s: %s ist anders:\n%q\n%q", when, n, a[n], b[n])
		}
	}
	for n := range b {
		if _, ok := a[n]; !ok {
			t.Errorf("%s: %s ist übrig", when, n)
		}
	}
}

func TestIniKeepsEverythingElse(t *testing.T) {
	raw := "\xef\xbb\xbf; oben\r\n[A]\r\nX=1 ; dazu\r\n\r\n; dazwischen\r\n[B]\r\nY = 2\r\n"
	b := lies([]byte(raw))
	if string(b.bytes()) != raw {
		t.Fatalf("Lesen und Schreiben ändert etwas:\n%q\n%q", raw, b.bytes())
	}
	b.set("A", "Z", "5")
	b.set("B", "Y", "3")
	b.set("C", "N", "1")
	want := "\xef\xbb\xbf; oben\r\n[A]\r\nX=1 ; dazu\r\n\r\n; dazwischen\r\nZ=5\r\n[B]\r\nY=3\r\n\r\n[C]\r\nN=1\r\n"
	if string(b.bytes()) != want {
		t.Fatalf("\n%q\n%q", b.bytes(), want)
	}
	if v, ok := b.get("A", "X"); !ok || v != "1" {
		t.Fatalf("X = %q", v)
	}
	if lf := lies([]byte("[A]\nX=1\n")); string(lf.bytes()) != "[A]\nX=1\n" {
		t.Fatalf("Zeilenenden: %q", lf.bytes())
	}
}

func TestEveryChoiceCanBeTakenBack(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	for n := range 60 {
		files := map[string]string{video: videoIni}
		if n%2 == 0 {
			files[adjust] = "[FSR]\r\nACTIVE=1\r\nQUALITY2=0.67\r\n\r\n[SCRIPTABLE_FILTER]\r\nENABLED=1\r\nIMPLEMENTATION=curved\r\n"
		}
		if n%3 == 0 {
			files[extra] = "; meine Werte\n[BASIC]\nENABLED=1\n[TAA]\nEXTRA_SHARPEN_PASS=0.2\n"
		}
		if n%4 == 0 {
			files[stilOrdner+"base"+stilEnde] = "[LINEAR_COLOR_SPACE]\r\nBLUE_NIGHTS=2\r\n"
			files[weather] = "[BASIC]\r\nIMPLEMENTATION=base\r\n"
		}
		w := neu(t, files)
		w.regal()
		if n%3 > 0 {
			w.wetter()
		}
		before := w.all()
		for range 1 + r.Intn(5) {
			c := Nichts()
			if r.Intn(5) > 0 {
				c.Stufe = Stufen[r.Intn(len(Stufen))].ID
			}
			if r.Intn(4) > 0 {
				c.Look = Looks[r.Intn(len(Looks))].ID
			}
			c.FSR = []int{-1, 0, 50, 67, 77}[r.Intn(5)]
			c.FPS = []int{-1, 0, 30, 60, 144}[r.Intn(5)]
			c.Staerke = r.Intn(130) - 10
			c.Filter = []string{"", "", "C13_AEGIS", "gibt es nicht", "../boese"}[r.Intn(5)]
			c.Himmel = []string{"", "", "pure", "sol", "weg", HimmelID}[r.Intn(6)]
			c.Kamera = Kamera{Hell: r.Intn(20) - 10, Wisch: r.Intn(300) - 50, Nass: []string{"", "nie", "regen", "immer", "x"}[r.Intn(5)], Hinten: r.Intn(2) == 0, Kopf: r.Intn(2) == 0}
			if err := w.g.Apply(c, w.root); err != nil {
				t.Fatal(err)
			}
			if c.FPS == 60 && w.g.Look().Anzeige.FPS != 60 || c.FSR == 50 && w.g.Look().Anzeige.FSR != 50 {
				t.Fatalf("%+v → %+v", c, w.g.Look().Anzeige)
			}
			if c.FSR == -1 && w.g.Look().Anzeige.FSR != map[bool]int{true: 67}[n%2 == 0] {
				t.Fatalf("FSR sollte bleiben: %+v", w.g.Look().Anzeige)
			}
		}
		if err := w.g.Undo(w.root); err != nil {
			t.Fatal(err)
		}
		equal(t, before, w.all(), "nach dem Zurücknehmen")
		if w.g.Look().Undo {
			t.Fatal("Es gibt nichts mehr zurückzunehmen.")
		}
		if t.Failed() {
			return
		}
	}
}

// regal legt Filter und Himmel in den Spielordner.
func (w *welt) regal() {
	for n, text := range map[string]string{
		"system/cfg/ppfilters/default.ini": "x", "system/cfg/ppfilters/C13_AEGIS.ini": "x", "system/cfg/ppfilters/__pure_gamma.INI": "x", "system/cfg/ppfilters/info.txt": "x", "system/cfg/ppfilters/a;b.ini": "x",
		"extension/weather/pure/weather.lua": "x", "extension/weather/pure/manifest.ini": "[ABOUT]\nNAME = Pure Gamma\n", "extension/weather/sol/weather.lua": "x", "extension/weather/leer/manifest.ini": "x",
		"extension/config/weather_fx.ini": "[BASIC]\nENABLED=1 ; Active\nIMPLEMENTATION=sol ; Weather style\n",
	} {
		to := filepath.Join(w.root, filepath.FromSlash(n))
		os.MkdirAll(filepath.Dir(to), 0o755)
		os.WriteFile(to, []byte(text), 0o644)
	}
}

func TestFilterAndSky(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	if r := w.g.Regal(w.root); len(r.Filter)+len(r.Himmel) != 0 || r.FilterAn != "pure" {
		t.Errorf("leerer Spielordner: %+v", r)
	}
	w.regal()
	r := w.g.Regal(w.root)
	names := func(l []Paket) (out []string) {
		for _, p := range l {
			n := p.ID + "=" + p.Name
			if p.Pure {
				n += "*"
			}
			out = append(out, n)
		}
		return out
	}
	if got := strings.Join(names(r.Filter), ", "); got != "C13_AEGIS=C13 AEGIS*, default=default, __pure_gamma=pure gamma*" {
		t.Errorf("Filter: %s", got)
	}
	if got := strings.Join(names(r.Himmel), ", "); got != "pure=Pure Gamma*, sol=sol" || r.HimmelAn != "sol" {
		t.Errorf("Himmel: %s, an ist %s", got, r.HimmelAn)
	}
	before := w.all()
	c := Nichts()
	c.Filter, c.Himmel = "C13_AEGIS", "pure"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(video), "POST_PROCESS", "FILTER", "C13_AEGIS")
	value(t, w.read(weather), "BASIC", "IMPLEMENTATION", "pure")
	if r := w.g.Regal(w.root); r.FilterAn != "C13_AEGIS" || r.HimmelAn != "pure" {
		t.Errorf("jetzt an: %+v", r)
	}
	// Ist der Filter weg, gilt wieder der eigene.
	os.Remove(filepath.Join(w.root, "system", "cfg", "ppfilters", "C13_AEGIS.ini"))
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(video), "POST_PROCESS", "FILTER", "pure")
	w.g.Undo(w.root)
	equal(t, before, w.all(), "nach dem Zurücknehmen")
}

func TestSkyNeedsNoPatchSettingWithoutPatch(t *testing.T) {
	w := neu(t, map[string]string{video: strings.Replace(videoIni, "ENABLED=1", "ENABLED=0", 1)})
	w.regal()
	os.RemoveAll(filepath.Join(w.root, "extension", "config"))
	c := Nichts()
	c.Filter, c.Himmel = "default", "pure"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(video), "POST_PROCESS", "ENABLED", "1") // sonst sähe man vom Filter nichts
	if w.read(weather) != "" {
		t.Error("Ohne den Patch gibt es keinen Himmel einzustellen.")
	}
}

func TestLevelWritesWhatItSays(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	c := Nichts()
	c.Stufe, c.Look, c.FSR = "sparsam", "nacht", 67
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	v := w.read(video)
	value(t, v, "VIDEO", "SHADOW_MAP_SIZE", "512")
	value(t, v, "VIDEO", "WIDTH", "1920")
	value(t, v, "POST_PROCESS", "FILTER", "pure")
	a := w.read(adjust)
	value(t, a, "FSR", "QUALITY2", "0.67")
	value(t, a, "SCRIPTABLE_FILTER", "IMPLEMENTATION", "linkespur")
	if w.read(extra) != "" {
		t.Error("Extra FX ist ab Werk aus, dafür braucht es keine Datei.")
	}
	if _, err := os.Stat(filepath.Join(w.root, "extension", "lua", "pp-filters", "linkespur", "filter.fx")); err != nil {
		t.Error("Der Filter fehlt im Spielordner.")
	}
	l := w.read("extension/state/linkespur_look.ini")
	value(t, l, "LOOK", "SCHEIN", "0.7600") // 0,95 bei 80 Prozent
	value(t, l, "LOOK", "SCHATTEN_B", "1.1920")
}

func TestOwnChangesSurvive(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	c := Nichts()
	c.Stufe = "schnell"
	w.g.Apply(c, w.root)
	// Danach stellt der Spieler im Content Manager etwas um.
	to := filepath.Join(w.docs, "cfg", video)
	os.WriteFile(to, []byte(strings.Replace(w.read(video), "SHADOW_MAP_SIZE=1024", "SHADOW_MAP_SIZE=3072", 1)), 0o644)
	if err := w.g.Undo(w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(video), "VIDEO", "SHADOW_MAP_SIZE", "3072")
	value(t, w.read(video), "MIRROR", "SIZE", "1024")
}

func TestHeadsetsAndTripleScreens(t *testing.T) {
	for mode, wantExtra := range map[string]string{"OPENVR": "", "TRIPLE": "", "DEFAULT": "1"} {
		w := neu(t, map[string]string{video: strings.Replace(videoIni, "MODE=DEFAULT", "MODE="+mode, 1)})
		c := Nichts()
		c.Stufe = "schoen"
		if err := w.g.Apply(c, w.root); err != nil {
			t.Fatal(err)
		}
		value(t, w.read(extra), "BASIC", "ENABLED", wantExtra)
		if mode == "OPENVR" {
			value(t, w.read(video), "POST_PROCESS", "DOF", "4")
		} else {
			value(t, w.read(video), "POST_PROCESS", "DOF", "0")
		}
	}
}

func TestNothingHalfDone(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	c := Nichts()
	c.Stufe = "sparsam"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	first := w.all()
	// smart_mirror.ini ist plötzlich ein Ordner: Lesen und Schreiben gehen beide schief.
	bad := filepath.Join(w.docs, "cfg", filepath.FromSlash(rain))
	os.Remove(bad)
	os.MkdirAll(filepath.Join(bad, "x"), 0o755)
	c.Stufe = "foto"
	if err := w.g.Apply(c, w.root); err == nil {
		t.Fatal("Das hätte scheitern müssen.")
	}
	delete(first, rain)
	equal(t, first, w.all(), "nach dem Fehler beim Lesen")
	os.RemoveAll(bad)
	// Jetzt klemmt es erst beim Schreiben, wenn andere Dateien schon umgestellt sind.
	stuck := filepath.Join(w.docs, "cfg", video+".neu")
	os.MkdirAll(stuck, 0o755)
	if err := w.g.Apply(c, w.root); err == nil {
		t.Fatal("Auch das hätte scheitern müssen.")
	}
	equal(t, first, w.all(), "nach dem Fehler beim Schreiben")
	os.RemoveAll(stuck)
	if err := w.g.Undo(w.root); err != nil {
		t.Fatal(err)
	}
	equal(t, map[string]string{video: videoIni}, w.all(), "am Ende")
}

func TestWithoutPatchOrGame(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	os.RemoveAll(filepath.Join(w.root, "extension"))
	c := Nichts()
	c.Look = "echt"
	if err := w.g.Apply(c, w.root); err != errPatch {
		t.Errorf("ohne Patch: %v", err)
	}
	c.Look, c.Stufe = "", "schnell"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Error(err)
	}
	if len(w.all()) != 1 {
		t.Errorf("ohne Patch gehört nur die video.ini angefasst: %v", w.all())
	}
	os.RemoveAll(filepath.Join(w.docs, "cfg"))
	if s := w.g.Look(); s.Ready || s.Why == "" {
		t.Errorf("ohne Spiel: %+v", s)
	}
	if w.g.Apply(c, w.root) == nil {
		t.Error("ohne Spiel gibt es nichts einzustellen")
	}
}

func TestTableIsSound(t *testing.T) {
	seen := map[string]bool{}
	for _, row := range tafel {
		k := row[0] + row[1] + row[2]
		if seen[k] {
			t.Errorf("doppelt: %v", row)
		}
		seen[k] = true
	}
	for _, l := range Looks {
		for k := range l.Werte {
			if _, ok := neutral[k]; !ok {
				t.Errorf("%s: unbekannter Wert %s", l.ID, k)
			}
		}
	}
	lua, _ := filterFiles.ReadFile("filter/filter.lua")
	for k := range neutral {
		if !strings.Contains(string(lua), k+" = ") {
			t.Errorf("Der Filter kennt %s nicht.", k)
		}
	}
	if !strings.Contains(Shader(), "float3 look(float2 uv)") {
		t.Error("Der gemeinsame Teil des Filters fehlt.")
	}
}

func TestPicksALevelForThePC(t *testing.T) {
	for _, c := range []struct {
		pc   PC
		want string
	}{
		{PC{GPU: kurz("NVIDIA GeForce RTX 3060"), VRAM: 12288, Cores: 12, RAM: 16}, "schoen"},
		{PC{GPU: kurz("NVIDIA GeForce GTX 1050 Ti"), VRAM: 4096, Cores: 8, RAM: 16}, "schnell"},
		{PC{GPU: kurz("NVIDIA GeForce GTX 750"), VRAM: 2048, Cores: 8, RAM: 8}, "sparsam"},
		{PC{GPU: kurz("Intel(R) UHD Graphics 630"), VRAM: 1024, Cores: 12, RAM: 16}, "sparsam"},
		{PC{GPU: kurz("AMD Radeon(TM) Graphics"), VRAM: 512, Cores: 16, RAM: 16}, "sparsam"},
		{PC{GPU: kurz("AMD Radeon RX 6600"), VRAM: 8176, Cores: 8, RAM: 16}, "schnell"},
		{PC{Cores: 8}, "schnell"},
	} {
		if got := c.pc.Passt(); got != c.want {
			t.Errorf("%+v → %s, gewollt %s", c.pc, got, c.want)
		}
	}
	if s := kurz("Intel(R) Core(TM) i5-9400F CPU @ 2.90GHz"); s != "Intel Core i5-9400F" {
		t.Errorf("CPU: %q", s)
	}
	if s := kurz("AMD Ryzen 5 3600 6-Core Processor"); s != "AMD Ryzen 5 3600" {
		t.Errorf("CPU: %q", s)
	}
}
