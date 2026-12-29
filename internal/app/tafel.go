package app

import (
	"cmp"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"linkespur/internal/server"
)

// Rekord ist ein Eintrag der Bestenliste.
type Rekord struct {
	Name  string `json:"name"`
	Wert  int    `json:"wert"` // Punkte, Siege oder Millisekunden
	Auto  string `json:"auto,omitempty"`
	Am    int64  `json:"am,omitempty"`
	Fahrt *Fahrt `json:"fahrt,omitempty"`
}

// Fahrt erzählt, wie die Punkte fürs Überholen zusammenkamen.
type Fahrt struct {
	Sek   int     `json:"sek"`
	Km    float64 `json:"km"`
	Kmh   int     `json:"kmh"` // im Schnitt
	Zahl  int     `json:"zahl"`
	Kombi float64 `json:"kombi"` // die höchste
}

// Tafeln: Art → Map → Einträge, die besten zuerst. Einmal gespeichert ändert
// sich eine Tafel nicht mehr, jeder neue Rekord legt sie neu an. So kann die
// Oberfläche lesen, während gerade einer dazukommt.
type Tafeln map[string]map[string][]Rekord

const (
	Punkte = "punkte" // fürs Überholen, bis zum dritten Crash
	Sprint = "sprint" // drei Minuten
	Lang   = "lang"   // zehn Minuten
	Drift  = "drift"
	Runden = "runden" // Rundenzeit, kleiner ist besser
	Duelle = "duelle" // Siege

	Woche = "woche:" // steht davor, wenn die Tafel nur für diese Woche gilt
)

// week zählt die Wochen ab Montag, wie das Skript im Spiel.
func week(unix int64) int64 { return (unix + 259200) / 604800 }

// ort ist der Schlüssel der Map. Rundenzeiten gelten nur für die eine Variante.
func ort(art, track, layout string) string {
	if strings.TrimPrefix(art, Woche) == Runden && layout != "" {
		return track + "|" + layout
	}
	return track
}

// with trägt einen Wert ein und sagt, ob er etwas geändert hat.
func (t Tafeln) with(art, ort string, r Rekord) (Tafeln, bool) {
	list := slices.Clone(t[art][ort])
	laps := strings.TrimPrefix(art, Woche) == Runden
	if strings.HasPrefix(art, Woche) {
		list = slices.DeleteFunc(list, func(x Rekord) bool { return week(x.Am) != week(r.Am) })
	}
	i := slices.IndexFunc(list, func(x Rekord) bool { return x.Name == r.Name })
	switch {
	case i < 0:
		list = append(list, r)
	case art == Duelle:
		r.Wert += list[i].Wert
		list[i] = r
	case laps && r.Wert < list[i].Wert, !laps && r.Wert > list[i].Wert:
		list[i] = r
	default:
		return t, false
	}
	slices.SortStableFunc(list, func(x, y Rekord) int {
		if laps {
			return cmp.Compare(x.Wert, y.Wert)
		}
		return cmp.Compare(y.Wert, x.Wert)
	})
	out := maps.Clone(t)
	if out == nil {
		out = Tafeln{}
	}
	byMap := maps.Clone(out[art])
	if byMap == nil {
		byMap = map[string][]Rekord{}
	}
	byMap[ort] = list[:min(len(list), 50)]
	out[art] = byMap
	return out, true
}

// at sammelt alles, was es zu einer Map gibt.
func (t Tafeln) at(track, layout string, top int) map[string][]Rekord {
	out := map[string][]Rekord{}
	now := week(time.Now().Unix())
	for _, art := range []string{Punkte, Sprint, Lang, Drift, Runden, Duelle, Woche + Punkte, Woche + Sprint, Woche + Lang, Woche + Runden} {
		l := t[art][ort(art, track, layout)]
		if strings.HasPrefix(art, Woche) {
			l = slices.DeleteFunc(slices.Clone(l), func(x Rekord) bool { return week(x.Am) != now })
		}
		if len(l) > 0 {
			out[art] = l[:min(len(l), top)]
		}
	}
	return out
}

// record nimmt einen Wert vom laufenden Server entgegen.
func (a *App) record(art, name string, wert int, fahrt *Fahrt) {
	if wert <= 0 || name == "" {
		return
	}
	a.mu.Lock()
	s := a.sess
	if s == nil {
		a.mu.Unlock()
		return
	}
	r := Rekord{Name: name, Wert: wert, Am: time.Now().Unix(), Fahrt: fahrt}
	for _, p := range a.live.Players {
		if p.Name != name {
			continue
		}
		if r.Auto = p.Car; s.lib != nil {
			if c := s.lib.Car(p.Car); c != nil {
				r.Auto = c.Name
			}
		}
	}
	track, layout := s.settings.Track, s.settings.Layout
	where := mapName(s.lib, track, layout)
	a.mu.Unlock()
	arts := []string{art}
	if art != Drift && art != Duelle {
		arts = append(arts, Woche+art)
	}
	for _, art := range arts {
		if _, new := a.store.get().Boards.with(art, ort(art, track, layout), r); new {
			a.store.edit(func(c *Config) { c.Boards, _ = c.Boards.with(art, ort(art, track, layout), r) })
			a.writeBoard(track, layout)
			if l := a.store.get().Boards[art][ort(art, track, layout)]; !strings.HasPrefix(art, Woche) && len(l) > 0 && l[0].Name == name && l[0].Wert == wert {
				a.announceRecord(art, name, where, wert)
			}
		}
	}
}

