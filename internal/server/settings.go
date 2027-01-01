// Package server baut aus den Launcher-Einstellungen eine fertige
// AssettoServer-Konfiguration, startet den Server und steuert ihn live.
package server

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"sort"
	"strings"

	"linkespur/internal/game"
)

type Settings struct {
	Name        string          `json:"name"`
	Password    string          `json:"password"`
	Track       string          `json:"track"`
	Layout      string          `json:"layout"`
	Mode        string          `json:"mode"` // traffic | cruise | race
	People      int             `json:"people"`
	Car         string          `json:"car"`  // damit fährst du selbst
	Skin        string          `json:"skin"` // und in dieser Lackierung
	Cars        []string        `json:"cars"` // stehen zusätzlich allen offen
	Tune        map[string]Tune `json:"tune"` // Ballast und Drossel je Auto
	TrafficCars []string        `json:"trafficCars"`

	// Verkehr
	Density      int  `json:"density"`      // 1..4
	TrafficCount int  `json:"trafficCount"` // 0 = nach Dichte
	PerPlayer    int  `json:"perPlayer"`    // Autos um jeden Fahrer, 0 = automatisch
	Speed        int  `json:"speed"`        // Tempo des Verkehrs in km/h
	LaneGap      int  `json:"laneGap"`      // so viel langsamer ist die langsame Spur
	SpeedSpread  int  `json:"speedSpread"`  // Unterschied von Auto zu Auto in Prozent
	CornerSpeed  int  `json:"cornerSpeed"`  // Kurventempo in Prozent
	Gap          int  `json:"gap"`          // Abstand in Prozent
	CrashStop    int  `json:"crashStop"`    // Sekunden, die ein gerammtes Auto steht
	BotHeight    int  `json:"botHeight"`    // Zentimeter, die der Verkehr höher fährt
	TwoWay       bool `json:"twoWay"`
	RushHour     bool `json:"rushHour"`
	Flash        bool `json:"flash"`      // Lichthupe: Der Verkehr macht Platz
	LaneChange   int  `json:"laneChange"` // Spurwechsel von selbst: 0 nie, 1 manchmal, 2 oft
	DayLights    bool `json:"dayLights"`
	Radar        bool `json:"radar"`  // zeigt im Spiel, wer dicht neben oder hinter dir ist
	Kurven       bool `json:"kurven"` // zeigt im Spiel die Straße voraus und die nächste Kurve
	Score        bool `json:"score"`

	// Himmel
	Minutes      int    `json:"minutes"`   // Uhrzeit in Minuten seit Mitternacht
	TimeSpeed    int    `json:"timeSpeed"` // 0 = Zeit steht, 1 = Echtzeit, ...
	RealTime     bool   `json:"realTime"`  // beim Start die Uhr des Rechners nehmen
	Weather      string `json:"weather"`
	WeatherEvery int    `json:"weatherEvery"` // Minuten bis zum nächsten Wetter, 0 = bleibt
	WeatherWet   bool   `json:"weatherWet"`   // Wechsel darf auch Regen bringen
	TempAuto     bool   `json:"tempAuto"`
	Temp         int    `json:"temp"`
	Wind         int    `json:"wind"`
	RainPct      int    `json:"rainPct"` // Regenstärke in Prozent, 0 = wie im Wetter

	// Fahrphysik
	ExtPhysics  bool   `json:"extPhysics"` // erweiterte Physik des Custom Shaders Patch erlauben
	ABS         int    `json:"abs"`        // 0 aus, 1 wie ab Werk, 2 für alle
	TC          int    `json:"tc"`
	Stability   bool   `json:"stability"`
	AutoClutch  bool   `json:"autoClutch"`
	Blankets    bool   `json:"blankets"`
	Grip        int    `json:"grip"`     // Prozent
	TyreWear    int    `json:"tyreWear"` // Prozent, -1 = nur im Rennen
	Fuel        int    `json:"fuel"`     // Prozent, -1 = nur im Rennen
	Damage      int    `json:"damage"`
	Slipstream  int    `json:"slipstream"` // Prozent
	Contact     string `json:"contact"`    // normal | weich | aus
	LagGuard    bool   `json:"lagGuard"`
	RainPhysics bool   `json:"rainPhysics"`
	NoAutoBrake bool   `json:"noAutoBrake"`

	// Regeln
	WrongWay   bool     `json:"wrongWay"`
	PitLimit   bool     `json:"pitLimit"`
	NoTeleport bool     `json:"noTeleport"`
	Rescue     bool     `json:"rescue"` // durch die Map gefallene Autos zurücksetzen
	Helper     bool     `json:"helper"` // Menü und Hinweise im Spiel
	Headlights bool     `json:"headlights"`
	Mirror     bool     `json:"mirror"`
	Paint      bool     `json:"paint"` // Farbe des eigenen Autos im Spiel ändern
	Votes      bool     `json:"votes"`
	AFK        int      `json:"afk"`      // Minuten, 0 = nie
	MapVote    bool     `json:"mapVote"`  // Mitspieler stimmen über die nächste Map ab
	MapEvery   int      `json:"mapEvery"` // Minuten bis zur nächsten Map, 0 = bleibt
	Maps       []string `json:"maps"`     // „Map|Variante“, stehen zur Wahl; leer = alle passenden
	Games      bool     `json:"games"`    // Duell und Fangen im Spiel
	Drift      bool     `json:"drift"`    // Drift-Punkte

	// Rennen
	Warmup      int    `json:"warmup"`
	Quali       int    `json:"quali"`
	RaceBy      string `json:"raceBy"` // laps | time
	Laps        int    `json:"laps"`
	RaceMinutes int    `json:"raceMinutes"`
	WaitTime    int    `json:"waitTime"`
	OverTime    int    `json:"overTime"`
	Reversed    int    `json:"reversed"` // zweites Rennen, so viele Plätze gedreht
	ExtraLap    bool   `json:"extraLap"`
	JumpStart   int    `json:"jumpStart"` // 0 gesperrt, 1 Box, 2 Durchfahrt
	Cuts        string `json:"cuts"`      // egal | runde | gas
	CrashCost   string `json:"crashCost"` // bei den Punkten: leben | kombi | egal
	Lives       int    `json:"lives"`     // so viele Crashes beenden einen Lauf
	NoPenalties bool   `json:"noPenalties"`

	// Netz
	Port        int    `json:"port"`
	HTTPPort    int    `json:"httpPort"`
	AutoPort    bool   `json:"autoPort"` // belegten Ports von allein ausweichen
	Strict      bool   `json:"strict"`   // nur mit genau gleichen Mod-Fassungen mitfahren lassen
	UPnP        bool   `json:"upnp"`
	Direct      bool   `json:"direct"` // Einladung ohne Portfreigabe
	SendRate    int    `json:"sendRate"`
	LoadMinutes int    `json:"loadMinutes"` // so lange darf das Laden dauern
	AdminPW     string `json:"adminPw"`
	Welcome     string `json:"welcome"`
	ShareMods   bool   `json:"shareMods"`
	OverPits    bool   `json:"overPits"`
	OwnOnly     bool   `json:"ownOnly"` // das eigene Auto nehmen Freunde nicht

	// Launcher
	Detail     string `json:"detail"`     // Texturen beim Installieren: full | mid | low
	OwnBrowser bool   `json:"ownBrowser"` // Mod-Seiten im normalen Browser statt im Launcher
	Light      bool   `json:"light"`      // Sparmodus: weniger Verkehr, leichtere Autos, ruhiger Launcher
}

