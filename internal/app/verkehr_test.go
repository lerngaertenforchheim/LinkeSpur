package app

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/server"
)

// strasse sucht die Map für die Verkehrstests: eine nachgebaute oder mit
// LINKESPUR_LINIE eine Linie aus der Community.
func strasse(t *testing.T, root string) (r, splines, id, ai string) {
	name := os.Getenv("LINKESPUR_LINIE")
	if name == "" {
		return root, "", "a7_kassel", filepath.Join(root, "content", "tracks", "a7_kassel", "ai")
	}
	id = map[string]string{"Shutoko Revival Project": "shuto_revival_project_beta"}[name]
	if id == "" {
		id = strings.ReplaceAll(strings.ToLower(name), " ", "_")
	}
	mine := filepath.Join(t.TempDir(), "spiel")
	content := filepath.Join(mine, "content")
	os.MkdirAll(filepath.Join(content, "tracks", id, "ui"), 0o755)
	os.Symlink(filepath.Join(root, "content", "cars"), filepath.Join(content, "cars"))
	os.WriteFile(filepath.Join(content, "tracks", id, "ui", "ui_track.json"), []byte(`{"name":"`+name+`","pitboxes":"90"}`), 0o644)
	a := &App{data: filepath.Join(mine, "daten"), splines: filepath.Join(mine, "daten", "traffic")}
	if err := a.fetchLine(context.Background(), mine, id, "", true, func(int64, int64) {}); err != nil {
		t.Fatal(err)
	}
	f, ok := game.ImportedSpline(a.splines, id, "")
	if !ok {
		t.Fatal("keine Linie")
	}
	return mine, a.splines, id, f
}

