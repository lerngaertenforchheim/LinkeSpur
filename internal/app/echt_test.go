package app

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/server"
)

// Diese Tests starten den echten AssettoServer. Sie laufen nur, wenn
// LINKESPUR_ECHT den Ordner einer fertigen Server-Software nennt und
// LINKESPUR_SPIELORDNER ein mit test/fakeac.py gebautes Spiel.
func echt(t *testing.T) (soft, root string) {
	soft, root = os.Getenv("LINKESPUR_ECHT"), os.Getenv("LINKESPUR_SPIELORDNER")
	if soft == "" || root == "" {
		t.Skip("LINKESPUR_ECHT und LINKESPUR_SPIELORDNER fehlen")
	}
	return soft, root
}

// boot schreibt die Einstellungen, startet den Server und wartet, bis er steht.
func boot(t *testing.T, soft, root, splines string, s server.Settings, port int) error {
	proc, _, err := boote(t, soft, root, splines, s, port)
	if proc != nil {
		proc.Stop()
	}
	return err
}

// boote lässt ihn laufen und nennt seinen Ordner.
func boote(t *testing.T, soft, root, splines string, s server.Settings, port int, before ...func(dir string)) (*server.Proc, string, error) {
	dir := filepath.Join(t.TempDir(), "server")
	if out, err := exec.Command("cp", "-al", soft, dir).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	for _, d := range []string{"cfg", "content", "cache", "logs"} { // sonst schreiben alle in dieselben Dateien
		os.RemoveAll(filepath.Join(dir, d))
	}
	lib, err := game.Scan(root, splines)
	if err != nil {
		t.Fatal(err)
	}
	s.Port, s.HTTPPort = port, port+1
	s.Normalize()
	p := server.MakePlan(s, lib)
	if !p.Ready {
		return nil, dir, fmt.Errorf("Plan: %v", p.Errors)
	}
	if err := server.Write(server.Lauf{Dir: dir, Root: root, Splines: splines, Settings: s, Plan: p, Lib: lib, Maps: server.Choice(s, lib), Admin: "geheimgeheim", Run: "test", Rcon: port + 2, Stiff: os.Getenv("LINKESPUR_OHNE") != ""}); err != nil {
		return nil, dir, err
	}
	for _, f := range before {
		f(dir)
	}
	proc := server.NewProc()
	if err := proc.Start(dir); err != nil {
		return nil, dir, err
	}
	for i := 0; i < 400; i++ {
		switch st, msg, _ := proc.State(); st {
		case server.Running:
			return proc, dir, nil
		case server.Failed:
			var last []string
			for _, l := range proc.Log(0) {
				last = append(last, l.Text)
			}
			return proc, dir, fmt.Errorf("%s\n%s", msg, strings.Join(last[max(0, len(last)-12):], "\n"))
		}
		time.Sleep(100 * time.Millisecond)
	}
	return proc, dir, fmt.Errorf("nach 40 Sekunden noch nicht bereit")
}

// TestBrokenAddonIsNamed: Startet der Server wegen unseres Zusatzes nicht, muss
// der Launcher das erkennen, sonst lässt er das Falsche weg.
func TestBrokenAddonIsNamed(t *testing.T) {
	soft, root := echt(t)
	good, err := os.ReadFile("../server/verkehr/LinkeSpurVerkehr.dll")
	if err != nil {
		t.Fatal(err)
	}
	for i, dll := range [][]byte{[]byte("kaputt"), good[:len(good)/2], nil, bytes.ReplaceAll(good, []byte("AiState"), []byte("AiStoto"))} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			s := server.Defaults()
			s.Track, s.Car, s.TrafficCount, s.People = "a7_kassel", "abarth500", 20, 2
			breakAddon := func(dir string) {
				f := filepath.Join(dir, "plugins", "LinkeSpurVerkehr", "LinkeSpurVerkehr.dll")
				if _, err := os.Stat(f); err != nil {
					t.Error(err)
				}
				if os.Remove(f); dll != nil {
					os.WriteFile(f, dll, 0o644)
				}
			}
			proc, _, err := boote(t, soft, root, "", s, 27000+10*i, breakAddon)
			if proc != nil {
				defer proc.Stop()
			}
			if err == nil {
				t.Fatal("läuft trotzdem")
			}
			if why, text := proc.Why(); why != server.Zusatz {
				t.Fatalf("%q %s\n%v", why, text, err)
			}
		})
	}
}

