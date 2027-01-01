package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/grafik"
	"linkespur/internal/netz"
	"linkespur/internal/server"
	"linkespur/internal/spiel"
)

// Driver sind Vorlieben, die nur für dich gelten, egal auf welchem Server.
type Driver struct {
	Direct    bool `json:"direct"` // sofort ins Spiel statt ins Fenster des Content Managers
	Aids      bool `json:"aids"`   // die Fahrhilfen hier beim Start setzen
	Auto      bool `json:"auto"`   // Automatik
	Clutch    bool `json:"clutch"`
	Blip      bool `json:"blip"`
	Line      bool `json:"line"`
	Brake     bool `json:"brake"`
	ABS       int  `json:"abs"` // 0 aus, 1 wie ab Werk, 2 immer
	TC        int  `json:"tc"`
	Stability int  `json:"stability"` // Prozent
	Follow    bool `json:"follow"`    // bei einem Map-Wechsel automatisch mitkommen
}

func defaultDriver() Driver {
	return Driver{Direct: true, Follow: true, Clutch: true, Blip: true, ABS: 1, TC: 1}
}

func (d *Driver) normalize() {
	d.ABS, d.TC, d.Stability = max(0, min(2, d.ABS)), max(0, min(2, d.TC)), max(0, min(100, d.Stability))
}

// assists schreibt die Fahrhilfen so, wie der Content Manager sie speichert.
func (d Driver) assists() []byte {
	raw, _ := json.Marshal(map[string]any{
		"IdealLine": d.Line, "AutoBlip": d.Blip, "StabilityControl": float64(d.Stability), "AutoBrake": d.Brake, "AutoShifter": d.Auto,
		"SlipSteam": 1.0, "AutoClutch": d.Clutch, "Abs": d.ABS, "TractionControl": d.TC,
		"VisualDamage": true, "Damage": 100.0, "TyreWear": 1.0, "FuelConsumption": 1.0, "TyreBlankets": true,
	})
	return raw
}

// Seat ist ein Auto auf einem Server und wie oft es noch frei ist.
type Seat struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Total int    `json:"total"`
	Free  int    `json:"free"`
	Have  bool   `json:"have"`
	Werte string `json:"werte"` // klein daneben: PS, Nm, kg
}

// werte fasst Leistung, Drehmoment und Gewicht eines Autos in eine Zeile.
func werte(ps string, nm, kg int) string {
	var w []string
	if ps != "" {
		w = append(w, ps)
	}
	if nm > 0 {
		w = append(w, strconv.Itoa(nm)+" Nm")
	}
	if kg > 0 {
		w = append(w, strconv.Itoa(kg)+" kg")
	}
	return strings.Join(w, " · ")
}

func seats(d details, lib *game.Library, names map[string]string) []Seat {
	out := []Seat{}
	for _, c := range d.Players.Cars {
		if !c.IsEntryList && !c.IsConnected {
			continue // Verkehr oder ein Platz, der für jemand anderen reserviert ist
		}
		i := slices.IndexFunc(out, func(s Seat) bool { return s.ID == c.Model })
		if i < 0 {
			s := Seat{ID: c.Model, Name: names[c.Model]}
			if lib != nil {
				if x := lib.Car(c.Model); x != nil {
					s.Name, s.Have = x.Name, true
					s.Werte = werte(x.Power, x.NM, x.KG)
				}
			}
			if s.Name == "" {
				s.Name = c.Model
			}
			out, i = append(out, s), len(out)
		}
		out[i].Total++
		if !c.IsConnected {
			out[i].Free++
		}
	}
	return out
}

// Ziel ist eine Fahrt auf den eigenen oder einen fremden Server.
type Ziel struct {
	ID     string // Freund, leer = eigener Server
	Car    string
	Window bool   // über das Fenster des Content Managers
	Force  bool   // auch wenn etwas fehlt
	Any    bool   // notfalls mit einem anderen Auto
	Optik  string // Antwort auf die Grafik-Frage: host, eigen oder so
}

