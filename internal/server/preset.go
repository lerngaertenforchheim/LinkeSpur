package server

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"linkespur/internal/game"
)

// Part ist ein Teil von Einstellungen, der sich einzeln übernehmen lässt.
type Part struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Preset sind Einstellungen aus einer Datei: von einem anderen Server, aus dem
// Content Manager oder aus diesem Launcher.
type Preset struct {
	Name     string   `json:"name"`
	Parts    []Part   `json:"parts"`
	Settings Settings `json:"-"`
}

// saved ist das Format, in dem der Launcher seine Profile weitergibt.
type saved struct {
	Launcher int      `json:"linkeSpur"`
	Name     string   `json:"name"`
	Settings Settings `json:"settings"`
}

// Share packt Einstellungen in eine Zeile, die in eine Chatnachricht passt.
// Passwörter kommen nicht mit.
func Share(name string, s Settings) string {
	s.Password, s.AdminPW = "", ""
	raw, _ := json.Marshal(saved{1, name, s})
	var b bytes.Buffer
	w, _ := flate.NewWriter(&b, flate.BestCompression)
	w.Write(raw)
	w.Close()
	return "LSP-" + base64.RawURLEncoding.EncodeToString(b.Bytes())
}

var shared = regexp.MustCompile(`LSP-([\w-]+)`)

// Shared packt so eine Zeile wieder aus, auch mitten aus einer Nachricht heraus.
// Ohne eine solche Zeile kommt der Text zurück, wie er ist.
func Shared(text string) ([]byte, error) {
	m := shared.FindStringSubmatch(text)
	if m == nil {
		return []byte(text), nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(m[1])
	if err == nil {
		raw, err = io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), 1<<20))
	}
	if err != nil {
		return nil, errors.New("Der Text ist nicht vollständig. Kopier ihn noch einmal ganz.")
	}
	return raw, nil
}

var weatherType = regexp.MustCompile(`(?i)type=(\d+)`)

// ReadPreset liest eine server_cfg.ini, einen Ordner damit oder ein Profil des
// Launchers.
func ReadPreset(path string, lib *game.Library) (Preset, error) {
	if i, err := os.Stat(path); err == nil && i.IsDir() {
		for _, f := range []string{"server_cfg.ini", filepath.Join("cfg", "server_cfg.ini")} {
			if _, err := os.Stat(filepath.Join(path, f)); err == nil {
				return ReadPreset(filepath.Join(path, f), lib)
			}
		}
		return Preset{}, errors.New("In diesem Ordner liegt keine server_cfg.ini.")
	}
	raw, err := readSmall(path)
	if err != nil {
		return Preset{}, errors.New("Die Datei lässt sich nicht lesen.")
	}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return readSaved(raw, lib)
	}
	list, _ := readSmall(filepath.Join(filepath.Dir(path), "entry_list.ini"))
	extra, _ := readSmall(filepath.Join(filepath.Dir(path), "extra_cfg.yml"))
	return readServer(raw, list, extra, lib)
}

func readSmall(path string) ([]byte, error) {
	i, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if i.Size() > 4<<20 {
		return nil, errors.New("zu groß")
	}
	return os.ReadFile(path)
}

func readSaved(raw []byte, lib *game.Library) (Preset, error) {
	v := saved{Settings: Defaults()}
	if json.Unmarshal(raw, &v) != nil || v.Launcher == 0 {
		return Preset{}, errors.New("Das ist kein Profil aus Linke Spur.")
	}
	v.Settings.Normalize()
	p := Preset{Name: clean(v.Name, 60), Settings: v.Settings}
	p.describe(lib, "map", "autos", "ablauf", "verkehr", "physik", "himmel", "regeln", "netz")
	return p, nil
}

type table map[string]map[string]string

