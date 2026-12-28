package mods

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func patchOf(v string, extra map[string]string) map[string]string {
	m := map[string]string{"dwrite.dll": "dll " + v, "extension/config/data_manifest.ini": "[VERSION]\nSHADERS_PATCH=" + v + " ; so heißt sie\nSHADERS_PATCH_BUILD=1\n",
		"extension/config/general.ini": "gleich", "extension/lua/a.lua": "a " + v}
	maps.Copy(m, extra)
	return m
}

// stand ist der ganze Spielordner ohne den Arbeitsordner.
func stand(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			if rel == work {
				return filepath.SkipDir
			}
			return nil
		}
		raw, _ := os.ReadFile(p)
		b.WriteString(filepath.ToSlash(rel) + "=" + string(raw) + "\n")
		return nil
	})
	return b.String()
}

func TestPatchComesOnlyOnRequest(t *testing.T) {
	for _, pre := range []string{"", "lights-patch/"} {
		root, z := gameDir(t), zipOf(t, "patch.zip", prefixed(pre, patchOf("0.3.0-preview440", nil)))
		d, _, err := Install(context.Background(), z, Options{Root: root, Splines: t.TempDir()})
		if err != nil || summary(d) != "patch:0.3.0-preview440:exists" || has(root, "extension") || has(root, "dwrite.dll") {
			t.Errorf("%q: %v %v", pre, d, err)
		}
		list, err := Inspect(context.Background(), z, root)
		if err != nil || len(list) != 1 || list[0].Key != "patch:0.3.0-preview440" || list[0].Name != "Custom Shaders Patch 0.3.0-preview440" || list[0].Size == 0 {
			t.Errorf("%q: Vorschau %+v %v", pre, list, err)
		}
		d, _, err = Install(context.Background(), z, Options{Root: root, Splines: t.TempDir(), Replace: true, Only: map[string]bool{list[0].Key: true}})
		if err != nil || summary(d) != "patch:0.3.0-preview440:new" || body(t, root, "dwrite.dll") != "dll 0.3.0-preview440" {
			t.Errorf("%q: %v %v", pre, d, err)
		}
	}
	// Ohne die Datei mit der Fassung ist es nur ein halber Patch.
	z := zipOf(t, "halb.zip", map[string]string{"dwrite.dll": "x", "extension/lua/a.lua": "x"})
	root := gameDir(t)
	if _, _, err := Install(context.Background(), z, Options{Root: root, Splines: t.TempDir(), Replace: true}); !errors.Is(err, ErrNothing) || has(root, "dwrite.dll") {
		t.Errorf("halber Patch: %v", err)
	}
	if _, err := Inspect(context.Background(), z, root); !errors.Is(err, ErrNothing) {
		t.Errorf("halber Patch, Vorschau: %v", err)
	}
}

func TestPatchThereAndBack(t *testing.T) {
	root := gameDir(t)
	put(t, root, "content/cars/auto/data.acd", "x")
	put(t, root, "extension/config/tracks/loaded/meine.ini", "vom Spieler")
	leer := stand(t, root)
	in := func(v string, extra map[string]string) error {
		t.Helper()
		time.Sleep(2 * time.Millisecond)
		extra["liesmich.txt"], extra["system/cfg/x.ini"] = "raus", "raus"
		d, _, err := Install(context.Background(), zipOf(t, "p.zip", patchOf(v, extra)), Options{Root: root, Splines: t.TempDir(), Replace: true})
		if err == nil && (len(d) != 1 || patchDa(root) != v) {
			t.Fatalf("%s: %v, da ist %q", v, d, patchDa(root))
		}
		return err
	}
	if err := in("0.2.0", map[string]string{"extension/nur_alt.lua": "alt", "extension/../boese.txt": "x"}); err == nil || stand(t, root) != leer {
		t.Fatalf("Ein Pfad mit .. darf nicht durchgehen: %v", err)
	}
	if err := in("0.2.0", map[string]string{"extension/nur_alt.lua": "alt", "extension/geaendert.lua": "alt"}); err != nil {
		t.Fatal(err)
	}
	if has(root, "liesmich.txt") || has(root, "system/cfg/x.ini") {
		t.Error("Es kam mehr ins Spiel als der Patch.")
	}
	// So führt der Content Manager Buch.
	put(t, root, "extension/geaendert.lua", "vom Spieler geändert")
	put(t, root, "extension/daten.bin", "123")
	put(t, root, "extension/installed.log", "# von Hand\r\nversion: 0.2.0\r\nbuild: 1\r\ndirectory: lua\r\nfile: lua\\a.lua:abc:7:1\r\nfile: nur_alt.lua:abc:3:1\r\nfile: geaendert.lua:abc:3:1\r\nfile: ..\\content\\cars\\auto\\data.acd:abc:1:1\r\nchunk: 5\r\nfile: daten.bin:abc:3:1\r\n")
	alt := stand(t, root)
	if err := in("0.3.1", map[string]string{"extension/nur_neu.lua": "neu"}); err != nil {
		t.Fatal(err)
	}
	neu := stand(t, root)
	for f, da := range map[string]bool{"extension/nur_alt.lua": false, "extension/installed.log": false, "extension/geaendert.lua": true, "extension/daten.bin": true, "extension/nur_neu.lua": true,
		"extension/config/tracks/loaded/meine.ini": true, "content/cars/auto/data.acd": true} {
		if has(root, f) != da {
			t.Errorf("%s: da=%v", f, !da)
		}
	}
	for i, want := range []struct{ von, stand string }{{"0.2.0", alt}, {"0.3.1", neu}, {"0.2.0", alt}} {
		if v, ok := PatchVorher(root); !ok || v != want.von {
			t.Fatalf("%d: in der Sicherung liegt %q %v", i, v, ok)
		}
		time.Sleep(2 * time.Millisecond)
		if err := PatchZurueck(root); err != nil {
			t.Fatal(err)
		}
		if got := stand(t, root); got != want.stand {
			t.Fatalf("%d: zurück auf %s:\n%s\nerwartet\n%s", i, want.von, got, want.stand)
		}
		if d, _ := os.ReadDir(patchLager(root)); len(d) != 1 {
			t.Fatalf("%d: %d Sicherungen", i, len(d))
		}
	}
}

