package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Tech ist, was in den Physikdaten eines Autos darüber entscheidet, ob es
// losfährt.
type Tech struct {
	Read       bool   `json:"read"`       // die Daten waren lesbar
	Ext        bool   `json:"ext"`        // erweiterte Physik des Custom Shaders Patch
	Build      int    `json:"build"`      // nötige Fassung des Patch, 0 = nicht angegeben
	Script     bool   `json:"script"`     // rechnet Teile der Physik mit eigenem Skript
	HShifter   bool   `json:"hShifter"`   // H-Schaltung
	SelfClutch bool   `json:"selfClutch"` // kuppelt beim Schalten selbst
	AutoGears  bool   `json:"autoGears"`  // hat Werte für die Automatik
	TC         bool   `json:"tc"`
	ABS        bool   `json:"abs"`
	Gears      int    `json:"gears"`
	Drive      string `json:"drive"` // Heck | Front | Allrad
	Fuel       int    `json:"fuel"`  // Liter beim Start
}

// Note ist ein Hinweis zu einem Auto. Bad heißt: So fährt es wahrscheinlich nicht.
// Fix nennt die Einstellung, die das behebt.
type Note struct {
	Bad  bool   `json:"bad"`
	Text string `json:"text"`
	Fix  string `json:"fix"` // extPhysics | autoClutch | csp
}

// Check vergleicht ein Auto mit dem, was Server und Patch hergeben.
func (t Tech) Check(cspBuild int, extAllowed, autoClutch bool) []Note {
	out := []Note{}
	add := func(fix, f string, a ...any) { out = append(out, Note{fix != "", fmt.Sprintf(f, a...), fix}) }
	if t.Ext && !extAllowed {
		add("extPhysics", "Dieses Auto rechnet mit erweiterter Physik. Die ist auf deinem Server aus, dann kann ihm der Motor fehlen.")
	}
	if t.Ext && cspBuild > 0 && t.Build > cspBuild {
		add("csp", "Es braucht den Custom Shaders Patch ab Build %d, installiert ist %d.", t.Build, cspBuild)
	}
	if t.HShifter && !t.SelfClutch && !autoClutch {
		add("autoClutch", "H-Schaltung: Ohne automatische Kupplung geht nur mit Kupplungspedal ein Gang rein.")
	}
	if t.Read && !t.AutoGears {
		add("", "Der Mod hat keine Werte für die Automatik. Hängt er im falschen Gang: Strg+G im Spiel und von Hand schalten.")
	}
	if t.Read && t.Fuel < 5 {
		add("", "Startet mit fast leerem Tank.")
	}
	return out
}

var techCache sync.Map

// CarTech liest die Physikdaten eines Autos. Ergebnisse bleiben im Speicher,
// bis sich die Datei ändert.
func CarTech(root, id string) Tech {
	if !ValidID(id) {
		return Tech{}
	}
	dir := filepath.Join(root, "content", "cars", id)
	probe := filepath.Join(dir, "data.acd")
	st, err := os.Stat(probe)
	if err != nil {
		if st, err = os.Stat(filepath.Join(dir, "data", "car.ini")); err != nil {
			return Tech{}
		}
	}
	key := fmt.Sprint(dir, "|", st.Size(), "|", st.ModTime().UnixNano())
	if v, ok := techCache.Load(key); ok {
		return v.(Tech)
	}
	t := readTech(dir)
	techCache.Store(key, t)
	return t
}

func readTech(dir string) Tech {
	files, err := carData(dir, "car.ini", "drivetrain.ini", "electronics.ini", "script.lua")
	if err != nil {
		return Tech{}
	}
	car, gear, aid := parseIni(files["car.ini"]), parseIni(files["drivetrain.ini"]), parseIni(files["electronics.ini"])
	version := strings.ToLower(car.get("HEADER", "VERSION"))
	if version == "" && len(gear) == 0 { // falscher Schlüssel oder leer
		return Tech{}
	}
	_, auto := gear["AUTO_SHIFTER"]
	_, script := files["script.lua"]
	t := Tech{
		Read: true, Ext: strings.HasPrefix(version, "extended"), Script: script, AutoGears: auto,
		Build:    car.num("_EXTENSION", "REQUIRED_VERSION"),
		HShifter: gear.num("GEARBOX", "SUPPORTS_SHIFTER") == 1, SelfClutch: gear.num("AUTOCLUTCH", "USE_ON_CHANGES") == 1,
		Gears: gear.num("GEARS", "COUNT"), Fuel: car.num("FUEL", "FUEL"),
		TC: aid.num("TRACTION_CONTROL", "PRESENT") == 1, ABS: aid.num("ABS", "PRESENT") == 1,
		Drive: map[string]string{"RWD": "Heck", "FWD": "Front", "AWD": "Allrad", "AWD2": "Allrad"}[strings.ToUpper(gear.get("TRACTION", "TYPE"))],
	}
	return t
}

