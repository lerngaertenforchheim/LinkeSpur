package app

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Ein nachgestellter Fahrer: meldet sich beim echten Server an wie das Spiel,
// fährt eine Traffic-Linie entlang und sieht dabei den Bots zu.

type punkt [3]float64

func (a punkt) minus(b punkt) punkt      { return punkt{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a punkt) plus(b punkt) punkt       { return punkt{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a punkt) mal(f float64) punkt      { return punkt{a[0] * f, a[1] * f, a[2] * f} }
func (a punkt) punktmal(b punkt) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a punkt) lang() float64            { return math.Sqrt(a.punktmal(a)) }

type bild struct {
	t              float64 // Sekunden nach der Uhr des Servers
	ort, dreh, v   punkt
	flag           uint32
	spur           int     // auf welcher Linie
	quer, laengs   float64 // Abstand zu ihr, Weg auf ihr
	blinkt, bremst bool
}

type fahrer struct {
	t     *testing.T
	tcp   net.Conn
	udp   net.Conn
	id    byte
	begin time.Time

	mu    sync.Mutex
	autos map[byte][]bild
	flag  uint32
	chat  []string
	statt func() (ort, richtung punkt, tempo float64, ok bool) // woanders als auf der Linie
}

const (
	lichtAn    = 0x20
	hupe       = 0x40
	blinkLinks = 0x800
	blinkRecht = 0x1000
	fernAus    = 0x4000
)

func kurz(s string) []byte { return append([]byte{byte(len(s))}, s...) }

func lang(s string) []byte {
	out := []byte{byte(len([]rune(s)))}
	for _, r := range s {
		out = binary.LittleEndian.AppendUint32(out, uint32(r))
	}
	return out
}

func (f *fahrer) schick(b []byte) {
	f.tcp.Write(append(binary.LittleEndian.AppendUint16(nil, uint16(len(b))), b...))
}

func (f *fahrer) hole() ([]byte, error) {
	var n uint16
	if err := binary.Read(f.tcp, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	b := make([]byte, n)
	_, err := io.ReadFull(f.tcp, b)
	return b, err
}

func einsteigen(t *testing.T, port int, name, auto string) (*fahrer, error) {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	f := &fahrer{t: t, tcp: c, begin: time.Now(), autos: map[byte][]bild{}, flag: lichtAn | fernAus}
	b := []byte{0x3D, 202, 0}
	b = append(b, kurz(fmt.Sprint(76561190000000000+uint64(len(name))*1000+uint64(name[0])))...)
	b = append(b, lang(name)...)
	b = append(b, kurz("")...)
	b = append(b, kurz("GER")...)
	b = append(b, kurz(auto)...)
	b = append(b, kurz("")...)
	kann := "SPECTATING_AWARE,LOWER_CLIENTS_SENDING_RATE,EMOJI,CLIENT_MESSAGES,WEATHERFX_V1,WEATHERFX_V2,3465"
	b = append(binary.LittleEndian.AppendUint16(b, uint16(len(kann))), kann...)
	f.schick(b)
	r, err := f.hole()
	if err != nil {
		return nil, err
	}
	if r[0] != 0x3E {
		return nil, fmt.Errorf("Absage %#x %q", r[0], r[1:])
	}
	at := 1
	at += 1 + 4*int(r[at]) + 2 + 1 // Name, Port, Takt
	for range 4 {
		at += 1 + int(r[at])
	}
	at += 4 + 2 + 1 + 1 + 1 + 1 + 1 + 1 + 4*3 + 1 + 1 + 4 + 4 + 1 + 1 + 2 + 2 + 2
	f.id = r[at]
	f.schick(append([]byte{0x44}, make([]byte, 16)...))
	go func() {
		for {
			b, err := f.hole()
			if err != nil {
				return
			}
			if len(b) > 2 && b[0] == 0x47 {
				text, _ := utf32le(b[3:])
				f.mu.Lock()
				f.chat = append(f.chat, text)
				f.mu.Unlock()
			}
		}
	}()
	if f.udp, err = net.Dial("udp", addr); err != nil {
		return nil, err
	}
	go f.hoeren()
	for range 3 {
		f.udp.Write([]byte{0x4E, f.id})
		time.Sleep(50 * time.Millisecond)
	}
	return f, nil
}

func utf32le(b []byte) (string, error) {
	var out []rune
	for ; len(b) >= 4; b = b[4:] {
		out = append(out, rune(binary.LittleEndian.Uint32(b)))
	}
	return string(out), nil
}

func (f *fahrer) hoeren() {
	buf := make([]byte, 4096)
	for {
		n, err := f.udp.Read(buf)
		if err != nil {
			return
		}
		b := buf[:n]
		switch {
		case n >= 5 && b[0] == 0xF9:
			f.udp.Write(binary.LittleEndian.AppendUint32(append([]byte{0xF8}, b[1:5]...), uint32(time.Since(f.begin).Milliseconds())))
		case n > 8 && b[0] == 0x48:
			f.mu.Lock()
			for i, at := 0, 8; i < int(b[7]) && at+57 <= n; i, at = i+1, at+57 {
				p := b[at:]
				x := func(k int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(p[8+4*k:]))) }
				z := bild{t: float64(binary.LittleEndian.Uint32(p[2:])) / 1000, ort: punkt{x(0), x(1), x(2)}, dreh: punkt{x(3), x(4), x(5)}, v: punkt{x(6), x(7), x(8)},
					flag: binary.LittleEndian.Uint32(p[53:])}
				f.autos[p[0]] = append(f.autos[p[0]], z)
			}
			f.mu.Unlock()
		}
	}
}

