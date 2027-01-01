package grafik

import (
	"slices"
	"strings"
	"testing"
)

func TestOptikWeiss(t *testing.T) {
	w := neu(t, map[string]string{video: "[POST_PROCESS]\nENABLED=1\nFILTER=__pure_gamma\n"})
	w.regal() // Himmel „sol“ ist an, der Filter braucht aber Pure
	o := w.g.Optik(Nichts(), w.root)
	if o.Himmel != "sol" || o.Filter != "__pure_gamma" || !strings.Contains(o.Weiss, "braucht Pure") {
		t.Fatalf("%+v", o)
	}
	if err := w.g.Apply(o.Heil(Nichts()), w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(video), "POST_PROCESS", "FILTER", "default")
	if o = w.g.Optik(Nichts(), w.root); o.Weiss != "" || o.FilterName != "Standard" {
		t.Fatalf("nach dem Reparieren: %+v", o)
	}
	// Mit Pure-Himmel ist der Filter richtig.
	c := Nichts()
	c.Himmel, c.Filter = "pure", "__pure_gamma"
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	if o = w.g.Optik(c, w.root); o.Weiss != "" || o.HimmelName != "Pure Gamma" {
		t.Fatalf("mit Pure: %+v", o)
	}
}

func TestOptikHimmelFehlt(t *testing.T) {
	w := neu(t, map[string]string{video: "[POST_PROCESS]\nENABLED=1\n", weather: "[BASIC]\nIMPLEMENTATION=pure\n"})
	o := w.g.Optik(Nichts(), w.root)
	if !strings.Contains(o.Weiss, "liegt nicht im Spielordner") || o.Heil(Nichts()).Himmel != "base" {
		t.Fatalf("%+v", o)
	}
}

func TestUebernahme(t *testing.T) {
	w := neu(t, map[string]string{video: "[POST_PROCESS]\nENABLED=1\nFILTER=default\n"})
	w.regal()
	r := w.g.Regal(w.root)
	host := Optik{Himmel: "pure", HimmelName: "Pure Gamma", Filter: "__PURE_GAMMA", Look: "echt"}
	c, fehlt := Uebernahme(Nichts(), host, r, true)
	if c.Himmel != "pure" || c.Filter != "__pure_gamma" || c.Look != "echt" || len(fehlt) != 0 {
		t.Fatalf("%+v %v", c, fehlt)
	}
	// Ohne Pure und ohne den Filter: nichts, was weiß macht.
	r.Himmel = slices.DeleteFunc(r.Himmel, func(p Paket) bool { return p.ID == "pure" })
	c, fehlt = Uebernahme(Nichts(), host, r, false)
	if c.Himmel != "" || c.Filter != "default" || c.Look != "" || len(fehlt) != 2 {
		t.Fatalf("%+v %v", c, fehlt)
	}
}