// Tune macht ein Auto schwerer oder schwächer, damit alle mithalten können.
type Tune struct {
	Ballast    int `json:"ballast"`    // kg
	Restrictor int `json:"restrictor"` // Prozent
}

func Defaults() Settings {
	return Settings{
		Name: "Linke Spur", Mode: "traffic", People: 4, Tune: map[string]Tune{},
		Density: 3, Speed: 90, LaneGap: 12, SpeedSpread: 20, CornerSpeed: 65, Gap: 100, CrashStop: 1, Score: true, Flash: true, LaneChange: 1,
		Minutes: 22*60 + 30, TimeSpeed: 1, Weather: "Clear", TempAuto: true, Temp: 22, Wind: 5,
		ExtPhysics: true, ABS: 2, TC: 2, Stability: true, AutoClutch: true, Blankets: true, Grip: 100, TyreWear: -1, Fuel: -1,
		Slipstream: 100, Contact: "normal", LagGuard: true, RainPhysics: true,
		WrongWay: true, Rescue: true, Helper: true, Paint: true, Votes: true, MapVote: true, Games: true, Drift: true, Radar: true, Kurven: true,
		Warmup: 0, Quali: 10, RaceBy: "laps", Laps: 5, RaceMinutes: 20, WaitTime: 60, OverTime: 120, Cuts: "runde", CrashCost: "leben", Lives: 3,
		Port: 9600, HTTPPort: 8081, AutoPort: true, UPnP: true, Direct: true, SendRate: 20, LoadMinutes: 10, ShareMods: true,
		Light: true, Detail: "mid",
	}
}

