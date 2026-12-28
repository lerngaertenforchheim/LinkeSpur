package mods

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
	"math"
	"regexp"
	"strings"
)

// Texturen stecken bei Assetto Corsa als DDS oder PNG in den Modellen und
// Lackierungen. Hier werden sie kleiner, möglichst ohne neu zu packen:
//   - Hat eine DDS kleinere Stufen (Mipmaps) dabei, fällt nur die größte weg.
//   - Ist die Deckkraft überall voll, reicht das halb so große Format DXT1.
//     Die Farben bleiben dabei Bit für Bit gleich.
//   - Nur sonst wird entpackt, verkleinert und neu gepackt.

var le = binary.LittleEndian

type dds struct {
	w, h, mips int
	head       int // Bytes vor den Bilddaten
	block      int // Bytes pro 4x4-Block, 0 = unkomprimiert
	bpp        int // Bytes pro Pixel, wenn unkomprimiert
	kind       string
	masks      [4]uint32
}

func parseDDS(b []byte) (d dds, ok bool) {
	if len(b) < 128 || string(b[:4]) != "DDS " || le.Uint32(b[4:]) != 124 {
		return
	}
	d.h, d.w, d.mips, d.head = int(le.Uint32(b[12:])), int(le.Uint32(b[16:])), max(1, int(le.Uint32(b[28:]))), 128
	if d.w < 1 || d.h < 1 || d.w > 32768 || d.h > 32768 || d.mips > 16 {
		return
	}
	if le.Uint32(b[112:])&0x200200 != 0 { // Würfel oder Volumen
		return
	}
	flags, cc := le.Uint32(b[80:]), string(b[84:88])
	if flags&4 == 0 {
		if flags&0x40 == 0 {
			return
		}
		d.kind, d.bpp = "rgb", int(le.Uint32(b[88:]))/8
		for i := range d.masks {
			d.masks[i] = le.Uint32(b[92+4*i:])
		}
		if flags&1 == 0 {
			d.masks[3] = 0
		}
		return d, d.bpp >= 1 && d.bpp <= 4
	}
	switch cc {
	case "DXT1":
		d.kind, d.block = cc, 8
	case "DXT3", "DXT5":
		d.kind, d.block = cc, 16
	case "ATI1", "BC4U", "BC4S":
		d.kind, d.block = "sonst", 8
	case "ATI2", "BC5U", "BC5S":
		d.kind, d.block = "sonst", 16
	case "DX10":
		if len(b) < 148 || le.Uint32(b[140:]) != 1 || le.Uint32(b[136:])&4 != 0 {
			return
		}
		d.head = 148
		switch f := le.Uint32(b[128:]); {
		case f >= 70 && f <= 72 || f >= 79 && f <= 81:
			d.kind, d.block = "sonst", 8
		case f >= 73 && f <= 78 || f >= 82 && f <= 84 || f >= 94 && f <= 99:
			d.kind, d.block = "sonst", 16
		default:
			return
		}
	default:
		return
	}
	return d, true
}

func (d dds) size(level int) int {
	w, h := max(1, d.w>>level), max(1, d.h>>level)
	if d.block > 0 {
		return (w + 3) / 4 * ((h + 3) / 4) * d.block
	}
	return w * h * d.bpp
}

// halvings sagt, wie oft sich die Kanten halbieren lassen, bis max passt.
// Komprimierte Texturen brauchen Kanten, die durch vier teilbar sind.
func halvings(w, h, most int) int {
	k := 0
	for max(w, h)>>k > most && (w>>k)%8 == 0 && (h>>k)%8 == 0 {
		k++
	}
	return k
}

var normalName = regexp.MustCompile(`(?i)(_nm|_nrm|_n|normal[a-z]*)\.\w+$`)

