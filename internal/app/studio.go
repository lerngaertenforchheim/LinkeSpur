package app

import (
	"image"
	"math"
	"sync"

	"golang.org/x/image/draw"
)

// studioLicht ist der Raum, in dem alle Autos stehen: graue Wand, dunkler Boden,
// darüber zwei weiche Lichtleisten.
var (
	studioLicht    = sync.OnceValue(func() *image.RGBA { return room(true) })
	studioSchlicht = sync.OnceValue(func() *image.RGBA { return room(false) }) // für kleine Bilder
)

func room(lamps bool) *image.RGBA {
	const w, h = 1600, 900
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		v := float64(y) / h
		for x := range w {
			u := (float64(x)/w - .5) * 2
			glow := math.Exp(-(u*u*1.1 + (v-.42)*(v-.42)*9))
			wall := 24 + 74*glow
			floor := 20 + 34*math.Exp(-(u*u*1.6+(v-.66)*(v-.66)*26))
			g := wall + (floor-wall)*ramp(.575, .645, v)
			for _, l := range [2][3]float64{{.075, .62, 1}, {.155, .44, .55}} { // Höhe, halbe Breite, Stärke
				if !lamps {
					break
				}
				d := math.Abs(v - l[0])
				side := 1 - ramp(l[1]-.05, l[1]+.05, math.Abs(u))
				g += l[2] * side * (120*(1-ramp(.006, .013, d)) + 20*math.Exp(-d*26))
			}
			g += float64((x*7919+y*104729)%5) * .3 // gegen Streifen im Verlauf
			i := m.PixOffset(x, y)
			m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = uint8(min(255, g*.985)), uint8(min(255, g)), uint8(min(255, g*1.02)), 255
		}
	}
	return m
}

func black(m *image.RGBA) bool {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	for _, p := range [][2]int{{0, 0}, {w - 1, 0}, {0, h / 3}, {w - 1, h / 3}} {
		if c := m.RGBAAt(p[0], p[1]); int(c.R)+int(c.G)+int(c.B) > 45 {
			return false
		}
	}
	return true
}

func ramp(a, b, x float64) float64 {
	t := min(1, max(0, (x-a)/(b-a)))
	return t * t * (3 - 2*t)
}

