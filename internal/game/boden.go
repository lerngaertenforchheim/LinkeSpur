package game

// Der Server setzt jeden Bot genau auf die Höhe der Traffic-Linie, ohne
// nachzumessen. Liegt die Linie zu tief, fährt der Verkehr im Boden. Deshalb
// wird die Straße aus den Modellen der Map gelesen und die Linie daraufgelegt.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// RideHeight ist die Höhe, auf der die Mitte eines üblichen Autos über der
// Straße liegt. So hoch liegen auch die Linien, die das Spiel selbst aufnimmt.
const RideHeight = 0.5

// CarHeight ist die Höhe der Automitte über der Straße in Metern, 0 wenn sie sich
// nicht lesen lässt.
func CarHeight(root, id string) float64 {
	if !ValidID(id) {
		return 0
	}
	files, err := carData(filepath.Join(root, "content", "cars", id), "suspensions.ini", "tyres.ini")
	if err != nil {
		return 0
	}
	susp, tyre := parseIni(files["suspensions.ini"]), parseIni(files["tyres.ini"])
	sum := 0.0
	for _, axle := range []string{"FRONT", "REAR"} {
		r, e1 := strconv.ParseFloat(strings.TrimSpace(tyre.get(axle, "RADIUS")), 64)
		y, e2 := strconv.ParseFloat(strings.TrimSpace(susp.get(axle, "BASEY")), 64)
		if e1 != nil || e2 != nil || r <= 0 {
			return 0
		}
		sum += r - y
	}
	if h := sum / 2; h > 0.15 && h < 2.5 {
		return h
	}
	return 0
}

type vec [3]float32

type tri [3]vec

const cellSize = 4.0

type cellID [2]int32

func cellOf(x, z float32) cellID {
	return cellID{int32(math.Floor(float64(x) / cellSize)), int32(math.Floor(float64(z) / cellSize))}
}

// ground hält nur die Flächen, unter denen wirklich Punkte der Linie liegen.
type ground struct {
	cells map[cellID][]tri
	big   []tri // riesige Flächen, die fast alles abdecken
}

func (g *ground) add(t tri) {
	// Wände und steile Flächen sind keine Straße.
	ux, uy, uz := float64(t[1][0]-t[0][0]), float64(t[1][1]-t[0][1]), float64(t[1][2]-t[0][2])
	vx, vy, vz := float64(t[2][0]-t[0][0]), float64(t[2][1]-t[0][1]), float64(t[2][2]-t[0][2])
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	if l := math.Sqrt(nx*nx + ny*ny + nz*nz); !(l > 0) || math.Abs(ny)/l < 0.5 {
		return
	}
	a := cellOf(min(t[0][0], t[1][0], t[2][0]), min(t[0][2], t[1][2], t[2][2]))
	b := cellOf(max(t[0][0], t[1][0], t[2][0]), max(t[0][2], t[1][2], t[2][2]))
	if int64(b[0]-a[0]+1)*int64(b[1]-a[1]+1) > 1024 {
		if len(g.big) < 4096 {
			g.big = append(g.big, t)
		}
		return
	}
	for x := a[0]; x <= b[0]; x++ {
		for z := a[1]; z <= b[1]; z++ {
			if list, ok := g.cells[cellID{x, z}]; ok {
				g.cells[cellID{x, z}] = append(list, t)
			}
		}
	}
}

// under nennt die Höhen aller Flächen senkrecht über und unter dem Punkt.
func (g *ground) under(x, z float32, out []float64) []float64 {
	for _, list := range [][]tri{g.cells[cellOf(x, z)], g.big} {
		for _, t := range list {
			ax, ay, az := float64(t[0][0]), float64(t[0][1]), float64(t[0][2])
			bx, by, bz := float64(t[1][0]), float64(t[1][1]), float64(t[1][2])
			cx, cy, cz := float64(t[2][0]), float64(t[2][1]), float64(t[2][2])
			d := (bz-cz)*(ax-cx) + (cx-bx)*(az-cz)
			if math.Abs(d) < 1e-9 {
				continue
			}
			u := ((bz-cz)*(float64(x)-cx) + (cx-bx)*(float64(z)-cz)) / d
			v := ((cz-az)*(float64(x)-cx) + (ax-cx)*(float64(z)-cz)) / d
			if w := 1 - u - v; u >= -1e-4 && v >= -1e-4 && w >= -1e-4 {
				out = append(out, u*ay+v*by+w*cy)
			}
		}
	}
	return out
}

