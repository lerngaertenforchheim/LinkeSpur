package mods

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func body(t *testing.T, root, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Error(err)
	}
	return string(raw)
}

func TestGraphicsPackages(t *testing.T) {
	tone := "[HEADER]\nVERSION=3\n[GLARE]\n[TONEMAPPING]\nEXPOSURE=1\n"
	for name, c := range map[string]struct {
		files map[string]string
		want  string
		there []string
		gone  []string
	}{
		"fertig für den Spielordner": {map[string]string{
			"system/cfg/ppfilters/C13_AEGIS.ini": tone, "extension/config-ext/Pure/scripts/c13.lua": "x", "system/cfg/ppfilters/pure_scripts/c13.lua": "x", "extension/textures/dirt.dds": "x", "LIESMICH.txt": "x", "Bild.png": "x"},
			"grafik:Filter C13_AEGIS:new", []string{"system/cfg/ppfilters/C13_AEGIS.ini", "system/cfg/ppfilters/pure_scripts/c13.lua", "extension/config-ext/Pure/scripts/c13.lua", "extension/textures/dirt.dds"}, []string{"LIESMICH.txt", "Bild.png"}},
		"tief verschachtelt": {prefixed("SKY v2/Main Files/", map[string]string{"system/cfg/ppfilters/S K Y.ini": tone, "apps/lua/sky/sky.lua": "x", "acs.exe": "x", "system/x.ini": "x"}),
			"grafik:Filter S K Y:new", []string{"system/cfg/ppfilters/S K Y.ini", "apps/lua/sky/sky.lua"}, []string{"acs.exe", "system/x.ini"}},
		"Himmel mit allem": {map[string]string{
			"extension/weather/pure/weather.lua": "x", "extension/weather/pure/manifest.ini": "x", "extension/weather-controllers/pureCtrl/controller.lua": "x", "extension/config/zusatz.ini": "x",
			"system/cfg/ppfilters/_pure.ini": tone, "content/texture/wolke.dds": "x", "content/cars.txt": "x", "launcher.dll": "x", "extension/bin/boese.exe": "x", "extension/x/lauf.bat": "x"},
			"grafik:Filter _pure:new", nil, nil},
		"nur der Ordner ppfilters": {map[string]string{"PP/ppfilters/Movie Night.ini": tone, "PP/ppfilters/pure_scripts/movie.lua": "x", "PP/ppfilters/info.txt": "x"},
			"grafik:Filter Movie Night:new", []string{"system/cfg/ppfilters/Movie Night.ini", "system/cfg/ppfilters/pure_scripts/movie.lua"}, []string{"ppfilters", "system/cfg/ppfilters/info.txt"}},
		"nur die Datei": {map[string]string{"Mein Filter.ini": tone, "desktop.ini": "[X]", "skripte/ppfilters/a.lua": "x"},
			"grafik:Filter Mein Filter:new", []string{"system/cfg/ppfilters/Mein Filter.ini"}, []string{"Mein Filter.ini", "system/cfg/ppfilters/desktop.ini"}},
	} {
		root := gameDir(t)
		d, _, err := Install(context.Background(), zipOf(t, "paket.zip", c.files), Options{Root: root, Splines: t.TempDir()})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if name == "Himmel mit allem" {
			if len(d) != 1 || d[0].Name != "Himmel pure, Filter  pure" && d[0].Name != "Himmel pure, Filter pure" {
				t.Errorf("%s: %+v", name, d)
			}
			c.there = []string{"extension/weather/pure/weather.lua", "extension/weather-controllers/pureCtrl/controller.lua", "extension/config/zusatz.ini", "content/texture/wolke.dds"}
			c.gone = []string{"content/cars.txt", "launcher.dll", "extension/bin/boese.exe", "extension/x/lauf.bat"}
		} else if s := summary(d); s != c.want {
			t.Errorf("%s: %s", name, s)
		}
		for _, f := range c.there {
			if !has(root, f) {
				t.Errorf("%s: %s fehlt", name, f)
			}
		}
		for _, f := range c.gone {
			if has(root, f) {
				t.Errorf("%s: %s hat dort nichts zu suchen", name, f)
			}
		}
	}
}

