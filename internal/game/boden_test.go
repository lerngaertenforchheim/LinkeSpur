package game

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

type netz struct {
	name   string
	x0, x1 float32
	y      float32
	z0, z1 float32
}

// modell baut ein kleines kn5: ein Knoten mit flachen Rechtecken darin.
func modell(netze ...netz) []byte {
	var b bytes.Buffer
	w := func(v ...any) {
		for _, x := range v {
			binary.Write(&b, binary.LittleEndian, x)
		}
	}
	str := func(s string) { w(int32(len(s))); b.WriteString(s) }
	b.WriteString("sc6969")
	w(int32(6), int32(0))
	w(int32(1), int32(1)) // eine Textur
	str("a.dds")
	w(int32(100000))
	b.Write(make([]byte, 100000))
	w(int32(1)) // ein Material
	str("m")
	str("ksPerPixel")
	w(uint16(0), int32(0), int32(1))
	str("ksAmbient")
	b.Write(make([]byte, 40))
	w(int32(1))
	str("txDiffuse")
	w(int32(0))
	str("a.dds")
	w(int32(1)) // Wurzel
	str("wurzel")
	w(int32(len(netze)), true)
	w([16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1})
	for _, n := range netze {
		w(int32(2))
		str(n.name)
		w(int32(0), true, [3]bool{true, true, false}, int32(4))
		for _, p := range [][3]float32{{n.x0, n.y, n.z0}, {n.x1, n.y, n.z0}, {n.x1, n.y, n.z1}, {n.x0, n.y, n.z1}} {
			w(p, [8]float32{})
		}
		w(int32(6), []uint16{0, 1, 2, 0, 2, 3})
		b.Write(make([]byte, 33))
	}
	return b.Bytes()
}

// gerade ist eine Spur entlang der x-Achse, alle 2 m ein Punkt.
func gerade(version int32, y float32) []byte {
	var b bytes.Buffer
	w := func(v ...any) {
		for _, x := range v {
			binary.Write(&b, binary.LittleEndian, x)
		}
	}
	w(version, int32(101))
	if version == 7 {
		w(int32(0), int32(0))
	}
	for i := range 101 {
		w(float32(i*2), y, float32(0), float32(0), int32(i))
	}
	return b.Bytes()
}

func hoehen(t *testing.T, raw []byte) []float64 {
	t.Helper()
	s, err := openSpur(raw)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]float64, s.n)
	for i := range out {
		_, y, _ := s.pos(i)
		out[i] = float64(y)
	}
	return out
}