type ini map[string]map[string]string

func (i ini) get(section, key string) string { return i[section][key] }

func (i ini) num(section, key string) int {
	f, _ := strconv.ParseFloat(numRe.FindString(i[section][key]), 64)
	return int(f)
}

func parseIni(raw []byte) ini {
	out, now := ini{}, ""
	for _, l := range strings.Split(string(raw), "\n") {
		l, _, _ = strings.Cut(l, ";")
		l, _, _ = strings.Cut(l, "//")
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			now = strings.ToUpper(strings.Trim(l, "[] "))
			if out[now] == nil {
				out[now] = map[string]string{}
			}
		} else if k, v, ok := strings.Cut(l, "="); ok && now != "" {
			out[now][strings.ToUpper(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out
}

// carData liest einzelne Physikdateien, gepackt oder als Ordner. Sind beide
// da, nimmt das Spiel das gepackte.
func carData(dir string, want ...string) (map[string][]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "data.acd"))
	if err == nil {
		return unpackACD(raw, filepath.Base(dir), want)
	}
	out := map[string][]byte{}
	for _, n := range want {
		if raw, err := os.ReadFile(filepath.Join(dir, "data", n)); err == nil {
			out[n] = raw
		}
	}
	if len(out) == 0 {
		return nil, os.ErrNotExist
	}
	return out, nil
}

var errACD = errors.New("data.acd ist beschädigt")

func unpackACD(b []byte, folder string, want []string) (map[string][]byte, error) {
	num := func(at int) int { return int(int32(binary.LittleEndian.Uint32(b[at:]))) }
	at := 0
	if len(b) >= 8 && num(0) == -1111 {
		at = 8
	}
	key, out := acdKey(folder), map[string][]byte{}
	for at+4 <= len(b) {
		n := num(at)
		at += 4
		if n < 0 || n > 512 || at+n+4 > len(b) {
			return nil, errACD
		}
		name := strings.ToLower(string(b[at : at+n]))
		at += n
		n = num(at)
		at += 4
		if n < 0 || n > (len(b)-at)/4 {
			return nil, errACD
		}
		for _, w := range want {
			if w == name {
				raw := make([]byte, n)
				for i := range raw {
					raw[i] = b[at+4*i] - key[i%len(key)]
				}
				out[name] = raw
			}
		}
		at += 4 * n
	}
	return out, nil
}

// acdKey ist der Schlüssel, den das Spiel aus dem Ordnernamen bildet.
func acdKey(folder string) string {
	s := []byte(strings.ToLower(folder))
	at := func(i int) int32 { return int32(s[i]) }
	l := len(s)
	var k1, k2, k3 int32
	for i := range s {
		k1 += at(i)
	}
	for i := 0; i < l-1; i += 2 {
		k2 = k2*at(i) - at(i+1)
	}
	for i := 1; i < l-3; i += 3 {
		k3 *= at(i)
		k3 /= at(i+1) + 27
		k3 += -27 - at(i-1)
	}
	k4 := int32(5763)
	for i := 1; i < l; i++ {
		k4 -= at(i)
	}
	k5 := int32(66)
	for i := 1; i < l-4; i += 4 {
		k5 = (at(i)+15)*k5*(at(i-1)+15) + 22
	}
	k6 := int32(101)
	for i := 0; i < l-2; i += 2 {
		k6 -= at(i)
	}
	k7 := int32(171)
	for i := 0; i < l-2; i += 2 {
		k7 %= at(i)
	}
	k8 := int32(171)
	for i := 0; i < l-1; i++ {
		k8 = k8/at(i) + at(i+1)
	}
	parts := make([]string, 8)
	for i, k := range []int32{k1, k2, k3, k4, k5, k6, k7, k8} {
		parts[i] = strconv.Itoa(int(k & 0xff))
	}
	return strings.Join(parts, "-")
}
