package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	mrand "math/rand/v2"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/mods"
	"linkespur/internal/netz"
	"linkespur/internal/server"
)

// ladung ist, was ein Start des Servers braucht.
type ladung struct {
	root     string
	lib      *game.Library
	wish     server.Settings // so wie eingestellt
	settings server.Settings // so wie es läuft
	plan     server.Plan
	packs    []server.Paket
	maps     []server.Wahl // stehen im Spiel zur Wahl
}

// session ist alles, was zu einem laufenden Server gehört, auch über Abstürze
// und Map-Wechsel hinweg. Geschrieben wird nur mit a.mu.
type session struct {
	ladung
	ctx      context.Context
	cancel   context.CancelFunc
	admin    string
	rcon     int
	run      string    // Kennung des laufenden Programms, neu bei jedem Start
	up       time.Time // seit wann es läuft
	clock    int       // Uhrzeit in Minuten, gestellt um clockAt
	clockAt  time.Time
	rush     float64              // Anteil des Verkehrs zur Uhrzeit, wie er gerade gilt
	routed   [2]int               // für diese Ports ist der Router schon gefragt
	tries    map[server.Grund]int // was schon versucht wurde, um ihn zu retten
	next     chan *ladung         // fertig vorbereitet: darauf wechselt der Server
	before   *ladung              // lief vor dem Wechsel, falls die neue Map nicht geht
	soon     *Soon                // angesagter Wechsel
	turn     time.Time            // zuletzt von allein gewechselt
	votes    map[int]int          // Platz → Nummer der Map
	stiff    bool                 // Verkehr ohne unseren Zusatz, weil der Server mit ihm nicht startet
	busy     time.Time            // bis dahin läuft ein Wetterwechsel
	rains    int                  // zählt jede Regenvorgabe, die ältere verfällt
	said     string               // welche Map im Discord-Kanal angesagt ist
	saidName string               // unter welchem Namen
}

// Soon ist ein angesagter Wechsel der Map.
type Soon struct {
	Track  string `json:"track"`
	Layout string `json:"layout"`
	Name   string `json:"name"`
	At     int64  `json:"at"` // Unix-Zeit in Millisekunden, 0 = wird noch vorbereitet
	stop   context.CancelFunc
}