// shrinkTexture liefert eine kleinere Fassung oder nil, wenn alles bleiben soll.
func shrinkTexture(b []byte, name string, most int) []byte {
	if bytes.HasPrefix(b, []byte("\x89PNG")) {
		return shrinkPNG(b, most)
	}
	d, ok := parseDDS(b)
	if !ok {
		return nil
	}
	sum := 0
	for l := range d.mips {
		sum += d.size(l)
	}
	if len(b) < d.head+sum {
		return nil
	}
	k := halvings(d.w, d.h, most)
	var out []byte
	switch {
	case d.mips > 1:
		k = min(k, d.mips-1)
		off := d.head
		for l := range k {
			off += d.size(l)
		}
		out = b
		if k > 0 {
			d.w, d.h, d.mips = d.w>>k, d.h>>k, d.mips-k
			out = append(header(b[:d.head], d), b[off:d.head+sum]...)
		}
		if o := opaque(out, d); o != nil {
			out = o
		}
	case d.kind == "rgb" && d.bpp >= 3 && max(d.w, d.h) > 512 || k > 0 && (d.kind == "rgb" && d.bpp >= 3 || strings.HasPrefix(d.kind, "DXT")):
		m := d.decode(b[d.head:])
		if m == nil {
			return nil
		}
		for range k {
			m = half(m)
		}
		if d.kind == "rgb" && normalName.MatchString(name) { // Reliefs vertragen keine Blöcke
			if k == 0 {
				return nil
			}
			return encodeRGBA(m)
		}
		if m.Rect.Dx()%4 != 0 || m.Rect.Dy()%4 != 0 {
			return nil
		}
		return encodeDXT(m)
	default:
		out = b
		if o := opaque(b, d); o != nil {
			out = o
		}
	}
	if len(out) >= len(b) {
		return nil
	}
	return out
}

func header(old []byte, d dds) []byte {
	h := append([]byte{}, old...)
	le.PutUint32(h[12:], uint32(d.h))
	le.PutUint32(h[16:], uint32(d.w))
	if d.block > 0 {
		le.PutUint32(h[20:], uint32(d.size(0)))
	} else {
		le.PutUint32(h[20:], uint32(d.w*d.bpp))
	}
	le.PutUint32(h[28:], uint32(d.mips))
	return h
}

// opaque macht aus DXT3 und DXT5 ohne jede Transparenz ein DXT1.
func opaque(b []byte, d dds) []byte {
	if d.kind != "DXT5" && d.kind != "DXT3" {
		return nil
	}
	sum := 0
	for l := range d.mips {
		sum += d.size(l)
	}
	data := b[d.head : d.head+sum]
	for i := 0; i < len(data); i += 16 {
		if !solid(data[i:i+8], d.kind == "DXT5") {
			return nil
		}
	}
	n := d
	n.kind, n.block = "DXT1", 8
	out := header(b[:d.head], n)
	copy(out[84:], "DXT1")
	for i := 0; i < len(data); i += 16 {
		c := data[i+8 : i+16]
		c0, c1, idx := le.Uint16(c), le.Uint16(c[2:]), le.Uint32(c[4:])
		if c0 < c1 { // sonst schaltet DXT1 auf drei Farben um
			c0, c1, idx = c1, c0, idx^0x55555555
		} else if c0 == c1 {
			idx = 0
		}
		out = le.AppendUint16(out, c0)
		out = le.AppendUint16(out, c1)
		out = le.AppendUint32(out, idx)
	}
	return out
}

func solid(a []byte, dxt5 bool) bool {
	v := le.Uint64(a)
	if !dxt5 {
		return v == math.MaxUint64
	}
	if a[0] == 255 && a[1] == 255 {
		return a[0] > a[1] || noSix(v>>16)
	}
	pal := alphas(a[0], a[1])
	for i, bits := 0, v>>16; i < 16; i, bits = i+1, bits>>3 {
		if pal[bits&7] != 255 {
			return false
		}
	}
	return true
}

func noSix(bits uint64) bool { // bei a0 <= a1 bedeutet 6 durchsichtig
	for i := 0; i < 16; i, bits = i+1, bits>>3 {
		if bits&7 == 6 {
			return false
		}
	}
	return true
}

func alphas(a0, a1 byte) (p [8]byte) {
	p[0], p[1] = a0, a1
	if a0 > a1 {
		for i := 1; i < 7; i++ {
			p[i+1] = byte((int(a0)*(7-i) + int(a1)*i + 3) / 7)
		}
	} else {
		for i := 1; i < 5; i++ {
			p[i+1] = byte((int(a0)*(5-i) + int(a1)*i + 2) / 5)
		}
		p[6], p[7] = 0, 255
	}
	return
}