var Weathers = map[string]int{
	"Clear": 15, "FewClouds": 16, "ScatteredClouds": 17, "BrokenClouds": 18, "OvercastClouds": 19,
	"Fog": 20, "Mist": 21, "LightRain": 6, "Rain": 7, "HeavyRain": 8, "Thunderstorm": 1, "Snow": 10,
}

// rainByWeather ist die Regenstärke in Prozent, die der Server je Wetter von
// sich aus nimmt. Was hier fehlt, ist trocken.
var rainByWeather = map[string]int{"LightRain": 30, "Rain": 60, "HeavyRain": 100, "Thunderstorm": 20}

// RainOf nennt die Regenstärke zum Wetter, 0 heißt: es regnet nicht.
func RainOf(weather string) int { return rainByWeather[weather] }

// strafen nennt, was an Strafen wirklich gilt: „Alle Strafen aus“ geht vor.
func (s Settings) strafen() Settings {
	if s.NoPenalties {
		s.Cuts, s.JumpStart, s.WrongWay, s.CrashCost = "egal", 0, true, "egal"
	}
	return s
}

// Normalize biegt alles in erlaubte Bereiche, egal was die Oberfläche schickt.
func (s *Settings) Normalize() {
	d := Defaults()
	s.Name = clean(s.Name, 60)
	if s.Name == "" {
		s.Name = d.Name
	}
	s.Password = plain(s.Password, 32)
	s.AdminPW = plain(s.AdminPW, 32)
	if len(s.AdminPW) < 8 || s.AdminPW == s.Password { // kürzere nimmt der Server nicht
		s.AdminPW = ""
	}
	s.Welcome = clean(s.Welcome, 300)
	s.Mode = oneOf(s.Mode, d.Mode, "traffic", "cruise", "race")
	s.RaceBy = oneOf(s.RaceBy, d.RaceBy, "laps", "time")
	s.Contact = oneOf(s.Contact, d.Contact, "normal", "weich", "aus")
	s.Cuts = oneOf(s.Cuts, d.Cuts, "egal", "runde", "gas")
	s.CrashCost = oneOf(s.CrashCost, d.CrashCost, "leben", "kombi", "egal")
	if s.Lives == 0 {
		s.Lives = d.Lives
	}
	s.Detail = oneOf(s.Detail, d.Detail, "full", "mid", "low")
	if _, ok := Weathers[s.Weather]; !ok {
		s.Weather = d.Weather
	}
	s.Minutes = ((s.Minutes % 1440) + 1440) % 1440
	for _, f := range []struct {
		v      *int
		lo, hi int
	}{
		{&s.People, 1, 32}, {&s.Density, 1, 4}, {&s.TrafficCount, 0, 200}, {&s.PerPlayer, 0, 60}, {&s.Speed, 30, 200},
		{&s.LaneGap, 0, 60}, {&s.SpeedSpread, 0, 50}, {&s.CornerSpeed, 30, 150}, {&s.Gap, 40, 300}, {&s.CrashStop, 0, 30}, {&s.LaneChange, 0, 2}, {&s.BotHeight, -30, 60},
		{&s.TimeSpeed, 0, 60}, {&s.WeatherEvery, 0, 120}, {&s.Temp, 0, 45}, {&s.Wind, 0, 40}, {&s.RainPct, 0, 100},
		{&s.ABS, 0, 2}, {&s.TC, 0, 2}, {&s.Grip, 80, 100}, {&s.TyreWear, -1, 500}, {&s.Fuel, -1, 500}, {&s.Damage, 0, 100}, {&s.Slipstream, 0, 300},
		{&s.AFK, 0, 60}, {&s.MapEvery, 0, 240}, {&s.Warmup, 0, 60}, {&s.Quali, 0, 120}, {&s.Laps, 1, 200}, {&s.RaceMinutes, 5, 240}, {&s.WaitTime, 10, 300},
		{&s.OverTime, 30, 600}, {&s.Reversed, 0, 32}, {&s.JumpStart, 0, 2}, {&s.Lives, 1, 5},
		{&s.SendRate, 10, 60}, {&s.LoadMinutes, 3, 30},
	} {
		*f.v = clamp(*f.v, f.lo, f.hi)
	}
	if s.Port < 1024 || s.Port > 65535 {
		s.Port = d.Port
	}
	if s.HTTPPort < 1024 || s.HTTPPort > 65535 || s.HTTPPort == s.Port {
		s.HTTPPort = d.HTTPPort
		if s.HTTPPort == s.Port {
			s.HTTPPort++
		}
	}
	if !game.ValidID(s.Car) {
		s.Car = ""
	}
	if !game.ValidID(s.Skin) {
		s.Skin = ""
	}
	s.Cars = dedupe(s.Cars)
	s.TrafficCars = dedupe(s.TrafficCars)
	maps := []string{}
	for _, m := range s.Maps {
		id, layout, _ := strings.Cut(m, "|")
		if m = id + "|" + layout; game.ValidID(id) && (layout == "" || game.ValidID(layout)) && !slices.Contains(maps, m) && len(maps) < maxChoice {
			maps = append(maps, m)
		}
	}
	s.Maps = maps
	tune := map[string]Tune{}
	for id, t := range s.Tune {
		t.Ballast, t.Restrictor = clamp(t.Ballast, 0, 300), clamp(t.Restrictor, 0, 100)
		if game.ValidID(id) && t != (Tune{}) {
			tune[id] = t
		}
	}
	s.Tune = tune
}

