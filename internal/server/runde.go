package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"linkespur/internal/game"
)

// Runde steht auf dem Server zum Abholen bereit: welcher Lauf das ist und
// welche Map als Nächstes kommt. Danach richten sich die Launcher der Freunde
// und das Skript im Spiel.
type Runde struct {
	Run  string    `json:"run"`
	Next *Naechste `json:"next,omitempty"`
}

type Naechste struct {
	Track  string `json:"track"`
	Layout string `json:"layout"`
	Name   string `json:"name"`
	Same   bool   `json:"same,omitempty"` // nur ein Neustart auf derselben Map
	In     int    `json:"in"`             // Sekunden ab dem Moment, in dem es angesagt wurde
}

// JSON ist die Runde als Datei.
func (r Runde) JSON() []byte { raw, _ := json.Marshal(r); return raw }

// Announce sagt die nächste Map an.
func (r Runde) Announce(dir string) error { return Publish(dir, "runde.json", r) }

// Publish legt eine Datei so ab, dass der laufende Server sie ausliefert. Wer
// sie gerade liest, bekommt die alte oder die neue, nie eine halbe.
func Publish(dir, name string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	to := filepath.Join(dir, "wwwroot", "linkespur", name)
	if err := os.WriteFile(to+".neu", raw, 0o644); err != nil {
		return err
	}
	return os.Rename(to+".neu", to)
}

// Wahl ist eine Map, die im Spiel zur Wahl steht. Mit „Map 3“ im Chat stimmt
// man für Nummer 3.
type Wahl struct {
	N      int    `json:"n"`
	Track  string `json:"id"`
	Layout string `json:"layout"`
	Name   string `json:"name"`
}

const maxChoice = 12

// Choice sind die Maps, die der Host zur Wahl stellt. Hat er keine ausgesucht,
// sind es alle, die zum Modus passen.
func Choice(s Settings, lib *game.Library) []Wahl {
	out := []Wahl{}
	if lib == nil {
		return out
	}
	add := func(id string, l *game.Layout) {
		out = append(out, Wahl{len(out) + 1, id, l.ID, l.Name})
	}
	for _, m := range s.Maps {
		id, layout, _ := strings.Cut(m, "|")
		if t := lib.Track(id); t != nil {
			if l := t.Layout(layout); l != nil {
				add(id, l)
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	for i := range lib.Tracks {
		t := &lib.Tracks[i]
		for j := range t.Layouts {
			l := &t.Layouts[j]
			if s.Mode == "traffic" && !l.Bots() || l.Pits > 0 && l.Pits < min(s.People, 4) {
				continue
			}
			if add(t.ID, l); len(out) == maxChoice {
				return out
			}
			break // von jeder Map eine Variante
		}
	}
	return out
}
