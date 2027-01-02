package server

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"linkespur/internal/game"
)

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TrackName hängt der Map die Erlaubnis für erweiterte Physik an ("D" steht
// für Autos und Map). Ohne sie bekommen Autos mit eigener Physik online keine
// Kraft vom Motor, weil der Custom Shaders Patch ihre Physik abschaltet.
func TrackName(s Settings) string {
	if s.ExtPhysics {
		return fmt.Sprintf("csp/%d/../D/../%s", game.MinCSP, s.Track)
	}
	return s.Track
}

// inRace: Verbrauch und Verschleiß laufen von allein nur im Rennen.
func (s Settings) inRace(v int) int {
	if v < 0 {
		return 100 * b2i(s.Mode == "race")
	}
	return v
}

func serverCfg(s Settings, p Plan, admin string) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\r\n", a...) }
	race := s.Mode == "race"
	w("[SERVER]")
	w("NAME=%s", s.Name)
	w("PASSWORD=%s", s.Password)
	w("ADMIN_PASSWORD=%s", admin)
	w("TRACK=%s", TrackName(s))
	w("CONFIG_TRACK=%s", s.Layout)
	w("MAX_CLIENTS=%d", p.Players+p.Traffic)
	w("UDP_PORT=%d", s.Port)
	w("TCP_PORT=%d", s.Port)
	w("HTTP_PORT=%d", s.HTTPPort)
	w("CLIENT_SEND_INTERVAL_HZ=%d", s.SendRate)
	// 13:00 Uhr ist Sonnenwinkel 0, jede Stunde sind 16 Grad.
	w("SUN_ANGLE=%.2f", (float64(s.Minutes)/60-13)*16)
	w("TIME_OF_DAY_MULT=%d", s.TimeSpeed)
	w("LOOP_MODE=1")
	w("ABS_ALLOWED=%d", s.ABS)
	w("TC_ALLOWED=%d", s.TC)
	w("STABILITY_ALLOWED=%d", b2i(s.Stability))
	w("AUTOCLUTCH_ALLOWED=%d", b2i(s.AutoClutch))
	w("TYRE_BLANKETS_ALLOWED=%d", b2i(s.Blankets))
	w("FORCE_VIRTUAL_MIRROR=%d", b2i(s.Mirror))
	w("FUEL_RATE=%d", s.inRace(s.Fuel))
	w("TYRE_WEAR_RATE=%d", s.inRace(s.TyreWear))
	w("DAMAGE_MULTIPLIER=%d", s.Damage)
	// Ohne RACE_GAS_PENALTY_DISABLED nimmt das Spiel nach einem Abkürzer für
	// ein paar Sekunden das Gas weg. Das will nur, wer es ausdrücklich wählt.
	strafe := s.strafen()
	if race && strafe.Cuts != "egal" {
		w("ALLOWED_TYRES_OUT=3")
	} else {
		w("ALLOWED_TYRES_OUT=-1")
	}
	w("RACE_GAS_PENALTY_DISABLED=%d", b2i(!race || strafe.Cuts != "gas"))
	w("START_RULE=%d", strafe.JumpStart)
	w("RACE_EXTRA_LAP=%d", b2i(race && s.RaceBy == "time" && s.ExtraLap))
	w("REVERSED_GRID_RACE_POSITIONS=%d", s.Reversed*b2i(race))
	w("REGISTER_TO_LOBBY=0")
	w("RESULT_SCREEN_TIME=30")
	w("RACE_OVER_TIME=%d", s.OverTime)
	if s.Welcome != "" {
		w("WELCOME_MESSAGE=cfg/welcome.txt")
	} else {
		w("WELCOME_MESSAGE=")
	}
	w("")
	if race {
		warmup := s.Warmup
		if warmup == 0 && s.Quali == 0 { // sonst startet das Rennen, während die Freunde noch laden
			warmup = 5
		}
		if warmup > 0 {
			w("[PRACTICE]\r\nNAME=Warmfahren\r\nTIME=%d\r\nIS_OPEN=1\r\n", warmup)
		}
		if s.Quali > 0 {
			w("[QUALIFY]\r\nNAME=Qualifying\r\nTIME=%d\r\nIS_OPEN=1\r\n", s.Quali)
		}
		laps, minutes := s.Laps, 0
		if s.RaceBy == "time" {
			laps, minutes = 0, s.RaceMinutes
		}
		w("[RACE]\r\nNAME=Rennen\r\nLAPS=%d\r\nTIME=%d\r\nWAIT_TIME=%d\r\nIS_OPEN=1\r\n", laps, minutes, s.WaitTime)
	} else {
		w("[PRACTICE]\r\nNAME=Freie Fahrt\r\nTIME=120\r\nIS_OPEN=1\r\nINFINITE=1\r\n")
	}
	w("[DYNAMIC_TRACK]\r\nSESSION_START=%d\r\nRANDOMNESS=0\r\nSESSION_TRANSFER=100\r\nLAP_GAIN=0\r\n", s.Grip)
	w("[WEATHER_0]\r\nGRAPHICS=3_clear_type=%d\r\nBASE_TEMPERATURE_AMBIENT=%d\r\nBASE_TEMPERATURE_ROAD=5\r\nVARIATION_AMBIENT=0\r\nVARIATION_ROAD=0", Weathers[s.Weather], s.ambient())
	w("WIND_BASE_SPEED_MIN=%d\r\nWIND_BASE_SPEED_MAX=%d\r\nWIND_BASE_DIRECTION=0\r\nWIND_VARIATION_DIRECTION=0", s.Wind/2, s.Wind)
	return b.String()
}