// FromOld übersetzt Einstellungen, die es bis 1.3 anders gab.
func (s *Settings) FromOld(raw map[string]json.RawMessage) {
	if string(raw["assists"]) == "false" && raw["abs"] == nil {
		s.ABS, s.TC, s.Stability = 1, 1, false // die automatische Kupplung bleibt an, sonst fahren manche Autos nicht los
	}
}

func oneOf(v, def string, ok ...string) string {
	if slices.Contains(ok, v) {
		return v
	}
	return def
}

// Same sagt, ob ein Server mit x genauso laufen würde. Welches der Autos man selbst
// fährt und wie der Launcher aussieht, ist dafür egal.
func (s Settings) Same(x Settings) bool {
	plain := func(s Settings) Settings {
		s.Cars = s.Garage()
		slices.Sort(s.Cars)
		s.TrafficCars, s.Maps = append([]string{}, s.TrafficCars...), append([]string{}, s.Maps...)
		if s.Tune == nil {
			s.Tune = map[string]Tune{}
		}
		s.Car, s.Skin, s.Detail, s.OwnBrowser = "", "", "", false
		return s
	}
	return reflect.DeepEqual(plain(s), plain(x))
}

// Garage: dein Auto zuerst, dann alle anderen für alle.
func (s Settings) Garage() []string { return dedupe(append([]string{s.Car}, s.Cars...)) }

func clamp(v, lo, hi int) int { return max(lo, min(hi, v)) }