func (f *fahrer) melde(nr int, ort, richtung punkt, tempo float64) {
	b := []byte{0x46, byte(nr)}
	b = binary.LittleEndian.AppendUint32(b, uint32(time.Since(f.begin).Milliseconds()))
	zahl := func(v float64) { b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v))) }
	for _, v := range ort {
		zahl(v)
	}
	zahl(math.Atan2(richtung[2], richtung[0]) - math.Pi/2)
	zahl(0)
	zahl(0)
	for _, v := range richtung.mal(tempo) {
		zahl(v)
	}
	b = append(b, 150, 150, 150, 150, 127, 127)
	b = binary.LittleEndian.AppendUint16(b, 5000)
	b = append(b, 5)
	f.mu.Lock()
	b = binary.LittleEndian.AppendUint32(b, f.flag)
	f.mu.Unlock()
	b = binary.LittleEndian.AppendUint16(b, 0)
	b = append(b, 255)
	zahl(0.5)
	f.udp.Write(b)
}

func (f *fahrer) aussteigen() { f.schick([]byte{0x43}); f.tcp.Close(); f.udp.Close() }

// linien liest alle Spuren einer Map, aus einem Ordner oder einer .aip-Datei.
func linien(ordner string) ([][]punkt, error) {
	var out [][]punkt
	lies := func(raw []byte) {
		if len(raw) < 16 {
			return
		}
		at := 8
		if binary.LittleEndian.Uint32(raw) == 7 {
			at = 16
		}
		n := int(binary.LittleEndian.Uint32(raw[4:]))
		l := make([]punkt, 0, n)
		for i := 0; i < n && at+20*i+12 <= len(raw); i++ {
			x := func(k int) float64 {
				return float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[at+20*i+4*k:])))
			}
			l = append(l, punkt{x(0), x(1), x(2)})
		}
		out = append(out, l)
	}
	if strings.HasSuffix(ordner, ".aip") {
		z, err := zip.OpenReader(ordner)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		for _, e := range z.File {
			if strings.HasSuffix(e.Name, ".ai") {
				r, _ := e.Open()
				raw, _ := io.ReadAll(r)
				r.Close()
				lies(raw)
			}
		}
		return out, nil
	}
	list, _ := filepath.Glob(filepath.Join(ordner, "fast_lane*.ai"))
	for _, n := range list {
		raw, err := os.ReadFile(n)
		if err != nil {
			return nil, err
		}
		lies(raw)
	}
	return out, nil
}

// raster findet schnell die nächste Linie zu einem Ort.
type raster struct {
	l    [][]punkt
	weg  [][]float64
	feld map[[2]int][][2]int
}

func neuesRaster(l [][]punkt) *raster {
	r := &raster{l: l, feld: map[[2]int][][2]int{}}
	for i, x := range l {
		weg := make([]float64, len(x))
		for j, p := range x {
			if j > 0 {
				weg[j] = weg[j-1] + p.minus(x[j-1]).lang()
			}
			k := [2]int{int(math.Floor(p[0] / 20)), int(math.Floor(p[2] / 20))}
			r.feld[k] = append(r.feld[k], [2]int{i, j})
		}
		r.weg = append(r.weg, weg)
	}
	return r
}

func (r *raster) naechste(o punkt) (spur int, quer, laengs float64) {
	spur, best := -1, 1e9
	k := [2]int{int(math.Floor(o[0] / 20)), int(math.Floor(o[2] / 20))}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for _, c := range r.feld[[2]int{k[0] + dx, k[1] + dz}] {
				l, j := r.l[c[0]], c[1]
				if j+1 >= len(l) {
					continue
				}
				ab := l[j+1].minus(l[j])
				n := ab.punktmal(ab)
				if n < 1e-6 || n > 2500 {
					continue
				}
				t := math.Max(0, math.Min(1, o.minus(l[j]).punktmal(ab)/n))
				d := o.minus(l[j].plus(ab.mal(t)))
				if g := d.lang(); g < best {
					q := (d[2]*ab[0] - d[0]*ab[2]) / math.Sqrt(n)
					best, spur, quer, laengs = g, c[0], q, r.weg[c[0]][j]+t*math.Sqrt(n)
				}
			}
		}
	}
	return
}

// fahr steuert eine Linie entlang. tu wird bei jedem Schritt gefragt.
func (f *fahrer) fahr(l []punkt, von int, kmh float64, dauer time.Duration, tu func(ort, richtung punkt)) {
	v, i, rest := kmh/3.6, von, 0.0
	last := time.Now()
	for nr := 0; time.Since(last) < dauer; nr++ {
		now := time.Now()
		_ = now
		ab := l[i+1].minus(l[i])
		n := ab.lang()
		richtung := ab.mal(1 / math.Max(n, 1e-6))
		ort := l[i].plus(richtung.mal(rest))
		if f.statt != nil {
			if o, r, w, ok := f.statt(); ok {
				f.melde(nr, o, r, w)
				time.Sleep(50 * time.Millisecond)
				continue
			}
		}
		f.melde(nr, ort, richtung, v)
		if tu != nil {
			tu(ort, richtung)
		}
		time.Sleep(50 * time.Millisecond)
		rest += v * time.Since(now).Seconds()
		for rest > n && i+2 < len(l) {
			rest -= n
			i++
			n = l[i+1].minus(l[i]).lang()
		}
		if i+2 >= len(l) {
			return
		}
	}
}
