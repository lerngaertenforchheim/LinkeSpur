package app

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"linkespur/internal/grafik"
	"linkespur/internal/server"
	"linkespur/internal/spiel"
)

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testApp(t *testing.T, config string) (*App, string) {
	t.Helper()
	root, data := t.TempDir(), t.TempDir()
	for _, id := range []string{"auto", "zweites"} {
		write(t, filepath.Join(root, "content/cars", id, "ui/ui_car.json"), `{"name":"`+strings.ToUpper(id)+`"}`)
		write(t, filepath.Join(root, "content/cars", id, id+".kn5"), "x")
		write(t, filepath.Join(root, "content/cars", id, "data.acd"), "x")
		write(t, filepath.Join(root, "content/cars", id, "skins/rot/preview.jpg"), "x")
	}
	write(t, filepath.Join(root, "content/tracks/meine-map/ui/ui_track.json"), `{"name":"Meine Map","pitboxes":"20"}`)
	write(t, filepath.Join(root, "content/tracks/meine-map/meine-map.kn5"), "x")
	write(t, filepath.Join(root, "content/tracks/meine-map/data/surfaces.ini"), "x")
	if config != "" {
		write(t, filepath.Join(data, "config.json"), config)
	}
	t.Setenv("LINKESPUR_OPENLOG", filepath.Join(data, "links.txt"))
	t.Setenv("LINKESPUR_DOWNLOADS", t.TempDir())
	a := New(data, root)
	for range 200 {
		a.mu.Lock()
		ok := a.lib != nil && !a.scanning
		a.mu.Unlock()
		if ok {
			return a, data
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("Bibliothek fehlt")
	return nil, ""
}

func TestOldConfigKeepsItsMeaning(t *testing.T) {
	a, _ := testApp(t, `{"root":"","settings":{"name":"Alt","assists":false,"port":9700,"httpPort":8082,"mode":"race","laps":7},"friends":[{"id":"x","host":"1.2.3.4","port":8081}]}`)
	c := a.store.get()
	s := c.Settings
	if s.Name != "Alt" || s.Port != 9700 || s.Laps != 7 || s.ABS != 1 || s.TC != 1 || s.Stability || !s.AutoClutch || !s.ExtPhysics || s.Fuel != -1 || !c.Driver.Direct || c.Ask != "mehrere" || len(c.Friends) != 1 {
		t.Fatalf("%+v %+v", s, c)
	}
}

func TestJoinGoesStraightIntoTheGame(t *testing.T) {
	a, data := testApp(t, "")
	seats := `[{"Model":"auto","Skin":"rot","IsConnected":true,"DriverName":"Ada","IsEntryList":true},{"Model":"auto","Skin":"rot","IsConnected":false,"IsEntryList":true},
		{"Model":"zweites","Skin":"blau","IsConnected":true,"DriverName":"Bo","IsEntryList":true},{"Model":"fehlt","IsConnected":false,"IsEntryList":true},{"Model":"traffic_x","IsConnected":false,"IsEntryList":false}]`
	mux := http.NewServeMux()
	guid := ""
	mux.HandleFunc("/api/details", func(w http.ResponseWriter, r *http.Request) {
		guid = r.URL.Query().Get("guid")
		w.Write([]byte(`{"name":"Runde\nX","track":"csp/2651/../D/../meine-map","trackBase":"csp/2651/../D/../meine-map","port":9601,"features":["CLIENT_MESSAGES"],"maxclients":4,"timeofday":48,"players":{"Cars":` + seats + `}}`))
	})
	mux.HandleFunc("/static/linkespur/info.json", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"launcher":2,"track":"meine-map","mode":"cruise","players":4,"rules":["kein Schaden"],"names":{"fehlt":"Fehlt Mir","meine-map":"Meine Map"},"acd":{"auto":"","zweites":""}}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	a.store.edit(func(c *Config) { c.Friends = []Friend{{ID: "f1", Host: "127.0.0.1", Port: port, Password: "geheim"}} })
	last := func() string {
		raw, _ := os.ReadFile(filepath.Join(data, "links.txt"))
		l := strings.Split(strings.TrimSpace(string(raw)), "\n")
		return l[len(l)-1]
	}

	// Ohne Steam-Nummer bleibt nur der Umweg über das Fenster.
	if err := a.Join(Ziel{ID: "f1", Car: "auto"}); err != nil || !strings.HasPrefix(last(), "acmanager://race/online/join?") {
		t.Fatal(err, last())
	}
	t.Setenv("LINKESPUR_STEAM", "76561198000000001")
	docs := t.TempDir()
	t.Setenv("LINKESPUR_DOKUMENTE", docs)
	write(t, filepath.Join(docs, "Assetto Corsa/cfg/race.ini"), "[RACE]\nMODEL=alt\nPENALTIES=1\n")
	a.refreshFriends()
	a.mu.Lock()
	f := a.friends["f1"]
	a.mu.Unlock()
	if !f.Online || guid != "76561198000000001" || len(f.Needs) != 0 || f.Minutes != 16*60 || len(f.Rules) != 1 || f.TrackName != "Meine Map" || strings.Join(f.Drivers, " ") != "Ada Bo" {
		t.Fatalf("%+v", f)
	}
	if len(f.Seats) != 3 || f.Seats[0] != (Seat{ID: "auto", Name: "AUTO", Total: 2, Free: 1, Have: true}) || f.Seats[2] != (Seat{ID: "fehlt", Name: "Fehlt Mir", Total: 1, Free: 1}) {
		t.Fatalf("%+v", f.Seats)
	}
	if err := a.Join(Ziel{ID: "f1", Car: "zweites"}); err == nil || !strings.Contains(err.Error(), "vergeben") {
		t.Fatal(err)
	}
	if err := a.Join(Ziel{ID: "f1", Car: "auto"}); err != nil {
		t.Fatal(err)
	}
	l, err := url.Parse(last())
	if err != nil || l.Host != "race" || l.Path != "/config" || strings.Contains(last(), "+") || l.Query().Has("assistsFile") {
		t.Fatal(last(), err)
	}
	raw, _ := os.ReadFile(l.Query().Get("configFile"))
	for _, want := range []string{"MODEL=auto\r\n", "TRACK=meine-map\r\n", "PENALTIES=1\r\n", "SERVER_IP=127.0.0.1\r\n", "SERVER_PORT=9601\r\n", "SERVER_HTTP_PORT=" + u.Port() + "\r\n",
		"SERVER_NAME=RundeX\r\n", "GUID=76561198000000001\r\n", "PASSWORD=geheim\r\n", "__FEATURES=CLIENT_MESSAGES\r\n", "SKIN=rot\r\n"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%q fehlt in\n%s", want, raw)
		}
	}
	if a.store.get().Friends[0].Car != "auto" {
		t.Fatal("Autowahl nicht gemerkt")
	}
	a.store.edit(func(c *Config) { c.Driver.Aids, c.Driver.Auto = true, true })
	if err := a.Join(Ziel{ID: "f1"}); err != nil {
		t.Fatal(err)
	}
	l, _ = url.Parse(last())
	raw, _ = os.ReadFile(l.Query().Get("assistsFile"))
	var aids map[string]any
	if json.Unmarshal(raw, &aids) != nil || aids["AutoShifter"] != true || aids["Abs"] != 1.0 {
		t.Fatal(string(raw))
	}
	if a.launched.IsZero() {
		t.Fatal("Das Spiel sollte unterwegs sein")
	}
	if err := a.Join(Ziel{ID: "f1", Window: true}); err != nil || !strings.HasPrefix(last(), "acmanager://race/online/join?") || !a.launched.IsZero() {
		t.Fatal(err, last())
	}

	// Läuft das Spiel schon, wird nichts doppelt gestartet.
	g := filepath.Join(t.TempDir(), "spiel.json")
	write(t, g, `{"running":true,"state":"faehrt"}`)
	t.Setenv("LINKESPUR_SPIEL", g)
	if err := a.Join(Ziel{ID: "f1"}); err == nil || !strings.Contains(err.Error(), "läuft schon") {
		t.Fatal(err)
	}
}

func TestProfiles(t *testing.T) {
	a, _ := testApp(t, "")
	a.store.edit(func(c *Config) {
		c.Settings.Speed, c.Settings.Password, c.Settings.Detail = 140, "geheim", "low"
	})
	if a.SaveProfile("  ") == nil {
		t.Fatal("leerer Name")
	}
	if err := a.SaveProfile("Nachts"); err != nil {
		t.Fatal(err)
	}
	text := a.ShareText("Nachts")
	a.store.edit(func(c *Config) { c.Settings.Speed, c.Settings.Detail, c.Settings.Track = 60, "full", "meine-map" })
	a.ResetSettings()
	if s := a.store.get().Settings; s.Speed != 90 || s.Password != "geheim" || s.Track != "meine-map" || s.Detail != "full" {
		t.Fatalf("%+v", s)
	}
	if err := a.LoadProfile("Nachts"); err != nil {
		t.Fatal(err)
	}
	if s := a.store.get().Settings; s.Speed != 140 || s.Detail != "full" {
		t.Fatalf("%+v", s)
	}
	p, path, err := a.preset("", text)
	if err != nil || p.Name != "Nachts" || p.Settings.Speed != 140 || p.Settings.Password != "" || path == "" {
		t.Fatal(err, p)
	}
	if _, _, err := a.preset("", "Hallo"); err == nil {
		t.Fatal("Unsinn angenommen")
	}
	a.DropProfile("Nachts")
	if a.LoadProfile("Nachts") == nil {
		t.Fatal("gelöschtes Profil geladen")
	}
}

func TestWeatherMovesOneStep(t *testing.T) {
	for _, wet := range []bool{false, true} {
		now, seen := "Clear", map[string]bool{}
		dice := rand.New(rand.NewPCG(1, 2))
		for range 400 {
			next := nextSky(now, wet, dice.Float64())
			a, b := slices.Index(skies, now), slices.Index(skies, next)
			if a-b != 1 && b-a != 1 || !wet && b > 4 {
				t.Fatal(now, next)
			}
			now, seen[next] = next, true
		}
		if wet && len(seen) < 7 || !wet && len(seen) < 4 {
			t.Fatal(seen)
		}
	}
	if w := nextSky("Thunderstorm", false, .9); w != "OvercastClouds" {
		t.Fatal(w)
	}
	if w := nextSky("Fog", false, .9); w != "ScatteredClouds" {
		t.Fatal(w)
	}
}

func TestBusyPortIsNamed(t *testing.T) {
	a, _ := testApp(t, "")
	l := httptest.NewServer(http.NotFoundHandler())
	defer l.Close()
	u, _ := url.Parse(l.URL)
	n, _ := strconv.Atoi(u.Port())
	s := server.Defaults()
	s.Port, s.HTTPPort = n, 18081
	x := &session{ladung: ladung{settings: s}}
	if err := a.clearPorts(t.TempDir(), x); err != nil || x.settings.Port == n || x.settings.HTTPPort != 18081 || len(a.blocked) != 0 || len(a.events) != 1 {
		t.Fatal(err, x.settings.Port, a.events) // weicht von allein aus
	}
	s.AutoPort = false
	x = &session{ladung: ladung{settings: s}}
	err := a.clearPorts(t.TempDir(), x)
	if err == nil || !strings.Contains(err.Error(), u.Port()) || len(a.blocked) != 1 || a.blocked[0].Which != "port" {
		t.Fatal(err, a.blocked)
	}
	a.store.edit(func(c *Config) { c.Settings.Port, c.Settings.HTTPPort = n, 18081 })
	if got, err := a.NextPort("port"); err != nil || got.Port <= n || len(a.blocked) != 0 || a.store.get().Settings.Port != got.Port {
		t.Fatal(got.Port, err)
	}
}

func TestGraphicsAdvice(t *testing.T) {
	own, one := grafik.Anzeige{Mode: "DEFAULT"}, grafik.Anzeige{Mode: "DEFAULT", VSync: true}
	for n, c := range []struct {
		avg, low int
		stufe    string
		fsr      int
		show     grafik.Anzeige
		light    bool
		want     string // vorgeschlagene Stufe
		wantFSR  int
		good     bool
	}{
		{70, 41, "", -1, own, false, "schnell", -1, false},
		{70, 41, "schoen", 0, own, false, "schnell", -1, false},
		{48, 30, "sparsam", 67, own, false, "sparsam", 50, false},
		{48, 30, "sparsam", 50, own, false, "", -1, false},
		{60, 58, "schnell", 0, one, false, "", -1, true},
		{30, 29, "schnell", 0, one, false, "sparsam", -1, false},
		{170, 120, "schnell", 0, own, false, "schoen", -1, true},
		{170, 120, "schoen", 0, own, false, "", -1, true},
		{84, 61, "schnell", 0, own, false, "", -1, true},
	} {
		c.show.FSR = max(0, c.fsr)
		r := rate(Messung{Fahrt: spiel.Fahrt{Seconds: 300, Avg: c.avg, Low: c.low}, FSR: max(0, c.fsr)}, grafik.Wahl{Stufe: c.stufe, FSR: c.fsr}, c.show, "schnell", c.light)
		if r.Stufe != c.want || r.FSR != c.wantFSR || r.Good != c.good || r.Text == "" {
			t.Errorf("%d: %+v", n, r)
		}
	}
}

func TestScreenshotsAndGraphicsView(t *testing.T) {
	docs := t.TempDir()
	t.Setenv("LINKESPUR_DOKUMENTE", docs)
	dir := filepath.Join(docs, "Assetto Corsa")
	write(t, filepath.Join(dir, "cfg/video.ini"), "[VIDEO]\r\nSHADOW_MAP_SIZE=4096\r\n[POST_PROCESS]\r\nENABLED=1\r\n")
	for i, n := range []string{"alt.jpg", "neu.png", "notiz.txt", "klein.jpg"} {
		size := 20000
		if n == "klein.jpg" {
			size = 100
		}
		write(t, filepath.Join(dir, "screens", n), strings.Repeat("x", size))
		at := time.Unix(int64(1700000000+i*60), 0)
		os.Chtimes(filepath.Join(dir, "screens", n), at, at)
	}
	a, _ := testApp(t, "")
	b := a.Bild()
	if !b.Ready || !slices.Equal(b.Shots, []string{"neu.png", "alt.jpg"}) || b.Wahl != grafik.Nichts() {
		t.Fatalf("%+v", b)
	}
	b, err := a.Paint(grafik.Wahl{Stufe: "sparsam", FSR: 67, FPS: 60, Staerke: 80})
	if err != nil || !b.Undo || b.Anzeige.FPS != 60 || a.store.get().Grafik.Stufe != "sparsam" {
		t.Fatalf("%+v %v", b, err)
	}
	if b, err = a.Paint(grafik.Nichts()); err != nil || b.Undo {
		t.Fatalf("%+v %v", b, err)
	}
	a.drove(spiel.Fahrt{Seconds: 30, Avg: 80, Low: 60}, "map", grafik.Nichts(), 0)
	a.drove(spiel.Fahrt{Seconds: 300, Avg: 80, Low: 30}, "map", grafik.Nichts(), 0)
	if b = a.Bild(); b.Drives["eigen"].Low != 30 || b.Rat.Stufe != "schnell" {
		t.Fatalf("%+v", b.Rat)
	}
}

func TestScoresWhileWatching(t *testing.T) { // die Oberfläche fragt, während Punkte ankommen
	a, _ := testApp(t, "")
	a.mu.Lock()
	a.sess = &session{ladung: ladung{settings: server.Settings{Track: "meine-map"}}, ctx: context.Background(), cancel: func() {}}
	a.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 300 {
			a.chat(i%7, "Fahrer "+strconv.Itoa(i%7), "Bestleistung: "+strconv.Itoa(i)+" Punkte (Endlos, 1:02 min, 3,4 km, 180 km/h, 12 überholt, Kombi 2,5)")
		}
	}()
	for {
		select {
		case <-done:
			b := a.State(true).Boards
			if s := b[Punkte]; len(s) != 7 || s[0].Wert != 299 || *s[0].Fahrt != (Fahrt{62, 3.4, 180, 12, 2.5}) || len(b[Woche+Punkte]) != 7 {
				t.Errorf("%+v", b)
			}
			return
		default:
			a.State(true)
		}
	}
}