// ambient ist die Lufttemperatur, passend zu Uhrzeit und Wetter.
func (s Settings) ambient() int {
	if !s.TempAuto {
		return s.Temp
	}
	if s.Weather == "Snow" {
		return 1
	}
	if s.Minutes < 6*60 || s.Minutes > 21*60 {
		return 15
	}
	return 24
}

// rights hängt an die Lackierung, was der Custom Shaders Patch einem Fahrer
// erlaubt: zu den Sprungpunkten springen, die Farbe ändern, beides.
func rights(jump, paint bool) string {
	switch {
	case jump && paint:
		return "/ADAn"
	case jump:
		return "/ACA3"
	case paint:
		return "/ABAH"
	}
	return ""
}

func entryList(list []entry, rights string) string {
	var b strings.Builder
	for i, e := range list {
		if !e.AI && e.Skin != "" {
			e.Skin += rights
		}
		fmt.Fprintf(&b, "[CAR_%d]\r\nMODEL=%s\r\nSKIN=%s\r\nSPECTATOR_MODE=0\r\nDRIVERNAME=\r\nTEAM=\r\nGUID=%s\r\nBALLAST=%d\r\nRESTRICTOR=%d\r\n", i, e.Model, e.Skin, e.Owner, e.Tune.Ballast, e.Tune.Restrictor)
		if e.AI {
			b.WriteString("AI=fixed\r\n")
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

// Länder mit Linksverkehr: dort ist die rechte Spur die schnelle.
var leftHand = []string{"japan", "united kingdom", "great britain", "england", "scotland", "wales", "ireland", "australia", "new zealand", "india", "south africa", "thailand", "hong kong", "malaysia", "singapore", "indonesia"}

// plugin heißt der Zusatz, mit dem der Verkehr die Spur wechselt.
const plugin = "LinkeSpurVerkehr"

func (s Settings) bots(p Plan) bool { return s.Mode == "traffic" && p.Traffic > 0 }

// Moves sagt, ob der Server den Zusatz für den Verkehr bekommt. Ohne ihn bleibt
// jeder Bot für immer in seiner Spur, und wo zwei zusammenlaufen, fahren sie
// ineinander.
func (s Settings) Moves(p Plan) bool { return s.bots(p) }

const moveFile = "cfg/linkespur_verkehr.json"

// Retune ändert den Verkehr eines laufenden Servers.
func Retune(dir string, s Settings) error {
	path := filepath.Join(dir, filepath.FromSlash(moveFile))
	if _, err := os.Stat(path); err != nil {
		return err
	}
	return os.WriteFile(path, moveCfg(s), 0o644)
}

// moveCfg liest der Zusatz alle zwei Sekunden neu.
func moveCfg(s Settings) []byte {
	raw, _ := json.Marshal(map[string]any{"platz": s.Flash, "spurwechsel": s.LaneChange, "pendeln": true})
	return raw
}

// extra ist, was in die Einstellungen des Servers gehört, aber niemand einstellt.
type extra struct {
	rcon    int
	country string
	moves   bool    // mit Zusatz für den Verkehr
	gap     float64 // Meter zwischen zwei Punkten der Traffic-Linie
	rides   map[string]float64
}

func extraCfg(s Settings, p Plan, x extra) string {
	offset := -s.LaneGap
	for _, c := range leftHand {
		if strings.Contains(strings.ToLower(x.country), c) {
			offset = s.LaneGap
		}
	}
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	race := s.Mode == "race"
	w("MinimumCSPVersion: %d", game.MinCSP)
	w("UseSteamAuth: false")
	bots := s.bots(p)
	w("EnableAi: %t", bots)
	if x.moves {
		w("EnablePlugins:\n- %s", plugin)
	}
	w("EnableUPnP: false") // macht der Launcher selbst, mit verständlicher Rückmeldung
	w("EnableServerDetails: true")
	w("ServerDescription: 'Gestartet mit Linke Spur. %s'", strings.ReplaceAll(strings.Join(Rules(s), ", "), "'", ""))
	w("EnableWeatherFx: true")
	w("EnableGlobalDrs: %t", !race)
	w("EnableUnlimitedP2P: %t", !race)
	w("ForceLights: %t", s.Headlights)
	w("EnableSessionVote: %t", s.Votes)
	w("EnableKickPlayerVote: %t", s.Votes)
	w("VoteKickMinimumConnectedPlayers: 3")
	w("PlayerLoadingTimeoutMinutes: %d", s.LoadMinutes)
	w("PlayerChecksumTimeoutSeconds: 90") // langsame Platten brauchen bei großen Maps länger als 40 Sekunden
	w("ForceServerTrackParams: true")     // die Sonne steht bei allen gleich
	w("RconPort: %d", x.rcon)
	w("IgnoreConfigurationErrors:")
	w("  MissingCarChecksums: true")
	w("  MissingTrackParams: true")
	w("  UnsafeAdminWhitelist: true")
	if !bots {
		return b.String()
	}
	d := s.flow()
	w("AiParams:")
	w("  AutoAssignTrafficCars: false")
	w("  HideAiCars: true")
	w("  NamePrefix: 'Verkehr'")
	w("  MaxSpeedKph: %d", s.Speed)
	w("  RightLaneOffsetKph: %d", offset)
	w("  MaxSpeedVariationPercent: %.2f", float64(s.SpeedSpread)/100)
	w("  CorneringSpeedFactor: %.2f", float64(s.CornerSpeed)/100)
	w("  MinAiSafetyDistanceMeters: %d", d.minGap)
	w("  MaxAiSafetyDistanceMeters: %d", d.maxGap)
	w("  MinCollisionStopTimeSeconds: %d", s.CrashStop)
	w("  MaxCollisionStopTimeSeconds: %d", s.CrashStop+2)
	w("  MaxPlayerDistanceToAiSplineMeters: 12")
	w("  EnableDaytimeLights: %t", s.DayLights)
	w("  TwoWayTraffic: %t", s.TwoWay || p.Both)
	w("  WrongWayTraffic: true")
	// 150 bis 600 Meter voraus. Üblich sind 1,5 Meter je Punkt, bei anderen
	// Linien stünde der Verkehr sonst vor der Nase oder kilometerweit weg.
	if x.gap > 0 && (x.gap < 1.2 || x.gap > 1.9) {
		w("  MinSpawnDistancePoints: %d", max(4, int(150/x.gap)))
		w("  MaxSpawnDistancePoints: %d", max(12, int(600/x.gap)))
	}
	if s.PerPlayer > 0 {
		w("  AiPerPlayerTargetCount: %d", s.PerPlayer)
	}
	// Die Linie liegt für ein übliches Auto richtig. Höher und tiefer gebaute
	// Verkehrsautos bekommen ihren eigenen Wert, sonst stecken sie im Boden.
	lift := float64(s.BotHeight) / 100
	if s.BotHeight != 0 {
		w("  SplineHeightOffsetMeters: %.3f", lift)
	}
	if len(x.rides) > 0 {
		w("  CarSpecificOverrides:")
		for _, id := range slices.Sorted(maps.Keys(x.rides)) {
			w("  - Model: '%s'", strings.ReplaceAll(id, "'", "''"))
			w("    SplineHeightOffsetMeters: %.3f", x.rides[id]-game.RideHeight+lift)
		}
	}
	if r := s.Rush(s.Minutes); r < 1 {
		w("  TrafficDensity: %.2f", r)
	}
	return b.String()
}

func cspExtra(s Settings, ext map[string]int, orte []game.Ort) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f+"\r\n", a...) }
	race := s.Mode == "race"
	w("[EXTRA_TWEAKS]")
	w("CUSTOM_MOTION = 1, RESET")
	if s.LagGuard && s.Mode != "traffic" { // der Verkehr springt beim Auftauchen immer
		w("JUMP_LIMIT = 0.3")
		w("JUMP_PAUSE_COLLISIONS_FOR = 3")
	}
	w("")
	w("[CUSTOM_PHYSICS]")
	w("REAL_MASS = 1")
	w("NEW_MOTION_PREDICTION = 1")
	w("YIELDING_COLLIDERS = 1")
	w("")
	w("[PHYSICS_EXPERIMENTS]")
	w("EQUALIZE_PITS_CHECK = 1")
	w("AWAKE_IN_PITS = 2") // das Auto bleibt in der Box wach
	w("")
	w("[EXTRA_RULES]")
	// Das Spiel misst Falschfahren an der Ideallinie der Map und irrt sich:
	// auf der Gegenfahrbahn, an Kreuzungen, auf engen Pässen. Darum auch im
	// Rennen nur, wenn der Host es so will.
	if s.NoPenalties || s.WrongWay {
		w("ALLOW_WRONG_WAY = 1")
	}
	if s.NoTeleport {
		w("NO_BACK_TO_PITS = 1")
	}
	if s.Slipstream != 100 {
		w("SLIPSTREAM_MULT = %.2f", float64(s.Slipstream)/100)
	}
	if !s.RainPhysics {
		w("DISABLE_RAIN_PHYSICS = 1")
	}
	if s.NoAutoBrake {
		w("DISABLE_AUTOBRAKING = 1")
	}
	if s.AFK > 0 {
		w("AFK_AUTOKICK = %d, INPUT", s.AFK)
	}
	w("")
	if !race && !s.PitLimit {
		w("[PITS_SPEED_LIMITER]")
		w("DISABLE_FORCED = 1")
		w("KEEP_COLLISIONS = 0")
		w("")
	}
	if s.Rescue {
		w("[EMERGENCY_RESET]")
		w("FALL = 5")
		w("COLLISION = 8")
		w("")
	}
	if s.Contact == "weich" {
		w("[CUSTOM_COLLISIONS]")
		w("SOFT_CFM = 0.001")
		w("INTENSITY = 0.5")
		w("")
	}
	if len(orte) > 0 {
		w("[TELEPORT_DESTINATIONS]")
		for i, o := range orte {
			w("POINT_%d = %s", i, strings.ReplaceAll(o.Name, ",", " "))
			if o.Group != "" {
				w("POINT_%d_GROUP = %s", i, strings.ReplaceAll(o.Group, ",", " "))
			}
			w("POINT_%d_POS = %.2f, %.2f, %.2f", i, o.X, o.Y, o.Z)
			w("POINT_%d_HEADING = %.0f", i, o.Head)
		}
		w("")
	}
	if s.Paint && !race {
		w("[CUSTOM_COLOR]")
		w("ALLOW_EVERYWHERE = 1")
		w("")
	}
	script := func(name, file string, body []byte) {
		sum := md5.Sum(body) // neue Fassung, neue Adresse: sonst nimmt das Spiel die alte aus dem Zwischenspeicher
		w("[SCRIPT_%s]", name)
		w("SCRIPT = 'http://{ServerIP}:{ServerHTTPPort}/static/linkespur/%s?v=%x'", file, sum[:4])
		w("")
	}
	if s.Mode == "traffic" && s.Score {
		script("LINKESPUR", "punkte.lua", pointsScript(s))
	}
	if !race && (s.Games || s.Drift) {
		script("LINKESPUR_SPIELE", "spiele.lua", gamesScript(s))
	}
	if s.Radar {
		script("LINKESPUR_RADAR", "radar.lua", radar)
	}
	if s.Kurven {
		script("LINKESPUR_KURVEN", "kurven.lua", kurven)
	}
	if race {
		script("LINKESPUR_RENNEN", "rennen.lua", raceScript(s))
	}
	script("LINKESPUR_REGEN", "regen.lua", regen)                        // Regen sehen auch die ohne Kaufpatch
	script("LINKESPUR_HELFER", "helfer.lua", helperScript(s, ext, orte)) // immer, sonst kommt ohne Launcher niemand auf die nächste Map mit
	return b.String()
}

