package app

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
)

// Die Listen bei Arcmite nennen keine Leistung, die steht nur auf der Seite jedes
// einzelnen Autos. Darum liegt der Stand vom 1. Januar 2027 bei. Unter „mod“
// steht, was die Seite des Mods nennt, unter „serie“ der Wert des Serienautos,
// wo sie nichts nennt.
//
//go:embed arcwerte.json
var werteRaw []byte

var tafel = func() (t struct {
	Mod   map[string][]string `json:"mod"`
	Serie map[string]string   `json:"serie"`
}) {
	json.Unmarshal(werteRaw, &t)
	return
}()

// datenblatt sind die Autos aus dem Schaufenster mit ihren Werten von Hand.
var datenblatt = func() map[string]Ware {
	m := map[string]Ware{}
	for _, w := range schauListe() {
		m[w.ID] = w
	}
	return m
}()

// mitWerten ergänzt eine Liste von Arcmite um Leistung und 1 Klick. Die Liste
// selbst bleibt, wie sie ist: sie liegt im Zwischenspeicher, auch von gestern.
func mitWerten(list []Ware) []Ware {
	out := slices.Clone(list)
	for i := range out {
		w := &out[i]
		if d, ok := datenblatt[w.ID]; ok {
			w.Specs, w.Note = dazu(w.Specs, d.Specs), d.Note
		} else if werte := tafel.Mod[w.ID]; werte != nil {
			w.Specs, w.Note = dazu(w.Specs, werte), "Werte aus der Beschreibung des Mods."
		} else if ps := tafel.Serie[w.ID]; ps != "" {
			w.Specs, w.Note = dazu(w.Specs, []string{ps}), "Werte vom Serienauto, der Mod kann abweichen."
		}
		if g, ok := geil[w.ID]; ok {
			w.Name, w.Direct = g.name, true
		}
	}
	return out
}

// dazu legt neue Angaben über alte, je Einheit zählt die neue.
func dazu(alt, neu []string) []string {
	out := slices.Clone(alt)
	for _, n := range neu {
		if i := slices.IndexFunc(out, func(a string) bool { return einheit(a) == einheit(n) }); i >= 0 {
			out[i] = n
		} else {
			out = append(out, n)
		}
	}
	return out
}

// einheit ist das zweite Wort: „343 PS“, „4,8 s bis 96“.
func einheit(v string) string {
	if f := strings.Fields(v); len(f) > 1 {
		return f[1]
	}
	return v
}