func rgb565(c uint16) [3]int {
	r, g, b := int(c>>11), int(c>>5&63), int(c&31)
	return [3]int{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2}
}

// decode entpackt die größte Stufe.
func (d dds) decode(b []byte) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, d.w, d.h))
	if d.kind == "rgb" {
		var shift [4]int
		for i, k := range d.masks {
			switch k {
			case 0xff:
			case 0xff00:
				shift[i] = 1
			case 0xff0000:
				shift[i] = 2
			case 0xff000000:
				shift[i] = 3
			case 0:
				if i < 3 {
					return nil
				}
				shift[i] = -1
			default:
				return nil
			}
			if shift[i] >= d.bpp {
				return nil
			}
		}
		for i, o := 0, 0; o < len(m.Pix); i, o = i+d.bpp, o+4 {
			for c := range 3 {
				m.Pix[o+c] = b[i+shift[c]]
			}
			m.Pix[o+3] = 255
			if shift[3] >= 0 {
				m.Pix[o+3] = b[i+shift[3]]
			}
		}
		return m
	}
	for y := 0; y < d.h; y += 4 {
		for x := 0; x < d.w; x += 4 {
			c := b[d.block-8 : d.block]
			c0, c1, idx := le.Uint16(c), le.Uint16(c[2:]), le.Uint32(c[4:])
			var pal [4][4]byte
			p, q := rgb565(c0), rgb565(c1)
			for i := range 3 {
				pal[0][i], pal[1][i] = byte(p[i]), byte(q[i])
				if d.kind != "DXT1" || c0 > c1 {
					pal[2][i], pal[3][i] = byte((2*p[i]+q[i]+1)/3), byte((p[i]+2*q[i]+1)/3)
				} else {
					pal[2][i] = byte((p[i] + q[i]) / 2)
				}
			}
			pal[0][3], pal[1][3], pal[2][3], pal[3][3] = 255, 255, 255, 255
			if d.kind == "DXT1" && c0 <= c1 {
				pal[3][3] = 0
			}
			var al [8]byte
			var bits uint64
			if d.kind != "DXT1" {
				bits = le.Uint64(b)
				if d.kind == "DXT5" {
					al = alphas(b[0], b[1])
					bits >>= 16
				}
			}
			for i := range 16 {
				px, py := x+i%4, y+i/4
				a := byte(255)
				switch d.kind {
				case "DXT5":
					a = al[bits>>(3*i)&7]
				case "DXT3":
					a = byte(bits>>(4*i)&15) * 17
				}
				if px < d.w && py < d.h {
					v := pal[idx>>(2*i)&3]
					if d.kind != "DXT1" {
						v[3] = a
					}
					copy(m.Pix[py*m.Stride+px*4:], v[:])
				}
			}
			b = b[d.block:]
		}
	}
	return m
}

// half mittelt je vier Pixel. Die Kanäle bleiben getrennt, weil das Spiel die
// Deckkraft auch für Glanz und anderes benutzt.
func half(m *image.NRGBA) *image.NRGBA {
	w, h := max(1, m.Rect.Dx()/2), max(1, m.Rect.Dy()/2)
	o := image.NewNRGBA(image.Rect(0, 0, w, h))
	dx, dy := 4, m.Stride
	if m.Rect.Dx() == 1 {
		dx = 0
	}
	if m.Rect.Dy() == 1 {
		dy = 0
	}
	for y := range h {
		s, t := m.Pix[2*y*dy:], o.Pix[y*o.Stride:]
		for x := range w {
			i := x * 2 * dx
			for c := range 4 {
				t[x*4+c] = byte((int(s[i+c]) + int(s[i+dx+c]) + int(s[i+dy+c]) + int(s[i+dx+dy+c]) + 2) >> 2)
			}
		}
	}
	return o
}