// gamesScript gibt den Spielen mit, was auf diesem Server gespielt wird.
func gamesScript(s Settings) []byte {
	return append(fmt.Appendf(nil, "local REGELN = { spiele = %t, drift = %t, geister = %t, punkte = %t }\n",
		s.Games, s.Drift, s.Contact == "aus", s.Mode == "traffic" && s.Score), spiele...)
}

// raceScript gibt der Rennanzeige mit, wie viele Runden gefahren werden.
func raceScript(s Settings) []byte {
	runden := s.Laps
	if s.RaceBy == "time" {
		runden = 0
	}
	return append(fmt.Appendf(nil, "local RUNDEN = %d\n", runden), rennen...)
}

// helperScript gibt dem Skript im Spiel mit, was auf diesem Server erlaubt ist
// und welche Autos (ext) eine erweiterte Physik mitbringen.
func helperScript(s Settings, ext map[string]int, orte []game.Ort) []byte {
	var own, places strings.Builder
	for _, id := range slices.Sorted(maps.Keys(ext)) {
		fmt.Fprintf(&own, "[%q] = %d, ", id, ext[id])
	}
	var groups []string
	list := map[string][]game.Ort{}
	for _, o := range orte { // „Tatsumi PA“ mit zehn Stellplätzen ist im Menü ein Eintrag
		n := o.Group
		if n == "" {
			n = o.Name
		}
		if list[n] == nil {
			groups = append(groups, n)
		}
		list[n] = append(list[n], o)
	}
	for _, n := range groups {
		fmt.Fprintf(&places, "{ name = %q, ", n)
		for _, o := range list[n] {
			fmt.Fprintf(&places, "{ %.2f, %.2f, %.2f, %.0f }, ", o.X, o.Y, o.Z, o.Head)
		}
		places.WriteString("}, ")
	}
	head := fmt.Sprintf("local REGELN = { rennen = %t, geister = %t, menue = %t, physik = %t, springen = %t, wahl = %t, retten = %t, eigene = { %s} }\n",
		s.Mode == "race", s.Contact == "aus", s.Helper, s.ExtPhysics, !s.NoTeleport, s.MapVote, s.Rescue, own.String())
	head += "local ORTE = { " + places.String() + "}\n"
	return append([]byte(head), helfer...)
}

