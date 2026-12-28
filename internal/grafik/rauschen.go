package grafik

import (
	"encoding/binary"
	"math"
	"runtime"
	"slices"
	"sync"
)

// Die Wolken brauchen ein räumliches Rauschen, das sich an allen Rändern
// nahtlos wiederholt. Es wird auf dem PC des Spielers gerechnet (ein, zwei
// Sekunden) statt mitgeliefert.
//
//	R  Grundform: weiches Rauschen, von Zellen ausgebeult (Blumenkohl)
//	G  Zellen, mittel
//	B  Zellen, fein
//	A  weiches Rauschen, gleich verteilt: „größer als 1-x" trifft auf x der Fläche zu
const rauschSeite = 128

// streu ist ein schneller, fester Zufall je Gitterpunkt.
func streu(x, y, z, saat uint32) uint32 {
	h := x*0x8da6b343 ^ y*0xd8163841 ^ z*0xcb1ab31f ^ saat*0x9e3779b1
	h ^= h >> 15
	h *= 0x2c1b3c6d
	h ^= h >> 12
	h *= 0x297a2d39
	return h ^ h>>15
}

// pfeile sind 256 gleichmäßig verteilte Richtungen.
var pfeile = func() (p [256][3]float64) {
	for i := range p {
		y := 1 - (float64(i)+0.5)/128
		r, w := math.Sqrt(1-y*y), float64(i)*math.Pi*(3-math.Sqrt(5))
		p[i] = [3]float64{math.Cos(w) * r, y, math.Sin(w) * r}
	}
	return p
}()

func rest(a, n int) uint32 { return uint32(((a % n) + n) % n) }

func glatt(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }

// weich ist Perlins Gradientenrauschen, wiederholt sich nach n Zellen.
func weich(x, y, z float64, n int, saat uint32) float64 {
	xi, yi, zi := int(x), int(y), int(z)
	x, y, z = x-float64(xi), y-float64(yi), z-float64(zi)
	ecke := func(dx, dy, dz int) float64 {
		h := streu(rest(xi+dx, n), rest(yi+dy, n), rest(zi+dz, n), saat)
		g := &pfeile[h>>8&255]
		return g[0]*(x-float64(dx)) + g[1]*(y-float64(dy)) + g[2]*(z-float64(dz))
	}
	u, v, w := glatt(x), glatt(y), glatt(z)
	m := func(a, b, t float64) float64 { return a + (b-a)*t }
	return m(
		m(m(ecke(0, 0, 0), ecke(1, 0, 0), u), m(ecke(0, 1, 0), ecke(1, 1, 0), u), v),
		m(m(ecke(0, 0, 1), ecke(1, 0, 1), u), m(ecke(0, 1, 1), ecke(1, 1, 1), u), v), w)
}

// netz hält je Gitterzelle einen zufälligen Punkt. Rundum liegt eine Zelle
// mehr, das ist die gegenüberliegende Seite: so braucht zellen kein Modulo.
type netz struct {
	n int
	p [][3]float32
}

func neuesNetz(n int, saat uint32) netz {
	m := n + 2
	p := make([][3]float32, 0, m*m*m)
	for z := -1; z <= n; z++ {
		for y := -1; y <= n; y++ {
			for x := -1; x <= n; x++ {
				h := streu(rest(x, n), rest(y, n), rest(z, n), saat)
				p = append(p, [3]float32{
					float32(x) + float32(h&1023)/1023,
					float32(y) + float32(h>>10&1023)/1023,
					float32(z) + float32(h>>20&1023)/1023,
				})
			}
		}
	}
	return netz{n, p}
}

// zellen ist 1 im Kern einer Zelle und fällt zum Rand auf 0 (Worley).
// Der Ort läuft von 0 bis 1.
func (k netz) zellen(px, py, pz float64) float64 {
	n, m := float64(k.n), k.n+2
	x, y, z := float32(px*n), float32(py*n), float32(pz*n)
	xi, yi, zi := int(x), int(y), int(z)
	best := float32(1)
	for dz := range 3 {
		for dy := range 3 {
			i := ((zi+dz)*m+yi+dy)*m + xi
			for _, q := range k.p[i : i+3] {
				a, b, c := q[0]-x, q[1]-y, q[2]-z
				best = min(best, a*a+b*b+c*c)
			}
		}
	}
	return 1 - math.Sqrt(float64(best))
}