func newHeader(w, h, mips int, kind string, first int) []byte {
	b := make([]byte, 128)
	copy(b, "DDS ")
	put := func(at int, v uint32) { le.PutUint32(b[at:], v) }
	put(4, 124)
	put(8, 0x1|0x2|0x4|0x1000|0x20000)
	put(12, uint32(h))
	put(16, uint32(w))
	put(28, uint32(mips))
	put(76, 32)
	if kind == "" {
		put(8, le.Uint32(b[8:])|0x8)
		put(20, uint32(w*4))
		put(80, 0x41)
		put(88, 32)
		put(92, 0xff0000)
		put(96, 0xff00)
		put(100, 0xff)
		put(104, 0xff000000)
	} else {
		put(8, le.Uint32(b[8:])|0x80000)
		put(20, uint32(first))
		put(80, 4)
		copy(b[84:], kind)
	}
	put(108, 0x401008)
	return b
}

func levels(m *image.NRGBA) []*image.NRGBA {
	out := []*image.NRGBA{m}
	for m.Rect.Dx() > 1 || m.Rect.Dy() > 1 {
		m = half(m)
		out = append(out, m)
	}
	return out
}

func encodeRGBA(m *image.NRGBA) []byte {
	ls := levels(m)
	out := newHeader(m.Rect.Dx(), m.Rect.Dy(), len(ls), "", 0)
	for _, l := range ls {
		for i := 0; i < len(l.Pix); i += 4 {
			out = append(out, l.Pix[i+2], l.Pix[i+1], l.Pix[i], l.Pix[i+3])
		}
	}
	return out
}

func encodeDXT(m *image.NRGBA) []byte {
	alpha := false
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] != 255 {
			alpha = true
			break
		}
	}
	kind, block := "DXT1", 8
	if alpha {
		kind, block = "DXT5", 16
	}
	ls := levels(m)
	w, h := m.Rect.Dx(), m.Rect.Dy()
	out := make([]byte, 0, 128+w*h*block/16*4/3+64*block)
	out = append(out, newHeader(w, h, len(ls), kind, (w+3)/4*((h+3)/4)*block)...)
	for _, l := range ls {
		w, h := l.Rect.Dx(), l.Rect.Dy()
		var px [16][4]byte
		for y := 0; y < h; y += 4 {
			for x := 0; x < w; x += 4 {
				for i := range 16 {
					copy(px[i][:], l.Pix[min(h-1, y+i/4)*l.Stride+min(w-1, x+i%4)*4:][:4])
				}
				if alpha {
					out = packAlpha(out, &px)
				}
				out = packColor(out, &px)
			}
		}
	}
	return out
}

func packAlpha(out []byte, px *[16][4]byte) []byte {
	lo, hi := px[0][3], px[0][3]
	for _, p := range px {
		lo, hi = min(lo, p[3]), max(hi, p[3])
	}
	if lo == hi {
		return append(out, hi, lo, 0, 0, 0, 0, 0, 0)
	}
	pal := alphas(hi, lo)
	var bits uint64
	for i, p := range px {
		best, at := 999, 0
		for j, v := range pal {
			if d := int(p[3]) - int(v); d*d < best*best {
				best, at = max(d, -d), j
			}
		}
		bits |= uint64(at) << (3 * i)
	}
	out = append(out, hi, lo)
	for i := range 6 {
		out = append(out, byte(bits>>(8*i)))
	}
	return out
}

func to565(c [3]float64) uint16 {
	q := func(v float64, n float64) uint16 { return uint16(min(n, max(0, math.Round(v*n/255)))) }
	return q(c[0], 31)<<11 | q(c[1], 63)<<5 | q(c[2], 31)
}

