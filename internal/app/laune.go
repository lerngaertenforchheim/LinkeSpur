package app

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"linkespur/internal/grafik"
	"linkespur/internal/server"
)

// Stimmung ist Uhrzeit, Wetter und der passende Look mit einem Klick.
type Stimmung struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Look    string  `json:"look"`
	Weather string  `json:"weather"`
	Minutes int     `json:"minutes"` // auf dieser Map, an diesem Tag
	sonne   float64 // so hoch steht sie, in Grad
}

var stimmungen = []Stimmung{
	{ID: "mittag", Name: "Mittag", Look: "echt", Weather: "FewClouds", sonne: 90},
	{ID: "wolken", Name: "Schönwetter", Look: "echt", Weather: "ScatteredClouds", sonne: 35},
	{ID: "viel", Name: "Viele Wolken", Look: "echt", Weather: "BrokenClouds", sonne: 25},
	{ID: "gold", Name: "Goldene Stunde", Look: "abend", Weather: "ScatteredClouds", sonne: 7},
	{ID: "rot", Name: "Abendrot", Look: "echt", Weather: "BrokenClouds", sonne: 0},
	{ID: "blau", Name: "Blaue Stunde", Look: "echt", Weather: "ScatteredClouds", sonne: -6},
	{ID: "nacht", Name: "Nacht", Look: "nacht", Weather: "FewClouds", sonne: -90},
	{ID: "regen", Name: "Regen", Look: "echt", Weather: "HeavyRain", sonne: 20},
}

func (a *App) sun(root, track string) server.Sonne {
	return server.Sun(root, filepath.Join(a.data, "server"), track, time.Now())
}

// lauf nennt den Spielordner und, solange der eigene Server läuft, dessen Fahrt.
func (a *App) lauf() (root string, s *session) {
	st, _, _ := a.proc.State()
	a.mu.Lock()
	defer a.mu.Unlock()
	if st == server.Running {
		s = a.sess
	}
	return a.root, s
}

// Launen sind die Stimmungen mit der Uhrzeit, zu der die Sonne auf der Map so
// steht, dazu wann sie dort auf- und untergeht.
type Launen struct {
	List []Stimmung `json:"list"`
	Rise int        `json:"rise"`
	Set  int        `json:"set"`
}

func (a *App) Moods() (l Launen) {
	root, sess := a.lauf()
	track := a.store.get().Settings.Track
	if sess != nil {
		track = sess.settings.Track
	}
	s := a.sun(root, track)
	l.Rise, l.Set = s.Day()
	l.List = slices.Clone(stimmungen)
	for i, x := range l.List {
		l.List[i].Minutes = s.At(x.sonne)
	}
	return l
}

// Gestimmt sagt der Oberfläche, was ein Klick auf eine Stimmung geändert hat.
type Gestimmt struct {
	Settings server.Settings `json:"settings"`
	Bild     *Bild           `json:"bild"` // nur, wenn der Look mitgegangen ist
}

// Mood stellt eine Stimmung ein, im laufenden Server sofort. Die Uhr bleibt dann
// stehen und das Wetter auch.
func (a *App) Mood(id string) (out Gestimmt, err error) {
	i := slices.IndexFunc(stimmungen, func(s Stimmung) bool { return s.ID == id })
	if i < 0 {
		return out, errors.New("Diese Stimmung gibt es nicht.")
	}
	x := stimmungen[i]
	set := func(s *server.Settings, n int) {
		s.Minutes, s.Weather, s.RealTime, s.TimeSpeed, s.WeatherEvery = n, x.Weather, false, 0, 0
	}
	root, sess := a.lauf()
	if sess != nil {
		n := a.sun(root, sess.settings.Track).At(x.sonne)
		for _, c := range [][2]string{{"clock", "0"}, {"time", strconv.Itoa(n)}, {"weather", x.Weather}} {
			if err := a.Command(c[0], c[1]); err != nil {
				return out, err
			}
		}
		a.mu.Lock()
		set(&sess.settings, n)
		set(&sess.wish, n) // gilt schon, also ist nichts offen
		a.mu.Unlock()
	}
	a.store.edit(func(c *Config) { set(&c.Settings, a.sun(root, c.Settings.Track).At(x.sonne)) })
	c := a.store.get()
	out.Settings = c.Settings
	if w := c.Grafik; w.Look != "" && w.Look != x.Look && w.Look != grafik.Brutal { // die Filmkamera kann alle
		w.Look = x.Look
		if b, err := a.Paint(w); err == nil {
			out.Bild = &b
		}
	}
	return out, nil
}