// stage stellt ein Auto, das vor reinem Schwarz fotografiert ist, in den hellen
// Raum. Vom Rand her wird alles gesucht, was gleichmäßig dunkel ist, das ist der
// Hintergrund. Das Licht wird dort nur dazugerechnet, nichts ausgeschnitten.
func stage(m *image.RGBA, lamps bool) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	const f = 2 // gesucht wird in halber Größe
	gw, gh := w/f, h/f
	lum := make([]float64, gw*gh)
	for y := range gh {
		for x := range gw {
			s := 0
			for dy := range f {
				for dx := range f {
					p := m.Pix[m.PixOffset(x*f+dx, y*f+dy):]
					s += int(max(p[0], p[1], p[2]))
				}
			}
			lum[y*gw+x] = float64(s) / (f * f)
		}
	}
	open := make([]bool, gw*gh)
	queue := make([]int32, 0, gw*gh)
	limit := func(y int) float64 { return 13 + 42*ramp(.5, .7, float64(y)/float64(gh)) }
	add := func(x, y int, from float64) {
		i := y*gw + x
		if !open[i] && lum[i] < limit(y) && lum[i]-from < 3.5 && from-lum[i] < 9 {
			open[i] = true
			queue = append(queue, int32(i))
		}
	}
	for x := range gw {
		add(x, 0, lum[x])
		add(x, gh-1, lum[(gh-1)*gw+x])
	}
	for y := range gh {
		add(0, y, lum[y*gw])
		add(gw-1, y, lum[y*gw+gw-1])
	}
	for n := 0; n < len(queue); n++ {
		i := int(queue[n])
		x, y, l := i%gw, i/gw, lum[i]
		if x > 0 {
			add(x-1, y, l)
		}
		if x < gw-1 {
			add(x+1, y, l)
		}
		if y > 0 {
			add(x, y-1, l)
		}
		if y < gh-1 {
			add(x, y+1, l)
		}
	}
	// Aus den Funden wird ein Umriss: Unter der Dachlinie ist alles Auto, auch
	// wenn schwarzer Lack dort nicht vom Hintergrund zu unterscheiden ist.
	at := func(x, y int) float64 { return lum[min(gh-1, max(0, y))*gw+min(gw-1, max(0, x))] }
	edge := func(x, y int) bool {
		return at(x, y) > 95 || math.Abs(at(x, y+1)-at(x, y-1))+math.Abs(at(x+1, y)-at(x-1, y)) > 13
	}
	top, low := make([]float64, gw), make([]float64, gw) // Höhe über dem unteren Rand, Tiefe unter dem oberen
	for x := range gw {
		run := 0
		for y := 0; y < gh*2/3; y++ {
			if run++; open[y*gw+x] {
				run = 0
			}
			if run == 3 {
				top[x] = float64(gh - y + 2)
				break
			}
		}
		for y := gh - 3; y > gh/2 && top[x] > 0; y-- {
			if edge(x, y) && edge(x, y-1) {
				low[x] = float64(y + 2)
				break
			}
		}
	}
	// Bei hellem Lack verrät schon der erste Fund den Umriss. Nur wenn das Auto
	// innen viele Löcher hat, werden auch breite Lücken überbrückt.
	islands(top, gw/50)
	holes, body := 0, 0
	for x := range gw {
		for y := gh - int(top[x]); top[x] > 0 && y < int(low[x]); y++ {
			if body++; open[y*gw+x] {
				holes++
			}
		}
	}
	gap := gw / 90
	leaky := holes*100 > body*28
	if leaky {
		gap = gw / 18
	}
	top, low = closing(top, gap), closing(low, gw/9)
	mask := make([]float64, gw*gh) // 1 = Auto
	for x := range gw {
		for y := range gh {
			if t := float64(gh) - top[x]; top[x] > 0 && float64(y) >= t && float64(y) <= max(low[x], t) {
				mask[y*gw+x] = 1
				if !leaky && open[y*gw+x] && y < gh*11/20 { // Luft unter dem Heckflügel
					mask[y*gw+x] = 0
				}
			}
		}
	}
	soft := blur(blur(mask, gw, gh, 5), gw, gh, 5) // für den Boden
	mask = blur(blur(mask, gw, gh, 1), gw, gh, 1)

	back := studioSchlicht()
	if lamps {
		back = studioLicht()
	}
	if back.Rect.Dx() != w || back.Rect.Dy() != h {
		b := image.NewRGBA(m.Rect)
		r := back.Rect
		if want := r.Dx() * h / w; want < r.Dy() { // seitlich gleich breit, oben kürzen
			r.Min.Y = r.Dy() - want
		}
		draw.ApproxBiLinear.Scale(b, b.Rect, back, r, draw.Src, nil)
		back = b
	}
	for y := range h {
		gy := min(gh-1, y/f)
		floor := ramp(.56, .66, float64(y)/float64(h))
		for x := range w {
			i := m.PixOffset(x, y)
			p, q := m.Pix[i:i+3], back.Pix[i:i+3]
			l := float64(max(p[0], p[1], p[2]))
			g := gy*gw + min(gw-1, x/f)
			a := (1-mask[g])*(1-ramp(40, 130, l))*(1-floor) + .6*(1-soft[g])*(1-ramp(10, 80, l))*floor
			for c := range 3 {
				v := float64(p[c])
				v += (255 - min(255, v)) / 255 * a * float64(q[c])
				p[c] = uint8(min(255, v))
			}
		}
	}
}

// islands nimmt schmale Einzelstücke weg, etwa Bildrauschen neben dem Auto.
func islands(v []float64, least int) {
	for a := 0; a < len(v); a++ {
		b := a
		for b < len(v) && v[b] > 0 {
			b++
		}
		if b-a < least {
			for x := a; x < b; x++ {
				v[x] = 0
			}
		}
		a = max(a, b)
	}
}

// closing füllt Lücken einer Höhenlinie, die schmaler als das Fenster sind.
func closing(v []float64, r int) []float64 {
	pass := func(v []float64, f func(a, b float64) float64) []float64 {
		o := make([]float64, len(v))
		for x := range v {
			o[x] = v[x]
			for d := max(0, x-r); d <= min(len(v)-1, x+r); d++ {
				o[x] = f(o[x], v[d])
			}
		}
		return o
	}
	o := pass(pass(v, math.Max), math.Min)
	for a := 0; a < len(v); a++ { // die Lücke schräg von Kante zu Kante schließen
		if o[a] <= v[a] {
			continue
		}
		b := a
		for b < len(v) && o[b] > v[b] {
			b++
		}
		if a > 0 && b < len(v) {
			for x := a; x < b; x++ {
				o[x] = max(v[x], v[a-1]+(v[b]-v[a-1])*float64(x-a+1)/float64(b-a+1))
			}
		}
		a = b
	}
	return o
}

func blur(v []float64, w, h, r int) []float64 {
	t, o := make([]float64, len(v)), make([]float64, len(v))
	n := float64(2*r + 1)
	for y := range h {
		s := 0.0
		for d := -r; d <= r; d++ {
			s += v[y*w+min(w-1, max(0, d))]
		}
		for x := range w {
			t[y*w+x] = s / n
			s += v[y*w+min(w-1, x+r+1)] - v[y*w+max(0, x-r)]
		}
	}
	for x := range w {
		s := 0.0
		for d := -r; d <= r; d++ {
			s += t[min(h-1, max(0, d))*w+x]
		}
		for y := range h {
			o[y*w+x] = s / n
			s += t[min(h-1, y+r+1)*w+x] - t[max(0, y-r)*w+x]
		}
	}
	return o
}
