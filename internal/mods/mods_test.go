package mods

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, base, rel, body string) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func zipOf(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	keys := []string{}
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w, err := z.Create(k)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(files[k]))
	}
	z.Close()
	f.Close()
	return p
}

func gameDir(t *testing.T) string {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "content", "cars"), 0o755)
	os.MkdirAll(filepath.Join(root, "content", "tracks"), 0o755)
	return root
}

func summary(d []Done) string {
	var s []string
	for _, x := range d {
		s = append(s, x.Kind+":"+x.ID+":"+x.Result)
	}
	sort.Strings(s)
	return strings.Join(s, " ")
}

func has(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

var car = map[string]string{
	"ui/ui_car.json": `{"name":"Test"}`, "data.acd": "acd", "auto.kn5": "kn5", "collider.kn5": "c", "skins/rot/preview.jpg": "x",
}

func prefixed(p string, m map[string]string) map[string]string {
	o := map[string]string{}
	for k, v := range m {
		o[p+k] = v
	}
	return o
}

func TestInstallLayouts(t *testing.T) {
	for name, c := range map[string]struct {
		file  string
		files map[string]string
		want  string
		path  string
	}{
		"mit content":     {"mod.zip", prefixed("content/cars/gtr/", car), "car:gtr:new", "content/cars/gtr/data.acd"},
		"tief":            {"mod.zip", prefixed("Mein Mod v2/Dateien/Content/Cars/gtr/", car), "car:gtr:new", "content/cars/gtr/data.acd"},
		"nur Ordner":      {"mod.zip", prefixed("gtr/", car), "car:gtr:new", "content/cars/gtr/data.acd"},
		"ohne Ordner":     {"Nissan GTR v1.2.zip", car, "car:nissan_gtr:new", "content/cars/nissan_gtr/data.acd"},
		"Backslashes":     {"mod.zip", map[string]string{`content\cars\gtr\data.acd`: "a", `content\cars\gtr\ui\ui_car.json`: "{}"}, "car:gtr:new", "content/cars/gtr/data.acd"},
		"Map mit Layouts": {"map.zip", map[string]string{"shuto/ui/a/ui_track.json": "{}", "shuto/ui/b/ui_track.json": "{}", "shuto/shuto.kn5": "k", "shuto/models_a.ini": "m"}, "track:shuto:new", "content/tracks/shuto/ui/b/ui_track.json"},
	} {
		t.Run(name, func(t *testing.T) {
			root := gameDir(t)
			res, _, err := Install(context.Background(), zipOf(t, c.file, c.files), Options{Root: root, Splines: t.TempDir()})
			if err != nil || summary(res) != c.want {
				t.Fatalf("%v %v", summary(res), err)
			}
			if !has(root, c.path) {
				t.Fatal("Datei fehlt", c.path)
			}
			if ents, _ := os.ReadDir(filepath.Join(root, ".linkespur", "tmp")); len(ents) != 0 {
				t.Fatal("Zwischenordner nicht aufgeräumt")
			}
		})
	}
}

func TestExistingStaysAndReplaceKeepsBackup(t *testing.T) {
	root := gameDir(t)
	put(t, root, "content/cars/gtr/data.acd", "alt")
	z := zipOf(t, "m.zip", prefixed("content/cars/gtr/", car))
	res, _, err := Install(context.Background(), z, Options{Root: root})
	if err != nil || summary(res) != "car:gtr:exists" {
		t.Fatal(summary(res), err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "content/cars/gtr/data.acd")); string(b) != "alt" {
		t.Fatal("überschrieben")
	}
	res, _, err = Install(context.Background(), z, Options{Root: root, Replace: true})
	if err != nil || summary(res) != "car:gtr:replaced" {
		t.Fatal(summary(res), err)
	}
	baks, _ := filepath.Glob(filepath.Join(root, ".linkespur/sicherung/cars/gtr-*/data.acd"))
	if len(baks) != 1 {
		t.Fatal("keine Sicherung")
	}
}

func TestSkinsAreAddedOnly(t *testing.T) {
	root := gameDir(t)
	put(t, root, "content/cars/gtr/data.acd", "alt")
	put(t, root, "content/cars/gtr/skins/rot/preview.jpg", "alt")
	z := zipOf(t, "skins.zip", map[string]string{"content/cars/gtr/skins/rot/preview.jpg": "neu", "content/cars/gtr/skins/blau/preview.jpg": "neu"})
	res, _, err := Install(context.Background(), z, Options{Root: root})
	if err != nil || summary(res) != "car:gtr:added" {
		t.Fatal(summary(res), err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "content/cars/gtr/skins/rot/preview.jpg")); string(b) != "alt" {
		t.Fatal("Skin überschrieben")
	}
	if !has(root, "content/cars/gtr/skins/blau/preview.jpg") {
		t.Fatal("neuer Skin fehlt")
	}
}

func TestEvilArchives(t *testing.T) {
	root := gameDir(t)
	files := prefixed("content/cars/gtr/", car)
	files["content/cars/gtr/../../../../boese.txt"] = "x"
	files["content/cars/gtr/start.exe"] = "x"
	files["content/cars/gtr/x.lnk"] = "x"
	files["content/cars/gtr/c:evil"] = "x"
	files["content/cars/gtr/nul.txt"] = "x"
	res, skipped, err := Install(context.Background(), zipOf(t, "m.zip", files), Options{Root: root})
	if err != nil || summary(res) != "car:gtr:new" || skipped != 5 {
		t.Fatal(summary(res), skipped, err)
	}
	filepath.WalkDir(filepath.Dir(root), func(p string, d os.DirEntry, _ error) error {
		if d != nil && (d.Name() == "boese.txt" || strings.HasSuffix(p, ".exe") || strings.HasSuffix(p, ".lnk")) {
			t.Error("durchgerutscht:", p)
		}
		return nil
	})
	if _, _, err := Install(context.Background(), zipOf(t, "m.zip", map[string]string{"content/cars/../../x/data.acd": "x", "content/tracks/../y/y.kn5": "x"}), Options{Root: root}); !errors.Is(err, ErrNothing) {
		t.Fatal(err)
	}
	if _, _, err := Install(context.Background(), zipOf(t, "rechnung.zip", map[string]string{"rechnung.pdf": "x"}), Options{Root: root}); !errors.Is(err, ErrNothing) {
		t.Fatal(err)
	}
}

func TestSplines(t *testing.T) {
	spl := t.TempDir()
	root := gameDir(t)
	put(t, root, "content/tracks/shuto/shuto.kn5", "k")
	// Linie in einem unvollständigen Map-Ordner: ab in den Launcher, nicht ins Spiel
	for i := 0; i < 20; i++ {
		os.RemoveAll(spl)
		res, _, err := Install(context.Background(), zipOf(t, "ai.zip", map[string]string{"content/tracks/shuto/ptb/ai/fast_lane.aip": "linie", "content/tracks/shuto/lies.txt": "x"}), Options{Root: root, Splines: spl})
		if err != nil || !strings.Contains(summary(res), "spline:shuto@ptb:new") {
			t.Fatal(summary(res), err)
		}
		if has(root, "content/tracks/shuto/ptb/ai") || !has(spl, "shuto@ptb.aip") {
			t.Fatal("Linie am falschen Ort")
		}
	}
	// Lose Linie ohne Angabe
	res, _, err := Install(context.Background(), zipOf(t, "x.zip", map[string]string{"fast_lane.ai": "linie"}), Options{Root: root, Splines: spl})
	if err != nil || summary(res) != "spline::unassigned" {
		t.Fatal(summary(res), err)
	}
	if err := AssignSpline(spl, "shuto", "c1"); err != nil || !has(spl, "shuto@c1.ai") {
		t.Fatal(err)
	}
	// .aip mit Angabe zur Map
	var inner bytes.Buffer
	z := zip.NewWriter(&inner)
	w, _ := z.Create("config.yml")
	w.Write([]byte("Author: x\nTrack: 'murree'\n"))
	z.Close()
	res, _, err = Install(context.Background(), zipOf(t, "x.zip", map[string]string{"sub/murree_v2.aip": inner.String()}), Options{Root: root, Splines: spl})
	if err != nil || summary(res) != "spline:murree@:new" {
		t.Fatal(summary(res), err)
	}
}

func TestNestedAndConfig(t *testing.T) {
	root := gameDir(t)
	inner, _ := os.ReadFile(zipOf(t, "a.zip", prefixed("gtr/", car)))
	res, _, err := Install(context.Background(), zipOf(t, "paket.zip", map[string]string{"autos/gtr.zip": string(inner), "lies.txt": "x"}), Options{Root: root})
	if err != nil || summary(res) != "car:gtr:new" {
		t.Fatal(summary(res), err)
	}
	f := prefixed("content/tracks/map1/", map[string]string{"map1.kn5": "k", "ui/ui_track.json": "{}"})
	f["extension/config/tracks/map1.ini"] = "[x]"
	res, _, err = Install(context.Background(), zipOf(t, "m.zip", f), Options{Root: root})
	if err != nil || summary(res) != "config:CSP-Config:added track:map1:new" {
		t.Fatal(summary(res), err)
	}
	if !has(root, "extension/config/tracks/map1.ini") {
		t.Fatal("Config fehlt")
	}
}

func TestOnly(t *testing.T) {
	root := gameDir(t)
	f := prefixed("content/cars/gtr/", car)
	for k, v := range prefixed("content/cars/boese/", car) {
		f[k] = v
	}
	res, _, err := Install(context.Background(), zipOf(t, "m.zip", f), Options{Root: root, Only: map[string]bool{"car:gtr": true}})
	if err != nil || summary(res) != "car:gtr:new" || has(root, "content/cars/boese") {
		t.Fatal(summary(res), err)
	}
}

func TestSevenZipAndRar(t *testing.T) {
	src := t.TempDir()
	for k, v := range prefixed("content/cars/größe/", car) {
		put(t, src, k, v)
	}
	put(t, src, "content/cars/größe/gross.kn5", strings.Repeat("0123456789abcdef", 1<<16))
	for _, c := range [][]string{{"7z", "a", "-bso0", "-bsp0", "m.7z", "content"}, {"rar", "a", "-idq", "-r", "m.rar", "content"}, {"rar", "a", "-idq", "-r", "-m0", "-v400k", "teil.rar", "content"}} {
		if _, err := exec.LookPath(c[0]); err != nil {
			t.Log("übersprungen:", c[0])
			continue
		}
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Dir = src
		cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Logf("übersprungen %v: %s", c, out)
			continue
		}
		for _, a := range []string{"m.7z", "m.rar", "teil.part1.rar"} {
			p := filepath.Join(src, a)
			if _, err := os.Stat(p); err != nil {
				continue
			}
			root := gameDir(t)
			res, _, err := Install(context.Background(), p, Options{Root: root})
			if err != nil || summary(res) != "car:größe:new" {
				t.Fatal(a, summary(res), err)
			}
			b, _ := os.ReadFile(filepath.Join(root, "content/cars/größe/gross.kn5"))
			if len(b) != 1<<20 {
				t.Fatal(a, "Inhalt falsch", len(b))
			}
			t.Log("ok", a)
			if a == "teil.part1.rar" {
				os.Remove(filepath.Join(src, "teil.part2.rar"))
				if _, _, err := Install(context.Background(), p, Options{Root: gameDir(t)}); !errors.Is(err, ErrVolumes) {
					t.Fatal("fehlender Teil:", err)
				}
			}
			os.Remove(p)
		}
	}
}

