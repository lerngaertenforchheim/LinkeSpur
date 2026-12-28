package spiel

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestDecodeAndJudge(t *testing.T) {
	phys, graph, static := make([]byte, physicsSize), make([]byte, graphicsSize), make([]byte, staticSize)
	f := func(at int, v float64) { binary.LittleEndian.PutUint32(phys[at:], math.Float32bits(float32(v))) }
	i := func(b []byte, at, v int) { binary.LittleEndian.PutUint32(b[at:], uint32(int32(v))) }
	put := func(at int, s string) {
		for n, c := range utf16.Encode([]rune(s)) {
			binary.LittleEndian.PutUint16(static[at+2*n:], c)
		}
	}
	f(4, 1)
	f(12, 30.4)
	f(28, 61.6)
	f(364, 1)
	i(phys, 16, 2)
	i(phys, 20, 4200)
	i(graph, 4, 2)
	i(static, 64, 12)
	put(68, "bmw_m5_ü")
	put(134, "shuto")
	s := decode(phys, graph, static)
	if s.Car != "bmw_m5_ü" || s.Track != "shuto" || !s.Online || s.State != "faehrt" || s.Gear != 1 || s.RPM != 4200 || s.Speed != 62 || s.Gas != 100 || s.Fuel != 30 {
		t.Fatalf("%+v", s)
	}
	why := func(change func(*Stand)) string {
		w := Wache{}
		start := time.Unix(1000, 0)
		var out string
		for n := range 6 {
			s := Stand{State: "faehrt", Gas: 100, Gear: 1, RPM: 3000, clutch: 1, fuel: 20}
			change(&s)
			w.judge(&s, start.Add(time.Duration(n)*time.Second))
			out = s.Why
		}
		return out
	}
	for want, change := range map[string]func(*Stand){
		"Tank":      func(s *Stand) { s.fuel = 0 },
		"Limiter":   func(s *Stand) { s.limiter, s.Speed = true, 80 },
		"kein Gang": func(s *Stand) { s.Gear = 0 },
		"Motor":     func(s *Stand) { s.RPM = 0 },
		"Kupplung":  func(s *Stand) { s.clutch = 0 },
		"Physik":    func(s *Stand) {},
	} {
		if got := why(change); !strings.Contains(got, want) {
			t.Errorf("%s: %q", want, got)
		}
	}
	for name, change := range map[string]func(*Stand){
		"ohne Gas": func(s *Stand) { s.Gas = 0 }, "Pause": func(s *Stand) { s.State = "pause" }, "Endtempo": func(s *Stand) { s.Speed = 250 },
	} {
		if got := why(change); got != "" {
			t.Errorf("%s meldet %q", name, got)
		}
	}
	if s := decode(nil, nil, nil); s.State != "laedt" {
		t.Fatal(s)
	}
}

func TestCountsFrames(t *testing.T) {
	var k Takt
	now, packet := time.Unix(1000, 0), 500
	run := func(seconds, fps float64, step time.Duration, drives bool) {
		for d := time.Duration(0); d < time.Duration(seconds*float64(time.Second)); d += step {
			now = now.Add(step)
			packet += int(fps*2*step.Seconds() + .5)
			k.count(packet, drives, now)
		}
	}
	run(20, 300, 500*time.Millisecond, false) // Menü zählt nicht
	run(4, 20, 500*time.Millisecond, true)    // die Map lädt nach
	run(100, 90, 500*time.Millisecond, true)
	run(8, 0, 500*time.Millisecond, true) // Fenster verkleinert
	run(80, 90, 4*time.Second, true)      // Launcher im Hintergrund
	run(40, 44, 500*time.Millisecond, true)
	if k.now < 43 || k.now > 45 {
		t.Errorf("gerade: %v", k.now)
	}
	now = now.Add(time.Hour) // Ruhezustand
	run(4, 44, 500*time.Millisecond, true)
	f := k.Fahrt()
	if f.Avg < 74 || f.Avg > 84 || f.Low != 44 || f.Seconds < 200 || f.Seconds > 235 {
		t.Errorf("%+v", f)
	}
	if f = k.Fahrt(); f != (Fahrt{}) {
		t.Errorf("danach leer: %+v", f)
	}
}
