package spiel

import (
	"slices"
	"time"
)

// Fahrt ist, was über die Bildrate einer ganzen Fahrt zusammenkommt.
type Fahrt struct {
	Seconds int `json:"seconds"`
	Avg     int `json:"avg"` // Bilder pro Sekunde im Schnitt
	Low     int `json:"low"` // an vollen Stellen: schlechter ist nur jedes zehnte Stück
}

// Takt misst die Bildrate aus dem Zähler, den das Spiel ohnehin führt. Der
// Content Manager rechnet genauso.
type Takt struct {
	from    time.Time // Beginn des laufenden Stücks
	packet  int
	now     float64
	parts   []float32
	frames  float64
	seconds float64
	skipped bool
}

// piece ist die kürzeste Zeit, über die gezählt wird. Kürzer springt der Wert.
const piece = 2 * time.Second

func (t *Takt) count(packet int, drives bool, now time.Time) {
	if !drives || packet <= t.packet && !t.from.IsZero() { // Menü, Pause oder das Spiel zeichnet gerade nicht
		t.from, t.now = time.Time{}, 0
		return
	}
	if t.from.IsZero() {
		t.from, t.packet = now, packet
		return
	}
	d := now.Sub(t.from)
	if d < piece {
		return
	}
	n := float64(packet-t.packet) / 2
	t.from, t.packet = now, packet
	if fps := n / d.Seconds(); d < 6*piece && fps < 1000 { // länger heißt: Der PC war im Ruhezustand
		if t.now = fps; !t.skipped { // die ersten Sekunden lädt die Map noch nach
			t.skipped = true
			return
		}
		t.parts = append(t.parts, float32(fps))
		t.frames += n
		t.seconds += d.Seconds()
	}
}

// Fahrt fasst zusammen und fängt danach neu an zu zählen.
func (t *Takt) Fahrt() (f Fahrt) {
	if t.seconds > 0 {
		l := slices.Sorted(slices.Values(t.parts))
		f = Fahrt{Seconds: int(t.seconds), Avg: int(t.frames/t.seconds + 0.5), Low: int(l[len(l)/10] + 0.5)}
	}
	*t = Takt{}
	return f
}