func workers(n int, f func(i int)) {
	var wg sync.WaitGroup
	gate := make(chan struct{}, 6)
	for i := 0; i < n; i++ {
		wg.Add(1)
		gate <- struct{}{}
		go func() { defer wg.Done(); defer func() { <-gate }(); f(i) }()
	}
	wg.Wait()
}

// Jede Linie der Sammlung laden und vom echten Server lesen lassen.
func TestRealServerTakesEveryCommunityLine(t *testing.T) {
	soft, root := echt(t)
	only := os.Getenv("LINKESPUR_NUR")
	workers(len(game.Sammlung), func(i int) {
		l := game.Sammlung[i]
		if len(l.Files) == 0 || only != "" && !strings.Contains(l.Name, only) {
			return
		}
		id := map[string]string{"Shutoko Revival Project": "shuto_revival_project_beta", "Nordschleife": "ks_nordschleife", "Project Kaido Irohazaka": "pk_irohazaka", "Sheikh Zayed Road": "sheikhzayed"}[l.Name]
		if id == "" {
			id = strings.ReplaceAll(strings.ToLower(l.Name), " ", "_")
		}
		mine := filepath.Join(t.TempDir(), strconv.Itoa(i))
		content := filepath.Join(mine, "content")
		os.MkdirAll(filepath.Join(content, "tracks", id, "ui"), 0o755)
		os.Symlink(filepath.Join(root, "content", "cars"), filepath.Join(content, "cars"))
		os.WriteFile(filepath.Join(content, "tracks", id, "ui", "ui_track.json"), []byte(`{"name":"`+l.Name+`","pitboxes":"40"}`), 0o644)
		os.MkdirAll(filepath.Join(mine, "system", "data"), 0o755)
		surf, _ := os.ReadFile(filepath.Join(root, "system", "data", "surfaces.ini"))
		os.WriteFile(filepath.Join(mine, "system", "data", "surfaces.ini"), surf, 0o644)
		a := &App{data: filepath.Join(mine, "daten"), splines: filepath.Join(mine, "daten", "traffic")}
		if err := a.fetchLine(context.Background(), mine, id, "", true, func(int64, int64) {}); err != nil {
			t.Errorf("%s: %v", l.Name, err)
			return
		}
		s := server.Defaults()
		s.Track, s.Car, s.Density = id, "abarth500", 4
		if err := boot(t, soft, mine, a.splines, s, 21000+i*10); err != nil {
			t.Errorf("%s: %v", l.Name, err)
			return
		}
		t.Logf("%s: gut, %d Orte", l.Name, len(game.Orte(a.splines, id)))
	})
}

// Zufällige Einstellungen dürfen nie dazu führen, dass der Server aussteigt.
func TestRealServerSurvivesAnySettings(t *testing.T) {
	soft, root := echt(t)
	lib, err := game.Scan(root, "")
	if err != nil {
		t.Fatal(err)
	}
	seed := time.Now().UnixNano()
	if v, err := strconv.ParseInt(os.Getenv("LINKESPUR_SAAT"), 10, 64); err == nil {
		seed = v
	}
	n := 60
	if v, err := strconv.Atoi(os.Getenv("LINKESPUR_ANZAHL")); err == nil {
		n = v
	}
	t.Log("LINKESPUR_SAAT =", seed)
	workers(n, func(i int) {
		r := rand.New(rand.NewSource(seed + int64(i)))
		s := zufall(r, lib)
		if err := boot(t, soft, root, "", s, 23000+i*10); err != nil {
			t.Errorf("Saat %d: %v\n%+v", seed+int64(i), err, s)
		}
	})
}

