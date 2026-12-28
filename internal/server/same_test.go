package server

import "testing"

func TestSameIgnoresOnlyWhatIsYourOwnBusiness(t *testing.T) {
	base := Defaults()
	base.Track, base.Car, base.Cars = "map", "a", []string{"b", "c"}
	copyOf := func(f func(*Settings)) Settings {
		s := base
		s.Cars = append([]string{}, base.Cars...)
		f(&s)
		return s
	}
	for name, s := range map[string]Settings{
		"nichts":              copyOf(func(*Settings) {}),
		"anderes Auto daraus": copyOf(func(s *Settings) { s.Car, s.Cars = "c", []string{"b", "a"} }),
		"andere Reihenfolge":  copyOf(func(s *Settings) { s.Cars = []string{"c", "b", "a"} }),
		"Lack und Launcher":   copyOf(func(s *Settings) { s.Skin, s.Detail, s.OwnBrowser = "rot", "low", !s.OwnBrowser }),
		"leer statt nichts":   copyOf(func(s *Settings) { s.TrafficCars, s.Maps, s.Tune = []string{}, []string{}, map[string]Tune{} }),
	} {
		if !base.Same(s) || !s.Same(base) {
			t.Errorf("%s: gilt fälschlich als geändert", name)
		}
	}
	for name, s := range map[string]Settings{
		"Map":          copyOf(func(s *Settings) { s.Track = "andere" }),
		"Layout":       copyOf(func(s *Settings) { s.Layout = "kurz" }),
		"ein Auto weg": copyOf(func(s *Settings) { s.Cars = []string{"b"} }),
		"Uhrzeit":      copyOf(func(s *Settings) { s.Minutes++ }),
		"Mitspieler":   copyOf(func(s *Settings) { s.People++ }),
		"Tuning":       copyOf(func(s *Settings) { s.Tune = map[string]Tune{"b": {Ballast: 50}} }),
		"Map-Liste":    copyOf(func(s *Settings) { s.Maps = []string{"map@"} }),
	} {
		if base.Same(s) || s.Same(base) {
			t.Errorf("%s: Änderung nicht bemerkt", name)
		}
	}
	if len(base.Cars) != 2 || base.Cars[0] != "b" {
		t.Error("Der Vergleich darf nichts umsortieren.")
	}
}
