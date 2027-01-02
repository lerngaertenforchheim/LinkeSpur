package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"linkespur/internal/game"
)

func lib(pits int, spline bool, cars int) *game.Library {
	l := &game.Library{Tracks: []game.Track{{ID: "map", Layouts: []game.Layout{{Pits: pits, Spline: spline}}}}}
	for i := 0; i < cars; i++ {
		l.Cars = append(l.Cars, game.Car{ID: fmt.Sprint("auto", i), Skins: []string{"a", "b"}})
	}
	l.Cars = append(l.Cars, game.Car{ID: "traffic_x", Traffic: true, Skins: []string{"a"}})
	return l
}

func TestPlanNeverExceedsPits(t *testing.T) {
	for _, pits := range []int{0, 1, 2, 5, 12, 24, 60, 200, 400} {
		for cars := 1; cars < 40; cars += 3 {
			for _, people := range []int{1, 4, 12, 32} {
				for d := 1; d <= 4; d++ {
					l := lib(pits, true, cars)
					s := Defaults()
					s.Track, s.People, s.Density = "map", people, d
					for i := 0; i < cars; i++ {
						s.Cars = append(s.Cars, fmt.Sprint("auto", i))
					}
					s.Normalize()
					p := MakePlan(s, l)
					limit := maxSlots
					if pits > 0 {
						limit = min(limit, pits)
					}
					n := len(entries(s, p, l))
					if p.Players+p.Traffic > limit || n != p.Players+p.Traffic || p.Players < 1 {
						t.Fatalf("Boxen %d Autos %d Leute %d Dichte %d: %+v, Liste %d", pits, cars, people, d, p, n)
					}
					if cars <= limit && people <= limit && p.Players < people {
						t.Fatalf("zu wenig Plätze: Boxen %d Autos %d Leute %d: %+v", pits, cars, people, p)
					}
					if !p.Ready { // zu viele Autos sind kein Grund mehr, nicht zu starten
						t.Fatalf("Ready falsch: %+v", p)
					}
				}
			}
		}
	}
}

func TestNormalizeAndConfigAreSafe(t *testing.T) {
	s := Settings{Name: "Böse\r\nADMIN_PASSWORD=x;[SERVER]", Password: "a b\n;c", Mode: "x", Weather: "x", Cars: []string{"../x", "ok", "ok"}, Minutes: -30, Port: 80, HTTPPort: 9600}
	s.Normalize()
	if strings.ContainsAny(s.Name+s.Password, "\r\n;[]") || s.Mode != "traffic" || s.Weather != "Clear" || len(s.Cars) != 1 || s.Minutes != 1410 || s.Port == s.HTTPPort {
		t.Fatalf("%+v", s)
	}
	if c := serverCfg(s, Plan{Players: 3, Traffic: 4}, "geheim"); !strings.Contains(c, "MAX_CLIENTS=7\r\n") || strings.Count(c, "ADMIN_PASSWORD=geheim\r\n") != 1 || !strings.Contains(c, "SUN_ANGLE=168.00") {
		t.Fatal(c)
	}
}

func TestReadsServerLines(t *testing.T) {
	p := NewProc()
	p.status = Starting
	var got string
	p.OnChat = func(slot int, n, text string) { got += fmt.Sprintf("%d %s: %s;", slot, n, text) }
	p.OnLap = func(n string, ms, cuts int) { got += fmt.Sprintf("%s %d ms %d;", n, ms, cuts) }
	p.line("[12:00:01 INF] CHAT: Max (Der Echte) (3): Bestleistung: 12.340 Punkte")
	p.line("[12:00:02 INF] CHAT: Max (0): Map 3: Shuto")
	p.line("[12:00:03 INF] Lap completed by Jörg (2), 1 cuts, laptime 07:03.4560")
	if got != "3 Max (Der Echte): Bestleistung: 12.340 Punkte;0 Max: Map 3: Shuto;Jörg (2) 423456 ms 1;" {
		t.Fatal(got)
	}
	p.line("[12:00:04 INF] Cached AI spline not found. Generating cache...")
	if !strings.Contains(p.Doing(), "nur beim ersten Mal") {
		t.Fatal(p.Doing())
	}
	p.line("[12:00:05 INF] Server startup completed in 312ms")
	if st, _, _ := p.State(); st != Running || p.Doing() != "" {
		t.Fatal(st, p.Doing())
	}
}