type step struct {
	Text  string `json:"text"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

type Player struct {
	Slot int    `json:"slot"`
	Name string `json:"name"`
	Car  string `json:"car"`
}

type Live struct {
	OK      bool     `json:"ok"`
	Players []Player `json:"players"`
	Seats   []Seat   `json:"seats"`
	Minutes int      `json:"minutes"`
	Weather string   `json:"weather"`
	Rain    int      `json:"rain"` // Regenstärke in Prozent
	Density float64  `json:"density"`
	Speed   int      `json:"speed"` // Tempo des Verkehrs
	Grip    int      `json:"grip"`
	Lanes   int      `json:"lanes"` // wie oft Bots die Spur wechseln, -1 heißt: geht hier nicht
}

func (a *App) serverDir() string { return filepath.Join(a.data, "server") }

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *App) Start() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sess != nil {
		if a.sess.ctx.Err() != nil {
			return errors.New("Der alte Server wird gerade noch beendet.")
		}
		return errors.New("Der Server läuft schon.")
	}
	c := a.store.get()
	l, err := draft(c.Settings, a.root, a.lib)
	if err != nil {
		return err
	}
	s := &session{ladung: *l, tries: map[server.Grund]int{}, next: make(chan *ladung, 1), votes: map[int]int{}}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if s.admin = c.Settings.AdminPW; s.admin == "" {
		s.admin = randomHex(12)
	}
	a.sess, a.blocked, a.notice, a.events = s, nil, "", nil
	a.begin(s)
	a.report = netz.Report{State: "off"}
	a.step = step{Text: "Wird vorbereitet"}
	a.proc.Set(server.Preparing, "")
	go func() {
		err := a.launch(s)
		stopped := s.ctx.Err() != nil
		s.cancel()
		a.proc.Stop()      // wartet, bis das Programm wirklich weg ist
		if !a.serveOn(s) { // sonst laden Freunde noch zu Ende
			a.fwd.Close()
			a.shutDoor()
		}
		a.announceDown(s)
		if stopped {
			a.proc.Set(server.Stopped, "")
		} else {
			a.proc.Set(server.Failed, sentence(err.Error()))
			a.tell("schlecht", sentence(err.Error()))
		}
		a.mu.Lock() // erst danach darf ein neuer Start beginnen
		a.sess, a.report = nil, netz.Report{State: "off"}
		a.mu.Unlock()
	}()
	return nil
}

// draft plant eine Fahrt mit diesen Einstellungen.
func draft(wish server.Settings, root string, lib *game.Library) (*ladung, error) {
	set := wish
	set.Cars = set.Garage()
	if set.RealTime {
		now := time.Now()
		set.Minutes, set.TimeSpeed = now.Hour()*60+now.Minute(), 1
	}
	plan := server.MakePlan(set, lib)
	if !plan.Ready {
		if len(plan.Errors) > 0 {
			return nil, errors.New(plan.Errors[0])
		}
		return nil, errors.New("Es fehlt noch etwas.")
	}
	return &ladung{root: root, lib: lib, wish: wish, settings: set, plan: plan, maps: server.Choice(set, lib)}, nil
}

// begin stellt die Live-Werte auf die Einstellungen. Der Aufrufer hält a.mu.
func (a *App) begin(s *session) {
	set := s.settings
	s.clock, s.clockAt, s.rush = set.Minutes, time.Now(), set.Rush(set.Minutes)
	a.live = Live{Players: []Player{}, Seats: []Seat{}, Weather: set.Weather, Rain: rainAt(set.Weather, set.RainPct), Minutes: set.Minutes, Density: 1, Speed: set.Speed, Grip: set.Grip, Lanes: set.LaneChange}
}

func (a *App) setStep(text string) func(done, total int64) {
	set := func(done, total int64) { a.mu.Lock(); a.step = step{text, done, total}; a.mu.Unlock() }
	set(0, 0)
	return set
}

// launch bereitet alles vor und lässt den Server laufen, bis er gestoppt wird
// oder sich nicht mehr retten lässt.
func (a *App) launch(s *session) error {
	if !server.Whole(a.serverDir()) {
		if err := a.install(s.ctx); err != nil {
			return err
		}
	}
	if err := a.prepare(s.ctx, &s.ladung); err != nil {
		return err
	}
	return a.guard(s)
}

func (a *App) install(ctx context.Context) error {
	return server.Install(ctx, a.serverDir(), a.setStep("Server-Software wird geladen (nur beim ersten Mal)"))
}

// prepare holt und packt, was die Map und die Freunde brauchen. Das geht auch,
// während noch ein Server läuft.
func (a *App) prepare(ctx context.Context, l *ladung) error {
	if err := a.bringLine(ctx, l); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		a.withoutBots(l, err.Error())
	}
	a.mu.Lock()
	build := a.setup.CSPBuild
	a.mu.Unlock()
	if note := a.blockers(l.settings.Garage(), l.root, l.lib, build); note != "" {
		a.mu.Lock()
		a.notice = note
		a.mu.Unlock()
	}
	if l.settings.ShareMods {
		packs := a.pack(ctx, l)
		a.mu.Lock()
		l.packs = packs
		a.mu.Unlock()
	}
	return ctx.Err()
}

// pack verpackt alle Mods, die Freunde für diesen Server brauchen könnten.
func (a *App) pack(ctx context.Context, l *ladung) []server.Paket {
	type want struct{ kind, id, name string }
	var list []want
	if t := l.lib.Track(l.settings.Track); t != nil && !t.Kunos && official(t.ID) == "" {
		list = append(list, want{"track", t.ID, t.Name})
	}
	seen := map[string]bool{}
	for _, id := range append(append([]string{}, l.settings.Cars...), l.plan.AutoCars...) {
		if c := l.lib.Car(id); c != nil && !c.Kunos && !seen[id] {
			seen[id] = true
			list = append(list, want{"car", c.ID, c.Name})
		}
	}
	var out []server.Paket
	var failed []string
	for i, w := range list {
		p := a.setStep(fmt.Sprintf("Mods für Freunde packen (%d von %d): %s", i+1, len(list), w.name))
		f, size, err := mods.Pack(ctx, l.root, w.kind, w.id, filepath.Join(a.data, "pakete"), p)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			failed = append(failed, w.name)
			continue
		}
		out = append(out, server.Paket{Kind: w.kind, ID: w.id, File: f, Size: size})
	}
	a.mu.Lock()
	if len(failed) > 0 {
		a.notice = strings.TrimSpace(a.notice + " Nicht gepackt, Freunde müssen das selbst haben: " + strings.Join(failed, ", ") + ".")
	}
	a.mu.Unlock()
	return out
}

// pace: Schaut gerade niemand auf den Launcher, reicht eine Abfrage alle paar
// Sekunden. Der PC hat dann mit dem Spiel genug zu tun.
func (a *App) pace() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.seen) < 4*time.Second {
		return 1500 * time.Millisecond
	}
	return 5 * time.Second
}

func (a *App) openRouter(ctx context.Context, s *session, want server.Settings) {
	set := func(r netz.Report) {
		a.mu.Lock()
		if a.sess == s {
			a.report = r
		}
		a.mu.Unlock()
	}
	if !want.UPnP {
		ip, _ := netz.PublicIP(ctx)
		set(netz.Report{State: "unknown", Public: ip, Text: "Automatische Router-Freigabe ist aus. Die Ports musst du selbst freigeben."})
		return
	}
	set(netz.Report{State: "busy", Text: "Router wird gefragt …"})
	r := a.fwd.Open(ctx, []netz.Mapping{{Proto: "TCP", Port: want.Port}, {Proto: "UDP", Port: want.Port}, {Proto: "TCP", Port: want.HTTPPort}})
	if ctx.Err() != nil {
		a.fwd.Close()
		return
	}
	set(r)
}

type details struct {
	Name      string   `json:"name"`
	Track     string   `json:"track"`
	TrackBase string   `json:"trackBase"`
	Port      int      `json:"port"`
	Features  []string `json:"features"`
	Cars      []string `json:"cars"`
	Clients   int      `json:"clients"`
	Max       int      `json:"maxclients"`
	Pass      bool     `json:"pass"`
	TimeOfDay float64  `json:"timeofday"`
	PoweredBy string   `json:"poweredBy"`
	Players   struct {
		Cars []struct {
			Model       string
			Skin        string
			DriverName  string
			IsConnected bool
			IsEntryList bool // der Platz ist für dich offen
		}
	} `json:"players"`
	Content json.RawMessage `json:"content"`
	Weather string          `json:"currentWeatherId"`
}

// minutes rechnet den Sonnenwinkel zurück: 0 ist 13 Uhr, 16 Grad sind eine Stunde.
func (d details) minutes() int { return ((int(d.TimeOfDay/16*60+13*60+0.5) % 1440) + 1440) % 1440 }

var local = &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{Proxy: nil}}

// poll fragt den eigenen Server, wer da ist und wie spät es im Spiel ist. false
// heißt: Er antwortet nicht.
func (a *App) poll(s *session) bool {
	resp, err := local.Get(fmt.Sprintf("http://127.0.0.1:%d/api/details?guid=%s", s.settings.HTTPPort, game.SteamID()))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var d details
	if json.NewDecoder(resp.Body).Decode(&d) != nil || d.Port == 0 {
		return false
	}
	players := []Player{}
	for i, c := range d.Players.Cars {
		if c.IsConnected && i < s.plan.Players {
			players = append(players, Player{Slot: i, Name: c.DriverName, Car: c.Model})
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.sess == s {
		a.live.OK = true
		a.greet(a.live.Players, players)
		a.live.Players = players
		a.live.Seats = seats(d, a.lib, nil)
		// Der Server meldet die Uhrzeit nur auf etwa vier Minuten genau. Darum läuft
		// die eigene Uhr mit und wird nur bei echten Abweichungen gestellt.
		seen := d.minutes()
		own := (s.clock + int(time.Since(s.clockAt).Minutes()*float64(s.settings.TimeSpeed))) % 1440
		if diff := (seen - own + 1440) % 1440; diff > 8 && diff < 1432 {
			s.clock, s.clockAt = seen, time.Now()
			own = seen
		}
		a.live.Minutes = own
	}
	return true
}

func (a *App) Stop() {
	a.mu.Lock()
	s := a.sess
	a.launched = time.Time{} // ohne Server kommt auch kein Spiel mehr
	a.mu.Unlock()
	if s != nil {
		s.cancel()
	}
	a.proc.Stop()
}

// Command steuert den laufenden Server.
func (a *App) Command(kind, value string) error {
	a.mu.Lock()
	s := a.sess
	a.mu.Unlock()
	if st, _, _ := a.proc.State(); s == nil || st != server.Running {
		return errors.New("Der Server läuft nicht.")
	}
	n, _ := strconv.Atoi(value)
	var cmd string
	var after func()
	switch kind {
	case "time":
		n = max(0, min(1439, n))
		cmd = fmt.Sprintf("settime %d:%02d", n/60, n%60)
		after = func() { a.live.Minutes, s.clock, s.clockAt = n, n, time.Now() }
	case "clock": // so schnell vergeht die Zeit, 0 hält sie an
		n = max(0, min(60, n))
		cmd = fmt.Sprintf("set Server.TimeOfDayMultiplier %d", n)
		after = func() { s.clock, s.clockAt, s.settings.TimeSpeed = a.live.Minutes, time.Now(), n }
	case "weather":
		w, ok := server.Weathers[value]
		if !ok {
			return errors.New("Unbekanntes Wetter.")
		}
		cmd = fmt.Sprintf("setcspweather %d 20", w)
		after = func() {
			a.live.Weather, a.live.Rain = value, rainAt(value, s.settings.RainPct)
			s.busy = time.Now().Add(20 * time.Second)
		}
	case "rain": // Prozent, gilt bis zum nächsten Wetterwechsel
		n = max(0, min(100, n))
		a.mu.Lock()
		now, busy := a.live.Weather, time.Now().Before(s.busy)
		s.rains++
		a.mu.Unlock()
		if busy { // sonst schreibt der laufende Übergang den Wert gleich wieder um
			if a.rcon(s, fmt.Sprintf("setcspweather %d 1", server.Weathers[now])) != nil {
				return errors.New("Der Server hat nicht reagiert.")
			}
			time.Sleep(rainSettle)
		}
		cmd = rainCmd(n)
		after = func() { a.live.Rain, s.busy = n, time.Time{} }
	case "density":
		f, err := strconv.ParseFloat(value, 64)
		if err != nil || f < 0 || f > 1 {
			return errors.New("Ungültiger Wert.")
		}
		a.mu.Lock()
		cmd = fmt.Sprintf("set Extra.AiParams.TrafficDensity %.2f", f*s.rush)
		a.mu.Unlock()
		after = func() { a.live.Density = f }
	case "speed":
		n = max(30, min(200, n))
		cmd = fmt.Sprintf("set Extra.AiParams.MaxSpeedKph %d", n) // gilt für jedes Auto, das neu auftaucht
		after = func() { a.live.Speed = n }
	case "lanes": // liest unser Zusatz im Server von selbst
		a.mu.Lock()
		defer a.mu.Unlock()
		set := s.settings
		set.LaneChange = max(0, min(2, n))
		if s.stiff || server.Retune(a.serverDir(), set) != nil {
			return errors.New("Die Bots können hier nicht die Spur wechseln.")
		}
		s.settings, a.live.Lanes = set, set.LaneChange
		return nil
	case "grip":
		n = max(70, min(100, n))
		cmd = fmt.Sprintf("setgrip %.2f", float64(n)/100)
		after = func() { a.live.Grip = n }
	case "ballast", "restrict", "lights": // „Platz:Wert“
		slot, v, _ := strings.Cut(value, ":")
		who, err := strconv.Atoi(slot)
		x, err2 := strconv.Atoi(v)
		if err != nil || err2 != nil || who < 0 {
			return errors.New("Ungültiger Wert.")
		}
		switch kind {
		case "ballast":
			cmd = fmt.Sprintf("ballast %d %d", who, max(0, min(300, x)))
		case "restrict":
			cmd = fmt.Sprintf("restrict %d %d", who, max(0, min(100, x)))
		case "lights":
			cmd = fmt.Sprintf("forcelights %s %d", map[bool]string{true: "on", false: "off"}[x > 0], who)
		}
	case "ban":
		cmd = fmt.Sprintf("ban_id %d", n)
	case "say":
		if value = strings.TrimSpace(value); value == "" {
			return nil
		}
		cmd = "say " + value
	case "kick":
		cmd = fmt.Sprintf("kick_id %d", n)
	case "pit":
		cmd = fmt.Sprintf("pit %d", n)
	case "next":
		cmd = "next_session"
	case "restart":
		cmd = "restart_session"
	default:
		return errors.New("Unbekannter Befehl.")
	}
	if a.rcon(s, cmd) != nil {
		return errors.New("Der Server hat nicht reagiert.")
	}
	if after != nil {
		a.mu.Lock()
		after()
		a.mu.Unlock()
	}
	if kind == "weather" {
		a.rainLater(s, 21*time.Second)
	}
	return nil
}

// Reihenfolge des Wetters: Von einem zum nächsten geht es immer nur einen
// Schritt, damit es nicht von klar auf Gewitter springt.
var skies = []string{"Clear", "FewClouds", "ScatteredClouds", "BrokenClouds", "OvercastClouds", "LightRain", "Rain", "HeavyRain", "Thunderstorm"}

func nextSky(now string, wet bool, dice float64) string {
	last := 4 // bis hier ist es trocken
	if wet {
		last = len(skies) - 1
	}
	i := slices.Index(skies, now)
	switch {
	case i < 0:
		return skies[2]
	case i >= last || i > 0 && dice < 0.5:
		return skies[min(i, last+1)-1]
	}
	return skies[i+1]
}

// rushHour passt die Menge des Verkehrs der Uhrzeit im Spiel an.
func (a *App) rushHour(s *session) {
	if !s.settings.RushHour || s.plan.Traffic == 0 {
		return
	}
	a.mu.Lock()
	now, by := s.settings.Rush(a.live.Minutes), a.live.Density
	old := s.rush
	a.mu.Unlock()
	if math.Abs(now-old) < 0.03 {
		return
	}
	if a.rcon(s, fmt.Sprintf("set Extra.AiParams.TrafficDensity %.2f", now*by)) != nil {
		return
	}
	a.mu.Lock()
	s.rush = now
	a.mu.Unlock()
}

func (a *App) nextWeather(s *session) {
	a.mu.Lock()
	now := a.live.Weather
	a.mu.Unlock()
	w := nextSky(now, s.settings.WeatherWet, mrand.Float64())
	if a.rcon(s, fmt.Sprintf("setcspweather %d 120", server.Weathers[w])) != nil {
		return
	}
	a.mu.Lock()
	if a.sess == s {
		a.live.Weather, a.live.Rain = w, rainAt(w, s.settings.RainPct)
		s.busy = time.Now().Add(120 * time.Second)
	}
	a.mu.Unlock()
	a.rainLater(s, 121*time.Second)
}

// rainSettle reicht dem Server, um einen auf eine Sekunde gekürzten Übergang
// abzuschließen: er rechnet einmal je Sekunde.
var rainSettle = 2200 * time.Millisecond

// rainCmd stellt die Regenstärke. Nässe und Pfützen rechnet der Server danach
// selbst weiter, die Pfützen bekommen nur einen Startwert.
func rainCmd(pct int) string {
	x := float64(pct) / 100
	return fmt.Sprintf("setrain %.2f %.2f %.2f", x, x, x*0.4)
}

// rainAt ist die Stärke, die zu diesem Wetter gehört: die eigene Vorgabe, wenn
// es überhaupt regnet, sonst die des Wetters.
func rainAt(weather string, want int) int {
	if base := server.RainOf(weather); base == 0 || want == 0 {
		return base
	}
	return want
}

// rainLater stellt die Regenstärke, die gelten soll, sobald der Server sie
// behält. Gibt er sie zum Wetter ohnehin, bleibt es dabei.
func (a *App) rainLater(s *session, wait time.Duration) {
	a.mu.Lock()
	s.rains++
	gen, want, base := s.rains, a.live.Rain, server.RainOf(a.live.Weather)
	a.mu.Unlock()
	if base == 0 || want == base {
		return
	}
	time.AfterFunc(wait, func() {
		a.mu.Lock()
		ok := a.sess == s && s.rains == gen
		a.mu.Unlock()
		if ok {
			a.rcon(s, rainCmd(want))
		}
	})
}

func sentence(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) == 0 {
		return ""
	}
	s = strings.ToUpper(string(r[0])) + string(r[1:])
	if !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}