// jumps: Sprungpunkte der Map, soweit man auf diesem Server springen darf.
func jumps(s Settings, splines string) []game.Ort {
	if s.Mode == "race" || s.NoTeleport {
		return nil
	}
	return game.Orte(splines, s.Track)
}

// Rules nennt in wenigen Worten, was von einer normalen Runde abweicht. Das
// lesen die Freunde, bevor sie beitreten.
func Rules(s Settings) []string {
	out := feel(s)
	add := func(ok bool, f string, a ...any) {
		if ok {
			out = append(out, fmt.Sprintf(f, a...))
		}
	}
	add(s.Mode == "traffic" && s.Flash, "Lichthupe räumt die Spur")
	add(s.NoTeleport, "kein Zurück in die Box")
	add(s.Headlights, "Licht ist Pflicht")
	add(s.AFK > 0, "wer %d Minuten nichts tut, fliegt", s.AFK)
	add(s.NoPenalties, "keine Strafen")
	if s.Mode == "traffic" && s.Score && !s.NoPenalties {
		add(s.CrashCost == "egal", "Crashes kosten nichts")
		add(s.CrashCost == "kombi", "Crash kostet die Kombi")
		add(s.CrashCost == "leben" && s.Lives != 3, "Leben je Lauf: %d", s.Lives)
	}
	if s.Mode == "race" {
		add(s.RaceBy == "laps", "%d Runden", s.Laps)
		add(s.RaceBy == "time", "%d Minuten", s.RaceMinutes)
		add(s.strafen().Cuts == "gas", "Abkürzen kostet Gas")
		add(s.Reversed > 0, "zweites Rennen gedreht")
	}
	return out
}