func TestPatchRemovesItselfAgain(t *testing.T) {
	root := gameDir(t)
	vorher := stand(t, root)
	if _, _, err := Install(context.Background(), zipOf(t, "p.zip", patchOf("0.3.1", nil)), Options{Root: root, Splines: t.TempDir(), Replace: true}); err != nil {
		t.Fatal(err)
	}
	if v, ok := PatchVorher(root); !ok || v != "" {
		t.Fatalf("%q %v", v, ok)
	}
	if err := PatchZurueck(root); err != nil || stand(t, root) != vorher {
		t.Fatalf("%v\n%s", err, stand(t, root))
	}
	if err := PatchZurueck(root); err != nil || patchDa(root) != "0.3.1" {
		t.Fatalf("wieder hin: %v", err)
	}
	if PatchZurueck(gameDir(t)) == nil {
		t.Error("Ohne Sicherung gibt es kein Zurück.")
	}
}

func TestPatchFailsAsAWhole(t *testing.T) {
	root := gameDir(t)
	for k, v := range patchOf("0.2.0", map[string]string{"extension/nur_alt.lua": "alt"}) {
		put(t, root, k, v)
	}
	put(t, root, "extension/installed.log", "version: 0.2.0\nfile: nur_alt.lua:abc:3:1\n")
	put(t, root, "extension/z/ordner.txt", "hier steht ein Ordner im Weg")
	vorher := stand(t, root)
	z := zipOf(t, "p.zip", patchOf("0.3.1", map[string]string{"extension/b.lua": "neu", "extension/z": "neu"}))
	o := Options{Root: root, Splines: t.TempDir(), Replace: true}
	if _, _, err := Install(context.Background(), z, o); err == nil || stand(t, root) != vorher {
		t.Fatalf("%v\n%s", err, stand(t, root))
	}
	if d, _ := os.ReadDir(patchLager(root)); len(d) != 0 {
		t.Errorf("Es bleibt eine leere Sicherung liegen: %v", d)
	}
	os.RemoveAll(filepath.Join(root, "extension", "z"))
	vorher = stand(t, root)
	n := 0
	o.Frei = func() error { // das Spiel startet, während entpackt wird
		if n++; n > 1 {
			return errors.New("Assetto Corsa läuft gerade")
		}
		return nil
	}
	if _, _, err := Install(context.Background(), z, o); err == nil || n != 2 || stand(t, root) != vorher {
		t.Fatalf("%v, gefragt: %d", err, n)
	}
}

func TestAddPatch(t *testing.T) {
	root := gameDir(t)
	m := NewManager(func() string { return root }, filepath.Join(t.TempDir(), "dl"), t.TempDir(), nil)
	falsch := zipOf(t, "p.zip", patchOf("0.3.1", nil))
	var url string
	get := func(_ context.Context, u, to string, p func(done, total int64)) error {
		url = u
		p(5, -1) // so meldet es der Download, wenn die Seite keine Größe nennt
		if j := m.View().Jobs[0]; j.Total != Fassungen[0].Size {
			t.Errorf("Größe %d", j.Total)
		}
		raw, _ := os.ReadFile(falsch)
		return os.WriteFile(to, raw, 0o644)
	}
	if m.AddPatch("9.9.9", get) == nil {
		t.Fatal("Unbekannte Fassung angenommen.")
	}
	if err := m.AddPatch("0.3.1", get); err != nil {
		t.Fatal(err)
	}
	j := wait(t, m, "error")
	if !strings.Contains(j.Text, "andere Datei") || has(root, "dwrite.dll") || url != "https://acstuff.club/patch/?get=0.3.1" {
		t.Errorf("%q von %s", j.Text, url)
	}
}

// Die echten Dateien vom Ersteller, wenn sie hier liegen.
func TestRealPatch(t *testing.T) {
	dir := os.Getenv("CSP_ZIPS")
	if dir == "" {
		t.Skip("CSP_ZIPS fehlt")
	}
	root := gameDir(t)
	m := NewManager(func() string { return root }, filepath.Join(t.TempDir(), "dl"), t.TempDir(), nil)
	get := func(_ context.Context, u, to string, _ func(done, total int64)) error {
		return os.Link(filepath.Join(dir, "csp-"+u[strings.LastIndex(u, "=")+1:]+".zip"), to)
	}
	for i, v := range []string{"0.2.11", "0.3.1", "0.2.11"} {
		at := time.Now()
		if i < 2 {
			if err := m.AddPatch(v, get); err != nil {
				t.Fatal(err)
			}
			for range 1500 {
				if j := m.View().Jobs[0]; j.State == "done" || j.State == "error" {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			if j := m.View().Jobs[0]; j.State != "done" {
				t.Fatalf("%+v", j)
			}
		} else if err := PatchZurueck(root); err != nil {
			t.Fatal(err)
		}
		if patchDa(root) != v {
			t.Fatalf("da ist %q statt %s", patchDa(root), v)
		}
		t.Log(v, time.Since(at).Round(time.Millisecond), len(stand(t, root))>>20, "MB")
	}
}