var (
	errNoSteam  = errors.New("ohne Steam-Nummer")
	errPassword = errors.New("Der Server will ein Passwort. Trag es unter „Fahren“, „Freunde“ ein.")
)

func (a *App) Join(z Ziel) error {
	host, port, pw := "127.0.0.1", 0, ""
	track, layout := "", "" // nur beim eigenen Server schon bekannt
	var needs []Need
	if z.ID == "" {
		a.mu.Lock()
		if a.sess == nil {
			a.mu.Unlock()
			return errors.New("Der Server läuft nicht.")
		}
		s := a.sess.settings
		a.mu.Unlock()
		port, pw, track, layout = s.HTTPPort, s.Password, s.Track, s.Layout
		if z.Car == "" {
			z.Car = s.Car
		}
	} else {
		list := a.store.get().Friends
		i := slices.IndexFunc(list, func(f Friend) bool { return f.ID == z.ID })
		if i < 0 {
			return errors.New("Diesen Server gibt es nicht mehr.")
		}
		f, note := a.reach(list[i])
		if note != "" {
			return errors.New(note)
		}
		host, port, pw = f.Host, f.Port, f.Password
		if z.Car == "" {
			z.Car = f.Car
		} else if z.Car != list[i].Car {
			a.store.edit(func(c *Config) {
				for i := range c.Friends {
					if c.Friends[i].ID == z.ID {
						c.Friends[i].Car = z.Car
					}
				}
			})
		}
		a.mu.Lock()
		needs = a.friends[z.ID].must()
		a.mu.Unlock()
	}
	if spiel.Running() {
		return errors.New("Assetto Corsa läuft schon. Beende es zuerst, oder nimm im Spiel das Menü „Linke Spur“.")
	}
	if len(needs) > 0 && !z.Force {
		return errors.New("Dir fehlen noch Autos oder die Map. Lade sie zuerst.")
	}
	me := a.store.get().Driver
	r := &ritt{id: z.ID, car: z.Car, since: time.Now()}
	if me.Follow {
		var now server.Runde
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		fetchJSON(ctx, Friend{Host: host, Port: port}.base()+"/static/linkespur/runde.json", &now)
		cancel()
		r.run = now.Run
	}
	err := errNoSteam
	if !z.Window && me.Direct {
		err = a.straight(host, port, pw, z)
	}
	if errors.Is(err, errNoSteam) {
		err = a.drive(netz.JoinURL(host, port, pw), false, track, layout)
	}
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.stay, a.at = "", z.ID
	if a.ride, a.folge = nil, nil; me.Follow {
		a.ride = r
	}
	a.mu.Unlock()
	return nil
}