func strecke(t *testing.T, files map[string][]byte) (root string) {
	t.Helper()
	root = t.TempDir()
	for name, raw := range files {
		p := filepath.Join(root, "content", filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func liegt(t *testing.T, was string, got []float64, want float64) {
	t.Helper()
	for i, y := range got {
		if math.Abs(y-want) > 0.001 {
			t.Fatalf("%s: Punkt %d liegt auf %.3f statt %.3f", was, i, y, want)
		}
	}
}

// Straße auf 10 m, darüber eine Brücke, eine Wand und ein reines Bild-Netz,
// dazu eine Lücke in der Straße.
var welt = modell(
	netz{"1ROAD_a", -10, 80, 10, -5, 5},
	netz{"1ROAD_b", 100, 210, 10, -5, 5},
	netz{"1ROAD_bruecke", 20, 60, 16, -5, 5},
	netz{"1WALL_kante", -10, 210, 10.8, -5, 5},
	netz{"road_nur_bild", -10, 210, 11, -5, 5},
)

func TestLinieAufDieStrasse(t *testing.T) {
	root := strecke(t, map[string][]byte{"tracks/a/a.kn5": welt})
	for _, version := range []int32{7, -1} {
		for _, y := range []float32{10, 9.2, 7, 11.3, 10.5} {
			f := filepath.Join(t.TempDir(), "fast_lane.ai")
			os.WriteFile(f, gerade(version, y), 0o644)
			ok, err := Lift(root, "a", "", []string{f})
			if !ok || err != nil {
				t.Fatalf("Fassung %d auf %.1f: %v %v", version, y, ok, err)
			}
			raw, _ := os.ReadFile(f)
			liegt(t, "gehoben", hoehen(t, raw), 10+RideHeight)
		}
	}
}

func TestLinieAlsPaket(t *testing.T) {
	root := strecke(t, map[string][]byte{
		"tracks/b/strasse.kn5":   modell(netz{"1ROAD", -10, 210, 4, -5, 5}),
		"tracks/b/models_l1.ini": []byte("[MODEL_0]\nFILE=strasse.kn5\nPOSITION=0,6,0\n"),
	})
	f := filepath.Join(t.TempDir(), "fast_lane.aip")
	if err := PackLine(f, []Strich{{"fast_lane.ai", gerade(7, 10)}, {"fast_lane2.ai", gerade(-1, 9)}}, []byte("Author: x\n")); err != nil {
		t.Fatal(err)
	}
	if ok, err := Lift(root, "b", "l1", []string{f}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	raw, _ := os.ReadFile(f)
	spuren, config, err := ReadLine(f, raw)
	if err != nil || len(spuren) != 2 || string(config) != "Author: x\n" {
		t.Fatal(len(spuren), string(config), err)
	}
	for _, s := range spuren {
		liegt(t, s.Name, hoehen(t, s.Raw), 10+RideHeight)
	}
	if _, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw))); err != nil {
		t.Fatal(err)
	}
}

// Ohne lesbare Straße bleibt alles, wie es ist, und nichts stürzt ab.
func TestLinieOhneStrasse(t *testing.T) {
	kaputt := [][]byte{nil, []byte("sc6969"), welt[:len(welt)/2], welt[:len(welt)-7], []byte("sc6969\x06\x00\x00\x00\x00\x00\x00\x00\xff\xff\xff\x7f")}
	for i := 40; i < 400; i += 3 { // verdrehte Bytes
		c := bytes.Clone(welt)
		if at := len(c) - i; at > 0 {
			c[at] ^= 0xff
		}
		kaputt = append(kaputt, c)
	}
	for i, k := range kaputt {
		root := strecke(t, map[string][]byte{"tracks/a/a.kn5": k})
		f := filepath.Join(t.TempDir(), "fast_lane.ai")
		os.WriteFile(f, gerade(7, 10), 0o644)
		if _, err := Lift(root, "a", "", []string{f}); err != nil {
			t.Fatal(i, err)
		}
		if i < 3 {
			raw, _ := os.ReadFile(f)
			liegt(t, "unverändert", hoehen(t, raw), 10)
		}
	}
}

func TestAutoHoehe(t *testing.T) {
	root := strecke(t, map[string][]byte{
		"cars/c/data/suspensions.ini": []byte("[FRONT]\nBASEY=-0.15 ; Mitte\n[REAR]\nBASEY=-0.17\n"),
		"cars/c/data/tyres.ini":       []byte("[FRONT]\nRADIUS=0.33\n[REAR]\nRADIUS=0.35\n"),
	})
	if h := CarHeight(root, "c"); math.Abs(h-0.5) > 0.001 {
		t.Fatal(h)
	}
	if h := CarHeight(root, "fehlt"); h != 0 {
		t.Fatal(h)
	}
}

func TestMapSize(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "content", "tracks", "gross")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "models_lang.ini"), []byte("[MODEL_0]\nFILE=a.kn5\n[MODEL_1]\nFILE=b.kn5\n[MODEL_2]\nFILE=fehlt.kn5\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.kn5"), make([]byte, 100), 0o644)
	os.WriteFile(filepath.Join(dir, "b.kn5"), make([]byte, 20), 0o644)
	os.WriteFile(filepath.Join(dir, "gross.kn5"), make([]byte, 7), 0o644)
	for _, x := range []struct {
		track, layout string
		want          int64
	}{{"gross", "lang", 120}, {"gross", "", 7}, {"gross", "weg", 7}, {"fehlt", "", 0}, {"..", "", 0}, {"gross", "../x", 0}} {
		if got := MapGroesse(root, x.track, x.layout); got != x.want {
			t.Errorf("%s/%s: %d statt %d", x.track, x.layout, got, x.want)
		}
	}
}
