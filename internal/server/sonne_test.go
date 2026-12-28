package server

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSun(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	write := func(path, body string) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(body), 0o644)
	}
	list := filepath.Join(root, "extension", "config", "data_track_params.ini")
	write(list, "[tokio]\r\nNAME=SRP\r\nLATITUDE=35.670479\r\nLONGITUDE=139.740921\r\nTIMEZONE=Asia/Tokyo\r\n\r\n[eifel]\r\nLATITUDE=50.3356\r\nLONGITUDE=6.9475\r\nTIMEZONE=Europe/Berlin\r\n")
	ui := func(track, body string) {
		write(filepath.Join(root, "content", "tracks", track, "ui", "a", "ui_track.json"), body)
	}
	ui("gunma", `{"geotags": ["lat", "lon"], "country": "Japan"}`)
	ui("polen", `{"geotags": ["52 25.054", "16 47.855"], "country": "Poland"}`)
	ui("insel", `{"geotags": ["33° 51′ 30″ S", "151.2 E"], "country": "Fantasy"}`)
	winter, summer := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC), time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	// Sonnenuntergang: Tokio 16:33 und 19:00, Eifel 16:33 und 21:47, Sydney 19:08 Uhr (ohne Sommerzeit)
	for _, c := range []struct {
		track    string
		day      time.Time
		from, to int
	}{{"tokio", winter, 15*60 + 35, 16*60 + 5}, {"tokio", summer, 18*60 + 5, 18*60 + 35}, {"eifel", winter, 15*60 + 10, 15*60 + 55}, {"eifel", summer, 20*60 + 40, 21*60 + 10},
		{"gunma", winter, 15*60 + 35, 16*60 + 5}, {"polen", winter, 14*60 + 20, 15*60 + 15}, {"insel", winter, 18*60 + 10, 18*60 + 45}, {"fremd", winter, 14*60 + 50, 15*60 + 45}} {
		s := Sun(root, dir, c.track, c.day)
		if n := s.At(7); n < c.from || n > c.to {
			t.Errorf("%s %s: %d:%02d", c.track, c.day.Month(), n/60, n%60)
		}
		last := 0
		for _, grad := range []float64{90, 20, 7, -1, -6, -90} {
			n := s.At(grad)
			if n < last || n < 12*60 || n > 1439 || grad == 90 && n > 14*60 || grad == -90 && n < 22*60 {
				t.Errorf("%s %s bei %v Grad: %d:%02d", c.track, c.day.Month(), grad, n/60, n%60)
			}
			last = n
		}
		if rise, set := s.Day(); rise < 4*60 || rise > 9*60 || set < 15*60 || set > 22*60 || s.At(0) < set-10 || s.At(0) > set+5 {
			t.Errorf("%s %s: Tag von %d bis %d Minuten", c.track, c.day.Month(), rise, set)
		}
	}
	for text, want := range map[string]float64{"50.3356": 50.3356, "-6,9": -6.9, "50.33° N": 50.33, "6.9 West": -6.9, "9.5 East": 9.5, "52 25.054": 52.41757, "50° 20′ 8″ S": -50.33556} {
		if v := degrees(text); math.Abs(v-want) > 1e-4 {
			t.Errorf("%q: %v", text, v)
		}
	}
	for name, o := range laender {
		if _, err := time.LoadLocation(o.Zone); err != nil || o.Lat == 0 || name != strings.ToLower(name) {
			t.Errorf("%s: %+v %v", name, o, err)
		}
	}
	// Eine Map, die in der Liste fehlt, wird genau einmal nachgetragen
	for range 2 {
		if err := addOrt(list, root, "insel"); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(list)
	if o, listed := findOrt(raw, root, "insel"); !listed || o.Zone != "Etc/GMT-10" || strings.Count(string(raw), "[insel]") != 1 || strings.Count(string(raw), "[tokio]") != 1 {
		t.Errorf("%+v %v\n%s", o, listed, raw)
	}
}