// Unter Windows schreibt der Server in der Zeichentabelle der Eingabeaufforderung.
func TestReadsOldWindowsLetters(t *testing.T) {
	if runtime.GOOS != "windows" {
		if got := readable([]byte("J\x94rg f\x84hrt \xcd\xcd")); got != "Jörg fährt ══" {
			t.Fatal(got)
		}
	}
	if got := readable([]byte("Jörg ═══ 東京")); got != "Jörg ═══ 東京" {
		t.Fatal(got)
	}
	p := NewProc()
	bar := strings.Repeat("\xcd", 80)
	for _, raw := range []string{"[12:00:01 INF] AssettoServer 0.0.55", bar, "There is already a server running on the same ports.", bar} {
		p.line(readable([]byte(raw)))
	}
	if runtime.GOOS != "windows" && (len(p.fatal) != 1 || p.inBox) {
		t.Fatalf("%q", p.fatal)
	}
}

func fakeDir(t *testing.T, script string) string {
	if runtime.GOOS == "windows" {
		t.Skip("braucht ein Shell-Skript")
	}
	dir := t.TempDir()
	if err := os.WriteFile(Exe(dir), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestKnowsWhyItDied(t *testing.T) {
	box := func(s string) string {
		return "echo " + strings.Repeat("═", 60) + "; echo '" + s + "'; echo " + strings.Repeat("═", 60) + "; exit 1"
	}
	for script, want := range map[string]struct {
		why  Grund
		text string
	}{
		box("There is already a server running on the same ports."):                                                         {Belegt, "belegt"},
		box("No AI splines found. Please put"):                                                                              {Linie, "Traffic-Linie"},
		"echo 'Server startup completed'; echo 'Fatal error. System.AccessViolationException: Attempted to read'; exit 134": {Speicher, "beschädigt"},
		"echo 'Failed to load the dll from hostpolicy'; exit 131":                                                           {Software, "unvollständig"},
		"exit 3": {Unklar, "exit status 3"},
	} {
		p := NewProc()
		if err := p.Start(fakeDir(t, script)); err != nil {
			t.Fatal(err)
		}
		<-p.Done()
		if why, text := p.Why(); why != want.why || !strings.Contains(text, want.text) {
			t.Errorf("%q: %q %q", script, why, text)
		}
	}
	p := NewProc()
	if err := p.Start(t.TempDir()); err == nil {
		t.Fatal("fehlendes Programm startet")
	}
	if why, text := p.Why(); why != Software || !strings.Contains(text, "verschwunden") {
		t.Fatal(why, text)
	}
	<-p.Done() // darf nicht hängen
}

func TestStopIsClean(t *testing.T) {
	dir := fakeDir(t, "trap 'echo sauber > ende; exit 0' INT\necho 'Server startup completed'\necho \"$http_proxy\" > netz\nwhile :; do sleep 0.1; done")
	p := NewProc()
	p.Proxy = "http://127.0.0.1:5"
	if err := p.Start(dir); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if st, _, _ := p.State(); st == Running {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	p.Stop()
	if st, msg, _ := p.State(); st != Stopped || msg != "" {
		t.Fatal(st, msg)
	}
	end, _ := os.ReadFile(filepath.Join(dir, "ende"))
	net, _ := os.ReadFile(filepath.Join(dir, "netz"))
	if string(end) != "sauber\n" || string(net) != "http://127.0.0.1:5\n" {
		t.Fatalf("%q %q", end, net)
	}
}

// Eine halb geschriebene Zwischendatei darf keinen weiteren Start überleben.
func TestHalfWrittenCacheGoes(t *testing.T) {
	dir := t.TempDir()
	put := func(name string, n int) {
		os.MkdirAll(filepath.Join(dir, "cache"), 0o755)
		os.WriteFile(filepath.Join(dir, "cache", name), make([]byte, n), 0o644)
	}
	left := func() string {
		l, _ := filepath.Glob(filepath.Join(dir, "cache", "*.aic"))
		for i := range l {
			l[i] = filepath.Base(l[i])
		}
		return strings.Join(l, " ")
	}
	put("a.aic", 100)
	if Swept(dir); left() != "" {
		t.Fatal(left())
	}
	put("a.aic", 100)
	Proven(dir)
	put("b.aic", 5)
	if Swept(dir); left() != "a.aic" {
		t.Fatal(left())
	}
	put("a.aic", 60)
	if Swept(dir); left() != "" {
		t.Fatal(left())
	}
}

// Bricht der Download ab, geht es dort weiter, wo er stehen geblieben ist.
func TestDownloadResumes(t *testing.T) {
	pause = time.Millisecond
	defer func() { pause = time.Second }()
	body := []byte(strings.Repeat("0123456789", 50000))
	n, tag := 0, `"eins"`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		if r.URL.Path == "/weg" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", tag)
		if r.URL.Path == "/neu" && n == 2 { // die Datei hat sich inzwischen geändert
			tag = `"zwei"`
			w.Header().Set("ETag", tag)
			body = []byte(strings.Repeat("abcdefghij", 50000))
		}
		if n < 3 {
			w = &shortWriter{ResponseWriter: w, left: 200000}
		}
		http.ServeContent(w, r, "x", time.Time{}, bytes.NewReader(body))
	}))
	defer srv.Close()
	for _, p := range []string{"/x", "/neu"} {
		n = 0
		to := filepath.Join(t.TempDir(), "x")
		if err := Download(context.Background(), srv.URL+p, to, nil); err != nil {
			t.Fatal(p, err)
		}
		if got, _ := os.ReadFile(to); !bytes.Equal(got, body) || n != 3 {
			t.Fatal(p, len(got), n)
		}
	}
	n = 0
	if err := Download(context.Background(), srv.URL+"/weg", filepath.Join(t.TempDir(), "x"), nil); err == nil || n != 1 {
		t.Fatal("404 wird wiederholt", n, err)
	}
}