// writeBoard legt die Bestenliste der Map auf den Server, für das Menü im Spiel
// und für die Launcher der Freunde.
func (a *App) writeBoard(track, layout string) {
	server.Publish(a.serverDir(), "tafel.json", a.store.get().Boards.at(track, layout, 10))
}

var (
	bestRe  = regexp.MustCompile(`^(?:Bestleistung|Beste Fahrt der Woche): ([\d.]+) Punkte \((\S+), (\d+):(\d\d) min, ([\d,]+) km, (\d+) km/h, (\d+) überholt, Kombi ([\d,]+)\)$`)
	driftRe = regexp.MustCompile(`^Drift: ([\d.]+) Punkte$`)
	duelRe  = regexp.MustCompile(`^Duell gewonnen gegen (.+)$`)
)

// boast erkennt Rekorde, die die Skripte im Spiel in den Chat schreiben.
func (a *App) boast(name, text string) {
	num := func(s string) int { n, _ := strconv.Atoi(strings.ReplaceAll(s, ".", "")); return n }
	dec := func(s string) float64 { f, _ := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64); return f }
	if m := bestRe.FindStringSubmatch(text); m != nil {
		art := cmp.Or(map[string]string{"Sprint": Sprint, "Lang": Lang}[m[2]], Punkte)
		a.record(art, name, num(m[1]), &Fahrt{num(m[3])*60 + num(m[4]), dec(m[5]), num(m[6]), num(m[7]), dec(m[8])})
	} else if m := driftRe.FindStringSubmatch(text); m != nil {
		a.record(Drift, name, num(m[1]), nil)
	} else if m := duelRe.FindStringSubmatch(text); m != nil && m[1] != name {
		a.record(Duelle, name, 1, nil)
	}
}

// lap ist eine gefahrene Runde. Wer abkürzt, steht nicht auf der Tafel.
func (a *App) lap(name string, ms, cuts int) {
	if cuts == 0 {
		a.record(Runden, name, ms, nil)
	}
}

// MapTafel ist die Bestenliste einer Map.
type MapTafel struct {
	Track  string              `json:"track"`
	Layout string              `json:"layout"`
	Name   string              `json:"name"`
	Boards map[string][]Rekord `json:"boards"`
}

// Boards liefert die Bestenlisten aller Maps, auf denen schon etwas steht. Mit
// friend ist es die vom Server eines Freundes.
func (a *App) Boards(r *http.Request, friend string) ([]MapTafel, error) {
	a.mu.Lock()
	lib, st := a.lib, a.friends[friend]
	a.mu.Unlock()
	if friend != "" {
		out := map[string][]Rekord{}
		if !st.Online || fetchJSON(r.Context(), st.base()+"/static/linkespur/tafel.json", &out) != nil {
			return []MapTafel{}, nil
		}
		for art, l := range out {
			out[art] = l[:min(len(l), 20)]
			for i := range out[art] {
				out[art][i].Name, out[art][i].Auto = clip(out[art][i].Name), clip(out[art][i].Auto)
			}
		}
		return []MapTafel{{st.Track, st.Layout, st.TrackName, out}}, nil
	}
	t := a.store.get().Boards
	keys := map[string]bool{}
	for _, byMap := range t {
		for k := range byMap {
			keys[k] = true
		}
	}
	list := []MapTafel{}
	for k := range keys {
		track, layout, _ := strings.Cut(k, "|")
		if layout == "" && slices.ContainsFunc(slices.Collect(maps.Keys(keys)), func(x string) bool { return strings.HasPrefix(x, track+"|") }) {
			continue // steht schon bei der Variante dabei
		}
		list = append(list, MapTafel{track, layout, mapName(lib, track, layout), t.at(track, layout, 50)})
	}
	slices.SortFunc(list, func(x, y MapTafel) int { return cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	return list, nil
}

// DropBoard löscht die Bestenliste einer Map.
func (a *App) DropBoard(track, layout string) {
	a.store.edit(func(c *Config) {
		next := Tafeln{}
		for art, byMap := range c.Boards {
			next[art] = maps.Clone(byMap)
			delete(next[art], ort(art, track, layout))
		}
		c.Boards = next
	})
	a.mu.Lock()
	s := a.sess
	here := s != nil && s.settings.Track == track
	a.mu.Unlock()
	if here {
		a.writeBoard(track, layout)
	}
}
