package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"linkespur/internal/grafik"
	"linkespur/internal/server"
)

func TestRevertKeepsYourCar(t *testing.T) {
	a, _ := testApp(t, "")
	a.Revert() // ohne Server passiert nichts
	was := server.Defaults()
	was.Track, was.Car, was.Skin, was.Cars, was.Detail = "meine-map", "auto", "rot", []string{"zweites"}, "mid"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.mu.Lock()
	a.sess = &session{ladung: ladung{wish: was, settings: was}, ctx: ctx, cancel: cancel}
	a.mu.Unlock()
	change := func(f func(*server.Settings)) server.Settings {
		a.store.edit(func(c *Config) { c.Settings = was; c.Settings.Cars = slices.Clone(was.Cars); f(&c.Settings) })
		a.Revert()
		return a.store.get().Settings
	}
	if s := change(func(s *server.Settings) { s.Track, s.Layout, s.Density = "andere", "kurz", s.Density+1 }); !s.Same(was) || s.Car != "auto" {
		t.Errorf("Map zurück: %+v", s)
	}
	if s := change(func(s *server.Settings) {
		s.Track, s.Car, s.Skin, s.Cars, s.Detail = "andere", "zweites", "blau", []string{"auto"}, "low"
	}); !s.Same(was) || s.Car != "zweites" || s.Skin != "blau" || s.Detail != "low" {
		t.Errorf("Eigenes Auto vom Server: %+v", s)
	}
	if s := change(func(s *server.Settings) { s.Car, s.Cars = "fremd", nil }); !s.Same(was) || s.Car != "auto" || !slices.Equal(s.Garage(), []string{"auto", "zweites"}) {
		t.Errorf("Auto, das nicht auf dem Server steht: %+v", s)
	}
}

func TestTipps(t *testing.T) {
	a, data := testApp(t, "")
	root := a.root
	have := func() string {
		var out []string
		for _, x := range a.Bild().Tipps {
			if x.Da {
				out = append(out, x.ID)
			}
		}
		return strings.Join(out, " ")
	}
	if s := have(); s != "" {
		t.Errorf("Leerer Spielordner, trotzdem da: %s", s)
	}
	write(t, filepath.Join(root, "system/cfg/ppfilters/S_K_Y Free.ini"), "x")
	write(t, filepath.Join(root, "system/cfg/ppfilters/C13_AEGIS.ini"), "x")
	write(t, filepath.Join(root, "extension/weather/pureLCS/weather.lua"), "x")
	if s := have(); s != "pure c13 sky" {
		t.Errorf("Da ist: %s", s)
	}
	seen := map[string]bool{}
	for _, x := range tipps {
		if !strings.HasPrefix(x.url, "https://") || x.Text == "" || x.mark == "" || seen[x.ID] || x.Kind != "himmel" && x.Kind != "filter" {
			t.Errorf("%+v", x)
		}
		seen[x.ID] = true
		if err := a.openTipp(x.ID); err != nil {
			t.Error(x.ID, err)
		}
	}
	raw, _ := os.ReadFile(filepath.Join(data, "links.txt"))
	if n := strings.Count(string(raw), "https://"); n != len(tipps) {
		t.Errorf("%d Seiten geöffnet, gewollt %d", n, len(tipps))
	}
	if a.openTipp("fremd") == nil {
		t.Error("Unbekannte Adressen bleiben zu.")
	}
	// Was es nicht gibt, lässt sich nicht einstellen.
	docs := t.TempDir()
	t.Setenv("LINKESPUR_DOKUMENTE", docs)
	write(t, filepath.Join(docs, "Assetto Corsa/cfg/video.ini"), "[POST_PROCESS]\nENABLED=1\nFILTER=alt\n")
	w := grafik.Nichts()
	w.Filter, w.Himmel = "weg", "auch weg"
	if b, err := a.Paint(w); err != nil || b.Wahl.Filter != "" || b.Wahl.Himmel != "" || b.Regal.FilterAn != "alt" {
		t.Errorf("%+v %v", b.Wahl, err)
	}
	w.Filter = "C13_AEGIS"
	if b, err := a.Paint(w); err != nil || b.Wahl.Filter != "C13_AEGIS" || b.Regal.FilterAn != "C13_AEGIS" {
		t.Errorf("%+v %v", b.Wahl, err)
	}
	os.Remove(filepath.Join(root, "system/cfg/ppfilters/C13_AEGIS.ini"))
	if b := a.Bild(); b.Wahl.Filter != "" {
		t.Error("Ein gelöschter Filter steht noch in der Auswahl.")
	}
}