func schichtWeich(x, y, z float64, n, okt int, saat uint32) float64 {
	sum, amp := 0.0, 1.0
	for o := range okt {
		k := float64(n)
		sum += weich(x*k, y*k, z*k, n, saat+uint32(o)) * amp
		n, amp = n*2, amp*0.5
	}
	return sum
}

type netze [3]netz

func neueNetze(n int, saat uint32) netze {
	return netze{neuesNetz(n, saat), neuesNetz(n*2, saat+1), neuesNetz(n*4, saat+2)}
}

func (k *netze) zellen(x, y, z float64) float64 {
	return k[0].zellen(x, y, z)*0.625 + k[1].zellen(x, y, z)*0.25 + k[2].zellen(x, y, z)*0.125
}

// gleichverteilt ersetzt jeden Wert durch seinen Rang (0 bis 1).
func gleichverteilt(v []float32) {
	const fein = 1 << 14
	lo, hi := slices.Min(v), slices.Max(v)
	k := float32(fein-1) / (hi - lo)
	var zahl [fein]int
	for _, x := range v {
		zahl[int((x-lo)*k)]++
	}
	var rang [fein]float32
	summe := 0
	for i, n := range zahl {
		rang[i] = float32(summe+n/2) / float32(len(v))
		summe += n
	}
	for i, x := range v {
		v[i] = rang[int((x-lo)*k)]
	}
}

// rauschen rechnet den Würfel als BGRA, 8 Bit je Kanal.
func rauschen(n int) []byte {
	kanal := [4][]float32{}
	for i := range kanal {
		kanal[i] = make([]float32, n*n*n)
	}
	mittel, fein := neueNetze(4, 31), neueNetze(8, 51)
	var wg sync.WaitGroup
	ebene := make(chan int)
	for range max(1, runtime.NumCPU()-1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for z := range ebene {
				for y := range n {
					for x := range n {
						i := (z*n+y)*n + x
						px, py, pz := float64(x)/float64(n), float64(y)/float64(n), float64(z)/float64(n)
						kanal[0][i] = float32(schichtWeich(px, py, pz, 4, 5, 11))
						kanal[1][i] = float32(mittel.zellen(px, py, pz))
						kanal[2][i] = float32(fein.zellen(px, py, pz))
						kanal[3][i] = float32(schichtWeich(px, py, pz, 3, 6, 71))
					}
				}
			}
		}()
	}
	for z := range n {
		ebene <- z
	}
	close(ebene)
	wg.Wait()

	gleichverteilt(kanal[3])
	gleichverteilt(kanal[0])
	// Grundform: die Zellen schieben die weichen Hügel nach oben.
	for i, w := range kanal[0] {
		z := kanal[1][i]
		kanal[0][i] = max(0, min(1, (w-(z-1))/(1-(z-1))))
	}
	gleichverteilt(kanal[1])
	gleichverteilt(kanal[2])

	out := make([]byte, 0, n*n*n*4)
	b := func(v float32) byte { return byte(max(0, min(255, v*255+0.5))) }
	for i := range kanal[0] {
		out = append(out, b(kanal[2][i]), b(kanal[1][i]), b(kanal[0][i]), b(kanal[3][i]))
	}
	return out
}

// dds packt den Würfel so ein, wie der Patch seine eigenen 3D-Texturen ablegt.
func dds(n int, bgra []byte) []byte {
	kopf := make([]byte, 128)
	copy(kopf, "DDS ")
	setz := func(feld int, v uint32) { binary.LittleEndian.PutUint32(kopf[4+feld*4:], v) }
	setz(0, 124)
	setz(1, 0x801007) // Maße, Tiefe, Pixelformat
	setz(2, uint32(n))
	setz(3, uint32(n))
	setz(5, uint32(n))
	setz(18, 32)
	setz(19, 0x41) // RGB mit Alpha
	setz(21, 32)
	setz(22, 0xff0000)
	setz(23, 0xff00)
	setz(24, 0xff)
	setz(25, 0xff000000)
	setz(26, 0x1002)   // Textur, aus mehreren Teilen
	setz(27, 0x200000) // räumlich
	return append(kopf, bgra...)
}
