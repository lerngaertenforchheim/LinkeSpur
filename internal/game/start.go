package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Ride beschreibt, womit das Spiel auf einen Server fährt.
type Ride struct {
	Car, Skin     string
	Track, Layout string
	IP            string
	Port          int
	HTTPPort      int
	Server        string
	Password      string
	Steam         string   // SteamID64, ohne die lässt der Server niemanden rein
	Features      []string // was der Server vom Custom Shaders Patch nutzt
}

type pair struct{ k, v string }

type section struct {
	name string
	kv   []pair
}

func (s *section) set(kv ...string) {
	for i := 0; i+1 < len(kv); i += 2 {
		p := pair{kv[i], kv[i+1]}
		if at := slices.IndexFunc(s.kv, func(x pair) bool { return x.k == p.k }); at >= 0 {
			s.kv[at] = p
		} else {
			s.kv = append(s.kv, p)
		}
	}
}

func (s *section) drop(match func(k string) bool) {
	s.kv = slices.DeleteFunc(s.kv, func(p pair) bool { return match(p.k) })
}

type sheet []*section

func readSheet(raw []byte) sheet {
	var out sheet
	for _, l := range strings.Split(string(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") && strings.Contains(l, "]") {
			out = append(out, &section{name: l[1:strings.Index(l, "]")]})
		} else if k, v, ok := strings.Cut(l, "="); ok && len(out) > 0 && !strings.HasPrefix(l, ";") {
			out[len(out)-1].set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
	return out
}

func (d *sheet) sec(name string) *section {
	for _, s := range *d {
		if s.name == name {
			return s
		}
	}
	s := &section{name: name}
	*d = append(*d, s)
	return s
}

func (d sheet) bytes() []byte {
	var b strings.Builder
	for _, s := range d {
		fmt.Fprintf(&b, "[%s]\r\n", s.name)
		for _, p := range s.kv {
			fmt.Fprintf(&b, "%s=%s\r\n", p.k, p.v)
		}
		b.WriteString("\r\n")
	}
	return []byte(b.String())
}

var lastRace = regexp.MustCompile(`^(CAR|SESSION|CONDITION)_\d+$|^(EVENT|SPECIAL_EVENT)$`)

// RaceINI baut die Startdatei des Spiels für eine Fahrt auf einem Server. base
// ist die Datei vom letzten Mal. Was darin nichts mit der Fahrt zu tun hat,
// bleibt stehen, genau so macht es auch der Content Manager.
func RaceINI(base []byte, r Ride) []byte {
	d := slices.DeleteFunc(readSheet(base), func(s *section) bool { return lastRace.MatchString(s.name) })
	cm := func(k string) bool { return strings.HasPrefix(k, "__CM_") || k == "__BACKGROUND_IMAGE" }
	for _, n := range []string{"LIGHTING", "RACE", "OPTIONS"} {
		d.sec(n).drop(cm)
	}
	d.sec("HEADER").set("VERSION", "2")
	for _, n := range []string{"BENCHMARK", "REPLAY", "RESTART", "__PREVIEW_GENERATION"} {
		d.sec(n).set("ACTIVE", "0")
	}
	d.sec("LAP_INVALIDATOR").set("ALLOWED_TYRES_OUT", "-1")
	race := d.sec("RACE")
	race.set("MODEL", r.Car, "MODEL_CONFIG", "", "SKIN", r.Skin, "TRACK", r.Track, "CONFIG_TRACK", r.Layout)
	if !slices.ContainsFunc(race.kv, func(p pair) bool { return p.k == "AI_LEVEL" }) {
		race.set("AI_LEVEL", "100")
	}
	d.sec("CAR_0").set("SETUP", "", "SKIN", r.Skin, "MODEL", "-", "MODEL_CONFIG", "", "BALLAST", "0", "RESTRICTOR", "0",
		"DRIVER_NAME", "", "NATION_CODE", "", "NATIONALITY", "")
	d.sec("OPTIONS").set("USE_MPH", "0")
	d.sec("GHOST_CAR").set("RECORDING", "0", "PLAYING", "0", "SECONDS_ADVANTAGE", "0", "LOAD", "0", "FILE", "", "ENABLED", "0")
	net := d.sec("REMOTE")
	net.kv = nil
	net.set("ACTIVE", "1", "SERVER_IP", r.IP, "SERVER_PORT", fmt.Sprint(r.Port), "SERVER_NAME", r.Server, "SERVER_HTTP_PORT", fmt.Sprint(r.HTTPPort),
		"REQUESTED_CAR", r.Car, "NAME", "", "TEAM", "", "GUID", r.Steam, "PASSWORD", r.Password, "__CM_EXTENDED", "1")
	if len(r.Features) > 0 {
		net.set("__FEATURES", strings.Join(r.Features, ","))
	}
	d.sec("SESSION_0").set("NAME", "Nothing", "TYPE", "1", "DURATION_MINUTES", "120")
	return d.bytes()
}

// LastRace liest die Startdatei der letzten Fahrt.
func LastRace() []byte {
	raw, _ := os.ReadFile(filepath.Join(Docs(), "cfg", "race.ini"))
	return raw
}

// Docs ist der Ordner, in dem das Spiel Einstellungen und Bilder ablegt.
func Docs() string {
	if dir := documents(); dir != "" {
		return filepath.Join(dir, "Assetto Corsa")
	}
	return ""
}