// kn5 liest ein Modell der Map. Texturen und alles, was man nicht anfassen
// kann, wird übersprungen: Große Maps sind über ein Gigabyte.
type kn5 struct {
	f         *os.File
	r         *bufio.Reader
	at, size  int64
	err       error
	transform [3]float32 // Verschiebung aus models.ini
}

var errKn5 = errors.New("Modell der Map nicht lesbar")

func (k *kn5) bytes(n int) []byte {
	if k.err != nil || n < 0 || int64(n) > k.size-k.at || n > 64<<20 {
		k.err = errKn5
		return nil
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(k.r, b); err != nil {
		k.err = errKn5
		return nil
	}
	k.at += int64(n)
	return b
}

func (k *kn5) skip(n int64) {
	if k.err != nil || n < 0 || n > k.size-k.at {
		k.err = errKn5
		return
	}
	k.at += n
	if n <= int64(k.r.Buffered()) {
		k.r.Discard(int(n))
		return
	}
	if _, err := k.f.Seek(k.at, io.SeekStart); err != nil {
		k.err = errKn5
		return
	}
	k.r.Reset(k.f)
}

func (k *kn5) int() int {
	b := k.bytes(4)
	if b == nil {
		return 0
	}
	return int(int32(binary.LittleEndian.Uint32(b)))
}

// count ist eine Anzahl, die nicht größer als die Datei sein kann.
func (k *kn5) count() int {
	n := k.int()
	if n < 0 || int64(n) > k.size {
		k.err = errKn5
		return 0
	}
	return n
}

func (k *kn5) str() string { return string(k.bytes(k.count())) }

func (k *kn5) skipStr() { k.skip(int64(k.count())) }

func f32(b []byte) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b)) }

type matrix [16]float32

func (a matrix) mul(b matrix) (out matrix) {
	for r := range 4 {
		for c := range 4 {
			for i := range 4 {
				out[r*4+c] += a[r*4+i] * b[i*4+c]
			}
		}
	}
	return
}

// drivable: Anfassbar sind die Netze, deren Name mit einer Ziffer beginnt,
// wie 1ROAD oder 2KERB.
func drivable(name string) bool {
	return name != "" && name[0] >= '0' && name[0] <= '9' && !strings.Contains(strings.ToUpper(name), "WALL")
}

func (k *kn5) node(g *ground, parent matrix, depth int) {
	kind, name, children := k.int(), k.str(), k.count()
	k.skip(1)
	if depth > 64 {
		k.err = errKn5
	}
	if k.err != nil {
		return
	}
	switch kind {
	case 1:
		if b := k.bytes(64); b != nil {
			var m matrix
			for i := range m {
				m[i] = f32(b[i*4:])
			}
			parent = m.mul(parent)
		}
	case 2:
		k.skip(3)
		n := k.count()
		if !drivable(name) || n > 65536 {
			k.skip(int64(n) * 44)
			k.skip(int64(k.count())*2 + 33)
			break
		}
		raw := k.bytes(n * 44)
		idx := k.bytes(k.count() * 2)
		k.skip(33)
		if k.err != nil {
			return
		}
		pts := make([]vec, n)
		for i := range pts {
			x, y, z := f32(raw[i*44:]), f32(raw[i*44+4:]), f32(raw[i*44+8:])
			pts[i] = vec{
				x*parent[0] + y*parent[4] + z*parent[8] + parent[12] + k.transform[0],
				x*parent[1] + y*parent[5] + z*parent[9] + parent[13] + k.transform[1],
				x*parent[2] + y*parent[6] + z*parent[10] + parent[14] + k.transform[2],
			}
		}
		for i := 0; i+5 < len(idx); i += 6 {
			a, b, c := int(binary.LittleEndian.Uint16(idx[i:])), int(binary.LittleEndian.Uint16(idx[i+2:])), int(binary.LittleEndian.Uint16(idx[i+4:]))
			if a < n && b < n && c < n {
				g.add(tri{pts[a], pts[b], pts[c]})
			}
		}
	case 3: // bewegliche Figuren: nie Straße
		k.skip(3)
		for range k.count() {
			k.skipStr()
			k.skip(64)
			if k.err != nil {
				return
			}
		}
		k.skip(int64(k.count()) * 76)
		k.skip(int64(k.count())*2 + 16)
	default:
		k.err = errKn5
	}
	for i := 0; i < children && k.err == nil; i++ {
		k.node(g, parent, depth+1)
	}
}