func TestBoardsPerRunAndWeek(t *testing.T) {
	a, _ := testApp(t, "")
	a.mu.Lock()
	a.sess = &session{ladung: ladung{settings: server.Settings{Track: "meine-map"}}, ctx: context.Background(), cancel: func() {}}
	a.mu.Unlock()
	run := func(what, points, mode string) string {
		return what + ": " + points + " Punkte (" + mode + ", 3:00 min, 8,2 km, 164 km/h, 37 überholt, Kombi 4,2)"
	}
	a.chat(0, "Ada", run("Bestleistung", "12.340", "Sprint"))
	a.chat(0, "Ada", run("Bestleistung", "1.012.340", "Lang"))
	a.chat(0, "Ada", "Drift: 5.000 Punkte")
	a.chat(0, "Bo", "Bestleistung: 99 Punkte, haha") // selbst getippt
	a.chat(0, "Bo", "Bestleistung")
	// Letzte Woche war Ada besser. Auf der Tafel für immer bleibt das, diese Woche zählt neu.
	old := time.Now().Unix() - 8*86400
	a.store.edit(func(c *Config) {
		c.Boards, _ = c.Boards.with(Sprint, "meine-map", Rekord{Name: "Ada", Wert: 50_000, Am: old})
		c.Boards[Woche+Sprint] = map[string][]Rekord{"meine-map": {{Name: "Ada", Wert: 50_000, Am: old}, {Name: "Cy", Wert: 40_000, Am: old}}}
	})
	if b := a.State(true).Boards; b[Woche+Sprint] != nil || b[Sprint][0].Wert != 50_000 {
		t.Errorf("alte Woche: %+v", b)
	}
	a.chat(0, "Ada", run("Beste Fahrt der Woche", "20.000", "Sprint"))
	b := a.State(true).Boards
	if s := b[Sprint]; len(s) != 1 || s[0].Wert != 50_000 {
		t.Errorf("für immer: %+v", s)
	}
	if s := b[Woche+Sprint]; len(s) != 1 || s[0].Wert != 20_000 || s[0].Fahrt.Zahl != 37 {
		t.Errorf("diese Woche: %+v", s)
	}
	if len(b[Lang]) != 1 || b[Lang][0].Wert != 1_012_340 || len(b[Drift]) != 1 || b[Woche+Drift] != nil || b[Punkte] != nil {
		t.Errorf("%+v", b)
	}
	// Montag um 0 Uhr beginnt eine neue Woche, im Launcher wie im Spiel.
	sunday := time.Date(2026, 12, 27, 23, 59, 59, 0, time.UTC).Unix()
	if week(sunday) == week(sunday+1) || week(sunday) != week(sunday-6*86400) {
		t.Error("Wochengrenze")
	}
	a.DropBoard("meine-map", "")
	if b := a.State(true).Boards; len(b) != 0 {
		t.Errorf("%+v", b)
	}
}

func TestWerte(t *testing.T) {
	if w := werte("420 PS", 430, 1560); w != "420 PS · 430 Nm · 1560 kg" {
		t.Fatal(w)
	}
	if w := werte("", 0, 900); w != "900 kg" {
		t.Fatal(w)
	}
}