// feel beschreibt, wie sich die Autos auf dem Server fahren.
func feel(s Settings) []string {
	out := []string{}
	add := func(ok bool, f string, a ...any) {
		if ok {
			out = append(out, fmt.Sprintf(f, a...))
		}
	}
	aid := []string{"verboten", "wie ab Werk", "für alle"}
	add(s.ABS == s.TC, "ABS und TC %s", aid[s.ABS])
	add(s.ABS != s.TC, "ABS %s, TC %s", aid[s.ABS], aid[s.TC])
	add(!s.AutoClutch, "Kupplung von Hand")
	add(s.Damage == 0, "kein Schaden")
	add(s.Damage > 0, "Schaden %d %%", s.Damage)
	fuel, wear := s.inRace(s.Fuel), s.inRace(s.TyreWear)
	add(fuel == 0, "kein Verbrauch")
	add(fuel > 0, "Verbrauch %d %%", fuel)
	add(wear > 0, "Reifen %d %%", wear)
	add(s.Grip < 100, "Grip %d %%", s.Grip)
	add(s.Slipstream != 100, "Windschatten %d %%", s.Slipstream)
	add(s.Contact == "weich", "weiche Kontakte")
	add(s.Contact == "aus", "Mitspieler ohne Kollision")
	return out
}