func (g *ground) load(file string, move [3]float32) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	k := &kn5{f: f, r: bufio.NewReaderSize(f, 1<<16), size: st.Size(), transform: move}
	if string(k.bytes(6)) != "sc6969" {
		return errKn5
	}
	version := k.int()
	if version > 5 {
		k.skip(4)
	}
	for i, n := 0, k.count(); i < n && k.err == nil; i++ { // Texturen
		k.skip(4)
		k.skipStr()
		k.skip(int64(k.count()))
	}
	for i, n := 0, k.count(); i < n && k.err == nil; i++ { // Materialien
		k.skipStr()
		k.skipStr()
		k.skip(2)
		if version > 4 {
			k.skip(4)
		}
		for j, m := 0, k.count(); j < m && k.err == nil; j++ {
			k.skipStr()
			k.skip(40)
		}
		for j, m := 0, k.count(); j < m && k.err == nil; j++ {
			k.skipStr()
			k.skip(4)
			k.skipStr()
		}
	}
	if k.err == nil {
		k.node(g, matrix{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}, 0)
	}
	return k.err
}

// modelle nennt die Modelle, aus denen ein Layout besteht, und wohin jedes
// verschoben wird.
func modelle(root, track, layout string) (dir string, models map[string][3]float32) {
	dir = filepath.Join(root, "content", "tracks", track)
	list := "models.ini"
	if layout != "" {
		list = "models_" + layout + ".ini"
	}
	models = map[string][3]float32{}
	if raw, err := os.ReadFile(filepath.Join(dir, list)); err == nil {
		for section, keys := range parseIni(raw) {
			name := keys["FILE"]
			if !strings.HasPrefix(section, "MODEL_") || !strings.EqualFold(filepath.Ext(name), ".kn5") || !filepath.IsLocal(name) {
				continue
			}
			var move [3]float32
			for i, v := range strings.SplitN(keys["POSITION"], ",", 3) {
				f, _ := strconv.ParseFloat(strings.TrimSpace(v), 32)
				move[i] = float32(f)
			}
			models[name] = move
		}
	}
	if len(models) == 0 {
		models[track+".kn5"] = [3]float32{}
	}
	return dir, models
}

// loadMap liest alle Modelle, aus denen dieses Layout besteht.
func (g *ground) loadMap(root, track, layout string) {
	dir, models := modelle(root, track, layout)
	for name, move := range models {
		g.load(filepath.Join(dir, name), move) // was sich nicht lesen lässt, fehlt eben
	}
}

// MapGroesse ist, wie viele Bytes die Modelle eines Layouts haben. Daran hängt,
// wie schwer die Map zu zeichnen ist. 0, wenn sie nicht hier liegt.
func MapGroesse(root, track, layout string) (n int64) {
	if root == "" || !ValidID(track) || layout != "" && !ValidID(layout) {
		return 0
	}
	dir, models := modelle(root, track, layout)
	for name := range models {
		if i, err := os.Stat(filepath.Join(dir, name)); err == nil && i.Mode().IsRegular() {
			n += i.Size()
		}
	}
	return n
}

// spur ist eine Spur, deren Höhen geändert werden.
type spur struct {
	raw   []byte
	at, n int
}

func (s spur) pos(i int) (x, y, z float32) {
	p := s.raw[s.at+i*20:]
	return f32(p), f32(p[4:]), f32(p[8:])
}

func (s spur) setY(i int, y float32) {
	binary.LittleEndian.PutUint32(s.raw[s.at+i*20+4:], math.Float32bits(y))
}

func openSpur(raw []byte) (spur, error) {
	pts, err := readAI(raw)
	if err != nil {
		return spur{}, err
	}
	s := spur{raw: bytes.Clone(raw), at: 8, n: len(pts)}
	if binary.LittleEndian.Uint32(raw) == 7 {
		s.at = 16
	}
	return s, nil
}

func median(v []float64) float64 {
	c := slices.Clone(v)
	slices.Sort(c)
	return c[len(c)/2]
}