func zufall(r *rand.Rand, lib *game.Library) server.Settings {
	s := server.Defaults()
	yes := func() bool { return r.Intn(2) == 0 }
	s.Mode = []string{"traffic", "cruise", "race"}[r.Intn(3)]
	for {
		t := lib.Tracks[r.Intn(len(lib.Tracks))]
		l := t.Layouts[r.Intn(len(t.Layouts))]
		if s.Mode != "traffic" || l.Spline {
			s.Track, s.Layout = t.ID, l.ID
			break
		}
	}
	s.Name = []string{"Linke Spur", "Tom's Server; [A7] #1", "Nächtliche Fahrt – ohne Bremse", `"Zitat" & 100 % \ Ende`}[r.Intn(4)]
	s.Password = []string{"", "geheim123"}[r.Intn(2)]
	s.Welcome = []string{"", "Hallo zusammen, 'viel Spaß'"}[r.Intn(2)]
	s.People = 1 + r.Intn(12)
	s.Car = lib.Cars[r.Intn(len(lib.Cars))].ID
	s.Tune[s.Car] = server.Tune{Ballast: r.Intn(200), Restrictor: r.Intn(60)}
	for i := r.Intn(4); i > 0; i-- {
		s.Cars = append(s.Cars, lib.Cars[r.Intn(len(lib.Cars))].ID)
	}
	for k := range server.Weathers {
		if r.Intn(len(server.Weathers)) == 0 {
			s.Weather = k
		}
	}
	for _, f := range []struct {
		v      *int
		lo, hi int
	}{
		{&s.Density, 1, 4}, {&s.TrafficCount, 0, 120}, {&s.PerPlayer, 0, 60}, {&s.Speed, 30, 200}, {&s.LaneGap, 0, 60}, {&s.SpeedSpread, 0, 50},
		{&s.CornerSpeed, 30, 150}, {&s.Gap, 40, 300}, {&s.CrashStop, 0, 30}, {&s.Minutes, 0, 1439}, {&s.TimeSpeed, 0, 60}, {&s.Temp, -10, 45}, {&s.Wind, 0, 40},
		{&s.ABS, 0, 2}, {&s.TC, 0, 2}, {&s.Grip, 80, 100}, {&s.TyreWear, -1, 500}, {&s.Fuel, -1, 500}, {&s.Damage, 0, 100}, {&s.Slipstream, 0, 300},
		{&s.AFK, 0, 60}, {&s.Warmup, 0, 60}, {&s.Quali, 0, 120}, {&s.Laps, 1, 200}, {&s.RaceMinutes, 5, 240}, {&s.WaitTime, 10, 300}, {&s.OverTime, 30, 600},
		{&s.Reversed, 0, 32}, {&s.JumpStart, 0, 2}, {&s.SendRate, 10, 60}, {&s.LoadMinutes, 3, 30},
	} {
		*f.v = f.lo + r.Intn(f.hi-f.lo+1)
	}
	for _, b := range []*bool{&s.TwoWay, &s.RushHour, &s.DayLights, &s.Score, &s.TempAuto, &s.ExtPhysics, &s.Stability, &s.AutoClutch, &s.Blankets, &s.LagGuard,
		&s.RainPhysics, &s.NoAutoBrake, &s.WrongWay, &s.PitLimit, &s.NoTeleport, &s.Rescue, &s.Helper, &s.Headlights, &s.Mirror, &s.Votes, &s.ExtraLap, &s.OverPits, &s.Light, &s.Paint,
		&s.MapVote, &s.Games, &s.Drift, &s.Flash, &s.Strict, &s.RealTime, &s.WeatherWet, &s.ShareMods} {
		*b = yes()
	}
	s.WeatherEvery, s.MapEvery, s.LaneChange = r.Intn(3)*20, r.Intn(3)*30, r.Intn(3)
	for i := r.Intn(4); i > 0; i-- {
		t := lib.Tracks[r.Intn(len(lib.Tracks))]
		s.Maps = append(s.Maps, t.ID+"|"+t.Layouts[r.Intn(len(t.Layouts))].ID)
	}
	for i := r.Intn(3); i > 0; i-- {
		s.TrafficCars = append(s.TrafficCars, lib.Cars[r.Intn(len(lib.Cars))].ID)
	}
	s.RaceBy = []string{"laps", "time"}[r.Intn(2)]
	s.Contact = []string{"normal", "weich", "aus"}[r.Intn(3)]
	s.Cuts = []string{"egal", "runde", "gas"}[r.Intn(3)]
	return s
}