// packColor sucht zwei Farben auf der Hauptachse des Blocks und verbessert sie
// einmal nach der Methode der kleinsten Quadrate.
func packColor(out []byte, px *[16][4]byte) []byte {
	var mean [3]float64
	same := true
	for _, p := range px {
		same = same && p[0] == px[0][0] && p[1] == px[0][1] && p[2] == px[0][2]
		for c := range 3 {
			mean[c] += float64(p[c]) / 16
		}
	}
	if same {
		c := to565(mean)
		out = le.AppendUint16(out, c)
		out = le.AppendUint16(out, c)
		return append(out, 0, 0, 0, 0)
	}
	var cov [6]float64
	for _, p := range px {
		r, g, b := float64(p[0])-mean[0], float64(p[1])-mean[1], float64(p[2])-mean[2]
		cov[0] += r * r
		cov[1] += r * g
		cov[2] += r * b
		cov[3] += g * g
		cov[4] += g * b
		cov[5] += b * b
	}
	v := [3]float64{1, 1, 1}
	for range 5 {
		x, y, z := v[0]*cov[0]+v[1]*cov[1]+v[2]*cov[2], v[0]*cov[1]+v[1]*cov[3]+v[2]*cov[4], v[0]*cov[2]+v[1]*cov[4]+v[2]*cov[5]
		n := max(math.Abs(x), math.Abs(y), math.Abs(z))
		if n < 1e-9 {
			v = [3]float64{.3, .59, .11}
			break
		}
		v = [3]float64{x / n, y / n, z / n}
	}
	lo, hi, a, b := math.Inf(1), math.Inf(-1), 0, 0
	for i, p := range px {
		t := float64(p[0])*v[0] + float64(p[1])*v[1] + float64(p[2])*v[2]
		if t < lo {
			lo, a = t, i
		}
		if t > hi {
			hi, b = t, i
		}
	}
	f := func(i int) [3]float64 {
		return [3]float64{float64(px[i][0]), float64(px[i][1]), float64(px[i][2])}
	}
	c0, c1 := to565(f(b)), to565(f(a))
	idx, err := match(px, c0, c1)
	// Verbesserung: beste Endfarben zu den gefundenen Stufen
	var aa, bb, ab float64
	var ax, bx [3]float64
	w := [4]float64{1, 0, 2. / 3, 1. / 3}
	for i, p := range px {
		s := w[idx>>(2*i)&3]
		t := 1 - s
		aa, bb, ab = aa+s*s, bb+t*t, ab+s*t
		for c := range 3 {
			ax[c] += s * float64(p[c])
			bx[c] += t * float64(p[c])
		}
	}
	if det := aa*bb - ab*ab; math.Abs(det) > 1e-6 {
		var p, q [3]float64
		for c := range 3 {
			p[c], q[c] = (ax[c]*bb-bx[c]*ab)/det, (bx[c]*aa-ax[c]*ab)/det
		}
		d0, d1 := to565(p), to565(q)
		if i2, e2 := match(px, d0, d1); e2 < err {
			c0, c1, idx = d0, d1, i2
		}
	}
	if c0 < c1 {
		c0, c1, idx = c1, c0, idx^0x55555555
	} else if c0 == c1 {
		idx = 0
	}
	out = le.AppendUint16(out, c0)
	out = le.AppendUint16(out, c1)
	return le.AppendUint32(out, idx)
}

func match(px *[16][4]byte, c0, c1 uint16) (idx uint32, sum int) {
	p, q := rgb565(c0), rgb565(c1)
	var pal [4][3]int
	for c := range 3 {
		pal[0][c], pal[1][c], pal[2][c], pal[3][c] = p[c], q[c], (2*p[c]+q[c])/3, (p[c]+2*q[c])/3
	}
	for i, x := range px {
		best, at := math.MaxInt, 0
		for j, v := range pal {
			r, g, b := int(x[0])-v[0], int(x[1])-v[1], int(x[2])-v[2]
			if e := r*r + g*g + b*b; e < best {
				best, at = e, j
			}
		}
		idx |= uint32(at) << (2 * i)
		sum += best
	}
	return
}

func shrinkPNG(b []byte, most int) []byte {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 16384 || cfg.Height > 16384 {
		return nil
	}
	k := halvings(cfg.Width, cfg.Height, most)
	if k == 0 {
		return nil
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	m, ok := src.(*image.NRGBA)
	if !ok {
		m = image.NewNRGBA(src.Bounds())
		draw.Draw(m, m.Rect, src, src.Bounds().Min, draw.Src)
	}
	for range k {
		m = half(m)
	}
	var o bytes.Buffer
	if png.Encode(&o, m) != nil || o.Len() >= len(b) {
		return nil
	}
	return o.Bytes()
}