// TestTrafficMoves lässt einen Fahrer durch den Verkehr des echten Servers
// fahren und prüft, ob Bots auf Lichthupe Platz machen, von selbst die Spur
// wechseln, dabei fließend fahren und niemanden rammen.
func TestTrafficMoves(t *testing.T) {
	soft, root := echt(t)
	for i, c := range []struct {
		name        string
		flash       bool
		change, kmh int
	}{{"lichthupe", true, 0, 135}, {"von selbst", false, 2, 80}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, splines, id, ai := strasse(t, root)
			s := server.Defaults()
			s.Track, s.Car, s.TrafficCount, s.Flash, s.LaneChange, s.LaneGap = id, "abarth500", 60, c.flash, c.change, 0
			s.TwoWay, s.OverPits, s.Light, s.SpeedSpread, s.People = false, true, false, 30, 2
			port, _ := strconv.Atoi(os.Getenv("LINKESPUR_PORT"))
			if port == 0 {
				port = 26000
			}
			port += i * 10
			os.Setenv("LINKESPUR_VERKEHR_LOG", "1")
			proc, dir, err := boote(t, soft, root, splines, s, port)
			if err != nil {
				t.Fatal(err)
			}
			defer proc.Stop()
			l, err := linien(ai)
			if err != nil || len(l) == 0 {
				t.Fatalf("Linien: %d %v", len(l), err)
			}
			r := neuesRaster(l)
			meine, _ := strconv.Atoi(os.Getenv("LINKESPUR_SPUR"))
			if os.Getenv("LINKESPUR_SPUR") == "" {
				for i := range l {
					if len(l[i]) > len(l[meine]) {
						meine = i
					}
				}
			}
			f, err := einsteigen(t, port, "Testfahrer", "abarth500")
			if err != nil {
				t.Fatal(err)
			}
			defer f.aussteigen()

			type bitte struct {
				auto byte
				ab   time.Time
				spur int
				quer float64
			}
			var offen *bitte
			nah, schritte, steht, tempo := 0, 0, 0, 0.0
			gut, schlecht := 0, 0
			gefragt := map[byte]time.Time{}
			start := time.Now()
			dauer := 45 * time.Second
			if n, _ := strconv.Atoi(os.Getenv("LINKESPUR_SEKUNDEN")); n > 0 {
				dauer = time.Duration(n) * time.Second
			}
			vonSpur := func(z bild) (int, float64) { sp, q, _ := r.naechste(z.ort); return sp, q }
			ende := time.Now().Add(dauer)
			for from := len(l[meine]) / 20; time.Now().Before(ende); {
				f.fahr(l[meine], from, float64(c.kmh), time.Until(ende), func(ort, richtung punkt) {
					f.mu.Lock()
					for _, list := range f.autos {
						if z := list[len(list)-1]; z.ort.minus(ort).lang() < 300 {
							nah++
							tempo += z.v.lang() * 3.6
							if z.v.lang() < 1 {
								steht++
							}
						}
					}
					schritte++
					f.mu.Unlock()
					if !c.flash {
						return
					}
					f.mu.Lock()
					defer f.mu.Unlock()
					if offen != nil {
						if time.Since(offen.ab) > 250*time.Millisecond {
							f.flag |= fernAus
						}
						list := f.autos[offen.auto]
						z := list[len(list)-1]
						sp, q := vonSpur(z)
						if z.ort.minus(ort).lang() > 250 { // neu gesetzt
							offen = nil
						} else if sp != offen.spur || math.Abs(q-offen.quer) > 0.6 {
							gut++
							offen = nil
						} else if time.Since(offen.ab) > 5*time.Second {
							schlecht++
							_, _, wo := r.naechste(z.ort)
							t.Logf("%d macht keinen Platz: Spur %d bei %.0f m, %.0f m vor mir, %.0f km/h, ich auf %d", offen.auto, sp, wo, z.ort.minus(ort).punktmal(richtung), z.v.lang()*3.6, func() int { i, _, _ := r.naechste(ort); return i }())
							offen = nil
						}
						return
					}
					f.flag |= fernAus
					if time.Since(start) < 3*time.Second {
						return
					}
					mein, _, _ := r.naechste(ort)
					best := 60.0
					for id, list := range f.autos {
						z := list[len(list)-1]
						d := z.ort.minus(ort)
						vorn := d.punktmal(richtung)
						if vorn < 12 || vorn > best || time.Since(gefragt[id]) < 8*time.Second {
							continue
						}
						if sp, q := vonSpur(z); sp == mein && math.Abs(q) < 0.6 && z.v.punktmal(richtung) > 0 {
							best = vorn
							offen = &bitte{id, time.Now(), sp, q}
						}
					}
					if os.Getenv("LINKESPUR_REDEN") == "2" && offen == nil {
						text := ""
						for id, list := range f.autos {
							z := list[len(list)-1]
							if d := z.ort.minus(ort); d.lang() < 150 {
								sp, q := vonSpur(z)
								text += fmt.Sprintf(" %d:%.0fm/%d/%.1f", id, d.punktmal(richtung), sp, q)
							}
						}
						t.Log(mein, text)
					}
					if offen != nil {
						gefragt[offen.auto] = time.Now()
						f.flag &^= fernAus
					}
				})
				from, offen = len(l[meine])/20, nil // am Ende der Spur geht es vorn weiter
			}
			f.mu.Lock()
			autos := map[byte][]bild{} // er hört noch weiter zu
			for id, list := range f.autos {
				autos[id] = slices.Clone(list)
			}
			f.mu.Unlock()

			// Auswerten: Spurwechsel, Sprünge, Abstände.
			wechsel, bilder := 0, 0
			sprung, quer, knick := []float64{}, 0.0, 0.0
			type wo struct {
				id byte
				z  bild
			}
			zeit := map[int][]wo{}
			for id, list := range autos {
				spur := -1
				for i := range list {
					z := &list[i]
					z.spur, z.quer, z.laengs = r.naechste(z.ort)
					bilder++
					zeit[int(z.t*4)] = append(zeit[int(z.t*4)], wo{id, *z})
					if math.Abs(z.quer) < 0.5 {
						if spur >= 0 && spur != z.spur && i > 0 && z.ort.minus(list[i-1].ort).lang() < 15 {
							wechsel++
						}
						spur = z.spur
					}
					if i == 0 {
						continue
					}
					dt := z.t - list[i-1].t
					if dt <= 0 || dt > 0.3 {
						continue
					}
					soll := list[i-1].ort.plus(z.v.plus(list[i-1].v).mal(dt / 2))
					d := z.ort.minus(soll).lang()
					if z.ort.minus(list[i-1].ort).lang() > 15 { // neu gesetzt
						spur = -1
						continue
					}
					sprung = append(sprung, d)
					if d > 0.5 {
						a, b := list[i-1], *z
						t.Logf("Sprung %.1f m: Bot %d bei t=%.2f (nach %.2f s), Spur %d/%.1f bei %.0f m → %d/%.1f bei %.0f m, %.0f → %.0f km/h, Blick %.0f → %.0f Grad, Höhe %.1f → %.1f", d, id, z.t, dt, a.spur, a.quer, a.laengs, b.spur, b.quer, b.laengs, a.v.lang()*3.6, b.v.lang()*3.6, a.dreh[0]*180/math.Pi, b.dreh[0]*180/math.Pi, a.ort[1], b.ort[1])
					}
					if v := z.v.lang(); v > 8 {
						// Schaut das Auto dahin, wohin es fährt?
						a := math.Atan2(z.v[2], z.v[0]) - math.Pi/2 - z.dreh[0]
						knick = math.Max(knick, math.Abs(math.Remainder(a, 2*math.Pi)))
						quer = math.Max(quer, math.Abs(math.Remainder(z.dreh[0]-list[i-1].dreh[0], 2*math.Pi))/dt)
					}
				}
			}
			sort.Float64s(sprung)
			eng, engGleich, paare := 0, 0, 0
			for _, list := range zeit {
				seen := map[byte]bool{}
				for i, a := range list {
					if seen[a.id] {
						continue
					}
					seen[a.id] = true
					for _, b := range list[i+1:] {
						// Hintereinander auf derselben Spur oder an einer Einfädelung?
						d := a.z.ort.minus(b.z.ort)
						if b.id == a.id || d.lang() > 12 || a.z.v.punktmal(b.z.v) < 0 {
							continue
						}
						paare++
						v := a.z.v.mal(1 / math.Max(1, a.z.v.lang()))
						if along := math.Abs(d.punktmal(v)); along < 3.6 && math.Sqrt(math.Max(0, d.punktmal(d)-along*along)) < 1.5 {
							eng++
							if a.z.spur == b.z.spur {
								engGleich++
							}
						}
					}
				}
			}
			t.Logf("im Schnitt %.1f Bots im Umkreis von 300 m, %.0f km/h, %.0f %% stehen", float64(nah)/float64(max(1, schritte)), tempo/float64(max(1, nah)), 100*float64(steht)/float64(max(1, nah)))
			n := len(sprung)
			if n == 0 {
				t.Fatal("keine Bots gesehen")
			}
			t.Logf("Spuren %d, Bots %d, Bilder %d, Spurwechsel %d, Lichthupe %d gut %d schlecht, Sprung mittel %.3f 99%% %.3f max %.3f m, Drehen max %.1f Grad/s, Blick neben Fahrt max %.1f Grad, eng %d (gleiche Spur %d) von %d",
				len(l), len(autos), bilder, wechsel, gut, schlecht, sprung[n/2], sprung[n*99/100], sprung[n-1], quer*180/math.Pi, knick*180/math.Pi, eng, engGleich, paare)
			text := ""
			for _, z := range proc.Log(0) {
				if strings.HasPrefix(z.Text, "Linke Spur") || z.Level == "ERR" || z.Level == "FTL" {
					text += "\n" + z.Text
				}
				if z.Level == "WRN" && strings.HasPrefix(z.Text, "Linke Spur") {
					t.Error("Fehler im Zusatz")
				}
			}
			if os.Getenv("LINKESPUR_REDEN") != "" {
				t.Log(text)
			}
			_ = dir
			if st, _, _ := proc.State(); st != server.Running {
				t.Error("Server ist weg")
			}
			if c.flash && len(l) > 1 && gut < 3*schlecht {
				t.Error("Bots machen zu selten Platz")
			}
			if c.change == 0 && !c.flash && wechsel > 0 || c.change > 0 && wechsel == 0 {
				t.Error("Spurwechsel:", wechsel)
			}
			if sprung[n*99/100] > 0.25 {
				t.Error("Bots ruckeln")
			}
		})
	}
}

