package grafik

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBigMapsAreSpared(t *testing.T) {
	w := neu(t, map[string]string{
		"video.ini":                          "[VIDEO]\nWIDTH=1920\n[CUBEMAP]\nSIZE=1024\nFACES_PER_FRAME=2\nFARPLANE=800\n[ASSETTOCORSA]\nWORLD_DETAIL=5\n",
		"extension/graphics_adjustments.ini": "[LODS]\nTRACK_DISTANCE_MULT=1.4\nTREES_DISTANCE_MULT=0.5 ; meins\n",
	})
	os.WriteFile(filepath.Join(w.root, "extension", "config", "smart_shadows.ini"), []byte("[BASIC]\nAUTOMATIC_SPLITS_DISTANCE=200 ; Distance\n"), 0o644)
	before := w.all()
	c := Nichts()
	c.Stufe = "schoen"
	schone := func(c Wahl, mb int64) {
		t.Helper()
		if err := w.g.Schone(c, w.root, mb<<20); err != nil {
			t.Fatal(err)
		}
	}
	steht := func(far, faces, detail, track, shadows string) {
		t.Helper()
		v, a := w.read("video.ini"), w.read("extension/graphics_adjustments.ini")
		value(t, v, "CUBEMAP", "FARPLANE", far)
		value(t, v, "CUBEMAP", "FACES_PER_FRAME", faces)
		value(t, v, "ASSETTOCORSA", "WORLD_DETAIL", detail)
		value(t, a, "LODS", "TRACK_DISTANCE_MULT", track)
		value(t, a, "LODS", "TREES_DISTANCE_MULT", "0.5") // lag schon darunter
		value(t, w.read("extension/smart_shadows.ini"), "BASIC", "AUTOMATIC_SPLITS_DISTANCE", shadows)
	}

	schone(c, 100) // kleine Map
	equal(t, before, w.all(), "bei einer kleinen Map")
	ohne := c
	ohne.OhneSchoner = true
	schone(ohne, 2000)
	equal(t, before, w.all(), "wenn der Spieler nicht will")
	schone(Nichts(), 2000)
	equal(t, before, w.all(), "wer die Grafik nicht dem Launcher gegeben hat")

	schone(c, 400)
	steht("600", "1", "4", "0.9", "160")
	if w.g.Look().Changed == 0 || !w.g.Look().Undo {
		t.Fatal("die gesenkten Werte fehlen auf der Seite")
	}
	schone(c, 1200) // nächste Map ist riesig
	steht("400", "1", "3", "0.75", "120")
	schone(c, 0) // Spiel zu
	equal(t, before, w.all(), "nach der Fahrt")

	// Was der Spieler währenddessen selbst ändert, bleibt.
	schone(c, 1200)
	p := filepath.Join(w.docs, "cfg", "video.ini")
	os.WriteFile(p, []byte(strings.Replace(w.read("video.ini"), "FARPLANE=400", "FARPLANE=1200", 1)), 0o644)
	schone(c, 0)
	value(t, w.read("video.ini"), "CUBEMAP", "FARPLANE", "1200")
	value(t, w.read("video.ini"), "ASSETTOCORSA", "WORLD_DETAIL", "5")
}

func TestUndoAlsoTakesBackTheMap(t *testing.T) {
	w := neu(t, map[string]string{"video.ini": "[VIDEO]\nWIDTH=1920\n[CUBEMAP]\nFARPLANE=1000\n"})
	before := w.all()
	c := Nichts()
	c.Stufe = "foto"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	level := w.all()
	if err := w.g.Schone(c, w.root, 1<<30); err != nil {
		t.Fatal(err)
	}
	value(t, w.read("video.ini"), "CUBEMAP", "FARPLANE", "400")
	if err := w.g.Schone(c, w.root, 0); err != nil {
		t.Fatal(err)
	}
	equal(t, level, w.all(), "zurück auf die Stufe")
	if err := w.g.Schone(c, w.root, 1<<30); err != nil {
		t.Fatal(err)
	}
	if err := w.g.Undo(w.root); err != nil {
		t.Fatal(err)
	}
	equal(t, before, w.all(), "nach dem Zurücknehmen")
}
