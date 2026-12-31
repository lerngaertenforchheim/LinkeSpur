package grafik

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"linkespur/internal/grafik/grafiktest"
)

func TestKartenReihe(t *testing.T) {
	for name, want := range map[string]int{
		"NVIDIA GeForce RTX 5090": 50, "NVIDIA GeForce RTX 5060 Ti": 50, "NVIDIA GeForce RTX 5070 Laptop GPU": 50,
		"NVIDIA GeForce RTX 4070 SUPER": 40, "NVIDIA GeForce RTX 3050": 30, "NVIDIA GeForce RTX 2060": 20,
		"NVIDIA GeForce GTX 1660": 0, "AMD Radeon RX 7800 XT": 0, "NVIDIA RTX 5000 Ada Generation": 0, "": 0,
	} {
		if got := (PC{GPU: name}).RTX(); got != want {
			t.Errorf("%q: %d statt %d", name, got, want)
		}
	}
}

func mitDLSS(t *testing.T, gpu string) (*welt, string) {
	w := neu(t, map[string]string{"video.ini": "[VIDEO]\nWIDTH=1920\nHEIGHT=1080\n[POST_PROCESS]\nENABLED=0\n"})
	os.WriteFile(filepath.Join(w.root, "extension", "config", "graphics_adjustments.ini"),
		[]byte("[FSR]\nACTIVE=0\nOLD_IMPLEMENTATION=7\nQUALITY2=0.77\nQUALITY_DLSS=0.67\n[NEURAL_RENDERING]\nACTIVE=0 ; Active\nDLSS_NR_DLL= ; Custom DLL\n"), 0o644)
	dll := filepath.Join(t.TempDir(), "Spiel mit DLSS 5", NeuralName)
	os.MkdirAll(filepath.Dir(dll), 0o755)
	os.WriteFile(dll, []byte("MZ"), 0o644)
	w.g.PC = func() PC { return PC{GPU: gpu} }
	w.g.Datei = func() string { return dll }
	return w, dll
}

const adjustIni = "extension/graphics_adjustments.ini"

func TestDLSS5(t *testing.T) {
	w, dll := mitDLSS(t, "NVIDIA GeForce RTX 5080")
	c := Nichts()
	c.DLSS = true
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(adjustIni), "NEURAL_RENDERING", "ACTIVE", "4")
	value(t, w.read(adjustIni), "NEURAL_RENDERING", "DLSS_NR_DLL", dll)
	value(t, w.read("extension/extra_fx.ini"), "BASIC", "ENABLED", "1")
	value(t, w.read("video.ini"), "POST_PROCESS", "ENABLED", "1")
	if err := w.g.Undo(w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(adjustIni), "NEURAL_RENDERING", "DLSS_NR_DLL", "")
	value(t, w.read("video.ini"), "POST_PROCESS", "ENABLED", "0")
}

// Ohne passende Karte oder ohne NVIDIAs Datei bleibt alles, wie es ist.
func TestDLSS5Nicht(t *testing.T) {
	for _, fall := range []string{"RTX 4090", "ohne Datei"} {
		w, _ := mitDLSS(t, "NVIDIA GeForce RTX 5080")
		if fall == "RTX 4090" {
			w.g.PC = func() PC { return PC{GPU: "NVIDIA GeForce RTX 4090"} }
		} else {
			w.g.Datei = func() string { return "" }
		}
		c := Nichts()
		c.DLSS = true
		if err := w.g.Apply(c, w.root); err != nil {
			t.Fatal(err)
		}
		if v, ok := lies([]byte(w.read(adjustIni))).get("NEURAL_RENDERING", "ACTIVE"); ok && v != "0" {
			t.Errorf("%s: DLSS 5 ist an", fall)
		}
	}
}

func TestHochrechnenMitDLSS(t *testing.T) {
	for gpu, art := range map[string]string{"NVIDIA GeForce RTX 3070": "3", "AMD Radeon RX 6700": "0"} {
		w, _ := mitDLSS(t, gpu)
		c := Nichts()
		c.Stufe, c.FSR = "schoen", 67
		if err := w.g.Apply(c, w.root); err != nil {
			t.Fatal(err)
		}
		value(t, w.read(adjustIni), "FSR", "OLD_IMPLEMENTATION", art)
		value(t, w.read(adjustIni), "FSR", "ACTIVE", "1")
	}
}

// Die nachgemachten Dateien haben keine Signatur, die Windows annimmt. Hier
// geht es nur darum, wer unterschrieben hat.
func ohneSiegel(t *testing.T) {
	alt := unversehrt
	unversehrt = func(string) bool { return true }
	t.Cleanup(func() { unversehrt = alt })
}

func TestFindNeural(t *testing.T) {
	ohneSiegel(t)
	top := t.TempDir()
	lege := func(p string) string {
		p = filepath.Join(top, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := grafiktest.DLL(p, "NVIDIA Corporation"); err != nil {
			t.Fatal(err)
		}
		return p
	}
	lege("leer/anderes.dll")
	lege("spiele/assettocorsa/content/nvngx_dlssnr.dll")    // Inhalte werden nicht durchsucht
	os.MkdirAll(filepath.Join(top, "spiele", "Alt"), 0o755) // nachgemacht: wird übergangen
	grafiktest.DLL(filepath.Join(top, "spiele", "Alt", NeuralName), "Irgendwer", "NVIDIA Corporation")
	want := lege("spiele/Rennen/Engine/Plugins/Runtime/Nvidia/DLSS/Binaries/NVNGX_DLSSNR.dll")
	bald := time.Now().Add(time.Minute)
	if got := FindNeural([]string{filepath.Join(top, "fehlt"), filepath.Join(top, "leer"), filepath.Join(top, "spiele")}, bald); got != want {
		t.Fatalf("%q statt %q", got, want)
	}
	if got := FindNeural([]string{top}, time.Now().Add(-time.Second)); got != "" {
		t.Fatal("Frist vorbei:", got)
	}
}

// Nur NVIDIAs eigene Unterschrift zählt, nicht ein mitgelegtes Zertifikat.
func TestUnterschrift(t *testing.T) {
	ohneSiegel(t)
	dir := t.TempDir()
	for _, f := range []struct {
		name, signer string
		bag          []string
		original     bool
	}{
		{"echt", "NVIDIA Corporation", []string{"Irgendeine Stelle"}, true},
		{"fremd", "Irgendwer", nil, false},
		{"untergeschoben", "Irgendwer", []string{"NVIDIA Corporation"}, false},
		{"ohne", "", nil, false},
	} {
		p := filepath.Join(dir, f.name+".dll")
		if err := grafiktest.DLL(p, f.signer, f.bag...); err != nil {
			t.Fatal(err)
		}
		if got := Original(p); got != f.original {
			t.Error(f.name, "gilt als Original:", got)
		}
	}
	os.WriteFile(filepath.Join(dir, "kaputt.dll"), []byte("MZ"), 0o644)
	if Original(filepath.Join(dir, "kaputt.dll")) || Original(filepath.Join(dir, "fehlt.dll")) {
		t.Error("kaputt oder fehlend gilt als Original")
	}
}
