// Package spiel schaut dem laufenden Assetto Corsa zu. Das Spiel legt seine
// Messwerte selbst im Speicher ab, daran wird nichts verändert.
package spiel

import (
	"encoding/binary"
	"math"
	"strings"
	"time"
	"unicode/utf16"
)

// Stand ist das, was im Spiel gerade passiert.
type Stand struct {
	Running bool    `json:"running"` // das Programm läuft
	State   string  `json:"state"`   // aus | laedt | menue | faehrt | pause | replay
	Car     string  `json:"car"`
	Track   string  `json:"track"`
	Speed   int     `json:"speed"`
	Gear    int     `json:"gear"` // -1 rückwärts, 0 Leerlauf
	RPM     int     `json:"rpm"`
	Gas     int     `json:"gas"`   // Prozent
	Brake   int     `json:"brake"` // Prozent
	Fuel    int     `json:"fuel"`  // Liter
	Why     string  `json:"why"`   // warum trotz Gas nichts passiert
	Online  bool    `json:"online"`
	FPS     int     `json:"fps"`
	clutch  float32 // 1 = eingekuppelt
	limiter bool
	fuel    float32
	packet  int // zählt je gezeichnetem Bild um zwei hoch
}

func f32(b []byte, at int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[at:])) }
func i32(b []byte, at int) int     { return int(int32(binary.LittleEndian.Uint32(b[at:]))) }

func text(b []byte, at, chars int) string {
	u := make([]uint16, 0, chars)
	for i := 0; i < chars; i++ {
		c := binary.LittleEndian.Uint16(b[at+2*i:])
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return strings.TrimSpace(string(utf16.Decode(u)))
}

// Größe der drei Bereiche, soweit sie hier gebraucht werden.
const physicsSize, graphicsSize, staticSize = 420, 280, 492

// decode liest die Werte aus dem Speicher des Spiels. Reihenfolge und Abstände
// sind seit Fassung 1.7 gleich.
func decode(phys, graph, static []byte) Stand {
	s := Stand{Running: true, State: "laedt"}
	if len(phys) < physicsSize || len(graph) < graphicsSize || len(static) < staticSize {
		return s
	}
	pct := func(v float32) int { return int(math.Round(float64(max(0, min(1, v)) * 100))) }
	s.Car, s.Track, s.Online = text(static, 68, 33), text(static, 134, 33), i32(static, 64) > 1
	s.Gas, s.Brake, s.fuel = pct(f32(phys, 4)), pct(f32(phys, 8)), f32(phys, 12)
	s.Gear, s.RPM, s.Speed = i32(phys, 16)-1, i32(phys, 20), int(f32(phys, 28)+0.5)
	s.Fuel, s.clutch, s.limiter, s.packet = int(s.fuel+0.5), f32(phys, 364), i32(phys, 248) != 0, i32(graph, 0)
	switch i32(graph, 4) {
	case 0:
		s.State = "menue"
	case 1:
		s.State = "replay"
	case 2:
		s.State = "faehrt"
	case 3:
		s.State = "pause"
	}
	return s
}

// Wache merkt sich, wie lange Vollgas schon nichts bewirkt, und zählt nebenbei
// die Bilder.
type Wache struct {
	Takt
	since time.Time
	speed int
}

// Look liest den Stand und sagt nach zwei Sekunden Vollgas ohne Wirkung, woran
// es liegt.
func (w *Wache) Look(now time.Time) Stand {
	s := look()
	w.judge(&s, now)
	w.count(s.packet, s.State == "faehrt", now)
	s.FPS = int(w.now + 0.5)
	return s
}

func (w *Wache) judge(s *Stand, now time.Time) {
	if s.State != "faehrt" || s.Gas < 60 || s.Speed > w.speed+3 && s.Speed > 15 {
		w.since, w.speed = time.Time{}, s.Speed
		return
	}
	if w.since.IsZero() {
		w.since, w.speed = now, s.Speed
		return
	}
	if now.Sub(w.since) < 2*time.Second {
		return
	}
	switch {
	case s.fuel <= 0.05:
		s.Why = "Der Tank ist leer."
	case s.limiter:
		s.Why = "Der Boxen-Limiter ist an."
	case s.Gear == 0:
		s.Why = "Es ist kein Gang drin."
	case s.RPM < 100:
		s.Why = "Der Motor ist aus."
	case s.clutch < 0.2 && s.Speed < 15:
		s.Why = "Die Kupplung ist getreten."
	case s.Speed < 5:
		s.Why = "Gas und Gang kommen an, das Auto bewegt sich trotzdem nicht. Handbremse lösen. Sonst fehlt ihm seine Physik, oder der Ersteller hat den Mod für fremde Server gesperrt. Dann hilft nur ein anderes Auto."
	}
}