func dedupe(in []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, v := range in {
		if game.ValidID(v) && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// clean macht Text INI-fest.
func clean(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(";#[]", r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return strings.TrimSpace(s)
}

func plain(s string, n int) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()[:min(n, b.Len())]
}

// rushHour ist die Verkehrsmenge je Stunde: nachts leer, morgens und abends voll.
var rushHour = [24]float64{.35, .3, .3, .3, .4, .6, .85, 1, 1, .85, .75, .75, .8, .8, .8, .9, 1, 1, 1, .85, .7, .6, .5, .4}

// Rush ist der Anteil des Verkehrs zu dieser Uhrzeit. Das rechnet der Launcher,
// weil der Server es nicht kann, wenn die Uhr steht, und jede Änderung von Hand
// wieder überschreibt.
func (s Settings) Rush(minutes int) float64 {
	if !s.RushHour {
		return 1
	}
	h, m := minutes/60%24, minutes%60
	a, b := rushHour[h], rushHour[(h+1)%24]
	return a + (b-a)*float64(m)/60
}

type flow struct{ slots, minGap, maxGap int }

var density = map[int]flow{1: {15, 50, 150}, 2: {30, 25, 90}, 3: {50, 18, 55}, 4: {80, 14, 35}}

// Jedes Verkehrsauto kostet auf jedem PC Speicher und Bilder pro Sekunde. Im
// Sparmodus sind es deshalb deutlich weniger, bei dichterem Abstand im Pulk.
var lightDensity = map[int]flow{1: {8, 60, 180}, 2: {14, 35, 120}, 3: {22, 22, 75}, 4: {32, 16, 50}}

func (s Settings) flow() flow {
	f := density[s.Density]
	if s.Light {
		f = lightDensity[s.Density]
	}
	if s.TrafficCount > 0 {
		f.slots = s.TrafficCount
	}
	f.minGap = max(12, f.minGap*s.Gap/100) // darunter bremst der Verkehr schon beim Auftauchen
	f.maxGap = max(f.minGap+6, f.maxGap*s.Gap/100)
	return f
}

// lightModels begrenzt, wie viele verschiedene Verkehrsautos geladen werden.
const lightModels = 4

var heavyWeather = map[string]bool{"LightRain": true, "Rain": true, "HeavyRain": true, "Thunderstorm": true}

// maxSlots: AssettoServer nummeriert Autos mit einem Byte.
const maxSlots = 250

type Plan struct {
	Ready    bool     `json:"ready"`
	PerCar   int      `json:"perCar"`
	Players  int      `json:"players"`
	Traffic  int      `json:"traffic"`
	Pits     int      `json:"pits"`
	AutoCars []string `json:"autoCars"` // Verkehrsautos, die der Launcher selbst wählt
	Fetch    bool     `json:"fetch"`    // die Traffic-Linie wird beim Start geladen
	NoLine   bool     `json:"noLine"`   // es gibt keine, also keine Bots
	Both     bool     `json:"both"`     // die Linie führt in beide Richtungen
	OwnOnly  bool     `json:"ownOnly"`  // dein Auto hat nur deinen Platz
	Errors   []string `json:"errors"`
	Hints    []string `json:"hints"`
}

// MakePlan verteilt die Startplätze. Jeder soll jedes Auto nehmen können,
// ohne dass die Map mehr Autos bekommt, als sie Boxen hat.
func MakePlan(s Settings, lib *game.Library) Plan {
	s.Cars = s.Garage()
	p := Plan{Errors: []string{}, Hints: []string{}, AutoCars: []string{}}
	if lib == nil {
		p.Errors = append(p.Errors, "Assetto Corsa ist noch nicht eingelesen.")
		return p
	}
	var layout *game.Layout
	if t := lib.Track(s.Track); t != nil {
		layout = t.Layout(s.Layout)
	}
	if layout == nil {
		p.Errors = append(p.Errors, "Such dir eine Map aus.")
	} else {
		p.Pits = layout.Pits
	}
	cars := 0
	for _, id := range s.Cars {
		if lib.Car(id) != nil {
			cars++
		}
	}
	if cars == 0 {
		p.Errors = append(p.Errors, "Such dir mindestens ein Auto aus.")
	}
	limit := maxSlots
	if p.Pits > 0 && !s.OverPits {
		limit = min(limit, p.Pits)
	}
	want := 0
	if s.Mode == "traffic" {
		p.AutoCars = trafficCars(s, lib)
		want = s.flow().slots
		if layout != nil {
			p.Both = layout.Source != nil && layout.Source.Both
			if o := layout.Offer; (!layout.Spline || layout.Simple) && o != nil && o.Line && !o.Skip {
				p.Fetch, p.Both = true, o.Both
			} else if !layout.Spline { // lieber ohne Bots fahren als gar nicht
				p.NoLine, want, p.AutoCars = true, 0, []string{}
				p.Hints = append(p.Hints, "Für diese Map gibt es keine Traffic-Linie. Der Server läuft ohne Bots.")
			}
		}
	}
	if cars > 0 {
		if cars > limit {
			p.Hints = append(p.Hints, fmt.Sprintf("Die Map hat nur %d Boxen. Von deinen %d Autos stehen die ersten %d bereit.", p.Pits, cars, limit))
		}
		reserve := min(want, limit*3/5)
		p.PerCar = clamp((limit-reserve)/cars, 1, s.People)
		if s.Light { // auch leere Startplätze lädt das Spiel mit
			p.PerCar = min(p.PerCar, (s.People+cars-1)/cars+1)
		}
		// Wäre das eigene Auto das einzige, könnte kein Freund mitfahren.
		p.OwnOnly = s.OwnOnly && cars > 1 && lib.Car(s.Car) != nil
		plaetze := func(jeAuto int) int {
			if p.OwnOnly {
				return min(1+(cars-1)*jeAuto, limit)
			}
			return min(cars*jeAuto, limit)
		}
		p.Players = plaetze(p.PerCar)
		p.Traffic = max(0, min(want, limit-p.Players))
		if p.Players < s.People {
			p.PerCar = (s.People + cars - 1) / cars
			if p.OwnOnly {
				p.PerCar = (s.People - 1 + cars - 2) / (cars - 1)
			}
			p.Players = plaetze(p.PerCar)
			p.Traffic = max(0, min(want, limit-p.Players))
		}
		if p.Traffic < want && p.Pits > 0 && !s.OverPits {
			p.Hints = append(p.Hints, fmt.Sprintf("Die Map hat %d Boxen, deshalb nur %d statt %d Verkehrsautos.", p.Pits, p.Traffic, want))
		}
		if p.Players < s.People {
			p.Hints = append(p.Hints, fmt.Sprintf("Es passen nur %d Leute auf diese Map.", p.Players))
		}
	}
	if s.Light && heavyWeather[s.Weather] {
		p.Hints = append(p.Hints, "Regen kostet im Spiel viel Leistung. Trocken läuft es flüssiger.")
	}
	p.Ready = len(p.Errors) == 0
	return p
}

func trafficCars(s Settings, lib *game.Library) []string {
	out := []string{}
	for _, id := range s.TrafficCars {
		if lib.Car(id) != nil {
			out = append(out, id)
		}
	}
	if len(out) > 0 {
		return out
	}
	var all []game.Car
	for _, c := range lib.Cars {
		if c.Traffic {
			all = append(all, c)
		}
	}
	most := 24
	if s.Light { // die leichtesten Modelle zuerst
		most = lightModels
		sort.SliceStable(all, func(a, b int) bool { return all[a].Size < all[b].Size })
	}
	for _, c := range all[:min(len(all), most)] {
		out = append(out, c.ID)
	}
	if len(out) > 0 {
		return out
	}
	most = 8
	if s.Light {
		most = lightModels
	}
	for _, id := range game.StreetFallback {
		if lib.Car(id) != nil && len(out) < most {
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		for _, id := range s.Cars {
			if lib.Car(id) != nil && len(out) < most {
				out = append(out, id)
			}
		}
	}
	return out
}

type entry struct {
	Model, Skin string
	AI          bool
	Tune        Tune
	Owner       string // Steam-Nummer, für die der Platz freigehalten wird
}

func entries(s Settings, p Plan, lib *game.Library) []entry {
	var out []entry
	skin := func(c *game.Car, i int) string {
		if len(c.Skins) == 0 {
			return ""
		}
		return c.Skins[i%len(c.Skins)]
	}
	// Reihum statt blockweise, damit die ersten Boxen (= der gemeinsame
	// Startpunkt) alle Autos anbieten.
	for n := 0; n < p.PerCar; n++ {
		for _, id := range s.Garage() {
			if p.OwnOnly && n > 0 && id == s.Car {
				continue
			}
			if c := lib.Car(id); c != nil && len(out) < p.Players {
				e := entry{Model: id, Skin: skin(c, n), Tune: s.Tune[id]}
				if id == s.Car && slices.Contains(c.Skins, s.Skin) { // dein Platz: der erste mit deinem Auto
					if at := slices.Index(c.Skins, s.Skin); n == 0 {
						e.Skin = s.Skin
					} else if n%len(c.Skins) == at { // die Lackierung ist schon vergeben, dafür die erste nehmen
						e.Skin = c.Skins[0]
					}
				}
				out = append(out, e)
			}
		}
	}
	if len(p.AutoCars) == 0 {
		return out
	}
	r := rand.New(rand.NewSource(int64(len(out)) + 7))
	for n := 0; n < p.Traffic; n++ {
		c := lib.Car(p.AutoCars[n%len(p.AutoCars)])
		out = append(out, entry{Model: c.ID, Skin: skin(c, r.Intn(max(1, len(c.Skins)))), AI: true})
	}
	return out
}