// Paket ist ein fertig gepackter Mod, den Mitspieler direkt laden können.
type Paket struct {
	Kind string `json:"kind"` // car | track
	ID   string `json:"id"`
	File string `json:"-"`
	Size int64  `json:"size"`
	ACD  string `json:"acd,omitempty"`
}

type cmEntry struct {
	File    string `json:"file"`
	Version string `json:"version,omitempty"`
}

// Lauf ist alles, woraus die Dateien für einen Start des Servers entstehen.
type Lauf struct {
	Dir, Root, Splines string
	Settings           Settings
	Plan               Plan
	Lib                *game.Library
	Packs              []Paket
	Maps               []Wahl // stehen im Spiel zur Wahl
	Admin              string
	Steam              string // Nummer des Gastgebers: Sein Platz in seiner Lackierung bleibt für ihn frei
	Run                string // Kennung: Ändert sie sich, ist der Server neu gestartet
	Rcon               int
	Stiff              bool // Verkehr ohne Zusatz, weil der Server mit ihm nicht startet
}

// Write legt alle Dateien an, die AssettoServer braucht.
func Write(a Lauf) error {
	dir, root, s, p, lib := a.Dir, a.Root, a.Settings, a.Plan, a.Lib
	for _, d := range []string{"cfg", "content", filepath.Join("wwwroot", "linkespur"), "system"} {
		full := filepath.Join(dir, d)
		if d == "cfg" {
			// data_track_params.ini behalten, den Rest neu schreiben
			for _, f := range []string{"extra_cfg.yml", "csp_extra_options.ini", "cm_wrapper_params.json", "welcome.txt"} {
				os.Remove(filepath.Join(full, f))
			}
			os.RemoveAll(filepath.Join(full, "cm_content"))
		} else if err := os.RemoveAll(full); err != nil {
			return fmt.Errorf("Serverordner lässt sich nicht aufräumen: %w", err)
		}
		if err := os.MkdirAll(full, 0o755); err != nil {
			return err
		}
	}
	list := entries(s, p, lib)
	if (p.PerCar > 1 || p.OwnOnly) && len(list) > 0 && list[0].Model == s.Car {
		list[0].Owner = a.Steam
	}
	country := ""
	if t := lib.Track(s.Track); t != nil {
		country = t.Country
	}
	type wheels struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Ext  int    `json:"ext,omitempty"` // nötige Fassung des Custom Shaders Patch
		// Werte, damit Freunde sie vor dem Beitreten sehen
		Power string `json:"power,omitempty"`
		NM    int    `json:"nm,omitempty"`
		KG    int    `json:"kg,omitempty"`
	}
	cast, ext := []wheels{}, map[string]int{}
	for _, id := range s.Garage() {
		c := lib.Car(id)
		if c == nil || !slices.ContainsFunc(list, func(e entry) bool { return e.Model == id }) {
			continue
		}
		w := wheels{ID: id, Name: c.Name, Power: c.Power, NM: c.NM, KG: c.KG}
		if t := game.CarTech(root, id); t.Ext {
			w.Ext = max(t.Build, game.MinCSP)
			ext[id] = w.Ext
		}
		cast = append(cast, w)
	}
	moves := s.Moves(p) && !a.Stiff
	if err := os.RemoveAll(filepath.Join(dir, "plugins", plugin)); err != nil {
		return fmt.Errorf("Serverordner lässt sich nicht aufräumen: %w", err)
	}
	orte := jumps(s, a.Splines)
	files := map[string]string{
		"cfg/server_cfg.ini":        serverCfg(s, p, a.Admin),
		"cfg/entry_list.ini":        entryList(list, rights(len(orte) > 0, s.Paint && s.Mode != "race")),
		"cfg/extra_cfg.yml":         extraCfg(s, p, extra{a.Rcon, country, moves, lineGap(root, a.Splines, s, p), botRides(root, s, p, list)}),
		"cfg/csp_extra_options.ini": cspExtra(s, ext, orte),
	}
	limit, _ := json.Marshal(map[string]any{"description": "", "downloadSpeedLimit": 0, "downloadPasswordOnly": s.Password != ""})
	files["cfg/cm_wrapper_params.json"] = string(limit)

	cars := map[string]cmEntry{}
	content := map[string]any{}
	for _, pk := range a.Packs {
		e := cmEntry{File: pk.File}
		if pk.Kind == "track" {
			content["track"] = e
		} else {
			cars[pk.ID] = e
		}
	}
	if len(cars) > 0 {
		content["cars"] = cars
	}
	if len(content) > 0 {
		raw, _ := json.MarshalIndent(content, "", "  ")
		files["cfg/cm_content/content.json"] = string(raw)
	}

	// Prüfsummen, damit der Launcher der Freunde andere Mod-Versionen erkennt.
	info := map[string]any{"launcher": 3, "run": a.Run, "strict": s.Strict, "track": s.Track, "layout": s.Layout, "mode": s.Mode, "packs": a.Packs, "maps": a.Maps, "players": p.Players, "traffic": p.Traffic, "rules": Rules(s), "extPhysics": s.ExtPhysics, "cars": cast}
	acd, sums, names := map[string]string{}, map[string]string{}, map[string]string{}
	for _, e := range list { // auch der Verkehr, sonst sehen Freunde die Autos nicht
		if _, ok := acd[e.Model]; !ok {
			sums[e.Model] = HashFile(filepath.Join(root, "content", "cars", e.Model, "data.acd"))
			if acd[e.Model] = ""; s.Strict { // Launcher bis 1.6 lassen bei einer Abweichung niemanden fahren
				acd[e.Model] = sums[e.Model]
			}
			if c := lib.Car(e.Model); c != nil {
				names[e.Model] = c.Name
			}
		}
	}
	if t := lib.Track(s.Track); t != nil {
		names[s.Track] = t.Name
		if l := t.Layout(s.Layout); l != nil {
			names[s.Track] = l.Name
		}
	}
	info["acd"], info["sums"], info["names"] = acd, sums, names // so heißt, was einem Freund fehlt
	raw, _ := json.Marshal(info)
	files["wwwroot/linkespur/info.json"] = string(raw)
	files["wwwroot/linkespur/runde.json"] = string(Runde{Run: a.Run}.JSON())
	files["wwwroot/linkespur/punkte.lua"] = string(pointsScript(s))
	files["wwwroot/linkespur/helfer.lua"] = string(helperScript(s, ext, orte))
	files["wwwroot/linkespur/spiele.lua"] = string(gamesScript(s))
	files["wwwroot/linkespur/radar.lua"] = string(radar)
	files["wwwroot/linkespur/kurven.lua"] = string(kurven)
	files["wwwroot/linkespur/regen.lua"] = string(regen)
	files["wwwroot/linkespur/rennen.lua"] = string(raceScript(s))
	if s.Welcome != "" {
		files["cfg/welcome.txt"] = s.Welcome
	}
	if moves {
		files["plugins/"+plugin+"/"+plugin+".dll"] = string(verkehr)
		files[moveFile] = string(moveCfg(s))
	}
	for name, body := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return mirror(dir, root, a.Splines, s, p, list)
}