// lift legt eine Spur auf die Straße. false heißt: Unter zu wenigen Punkten
// war eine Straße zu finden, die Spur bleibt, wie sie ist.
func (g *ground) lift(s spur) bool {
	// Erst grob: Wie weit liegt die Spur im Ganzen daneben?
	hits := make([][]float64, s.n)
	var rough []float64
	for i := range s.n {
		x, y, z := s.pos(i)
		hits[i] = g.under(x, z, nil)
		best := math.Inf(1)
		for _, h := range hits[i] {
			if d := h - float64(y); math.Abs(d) < math.Abs(best) {
				best = d
			}
		}
		if math.Abs(best) <= 8 {
			rough = append(rough, best)
		}
	}
	if len(rough)*2 < s.n {
		return false
	}
	// Dann genau: die oberste Fläche nahe der erwarteten Straße. Brücken und
	// Tunnel liegen mehrere Meter weg und stören so nicht.
	off := median(rough)
	delta := make([]float64, s.n)
	var found []int
	for i := range s.n {
		_, y, _ := s.pos(i)
		want, best := float64(y)+off, math.Inf(-1)
		for _, h := range hits[i] {
			if math.Abs(h-want) <= 1.5 {
				best = max(best, h)
			}
		}
		if !math.IsInf(best, -1) {
			delta[i] = best + RideHeight - float64(y)
			found = append(found, i)
		}
	}
	if len(found)*2 < s.n {
		return false
	}
	// Lücken aus den Nachbarn füllen.
	x0, _, z0 := s.pos(0)
	x1, _, z1 := s.pos(s.n - 1)
	closed := math.Hypot(float64(x1-x0), float64(z1-z0)) < 50
	first, last := found[0], found[len(found)-1]
	fill := func(from, to, steps int) {
		for k := 1; k < steps; k++ {
			delta[(from+k)%s.n] = delta[from] + (delta[to]-delta[from])*float64(k)/float64(steps)
		}
	}
	for j := 1; j < len(found); j++ {
		fill(found[j-1], found[j], found[j]-found[j-1])
	}
	if closed {
		fill(last, first, first+s.n-last)
	} else {
		for i := range first {
			delta[i] = delta[first]
		}
		for i := last + 1; i < s.n; i++ {
			delta[i] = delta[last]
		}
	}
	// Einzelne Ausreißer (Fugen, Kanten) dürfen keinen Bot hüpfen lassen.
	smooth := slices.Clone(delta)
	win := make([]float64, 0, 9)
	for i := range s.n {
		win = win[:0]
		for k := -4; k <= 4; k++ {
			j := i + k
			if closed {
				j = (j + s.n) % s.n
			}
			if j >= 0 && j < s.n {
				win = append(win, delta[j])
			}
		}
		if m := median(win); math.Abs(delta[i]-m) > 0.15 {
			smooth[i] = m
		}
	}
	for i := range s.n {
		_, y, _ := s.pos(i)
		s.setY(i, y+float32(smooth[i]))
	}
	return true
}

// Lift legt die Traffic-Linien in diesen Dateien auf die Straße der Map. Die
// Dateien werden überschrieben, also nur Kopien übergeben. Zurück kommt, ob
// jede Spur ihre Straße gefunden hat.
func Lift(root, track, layout string, files []string) (bool, error) {
	type file struct {
		path   string
		spuren []spur
		names  []string
		config []byte
	}
	var list []file
	g := &ground{cells: map[cellID][]tri{}}
	for _, p := range files {
		if ext := strings.ToLower(filepath.Ext(p)); ext != ".ai" && ext != ".aip" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return false, err
		}
		lines, config, err := ReadLine(p, raw)
		if err != nil {
			return false, err
		}
		f := file{path: p, config: config}
		for _, l := range lines {
			s, err := openSpur(l.Raw)
			if err != nil {
				return false, err
			}
			for i := range s.n {
				x, _, z := s.pos(i)
				g.cells[cellOf(x, z)] = nil
			}
			f.spuren, f.names = append(f.spuren, s), append(f.names, l.Name)
		}
		list = append(list, f)
	}
	if len(list) == 0 {
		return false, nil
	}
	g.loadMap(root, track, layout)
	all := true
	for _, f := range list {
		done := false
		for _, s := range f.spuren {
			if g.lift(s) {
				done = true
			} else {
				all = false
			}
		}
		if !done {
			continue
		}
		if !strings.EqualFold(filepath.Ext(f.path), ".aip") {
			if err := os.WriteFile(f.path, f.spuren[0].raw, 0o644); err != nil {
				return false, err
			}
			continue
		}
		out := make([]Strich, len(f.spuren))
		for i, s := range f.spuren {
			out[i] = Strich{f.names[i], s.raw}
		}
		if err := PackLine(f.path, out, f.config); err != nil {
			return false, err
		}
	}
	return all, nil
}