// straight startet das Spiel ohne Zwischenstopp. Dafür bekommt der Content
// Manager eine fertige Startdatei.
func (a *App) straight(host string, port int, pw string, z Ziel) error {
	want := z.Car
	steam := game.SteamID()
	if steam == "" {
		return errNoSteam
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	var d details
	if err := fetchJSON(ctx, Friend{Host: host, Port: port}.base()+"/api/details?guid="+steam, &d); err != nil || d.Port == 0 {
		return errNoSteam // kein AssettoServer: dann kennt sich der Content Manager besser aus
	}
	a.mu.Lock()
	lib, root := a.lib, a.root
	a.mu.Unlock()
	list := seats(d, lib, nil)
	i := slices.IndexFunc(list, func(s Seat) bool { return s.ID == want && s.Have && s.Free > 0 })
	if i < 0 && want != "" && !z.Any && slices.ContainsFunc(list, func(s Seat) bool { return s.ID == want }) {
		return errors.New("Dieses Auto ist auf dem Server gerade komplett vergeben. Nimm ein anderes.")
	}
	if i < 0 {
		i = slices.IndexFunc(list, func(s Seat) bool { return s.Have && s.Free > 0 })
	}
	if i < 0 {
		if slices.ContainsFunc(list, func(s Seat) bool { return s.Free > 0 }) {
			return errors.New("Von den freien Autos auf diesem Server hast du keins.")
		}
		return errors.New("Der Server ist voll.")
	}
	track, layout := d.where()
	ride := game.Ride{
		Car: list[i].ID, Track: track, Layout: layout, IP: host, Port: d.Port, HTTPPort: port,
		Server: clip(oneLine(d.Name)), Password: pw, Steam: steam, Features: d.Features,
	}
	for _, c := range d.Players.Cars { // so sieht das Auto beim Laden schon richtig aus
		c.Skin, _, _ = strings.Cut(c.Skin, "/") // dahinter stehen nur Rechte für den Custom Shaders Patch
		if c.Model == ride.Car && c.IsEntryList && !c.IsConnected && game.ValidID(c.Skin) && isDir(filepath.Join(root, "content", "cars", c.Model, "skins", c.Skin)) {
			ride.Skin = c.Skin
			break
		}
	}
	dir := filepath.Join(a.data, "start")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.New("Die Startdatei lässt sich nicht schreiben.")
	}
	file := filepath.Join(dir, "race.ini")
	if err := os.WriteFile(file, game.RaceINI(game.LastRace(), ride), 0o600); err != nil {
		return errors.New("Die Startdatei lässt sich nicht schreiben.")
	}
	link := "acmanager://race/config?configFile=" + escape(file)
	if me := a.store.get().Driver; me.Aids {
		file := filepath.Join(dir, "hilfen.json")
		if os.WriteFile(file, me.assists(), 0o644) == nil {
			link += "&assistsFile=" + escape(file)
		}
	}
	return a.drive(link, true, track, layout)
}

func escape(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

func oneLine(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 {
			return -1
		}
		return r
	}, s))
}

func isDir(p string) bool { i, err := os.Stat(p); return err == nil && i.IsDir() }

// pflege legt nach einem Update des Launchers die neuen Grafik-Skripte ins Spiel,
// auch für alle, die danach am Launcher vorbei losfahren.
func (a *App) pflege() {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	if !spiel.Running() {
		c := a.store.get().Grafik
		a.look.Schone(c, root, 0) // falls der Launcher mitten in einer Fahrt zuging
		a.look.Refresh(c, root)
	}
}

// drive übergibt an den Content Manager und legt im Sparmodus das Fenster
// schlafen, damit das Spiel die Grafikkarte für sich hat. direct heißt: Das Spiel
// kommt von selbst. Sonst wartet erst der Content Manager auf einen Klick.
func (a *App) drive(link string, direct bool, track, layout string) error {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	c := a.store.get().Grafik
	a.look.Refresh(c, root)
	a.look.Schone(c, root, game.MapGroesse(root, track, layout)) // geht es nicht, fährt man eben so
	if err := a.open(link); err != nil {
		return err
	}
	a.mu.Lock()
	a.launched = time.Time{}
	if direct {
		a.launched = time.Now()
	}
	a.mu.Unlock()
	if a.OnDrive != nil && a.store.get().Settings.Light {
		time.AfterFunc(1500*time.Millisecond, a.OnDrive)
	}
	return nil
}

// Spiel ist, was die Oberfläche über das laufende Assetto Corsa zeigt.
type Spiel struct {
	spiel.Stand
	CarName string `json:"carName"`
	Coming  bool   `json:"coming"` // gestartet, aber noch nicht da
}