// TestTrafficGivesWay setzt sich neben Bots, die gerade die Spur wechseln. Sie
// sollen hupen und in ihre Spur zurückgehen.
func TestTrafficGivesWay(t *testing.T) {
	soft, root := echt(t)
	root, splines, id, ai := strasse(t, root)
	s := server.Defaults()
	s.Track, s.Car, s.TrafficCount, s.Flash, s.LaneChange, s.TwoWay, s.OverPits, s.Light, s.People = id, "abarth500", 60, false, 2, false, true, false, 2
	port, _ := strconv.Atoi(os.Getenv("LINKESPUR_PORT"))
	if port == 0 {
		port = 26000
	}
	port += 30
	os.Setenv("LINKESPUR_VERKEHR_LOG", "1")
	proc, _, err := boote(t, soft, root, splines, s, port)
	if err != nil {
		t.Fatal(err)
	}
	defer proc.Stop()
	l, err := linien(ai)
	if err != nil || len(l) < 2 {
		t.Fatalf("Linien: %d %v", len(l), err)
	}
	r := neuesRaster(l)
	f, err := einsteigen(t, port, "Testfahrer", "abarth500")
	if err != nil {
		t.Fatal(err)
	}
	defer f.aussteigen()
	spur, seit := map[byte]int{}, map[byte]time.Time{} // wo jeder zuletzt ruhig fuhr
	var opfer byte
	var bis time.Time
	var seite, start float64
	zurueck, durch, gehupt := 0, 0, 0
	f.statt = func() (punkt, punkt, float64, bool) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if opfer != 0 {
			list := f.autos[opfer]
			z := list[len(list)-1]
			v := z.v.mal(1 / math.Max(1, z.v.lang()))
			sp, q, _ := r.naechste(z.ort)
			if time.Now().After(bis) {
				if sp == spur[opfer] && math.Abs(q) < 0.6 {
					zurueck++
				} else {
					durch++
				}
				for _, x := range list {
					if x.t > start && x.flag&hupe != 0 {
						gehupt++
						break
					}
				}
				delete(seit, opfer)
				opfer = 0
				return punkt{}, punkt{}, 0, false
			}
			// 2,4 Meter neben der alten Spur, auf der Seite, zu der es will.
			rechts := punkt{-v[2], 0, v[0]}
			return z.ort.plus(rechts.mal(seite * 2.4)), v, z.v.lang(), true
		}
		for id, list := range f.autos {
			z := list[len(list)-1]
			sp, q, _ := r.naechste(z.ort)
			if math.Abs(q) < 0.25 {
				if alt, ok := spur[id]; !ok || alt != sp {
					spur[id], seit[id] = sp, time.Now()
				} else if seit[id].IsZero() {
					seit[id] = time.Now()
				}
				continue
			}
			if sp == spur[id] && math.Abs(q) > 0.45 && math.Abs(q) < 1.2 && time.Since(seit[id]) > 3*time.Second && z.flag&(blinkLinks|blinkRecht) != 0 {
				opfer, bis, seite, start = id, time.Now().Add(4*time.Second), math.Copysign(1, q), z.t
				return punkt{}, punkt{}, 0, false
			}
		}
		return punkt{}, punkt{}, 0, false
	}
	ende := time.Now().Add(45 * time.Second)
	for time.Now().Before(ende) {
		f.fahr(l[0], len(l[0])/20, 75, time.Until(ende), nil)
	}
	t.Logf("daneben gesetzt: %d zurück, %d durchgezogen, %d gehupt", zurueck, durch, gehupt)
	for _, z := range proc.Log(0) {
		if os.Getenv("LINKESPUR_REDEN") != "" && strings.HasPrefix(z.Text, "Linke Spur") {
			t.Log(z.Text)
		}
	}
	if zurueck < 2*durch || zurueck == 0 || gehupt == 0 {
		t.Error("Bots weichen nicht zurück")
	}
}
