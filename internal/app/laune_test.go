package app

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"linkespur/internal/grafik"
	"linkespur/internal/server"
)

func TestMood(t *testing.T) {
	docs := t.TempDir()
	t.Setenv("LINKESPUR_DOKUMENTE", docs)
	write(t, filepath.Join(docs, "Assetto Corsa/cfg/video.ini"), "[VIDEO]\nWIDTH=1920\nHEIGHT=1080\n[CAMERA]\nMODE=DEFAULT\n")
	a, _ := testApp(t, `{"settings":{"weatherEvery":20,"realTime":true,"timeSpeed":6}}`)
	write(t, filepath.Join(a.root, "dwrite.dll"), "x")
	write(t, filepath.Join(a.root, "extension/config/data_manifest.ini"), "[VERSION]\nSHADERS_PATCH=0.3.1\nSHADERS_PATCH_BUILD=4302\n")
	seen := map[string]string{} // jede stellt etwas anderes ein
	for _, x := range a.Moods().List {
		v, err := a.Mood(x.ID)
		if err != nil {
			t.Fatal(err)
		}
		s := v.Settings
		if _, ok := server.Weathers[s.Weather]; !ok || s.Weather != x.Weather || s.Minutes != x.Minutes || s.RealTime || s.TimeSpeed != 0 || s.WeatherEvery != 0 {
			t.Errorf("%s: %+v", x.ID, s)
		}
		if v.Bild != nil || a.store.get().Grafik.Look != "" {
			t.Errorf("%s hat einen Look eingeschaltet, den keiner wollte", x.ID)
		}
		k := s.Weather + " " + strconv.Itoa(s.Minutes)
		if seen[k] != "" {
			t.Errorf("%s ist dasselbe wie %s", x.ID, seen[k])
		}
		seen[k] = x.ID
		if _, err := os.Stat(filepath.Join("web/himmel", x.ID+".jpg")); err != nil {
			t.Error(err)
		}
		if x.Look != "" && !slices.ContainsFunc(grafik.Looks, func(l grafik.Look) bool { return l.ID == x.Look }) {
			t.Errorf("%s: Look %s gibt es nicht", x.ID, x.Look)
		}
	}
	if _, err := a.Mood("quatsch"); err == nil {
		t.Error("Unbekannte Stimmung wurde angenommen")
	}
	if _, err := a.Paint(grafik.Wahl{Look: "kino", Staerke: 70, FSR: -1, FPS: -1}); err != nil {
		t.Fatal(err)
	}
	if v, err := a.Mood("gold"); err != nil || v.Bild == nil || v.Bild.Wahl.Look != "abend" || v.Bild.Wahl.Staerke != 70 {
		t.Errorf("Der Look geht nicht mit: %+v %v", v.Bild, err)
	}
	if _, err := a.Paint(grafik.Wahl{Look: grafik.Brutal, Staerke: 85, FSR: -1, FPS: -1}); err != nil {
		t.Fatal(err)
	}
	if v, err := a.Mood("nacht"); err != nil || v.Bild != nil || a.store.get().Grafik.Look != grafik.Brutal {
		t.Errorf("„Brutal“ muss bei jeder Stimmung bleiben: %+v %v", v.Bild, err)
	}
	if k := a.store.get().Grafik.Kamera; k.Wisch != 100 || k.Nass != "regen" {
		t.Errorf("Ohne Angabe gelten die normalen Werte: %+v", k)
	}
}

func TestPatchAb(t *testing.T) {
	for v, want := range map[string]bool{
		"": false, "?": false, "0.2.11": false, "0.2.12-preview900": false, "0.3.0-preview301": false,
		"0.3.0-preview302": true, "0.3.0-preview440": true, "0.3.0": true, "0.3.1": true, "0.4.0-preview1": true, "1.0": true,
	} {
		if patchAb(v, 0, 3, 0, 302) != want {
			t.Errorf("%q: %v", v, !want)
		}
	}
}

func TestSaetze(t *testing.T) {
	p := func(ids ...string) (out []grafik.Paket) {
		for _, id := range ids {
			out = append(out, grafik.Paket{ID: id, Name: id})
		}
		return
	}
	for _, x := range []struct {
		name           string
		himmel, filter []grafik.Paket
		patch          string
		pure, cevitee  string
	}{
		{"nichts da", p("base"), p("default"), "0.3.1", "fehlt Pure", "fehlt Pure LCS, CEVITEE"},
		{"nur Pure", p("base", "pureCtrl static", "pureCtrl dynamic"), p("pureCandy", "default"), "0.3.1", "pureCtrl static/pureCandy", "fehlt Pure LCS, CEVITEE"},
		{"Pure mit LCS", p("base", "pure", "pureLCS"), p("pureCandy", "pure_LCS"), "0.3.1", "pureLCS/pure_LCS", "fehlt CEVITEE"},
		{"LCS ohne eigenen Filter", p("pureLCS"), p("pureCandy"), "0.3.1", "pureLCS/", "fehlt CEVITEE"},
		{"alles da", p("pureLCS"), p("CEVITEE VR 1.04", "CEVITEE 1.04"), "0.3.0-preview440", "pureLCS/", "pureLCS/CEVITEE 1.04"},
		{"Patch zu alt", p("pureLCS"), p("cevitee"), "0.2.11", "pureLCS/", "fehlt Custom Shaders Patch 0.3"},
		{"kein Patch", nil, nil, "", "fehlt Pure", "fehlt Custom Shaders Patch 0.3, Pure LCS, CEVITEE"},
	} {
		show := func(s Satz) string {
			if len(s.Fehlt) > 0 {
				return "fehlt " + strings.Join(s.Fehlt, ", ")
			}
			return s.Himmel + "/" + s.Filter
		}
		s := saetze(grafik.Regal{Himmel: x.himmel, Filter: x.filter}, x.patch)
		if len(s) != 2 || show(s[0]) != x.pure || show(s[1]) != x.cevitee {
			t.Errorf("%s: %q und %q", x.name, show(s[0]), show(s[1]))
		}
	}
}