// watchGame schaut dem Spiel zu, solange jemand den Launcher sieht.
func (a *App) watchGame() {
	var w spiel.Wache
	var with grafik.Wahl // die Grafik, mit der das laufende Spiel gestartet ist
	was, track, fsr := false, "", 0
	var began time.Time
	for {
		s := Spiel{Stand: w.Look(time.Now())}
		if s.Running && !was {
			with, fsr = a.store.get().Grafik, a.look.Look().Anzeige.FSR
			began = time.Now()
		}
		if s.Track != "" {
			track = s.Track
		}
		if was && !s.Running {
			a.drove(w.Fahrt(), track, with, fsr)
			why := a.crashed(began)
			a.mu.Lock()
			root := a.root
			a.mu.Unlock()
			a.look.Schone(a.store.get().Grafik, root, 0) // wieder wie vor der Fahrt
			a.mu.Lock()
			a.at, a.crash = "", why
			a.mu.Unlock()
		}
		was = s.Running
		a.mu.Lock()
		if s.Running {
			a.launched, a.crash = time.Time{}, ""
			if a.lib != nil {
				if c := a.lib.Car(s.Car); c != nil {
					s.CarName = c.Name
				}
			}
		}
		s.Coming = !s.Running && !a.launched.IsZero() && time.Since(a.launched) < 90*time.Second
		a.game = s
		active := time.Since(a.seen) < 5*time.Second
		a.mu.Unlock()
		if active {
			time.Sleep(500 * time.Millisecond)
		} else {
			time.Sleep(4 * time.Second)
		}
	}
}

// crashed schaut nach, ob das Spiel abgestürzt ist und woran es lag.
func (a *App) crashed(began time.Time) string {
	file := filepath.Join(game.Docs(), "logs", "log.txt")
	if st, err := os.Stat(file); game.Docs() == "" || err != nil || st.ModTime().Before(began.Add(-time.Minute)) || st.Size() > 64<<20 {
		return "" // von einer anderen Fahrt
	}
	raw, _ := os.ReadFile(file)
	a.mu.Lock()
	lib := a.lib
	a.mu.Unlock()
	return spiel.Crash(strings.ToValidUTF8(string(raw), "?"), func(id string) string {
		if lib != nil {
			if c := lib.Car(id); c != nil {
				return c.Name
			}
		}
		return id
	})
}

// carNotes sagt für ein installiertes Auto, was gegen das Losfahren spricht.
// now ist, was die Oberfläche gerade eingestellt hat („10“: erweiterte Physik an,
// automatische Kupplung aus). Gespeichert ist das erst einen Moment später.
func (a *App) carNotes(root, id string, build int, now string) []game.Note {
	s := a.store.get().Settings
	if len(now) == 2 {
		s.ExtPhysics, s.AutoClutch = now[0] == '1', now[1] == '1'
	}
	return game.CarTech(root, id).Check(build, s.ExtPhysics, s.AutoClutch)
}

// Doctor prüft alle Autos, die auf dem Server stehen.
type Doctor struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Notes []game.Note `json:"notes"`
}

func (a *App) Doctor(now string) []Doctor {
	a.mu.Lock()
	lib, root, build := a.lib, a.root, a.setup.CSPBuild
	a.mu.Unlock()
	out := []Doctor{}
	if lib == nil {
		return out
	}
	for _, c := range lib.Cars {
		if c.Traffic {
			continue
		}
		if n := a.carNotes(root, c.ID, build, now); len(n) > 0 {
			out = append(out, Doctor{c.ID, c.Name, n})
		}
	}
	slices.SortStableFunc(out, func(x, y Doctor) int { return rank(x) - rank(y) })
	return out
}

func rank(d Doctor) int {
	if slices.ContainsFunc(d.Notes, func(n game.Note) bool { return n.Bad }) {
		return 0
	}
	return 1
}

// blockers nennt die Autos, die auf diesem Server wahrscheinlich nicht fahren.
func (a *App) blockers(ids []string, root string, lib *game.Library, build int) string {
	var bad []string
	for _, id := range ids {
		if c := lib.Car(id); c != nil && slices.ContainsFunc(a.carNotes(root, id, build, ""), func(n game.Note) bool { return n.Bad }) {
			bad = append(bad, c.Name)
		}
	}
	switch len(bad) {
	case 0:
		return ""
	case 1:
		return bad[0] + " fährt so wahrscheinlich nicht. Warum, steht beim Auto unter „Alle Angaben“."
	}
	return fmt.Sprintf("%d Autos fahren so wahrscheinlich nicht: %s. Warum, steht unter „Einstellungen“, „Check“.", len(bad), strings.Join(bad[:min(len(bad), 4)], ", "))
}