type shortWriter struct {
	http.ResponseWriter
	left int
}

func (s *shortWriter) Write(b []byte) (int, error) {
	if len(b) > s.left {
		s.ResponseWriter.Write(b[:s.left])
		s.ResponseWriter.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	s.left -= len(b)
	return s.ResponseWriter.Write(b)
}

func TestFallsBackInsteadOfFailing(t *testing.T) {
	l := lib(6, false, 9)
	s := Defaults()
	s.Track = "map"
	for i := range 9 {
		s.Cars = append(s.Cars, fmt.Sprint("auto", i))
	}
	s.Normalize()
	p := MakePlan(s, l)
	if !p.Ready || !p.NoLine || p.Traffic != 0 || p.Players != 6 || len(p.Errors) != 0 || len(p.Hints) < 2 {
		t.Fatalf("%+v", p)
	}
	if c := extraCfg(s, p, extra{rcon: 1}); !strings.Contains(c, "EnableAi: false") || strings.Contains(c, "AiParams") {
		t.Fatal(c)
	}
}

func TestChoice(t *testing.T) {
	l := &game.Library{}
	for i := range 20 {
		l.Tracks = append(l.Tracks, game.Track{ID: fmt.Sprint("m", i), Layouts: []game.Layout{{ID: "a", Name: "A", Pits: 10}, {ID: "b", Name: "B", Pits: 10, Spline: i%2 == 0}}})
	}
	s := Defaults()
	c := Choice(s, l)
	if len(c) != 10 || c[3] != (Wahl{4, "m6", "b", "B"}) {
		t.Fatalf("%+v", c)
	}
	s.Maps = []string{"m1|a", "m1|a", "../x|", "weg|", "m2"}
	s.Normalize()
	if c = Choice(s, l); len(c) != 1 || c[0] != (Wahl{1, "m1", "a", "A"}) {
		t.Fatalf("%+v %q", c, s.Maps)
	}
	s.Mode, s.Maps = "cruise", nil
	if c = Choice(s, l); len(c) != 12 || c[0].Layout != "a" {
		t.Fatalf("%+v", c)
	}
}

func TestGasStaysOn(t *testing.T) {
	s := Defaults()
	s.Track, s.Cars = "map", []string{"auto0"}
	has := func(want ...string) {
		t.Helper()
		c := serverCfg(s, Plan{Players: 2}, "geheim") + cspExtra(s, nil, nil)
		for _, w := range want {
			if !strings.Contains(c, w+"\r\n") {
				t.Errorf("%s fehlt in\n%s", w, c)
			}
		}
	}
	s.Normalize()
	has("TRACK=csp/2651/../D/../map", "RACE_GAS_PENALTY_DISABLED=1", "ALLOWED_TYRES_OUT=-1", "AUTOCLUTCH_ALLOWED=1", "FUEL_RATE=0", "AWAKE_IN_PITS = 2")
	s.Mode = "race"
	has("RACE_GAS_PENALTY_DISABLED=1", "ALLOWED_TYRES_OUT=3", "FUEL_RATE=100", "TYRE_WEAR_RATE=100", "LAPS=5", "TIME=0")
	s.Cuts, s.RaceBy, s.Fuel, s.ExtPhysics = "gas", "time", 200, false
	has("RACE_GAS_PENALTY_DISABLED=0", "LAPS=0", "TIME=20", "FUEL_RATE=200", "TRACK=map")
	s.Cuts, s.Quali, s.Warmup = "egal", 0, 0
	has("ALLOWED_TYRES_OUT=-1", "RACE_GAS_PENALTY_DISABLED=1", "NAME=Warmfahren")

	// Wer bis 1.3 die Fahrhilfen aus hatte, behält das, aber die Kupplung greift wieder.
	old := Defaults()
	old.FromOld(map[string]json.RawMessage{"assists": json.RawMessage("false")})
	if old.ABS != 1 || old.TC != 1 || old.Stability || !old.AutoClutch {
		t.Fatalf("%+v", old)
	}
}

func TestOwnSkinComesFirst(t *testing.T) {
	l := lib(0, true, 2)
	s := Defaults()
	s.Mode, s.Track, s.Car, s.Skin, s.Cars, s.People = "cruise", "map", "auto1", "b", []string{"auto0"}, 4
	s.Tune = map[string]Tune{"auto1": {Ballast: 40, Restrictor: 500}, "../x": {Ballast: 1}, "auto0": {}}
	s.Normalize()
	if len(s.Tune) != 1 || s.Tune["auto1"].Restrictor != 100 {
		t.Fatal(s.Tune)
	}
	e := entries(s, MakePlan(s, l), l)
	if e[0].Model != "auto1" || e[0].Skin != "b" || e[0].Tune.Ballast != 40 || e[1].Tune.Ballast != 0 {
		t.Fatalf("%+v", e)
	}
	skins := ""
	for _, x := range e {
		if x.Model == "auto1" {
			skins += x.Skin
		}
	}
	if !strings.HasPrefix(skins, "ba") {
		t.Fatal(skins)
	}
}

func lua(t *testing.T, args ...string) {
	t.Helper()
	bin, err := exec.LookPath("luajit")
	if err != nil {
		t.Skip("luajit fehlt")
	}
	if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
}

func TestHelperScript(t *testing.T) {
	for _, x := range [][2]string{{"traffic", "aus"}, {"race", "aus"}, {"traffic", "normal"}} {
		s := Defaults()
		s.Mode, s.Contact, s.MapVote = x[0], x[1], true
		f := filepath.Join(t.TempDir(), "helfer.lua")
		if err := os.WriteFile(f, helperScript(s, map[string]int{"eigenes_auto": 3000}, []game.Ort{{Name: "Position 1", Group: "Parkplatz", X: 100, Y: 5, Z: 200, Head: 90}, {Name: "Position 2", Group: "Parkplatz", X: 110, Y: 5, Z: 200, Head: 90}}), 0o644); err != nil {
			t.Fatal(err)
		}
		lua(t, "testdata/helfer_test.lua", f, x[0], x[1])
	}
}

func TestScoreScript(t *testing.T) {
	// Die Regeln wie ab Werk, dann: nur die Kombi, gar nichts, ein einziges Leben
	kombi, nichts, eins := Defaults(), Defaults(), Defaults()
	kombi.CrashCost, nichts.NoPenalties, eins.Lives = "kombi", true, 1
	var files []string
	for _, s := range []Settings{Defaults(), kombi, nichts, eins} {
		files = append(files, filepath.Join(t.TempDir(), "punkte.lua"))
		if err := os.WriteFile(files[len(files)-1], pointsScript(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lua(t, append([]string{"testdata/punkte_test.lua"}, files...)...)
}

func TestPenalties(t *testing.T) {
	s := Defaults()
	s.Mode, s.Cuts, s.JumpStart, s.WrongWay = "race", "gas", 2, false
	cfg := serverCfg(s, Plan{}, "geheimgeheim")
	for _, line := range []string{"ALLOWED_TYRES_OUT=3", "RACE_GAS_PENALTY_DISABLED=0", "START_RULE=2"} {
		if !strings.Contains(cfg, line+"\r\n") && !strings.Contains(cfg, line+"\n") {
			t.Error("mit Strafen fehlt", line)
		}
	}
	if strings.Contains(cspExtra(s, nil, nil), "ALLOW_WRONG_WAY") {
		t.Error("Umdrehen ist im Rennen ohne „Alle Strafen aus“ nicht erlaubt")
	}
	s.NoPenalties = true
	cfg = serverCfg(s, Plan{}, "geheimgeheim")
	for _, line := range []string{"ALLOWED_TYRES_OUT=-1", "RACE_GAS_PENALTY_DISABLED=1", "START_RULE=0"} {
		if !strings.Contains(cfg, line+"\r\n") && !strings.Contains(cfg, line+"\n") {
			t.Error("ohne Strafen fehlt", line)
		}
	}
	if !strings.Contains(cspExtra(s, nil, nil), "ALLOW_WRONG_WAY = 1") {
		t.Error("Umdrehen bleibt bestraft")
	}
	if rules := strings.Join(Rules(s), ", "); !strings.Contains(rules, "keine Strafen") || strings.Contains(rules, "Abkürzen") {
		t.Error(rules)
	}
}

func TestGamesScript(t *testing.T) { lua(t, "testdata/spiele_test.lua", "spiele.lua") }

func TestRadarScript(t *testing.T) { lua(t, "testdata/radar_test.lua", "radar.lua") }

func TestCurveScript(t *testing.T) { lua(t, "testdata/kurven_test.lua", "kurven.lua") }

func TestRainScript(t *testing.T) { lua(t, "testdata/regen_test.lua", "regen.lua") }

func TestRaceScript(t *testing.T) {
	lua(t, "testdata/rennen_test.lua", "rennen.lua")
	s := Defaults()
	s.Mode, s.Laps = "race", 7
	extra := cspExtra(s, nil, nil)
	if !strings.Contains(extra, "rennen.lua") || !strings.HasPrefix(string(raceScript(s)), "local RUNDEN = 7\n") {
		t.Fatal(extra)
	}
	s.RaceBy = "time"
	if !strings.HasPrefix(string(raceScript(s)), "local RUNDEN = 0\n") {
		t.Fatal("auf Zeit gibt es kein Rundenziel")
	}
	s.Mode = "traffic"
	if strings.Contains(cspExtra(s, nil, nil), "rennen.lua") {
		t.Fatal("die Rennanzeige gehört nur ins Rennen")
	}
}

func TestCurveDisplayIsASwitch(t *testing.T) {
	s := Defaults()
	for _, on := range []bool{true, false} {
		s.Kurven = on
		if got := strings.Contains(cspExtra(s, nil, nil), "kurven.lua"); got != on {
			t.Fatal(on, got)
		}
	}
}

// Den Regen-Überzug bekommt jeder Server: das Wetter lässt sich live ändern.
func TestRainScriptComesAlong(t *testing.T) {
	for _, mode := range []string{"traffic", "race"} {
		s := Defaults()
		s.Mode = mode
		if !strings.Contains(cspExtra(s, nil, nil), "regen.lua") {
			t.Fatal(mode)
		}
	}
}

// Das Radar kommt nur vom Server, wenn es eingeschaltet ist.
func TestRadarIsASwitch(t *testing.T) {
	s := Defaults()
	for _, on := range []bool{true, false} {
		s.Radar = on
		if got := strings.Contains(cspExtra(s, nil, nil), "radar.lua"); got != on {
			t.Fatal(on, got)
		}
	}
}

func TestExplainKnowsGermanWindows(t *testing.T) {
	for msg, want := range map[string]string{
		"There is already a server running on the same ports.":                                                                   "schon belegt",
		"Normalerweise darf jede Socketadresse (Protokoll, Netzwerkadresse oder Anschluss) nur jeweils einmal verwendet werden.": "schon belegt",
		"Der Zugriff auf einen Socket war aufgrund der Zugriffsrechte des Sockets unzulässig.":                                   "Windows hält",
		"An attempt was made to access a socket in a way forbidden by its access permissions.":                                   "Windows hält",
		"Etwas ganz anderes": "ausgestiegen: Etwas ganz anderes",
	} {
		if _, got := explain([]string{msg}, nil, nil); !strings.Contains(got, want) {
			t.Error(msg, "→", got)
		}
	}
}

// Jedes Verkehrsauto bekommt seine eigene Höhe, sonst steckt es im Boden.
func TestBotsDoNotSink(t *testing.T) {
	s := Defaults()
	s.Mode = "traffic"
	p := Plan{Players: 2, Traffic: 3}
	c := extraCfg(s, p, extra{rides: map[string]float64{"laster": 1.1, "klein": 0.42}})
	for _, want := range []string{"CarSpecificOverrides:\r\n", "- Model: 'klein'\r\n    SplineHeightOffsetMeters: -0.080", "- Model: 'laster'\r\n    SplineHeightOffsetMeters: 0.600"} {
		if !strings.Contains(strings.ReplaceAll(c, "\r\n", "\n"), strings.ReplaceAll(want, "\r\n", "\n")) {
			t.Fatalf("%q fehlt:\n%s", want, c)
		}
	}
	s.BotHeight = 10
	c = strings.ReplaceAll(extraCfg(s, p, extra{rides: map[string]float64{"laster": 1.1}}), "\r\n", "\n")
	if !strings.Contains(c, "  SplineHeightOffsetMeters: 0.100\n") || !strings.Contains(c, "    SplineHeightOffsetMeters: 0.700") {
		t.Fatal(c)
	}
}

// Beim Freund: Nach „Server stoppen“ liefert der Launcher weiter. Dasselbe Paket
// wird fortgesetzt, ein neu gepacktes von vorn geholt, ein anderes abgelehnt.
func TestDownloadFromFriend(t *testing.T) {
	pause, patience = time.Millisecond, 100*time.Millisecond
	defer func() { pause, patience = time.Second, 3*time.Minute }()
	body := []byte(strings.Repeat("0123456789", 50000))
	n, name, data := 0, "car-m3-aaaa.zip", body
	var ranged []bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		ranged = append(ranged, r.Header.Get("Range") != "")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		if n == 1 { // der Spielserver kennt keine Fortsetzung und wird mittendrin gestoppt
			w.Header().Set("Content-Length", fmt.Sprint(len(body)))
			w.Write(body[:200000])
			return
		}
		http.ServeContent(w, r, "x", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()
	get := func() ([]byte, error) {
		n, ranged = 0, nil
		to := filepath.Join(t.TempDir(), "x")
		err := DownloadDirect(context.Background(), srv.URL, to, nil)
		got, _ := os.ReadFile(to)
		return got, err
	}

	if got, err := get(); err != nil || !bytes.Equal(got, body) || n != 2 || !ranged[1] {
		t.Fatal("nicht fortgesetzt", len(got), n, err)
	}

	// Inzwischen neu gepackt: gleiche Sache, anderer Inhalt
	was := srv.Config.Handler
	change := func(to string, content []byte) {
		srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if n == 1 {
				name, data = to, content
			}
			was.ServeHTTP(w, r)
		})
		name, data = "car-m3-aaaa.zip", body
	}
	other := []byte(strings.Repeat("abcdefghij", 60000))
	change("car-m3-bbbb.zip", other)
	if got, err := get(); err != nil || !bytes.Equal(got, other) || n != 3 {
		t.Fatal("altes und neues gemischt", len(got), n, err)
	}

	change("track-eifel-cccc.zip", other)
	if _, err := get(); err == nil || !strings.Contains(err.Error(), "etwas anderes") {
		t.Fatal("andere Datei angenommen", err)
	}

	// Kommt gar nichts mehr, ist irgendwann Schluss
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		http.Error(w, "weg", http.StatusServiceUnavailable)
	})
	began := time.Now()
	if _, err := get(); err == nil || n < 3 || time.Since(began) > 10*time.Second {
		t.Fatal("gibt nie auf", n, err)
	}
}
