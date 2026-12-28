package server

import (
	"math"
	"time"
	_ "time/tzdata" // Windows bringt die Zeitzonen nicht in dieser Form mit
)

// Sonne ist, wie hoch die Sonne auf einer Map an einem Tag steht, alle fünf
// Minuten in Grad.
type Sonne [288]float64

// Sun rechnet den Lauf der Sonne aus. Der Server nimmt das heutige Datum, im
// Winter ist Abend also viel früher.
func Sun(root, dir, track string, day time.Time) (s Sonne) {
	o, _ := findOrt(trackParams(root, dir), root, track)
	loc, err := time.LoadLocation(o.Zone) // ohne Angabe ist das UTC, wie beim Server
	if err != nil {
		loc = time.UTC
	}
	y, m, d := day.In(loc).Date()
	for i := range s {
		s[i] = sunHeight(time.Date(y, m, d, i/12, i%12*5, 0, 0, loc), o.Lat, o.Lon)
	}
	return s
}

// At ist die Minute des Tages ab Mittag, in der die Sonne am ehesten grad Grad
// hoch steht. 90 ist also der Mittag selbst, -90 die tiefe Nacht.
func (s Sonne) At(grad float64) int {
	best := len(s) / 2
	for i := best; i < len(s); i++ {
		if math.Abs(s[i]-grad) < math.Abs(s[best]-grad) {
			best = i
		}
	}
	return best * 5
}

// Day nennt Aufgang und Untergang. Null heißt: Den gibt es an diesem Tag nicht.
func (s Sonne) Day() (rise, set int) {
	for i := 1; i < len(s); i++ {
		if s[i-1] < 0 && s[i] >= 0 && rise == 0 {
			rise = i * 5
		}
		if s[i-1] >= 0 && s[i] < 0 {
			set = i * 5
		}
	}
	return rise, set
}

// sunHeight ist die Höhe der Sonne in Grad, auf etwa ein halbes Grad genau.
func sunHeight(t time.Time, lat, lon float64) float64 {
	const rad = math.Pi / 180
	n := float64(t.Unix())/86400 - 10957.5 // Tage seit dem 1.1.2000, 12 Uhr
	g := (357.528 + 0.9856003*n) * rad
	l := (280.46 + 0.9856474*n + 1.915*math.Sin(g) + 0.02*math.Sin(2*g)) * rad
	tilt := 23.439 * rad
	dec := math.Asin(math.Sin(tilt) * math.Sin(l))
	asc := math.Atan2(math.Cos(tilt)*math.Sin(l), math.Cos(l))
	side := (280.46062 + 360.98564737*n + lon) * rad
	return math.Asin(math.Sin(lat*rad)*math.Sin(dec)+math.Cos(lat*rad)*math.Cos(dec)*math.Cos(side-asc)) / rad
}