// mirror kopiert nur die paar Dateien, die der Server braucht. Womit er die
// Dateien der Freunde vergleicht, bekommt er nur, wenn er streng sein soll.
// Sonst wirft er jeden raus, der ein Auto in einer etwas anderen Fassung hat.
func mirror(dir, root, splines string, s Settings, p Plan, list []entry) error {
	copyRel := func(rel ...string) error {
		p := filepath.Join(rel...)
		err := copyFile(filepath.Join(root, p), filepath.Join(dir, p))
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if s.Strict {
		if err := copyRel("system", "data", "surfaces.ini"); err != nil {
			return err
		}
	}
	// Zeitzonen der Maps liegen CSP bei, dann muss der Server sie nicht laden.
	params := filepath.Join(dir, "cfg", "data_track_params.ini")
	if err := copyFile(filepath.Join(root, "extension", "config", "data_track_params.ini"), params); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := addOrt(params, root, s.Track); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, e := range list {
		if seen[e.Model] {
			continue
		}
		seen[e.Model] = true
		car := filepath.Join("content", "cars", e.Model)
		if err := os.MkdirAll(filepath.Join(dir, car), 0o755); err != nil {
			return err
		}
		if !s.Strict {
			continue
		}
		for _, f := range []string{"data.acd", "collider.kn5"} {
			if err := copyRel(car, f); err != nil {
				return err
			}
		}
	}
	track := filepath.Join("content", "tracks", s.Track)
	base := track
	models := "models.ini"
	if s.Layout != "" {
		base = filepath.Join(track, s.Layout)
		models = "models_" + s.Layout + ".ini"
	}
	if err := os.MkdirAll(filepath.Join(dir, base), 0o755); err != nil {
		return err
	}
	files := [][]string{{base, "data", "drs_zones.ini"}}
	if s.Strict {
		files = append(files, []string{base, "data", "surfaces.ini"}, []string{track, models})
	}
	for _, f := range files {
		if err := copyRel(f...); err != nil {
			return err
		}
	}
	if s.Mode != "traffic" || p.Traffic == 0 {
		return nil
	}
	ai := filepath.Join(dir, base, "ai")
	if err := os.MkdirAll(ai, 0o755); err != nil {
		return err
	}
	lines, err := lineFiles(root, splines, s)
	if err != nil {
		return err
	}
	_, own := game.ImportedSpline(splines, s.Track, s.Layout)
	var copies []string
	for _, f := range lines {
		name := filepath.Base(f)
		if own { // heißt in unserem Ordner nach der Map
			name = "fast_lane" + filepath.Ext(f)
		}
		to := filepath.Join(ai, name)
		if err := game.CopyLine(f, to); err != nil {
			return err
		}
		copies = append(copies, to)
	}
	// Nur die Kopien im Serverordner. Lässt sich die Straße nicht messen,
	// bleibt die Linie, wie sie ist: lieber so fahren als gar nicht.
	game.Lift(root, s.Track, s.Layout, copies)
	return nil
}

// botRides nennt für jedes Verkehrsauto die Höhe seiner Mitte über der Straße.
func botRides(root string, s Settings, p Plan, list []entry) map[string]float64 {
	out := map[string]float64{}
	if !s.bots(p) {
		return out
	}
	for _, e := range list {
		if _, done := out[e.Model]; !e.AI || done {
			continue
		}
		if h := game.CarHeight(root, e.Model); h > 0 {
			out[e.Model] = h
		}
	}
	return out
}

// lineFiles nennt die Dateien der Traffic-Linie, mit der diese Map fährt.
func lineFiles(root, splines string, s Settings) (list []string, err error) {
	if f, ok := game.ImportedSpline(splines, s.Track, s.Layout); ok {
		return []string{f}, nil
	}
	src := game.SplineDir(root, s.Track, s.Layout)
	if src == "" {
		return nil, fmt.Errorf("Für diese Map fehlt die Traffic-Linie")
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return nil, err
	}
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if !e.IsDir() && (n == "config.yml" || n == "fast_lane.aip" || strings.HasPrefix(n, "fast_lane") && strings.HasSuffix(n, ".ai")) {
			list = append(list, filepath.Join(src, e.Name()))
		}
	}
	return list, nil
}

func lineGap(root, splines string, s Settings, p Plan) float64 {
	if !s.bots(p) {
		return 0
	}
	list, _ := lineFiles(root, splines, s)
	return game.PointGap(slices.DeleteFunc(list, func(f string) bool { return strings.HasSuffix(f, ".yml") })...)
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