// readTable liest INI-Dateien, in denen auch Werte ein Semikolon haben.
func readTable(raw []byte) table {
	out, now := table{}, ""
	for _, l := range strings.Split(strings.TrimPrefix(string(raw), "\xef\xbb\xbf"), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			now = strings.ToUpper(strings.Trim(l, "[] "))
			if out[now] == nil {
				out[now] = map[string]string{}
			}
		} else if k, v, ok := strings.Cut(l, "="); ok && now != "" && !strings.HasPrefix(l, ";") {
			out[now][strings.ToUpper(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out
}

func readServer(raw, list, extra []byte, lib *game.Library) (Preset, error) {
	t := readTable(raw)
	sv := t["SERVER"]
	if sv == nil || sv["TRACK"] == "" {
		return Preset{}, errors.New("Das ist keine server_cfg.ini.")
	}
	s := Defaults()
	num := func(sec map[string]string, key string, to *int) {
		if f, err := strconv.ParseFloat(strings.ReplaceAll(sec[key], ",", "."), 64); err == nil {
			*to = int(math.Round(f))
		}
	}
	yes := func(key string, to *bool) {
		if v := sv[key]; v != "" {
			*to = v != "0"
		}
	}
	// Map: Vorgaben für den Shaders Patch stecken im Namen
	s.Track = Plain(sv["TRACK"])
	s.Layout = sv["CONFIG_TRACK"]
	s.Name, s.Password, s.AdminPW = sv["NAME"], sv["PASSWORD"], sv["ADMIN_PASSWORD"]
	num(sv, "UDP_PORT", &s.Port)
	num(sv, "HTTP_PORT", &s.HTTPPort)
	num(sv, "CLIENT_SEND_INTERVAL_HZ", &s.SendRate)

	// Autos und wer damit fährt
	cars, players := readTable(list), 0
	tune := map[string]Tune{}
	s.Cars, s.TrafficCars = nil, nil
	for i := 0; ; i++ {
		c := cars[fmt.Sprintf("CAR_%d", i)]
		if c == nil {
			break
		}
		id := c["MODEL"]
		if strings.EqualFold(c["AI"], "fixed") || strings.EqualFold(c["AI"], "auto") && strings.Contains(strings.ToLower(id), "traffic") {
			s.TrafficCars = append(s.TrafficCars, id)
			continue
		}
		players++
		s.Cars = append(s.Cars, id)
		var u Tune
		num(c, "BALLAST", &u.Ballast)
		num(c, "RESTRICTOR", &u.Restrictor)
		if old, ok := tune[id]; ok && old != u { // nur, was für alle mit diesem Auto gilt
			u = Tune{}
		}
		tune[id] = u
	}
	if players == 0 {
		s.Cars = strings.Split(sv["CARS"], ";")
		num(sv, "MAX_CLIENTS", &players)
	}
	s.Tune, s.People = tune, max(1, players)

	// Ablauf
	s.Mode = "cruise"
	if strings.Contains(strings.ReplaceAll(string(extra), " ", ""), "\nEnableAi:true") {
		s.Mode = "traffic"
	}
	if r := t["RACE"]; r != nil {
		s.Mode = "race"
		laps, minutes := 0, 0
		num(r, "LAPS", &laps)
		num(r, "TIME", &minutes)
		if laps > 0 {
			s.RaceBy, s.Laps = "laps", laps
		} else if minutes > 0 {
			s.RaceBy, s.RaceMinutes = "time", minutes
		}
		num(r, "WAIT_TIME", &s.WaitTime)
		s.Quali, s.Warmup = 0, 0
		num(t["QUALIFY"], "TIME", &s.Quali)
		num(t["PRACTICE"], "TIME", &s.Warmup)
	}
	num(sv, "RACE_OVER_TIME", &s.OverTime)
	num(sv, "REVERSED_GRID_RACE_POSITIONS", &s.Reversed)
	num(sv, "START_RULE", &s.JumpStart)
	yes("RACE_EXTRA_LAP", &s.ExtraLap)
	out, free := -1, 1
	num(sv, "ALLOWED_TYRES_OUT", &out)
	num(sv, "RACE_GAS_PENALTY_DISABLED", &free)
	switch { // ohne Eintrag bestraft das Spiel zwar mit Gaswegnahme, gewollt ist das selten
	case out < 0:
		s.Cuts = "egal"
	case sv["RACE_GAS_PENALTY_DISABLED"] != "" && free == 0:
		s.Cuts = "gas"
	}

	// Fahrhilfen und Physik
	num(sv, "ABS_ALLOWED", &s.ABS)
	num(sv, "TC_ALLOWED", &s.TC)
	yes("STABILITY_ALLOWED", &s.Stability)
	yes("AUTOCLUTCH_ALLOWED", &s.AutoClutch)
	yes("TYRE_BLANKETS_ALLOWED", &s.Blankets)
	yes("FORCE_VIRTUAL_MIRROR", &s.Mirror)
	num(sv, "FUEL_RATE", &s.Fuel)
	num(sv, "TYRE_WEAR_RATE", &s.TyreWear)
	num(sv, "DAMAGE_MULTIPLIER", &s.Damage)
	num(t["DYNAMIC_TRACK"], "SESSION_START", &s.Grip)

	// Himmel: Sonnenwinkel 0 ist 13 Uhr, jede Stunde sind 16 Grad
	if a, err := strconv.ParseFloat(sv["SUN_ANGLE"], 64); err == nil {
		s.Minutes = int(math.Round((a/16 + 13) * 60))
	}
	num(sv, "TIME_OF_DAY_MULT", &s.TimeSpeed)
	if w := t["WEATHER_0"]; w != nil {
		s.Weather = weatherOf(w["GRAPHICS"])
		if w["BASE_TEMPERATURE_AMBIENT"] != "" {
			s.TempAuto = false
			num(w, "BASE_TEMPERATURE_AMBIENT", &s.Temp)
		}
		num(w, "WIND_BASE_SPEED_MAX", &s.Wind)
	}
	s.Normalize()
	p := Preset{Name: s.Name, Settings: s}
	p.describe(lib, "map", "autos", "ablauf", "physik", "himmel", "netz")
	return p, nil
}

// weatherOf übersetzt den Namen eines Wetters in eins, das der Launcher kennt.
func weatherOf(name string) string {
	if m := weatherType.FindStringSubmatch(name); m != nil {
		for id, n := range Weathers {
			if fmt.Sprint(n) == m[1] {
				return id
			}
		}
	}
	name = strings.ToLower(name)
	for _, w := range [][2]string{{"thunder", "Thunderstorm"}, {"heavy_rain", "HeavyRain"}, {"rain", "Rain"}, {"snow", "Snow"}, {"heavy_fog", "Fog"}, {"light_fog", "Mist"}, {"fog", "Fog"},
		{"heavy_clouds", "OvercastClouds"}, {"mid_clouds", "BrokenClouds"}, {"light_clouds", "FewClouds"}, {"overcast", "OvercastClouds"}, {"cloud", "ScatteredClouds"}} {
		if strings.Contains(name, w[0]) {
			return w[1]
		}
	}
	return "Clear"
}

var titles = map[string]string{
	"map": "Map", "autos": "Autos", "ablauf": "Modus und Rennen", "verkehr": "Verkehr", "physik": "Fahrhilfen und Physik",
	"himmel": "Uhrzeit und Wetter", "regeln": "Regeln", "netz": "Name, Passwort und Ports",
}

func (p *Preset) describe(lib *game.Library, ids ...string) {
	s := p.Settings
	for _, id := range ids {
		text := ""
		switch id {
		case "map":
			text = s.Track
			t := (*game.Track)(nil)
			if lib != nil {
				t = lib.Track(s.Track)
			}
			if t == nil {
				text += ", hast du nicht"
			} else if l := t.Layout(s.Layout); l != nil {
				text = l.Name
			}
		case "autos":
			all, miss := s.Garage(), 0
			for _, c := range all {
				if lib == nil || lib.Car(c) == nil {
					miss++
				}
			}
			text = fmt.Sprintf("%d Autos für %d Leute", len(all), s.People)
			if len(all) == 1 {
				text = fmt.Sprintf("1 Auto für %d Leute", s.People)
			}
			if miss > 0 {
				text += fmt.Sprintf(", %d davon fehlen dir", miss)
			}
			if miss == 1 {
				text = strings.Replace(text, "1 davon fehlen", "1 davon fehlt", 1)
			}
			if len(all) == 0 {
				continue
			}
		case "ablauf":
			text = map[string]string{"traffic": "Mit Verkehr", "cruise": "Freie Fahrt", "race": fmt.Sprintf("Rennen über %d Runden", s.Laps)}[s.Mode]
			if s.Mode == "race" && s.RaceBy == "time" {
				text = fmt.Sprintf("Rennen über %d Minuten", s.RaceMinutes)
			}
		case "verkehr":
			text = fmt.Sprintf("Tempo %d km/h", s.Speed)
		case "physik":
			text = strings.Join(feel(s), ", ")
		case "himmel":
			text = fmt.Sprintf("%d:%02d Uhr, %s", s.Minutes/60, s.Minutes%60, weatherName[s.Weather])
		case "regeln":
			text = "Strafen, Boxen, Untätige"
		case "netz":
			text = fmt.Sprintf("%s, Ports %d und %d", s.Name, s.Port, s.HTTPPort)
		}
		p.Parts = append(p.Parts, Part{id, titles[id], text})
	}
}

var weatherName = map[string]string{
	"Clear": "klar", "FewClouds": "paar Wolken", "ScatteredClouds": "wolkig", "BrokenClouds": "wolkig", "OvercastClouds": "bedeckt", "Fog": "Nebel", "Mist": "Dunst",
	"LightRain": "Niesel", "Rain": "Regen", "HeavyRain": "Starkregen", "Thunderstorm": "Gewitter", "Snow": "Schnee",
}

// Apply übernimmt die gewählten Teile.
func (p Preset) Apply(to *Settings, parts []string) {
	f := p.Settings
	for _, id := range parts {
		if !slices.ContainsFunc(p.Parts, func(x Part) bool { return x.ID == id }) {
			continue
		}
		switch id {
		case "map":
			to.Track, to.Layout = f.Track, f.Layout
		case "autos":
			if f.Car != "" || !slices.Contains(f.Cars, to.Car) { // dein Auto bleibt, wenn es auch dort dabei ist
				to.Car, to.Skin = f.Car, f.Skin
			}
			to.Cars, to.TrafficCars, to.Tune, to.People = f.Cars, f.TrafficCars, f.Tune, f.People
		case "ablauf":
			to.Mode, to.Warmup, to.Quali, to.RaceBy, to.Laps, to.RaceMinutes = f.Mode, f.Warmup, f.Quali, f.RaceBy, f.Laps, f.RaceMinutes
			to.WaitTime, to.OverTime, to.Reversed, to.ExtraLap, to.JumpStart, to.Cuts = f.WaitTime, f.OverTime, f.Reversed, f.ExtraLap, f.JumpStart, f.Cuts
		case "verkehr":
			to.Density, to.TrafficCount, to.PerPlayer, to.Speed, to.LaneGap, to.SpeedSpread = f.Density, f.TrafficCount, f.PerPlayer, f.Speed, f.LaneGap, f.SpeedSpread
			to.CornerSpeed, to.Gap, to.CrashStop, to.TwoWay, to.RushHour, to.DayLights, to.Score = f.CornerSpeed, f.Gap, f.CrashStop, f.TwoWay, f.RushHour, f.DayLights, f.Score
		case "physik":
			to.ABS, to.TC, to.Stability, to.AutoClutch, to.Blankets, to.Grip, to.TyreWear, to.Fuel, to.Damage = f.ABS, f.TC, f.Stability, f.AutoClutch, f.Blankets, f.Grip, f.TyreWear, f.Fuel, f.Damage
			to.ExtPhysics, to.Slipstream, to.Contact, to.LagGuard, to.RainPhysics, to.NoAutoBrake = f.ExtPhysics, f.Slipstream, f.Contact, f.LagGuard, f.RainPhysics, f.NoAutoBrake
		case "himmel":
			to.Minutes, to.TimeSpeed, to.RealTime, to.Weather, to.WeatherEvery, to.WeatherWet = f.Minutes, f.TimeSpeed, f.RealTime, f.Weather, f.WeatherEvery, f.WeatherWet
			to.TempAuto, to.Temp, to.Wind = f.TempAuto, f.Temp, f.Wind
		case "regeln":
			to.WrongWay, to.PitLimit, to.NoTeleport, to.Rescue, to.Helper, to.Headlights = f.WrongWay, f.PitLimit, f.NoTeleport, f.Rescue, f.Helper, f.Headlights
			to.Mirror, to.Votes, to.AFK, to.Paint = f.Mirror, f.Votes, f.AFK, f.Paint
			to.NoPenalties, to.CrashCost, to.Lives = f.NoPenalties, f.CrashCost, f.Lives
		case "netz":
			to.Name, to.Port, to.HTTPPort, to.SendRate, to.LoadMinutes, to.Welcome = f.Name, f.Port, f.HTTPPort, f.SendRate, f.LoadMinutes, f.Welcome
			to.UPnP, to.Direct, to.ShareMods, to.OverPits = f.UPnP, f.Direct, f.ShareMods, f.OverPits
			if f.Password != "" {
				to.Password = f.Password
			}
			if f.AdminPW != "" {
				to.AdminPW = f.AdminPW
			}
		}
	}
	to.Normalize()
}

var cspPath = regexp.MustCompile(`^(?:csp/[^/]+/(?:\.\./)?)+`)

// Plain nimmt vom Namen einer Map die Vorgaben für den Shaders Patch weg:
// "csp/2651/../D/../map" wird zu "map".
func Plain(t string) string {
	t = cspPath.ReplaceAllString(t, "")
	return t[strings.LastIndex(t, "/")+1:]
}

// Presets findet die Server, die im Content Manager angelegt sind.
func Presets(root string, lib *game.Library) []Found {
	out := []Found{}
	dirs, _ := filepath.Glob(filepath.Join(root, "server", "presets", "*"))
	for _, d := range append(dirs, filepath.Join(root, "server", "cfg")) {
		if p, err := ReadPreset(d, lib); err == nil {
			out = append(out, Found{Path: d, Name: p.Name, Text: p.Parts[0].Text})
		}
		if len(out) == 40 {
			break
		}
	}
	return out
}

type Found struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Text string `json:"text"`
}