func TestPackRoundtrip(t *testing.T) {
	root := gameDir(t)
	for k, v := range prefixed("content/cars/gtr/", car) {
		put(t, root, k, v)
	}
	out := t.TempDir()
	f, _, err := Pack(context.Background(), root, "car", "gtr", out, nil)
	if err != nil {
		t.Fatal(err)
	}
	f2, _, _ := Pack(context.Background(), root, "car", "gtr", out, nil)
	if f != f2 {
		t.Fatal("nicht wiederverwendet")
	}
	friend := gameDir(t)
	res, _, err := Install(context.Background(), f, Options{Root: friend, Only: map[string]bool{"car:gtr": true}})
	if err != nil || summary(res) != "car:gtr:new" || !has(friend, "content/cars/gtr/skins/rot/preview.jpg") {
		t.Fatal(summary(res), err)
	}
}

func TestWatcher(t *testing.T) {
	root, dl := gameDir(t), t.TempDir()
	old := zipOf(t, "alt.zip", prefixed("content/cars/alt/", car))
	raw, _ := os.ReadFile(old)
	os.WriteFile(filepath.Join(dl, "alt.zip"), raw, 0o644)
	m := NewManager(func() string { return root }, filepath.Join(t.TempDir(), "d"), t.TempDir(), nil)
	go m.Watch(dl, func() bool { return true })
	time.Sleep(300 * time.Millisecond)
	neu, _ := os.ReadFile(zipOf(t, "neu.zip", prefixed("content/cars/neu/", car)))
	pdf, _ := os.ReadFile(zipOf(t, "x.zip", map[string]string{"rechnung.pdf": "x"}))
	os.WriteFile(filepath.Join(dl, "neu.zip.crdownload"), neu[:100], 0o644)
	os.WriteFile(filepath.Join(dl, "rechnung.zip"), pdf, 0o644)
	time.Sleep(1700 * time.Millisecond)
	if v := m.View(); v.Active != 1 {
		t.Fatal("laufender Download nicht erkannt", v)
	}
	os.WriteFile(filepath.Join(dl, "neu.zip.crdownload"), neu, 0o644)
	os.Rename(filepath.Join(dl, "neu.zip.crdownload"), filepath.Join(dl, "neu.zip"))
	end := time.Now().Add(12 * time.Second)
	for time.Now().Before(end) {
		if v := m.View(); len(v.Jobs) > 0 && v.Jobs[0].State == "done" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	v := m.View()
	if len(v.Jobs) != 1 || v.Jobs[0].State != "done" || !has(root, "content/cars/neu/data.acd") || has(root, "content/cars/alt") {
		t.Fatalf("%+v", v)
	}
	if !has(dl, "neu.zip") {
		t.Fatal("Download des Nutzers gelöscht")
	}
}