func TestPackageUpdateKeepsTheOldFiles(t *testing.T) {
	root := gameDir(t)
	put(t, root, "system/cfg/ppfilters/sky.ini", "alt")
	put(t, root, "extension/textures/gleich.dds", "gleich")
	z := zipOf(t, "sky.zip", map[string]string{"system/cfg/ppfilters/sky.ini": "neu", "extension/textures/gleich.dds": "gleich", "extension/textures/neu.dds": "x"})
	o := Options{Root: root, Splines: t.TempDir()}
	if d, _, err := Install(context.Background(), z, o); err != nil || summary(d) != "grafik:Filter sky:exists" || body(t, root, "system/cfg/ppfilters/sky.ini") != "alt" {
		t.Fatalf("ohne Nachfrage: %v %v", d, err)
	}
	list, err := Inspect(context.Background(), z, root)
	if err != nil || len(list) != 1 || !list[0].Have || !list[0].Full || list[0].Name != "Filter sky" || list[0].Kind != "grafik" {
		t.Fatalf("Vorschau: %+v %v", list, err)
	}
	o.Replace, o.Only = true, map[string]bool{list[0].Key: true}
	if d, _, err := Install(context.Background(), z, o); err != nil || summary(d) != "grafik:Filter sky:replaced" {
		t.Fatalf("ersetzen: %v %v", d, err)
	}
	if body(t, root, "system/cfg/ppfilters/sky.ini") != "neu" || !has(root, "extension/textures/neu.dds") {
		t.Error("Die neue Fassung ist nicht da.")
	}
	old, _ := filepath.Glob(filepath.Join(root, work, "sicherung", "grafik", "*", "system", "cfg", "ppfilters", "sky.ini"))
	if len(old) != 1 {
		t.Fatal("Die Sicherung fehlt.")
	}
	if raw, _ := os.ReadFile(old[0]); string(raw) != "alt" {
		t.Error("In der Sicherung steht das Falsche.")
	}
	if same, _ := filepath.Glob(filepath.Join(root, work, "sicherung", "grafik", "*", "extension", "textures", "gleich.dds")); len(same) != 0 {
		t.Error("Unveränderte Dateien brauchen keine Sicherung.")
	}
}

func TestPackageFailsAsAWhole(t *testing.T) {
	root := gameDir(t)
	put(t, root, "extension/textures/a.dds", "alt")
	put(t, root, "system/cfg/ppfilters/x.ini/ordner.txt", "hier steht ein Ordner im Weg")
	z := zipOf(t, "x.zip", map[string]string{"extension/textures/a.dds": "neu", "extension/textures/b.dds": "neu", "system/cfg/ppfilters/x.ini": "neu"})
	if _, _, err := Install(context.Background(), z, Options{Root: root, Splines: t.TempDir(), Replace: true}); err == nil {
		t.Fatal("Das hätte nicht klappen dürfen.")
	}
	if body(t, root, "extension/textures/a.dds") != "alt" || has(root, "extension/textures/b.dds") {
		t.Error("Nach dem Fehler ist nicht alles wie vorher.")
	}
}

func TestCarBringsNoFilter(t *testing.T) {
	root := gameDir(t)
	files := prefixed("content/cars/gtr/", car)
	files["system/cfg/ppfilters/vorschau.ini"] = "x"
	files["extension/weather/fremd/weather.lua"] = "x"
	d, _, err := Install(context.Background(), zipOf(t, "gtr.zip", files), Options{Root: root, Splines: t.TempDir()})
	if err != nil || summary(d) != "car:gtr:new" || has(root, "system/cfg/ppfilters/vorschau.ini") || has(root, "extension/weather") {
		t.Errorf("%v %v", d, err)
	}
}

func TestTwoVersionsInOneArchive(t *testing.T) {
	files := prefixed("Fassung Pure/", map[string]string{"system/cfg/ppfilters/wow.ini": "pure"})
	for k, v := range prefixed("Fassung Sol/", map[string]string{"system/cfg/ppfilters/wow.ini": "sol"}) {
		files[k] = v
	}
	root, z := gameDir(t), zipOf(t, "wow.zip", files)
	list, err := Inspect(context.Background(), z, root)
	if err != nil || len(list) != 2 || list[0].Key == list[1].Key || list[1].Name != "Filter wow (Fassung Sol)" {
		t.Fatalf("%+v %v", list, err)
	}
	d, _, err := Install(context.Background(), z, Options{Root: root, Splines: t.TempDir(), Replace: true, Only: map[string]bool{list[1].Key: true}})
	if err != nil || len(d) != 1 || body(t, root, "system/cfg/ppfilters/wow.ini") != "sol" {
		t.Errorf("%v %v", d, err)
	}
}

func TestPackageFromDownloadsAsks(t *testing.T) {
	root := gameDir(t)
	m := NewManager(func() string { return root }, t.TempDir(), t.TempDir(), func() {})
	files := map[string]string{"system/cfg/ppfilters/neu.ini": "x"}
	m.add(&Job{Title: "von selbst", file: zipOf(t, "neu.zip", files)}) // so meldet es die Überwachung des Ordners
	j := wait(t, m, "choose")
	if has(root, "system/cfg/ppfilters/neu.ini") || len(j.Found) != 1 {
		t.Fatal("Ohne Antwort darf nichts installiert werden.")
	}
	if err := m.Choose(j.ID, []string{j.Found[0].Key}); err != nil {
		t.Fatal(err)
	}
	wait(t, m, "done")
	if !has(root, "system/cfg/ppfilters/neu.ini") {
		t.Error("Der Filter fehlt.")
	}
	files = map[string]string{"system/cfg/ppfilters/zwei.ini": "x"}
	m.AddFile(zipOf(t, "zwei.zip", files), "auf der Seite geladen", false)
	for range 200 {
		if has(root, "system/cfg/ppfilters/zwei.ini") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("Ausdrücklich geladen, trotzdem nicht installiert.")
}
