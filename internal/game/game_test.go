package game

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLooseJSON(t *testing.T) {
	for name, raw := range map[string][]byte{
		"sauber":           []byte(`{"name":"Größe","bhp":"300"}`),
		"BOM":              []byte("\xef\xbb\xbf{\"name\":\"Größe\"}"),
		"Umbruch":          []byte("{\"name\":\"Größe\",\"description\":\"a\nb\tc\"}"),
		"Komma":            []byte(`{"name":"Größe","tags":["a","b",],}`),
		"Windows-1252":     []byte("{\"name\":\"Gr\xf6\xdfe\"}"),
		"ganz zerschossen": []byte(`{"name":"Größe", "x": ` + "\x00" + `{{{`),
	} {
		if got := str(parseLoose(raw), "name"); got != "Größe" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestScanTrackWithoutUI(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "content", "tracks", "leer"), 0o755)
	os.MkdirAll(filepath.Join(root, "content", "cars", "leer"), 0o755)
	// „alt“ ist ein Mod ohne ui-Ordner, „ohne-modell“ und „ohne-physik“ würden
	// das Spiel beim Laden abbrechen lassen.
	for _, f := range []string{"alt/data/car.ini", "alt/alt.kn5", "ohne-modell/data.acd", "ohne-modell/collider.kn5", "ohne-physik/ohne-physik.kn5", "ohne-physik/ui/ui_car.json"} {
		p := filepath.Join(root, "content", "cars", filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("{}"), 0o644)
	}
	lib, err := Scan(root, "")
	if err != nil || len(lib.Tracks) != 0 || len(lib.Cars) != 1 || lib.Cars[0].ID != "alt" || !slices.Equal(lib.Broken, []string{"ohne-modell", "ohne-physik"}) {
		t.Fatalf("%+v %v", lib, err)
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{"ks_bmw": true, "größe 2": true, "../x": false, "a/b": false, `a\b`: false, "": false, "x\nMODEL=y": false, "a.": false} {
		if ValidID(id) != want {
			t.Errorf("%q", id)
		}
	}
}

func TestLength(t *testing.T) {
	for in, want := range map[string]string{"5793": "5,8 km", "98000 m": "98 km", "20.832 km": "20,832 km", "20,832": "20,8 km", "3.7": "3,7 km", "": "", "lang": ""} {
		if got := length(in); got != want {
			t.Errorf("%q → %q statt %q", in, got, want)
		}
	}
}
