package game

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Punkt ist eine Stelle auf der Karte, ohne Höhe.
type Punkt struct{ X, Z float32 }

const maxLine = 64 << 20

// readAI liest die Punkte einer .ai-Datei. Es gibt sie in zwei Fassungen: 7
// kommt aus dem Spiel, -1 aus den Werkzeugen der Server-Szene.
func readAI(raw []byte) ([]Punkt, error) {
	bad := errors.New("die Traffic-Linie ist beschädigt")
	if len(raw) < 16 {
		return nil, bad
	}
	at := 8
	switch int32(binary.LittleEndian.Uint32(raw)) {
	case 7:
		at = 16
	case -1:
	default:
		return nil, bad
	}
	n := int(int32(binary.LittleEndian.Uint32(raw[4:])))
	if n < 2 || n > 4<<20 || len(raw) < at+n*20 {
		return nil, bad
	}
	f := func(o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(raw[o:])) }
	out := make([]Punkt, n)
	for i := range out {
		out[i] = Punkt{f(at + i*20), f(at + i*20 + 8)}
	}
	return out, nil
}

// Strich ist eine einzelne Spur.
type Strich struct {
	Name string
	Raw  []byte
}

// ReadLine liest eine Traffic-Linie, egal ob .ai oder .aip.
func ReadLine(name string, raw []byte) (spuren []Strich, config []byte, err error) {
	if !strings.EqualFold(path.Ext(name), ".aip") {
		return []Strich{{path.Base(name), raw}}, nil, nil
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, nil, errors.New("die Traffic-Linie ist beschädigt")
	}
	sum := int64(0)
	for _, f := range z.File {
		low := strings.ToLower(f.Name)
		if low != "config.yml" && !strings.HasSuffix(low, ".ai") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, nil, errors.New("die Traffic-Linie ist beschädigt")
		}
		body, err := io.ReadAll(io.LimitReader(r, maxLine))
		r.Close()
		if sum += int64(len(body)); err != nil || sum > maxLine {
			return nil, nil, errors.New("die Traffic-Linie ist beschädigt")
		}
		if low == "config.yml" {
			config = body
		} else {
			spuren = append(spuren, Strich{path.Base(f.Name), body})
		}
	}
	if len(spuren) == 0 {
		return nil, nil, errors.New("in der Datei steckt keine Traffic-Linie")
	}
	return spuren, config, nil
}

var trackLine = regexp.MustCompile(`(?mi)^\s*Track:.*\r?\n?`)

func anyTrack(config []byte) []byte {
	return trackLine.ReplaceAll(bytes.TrimPrefix(config, []byte("\xef\xbb\xbf")), nil)
}

// PackLine schreibt alle Spuren in eine .aip. Für welche Map sie gemacht ist,
// steht danach nicht mehr drin: Heißt der Ordner anders, startet der Server
// sonst nicht. Ob sie passt, prüft vorher Fits.
func PackLine(to string, spuren []Strich, config []byte) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	tmp := to + ".neu"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	z := zip.NewWriter(f)
	put := func(name string, body []byte) error {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write(body)
		}
		return err
	}
	if config = anyTrack(config); len(bytes.TrimSpace(config)) > 0 {
		err = put("config.yml", config)
	}
	for _, s := range spuren {
		if err == nil {
			err = put(s.Name, s.Raw)
		}
	}
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp, to)
}

// CopyLine kopiert eine Traffic-Linie und nimmt den Namen der Map heraus.
func CopyLine(from, to string) error {
	raw, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	switch strings.ToLower(filepath.Ext(from)) {
	case ".aip":
		spuren, config, err := ReadLine(from, raw)
		if err != nil {
			return err
		}
		return PackLine(to, spuren, config)
	case ".yml":
		raw = anyTrack(raw)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, raw, 0o644)
}

var ErrFit = errors.New("Die Traffic-Linie der Community passt nicht zu deiner Fassung der Map.")

// Fits prüft, ob eine Traffic-Linie zu der Fassung der Map passt, die auf
// diesem Rechner liegt. Maßstab ist die Linie, die die Map selbst mitbringt,
// sonst der Ausschnitt ihrer Karte. Gibt es beides nicht, gilt sie als passend.
func Fits(root, track, layout string, spuren []Strich) error {
	var pts []Punkt
	long := 0.0
	for _, s := range spuren {
		p, err := readAI(s.Raw)
		if err != nil {
			return err
		}
		pts, long = append(pts, p...), long+length2(p)
	}
	base := filepath.Join(root, "content", "tracks", track)
	dirs := []string{base}
	if layout != "" {
		dirs = []string{filepath.Join(base, layout), base}
	}
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(d, "ai", "fast_lane.ai"))
		if err != nil {
			continue
		}
		own, err := readAI(raw)
		// Ein kurzer Stummel oder ein Stück abseits der Straßen sagt nichts.
		if l := length2(own); err != nil || l < 500 || l < long/20 {
			break
		}
		if near(own, pts, 20) < 0.25 {
			return ErrFit
		}
		return nil
	}
	for _, d := range dirs {
		r, ok := mapRect(filepath.Join(d, "data", "map.ini"))
		if !ok {
			continue
		}
		in := 0
		for _, p := range pts {
			if r.has(p) {
				in++
			}
		}
		if float64(in) < 0.3*float64(len(pts)) {
			return ErrFit
		}
		return nil
	}
	return nil
}

// PointGap ist der mittlere Abstand zweier Punkte einer Traffic-Linie in
// Metern. Der Server zählt in Punkten, wie weit vorn er Autos aufstellt.
func PointGap(files ...string) float64 {
	long, n := 0.0, 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		spuren, _, err := ReadLine(f, raw)
		if err != nil {
			continue
		}
		for _, s := range spuren {
			if p, err := readAI(s.Raw); err == nil {
				long, n = long+length2(p), n+len(p)-1
			}
		}
	}
	if n == 0 {
		return 0
	}
	return long / float64(n)
}

func length2(p []Punkt) (sum float64) {
	for i := 1; i < len(p); i++ {
		sum += math.Hypot(float64(p[i].X-p[i-1].X), float64(p[i].Z-p[i-1].Z))
	}
	return sum
}

// near: Anteil der Punkte aus a, die höchstens so viele Meter neben b liegen.
func near(a, b []Punkt, dist float32) float64 {
	type cell struct{ x, z int32 }
	at := func(p Punkt) cell {
		return cell{int32(math.Floor(float64(p.X / dist))), int32(math.Floor(float64(p.Z / dist)))}
	}
	grid := map[cell][]Punkt{}
	for _, p := range b {
		c := at(p)
		grid[c] = append(grid[c], p)
	}
	hit, all := 0, 0
	for i := 0; i < len(a); i += max(1, len(a)/300) {
		all++
		c, p := at(a[i]), a[i]
	search:
		for x := c.x - 1; x <= c.x+1; x++ {
			for z := c.z - 1; z <= c.z+1; z++ {
				for _, q := range grid[cell{x, z}] {
					if dx, dz := p.X-q.X, p.Z-q.Z; dx*dx+dz*dz <= dist*dist {
						hit++
						break search
					}
				}
			}
		}
	}
	return float64(hit) / float64(max(1, all))
}

type rect struct{ x0, x1, z0, z1 float64 }

func (r rect) has(p Punkt) bool {
	const edge = 500
	x, z := float64(p.X), float64(p.Z)
	return x >= r.x0-edge && x <= r.x1+edge && z >= r.z0-edge && z <= r.z1+edge
}

// mapRect liest aus map.ini, welchen Teil der Welt die Karte zeigt.
func mapRect(file string) (rect, bool) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return rect{}, false
	}
	v, doc := map[string]float64{}, readSheet(raw)
	for _, p := range doc.sec("PARAMETERS").kv {
		if n, err := strconv.ParseFloat(strings.ReplaceAll(p.v, ",", "."), 64); err == nil {
			v[strings.ToUpper(p.k)] = n
		}
	}
	w, h, s := v["WIDTH"], v["HEIGHT"], v["SCALE_FACTOR"]
	if w <= 0 || h <= 0 || s <= 0 {
		return rect{}, false
	}
	x, z := v["X_OFFSET"], v["Z_OFFSET"]
	return rect{-x, w*s - x, -z, h*s - z}, true
}

// Ort ist ein Punkt, zu dem man im Spiel springen kann.
type Ort struct {
	Name  string  `json:"name"`
	Group string  `json:"group"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	Head  float64 `json:"head"` // Grad
}

var ortLine = regexp.MustCompile(`(?i)^POINT_(\d+)(_GROUP|_POS|_HEADING)?\s*=\s*(.*)$`)

// ReadOrte liest Sprungpunkte, wie sie Server-Betreiber weitergeben. Die
// Listen sind von Hand geschrieben, darum darf fast alles darin schiefstehen.
func ReadOrte(raw []byte) []Ort {
	var out []Ort
	nr := map[string]int{}
	pos := map[int]bool{}
	for _, l := range strings.Split(string(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))), "\n") {
		l, _, _ = strings.Cut(l, ";")
		m := ortLine.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		val := oneLine(m[3])
		if m[2] == "" { // ein Name fängt immer einen neuen Punkt an, auch bei doppelter Nummer
			nr[m[1]] = len(out)
			out = append(out, Ort{Name: val})
			continue
		}
		i, ok := nr[m[1]]
		if !ok {
			continue
		}
		o := &out[i]
		switch strings.ToUpper(m[2]) {
		case "_GROUP":
			o.Group = val
		case "_HEADING":
			o.Head, _ = strconv.ParseFloat(strings.TrimSpace(val), 64)
		case "_POS":
			p := strings.Split(val, ",")
			if len(p) != 3 {
				continue
			}
			var e [3]error
			o.X, e[0] = strconv.ParseFloat(strings.TrimSpace(p[0]), 64)
			o.Y, e[1] = strconv.ParseFloat(strings.TrimSpace(p[1]), 64)
			o.Z, e[2] = strconv.ParseFloat(strings.TrimSpace(p[2]), 64)
			pos[i] = e == [3]error{}
		}
	}
	kept := []Ort{}
	for i, o := range out {
		same := slices.ContainsFunc(kept, func(k Ort) bool { return math.Hypot(k.X-o.X, k.Z-o.Z) < 4 && k.Name == o.Name })
		if pos[i] && o.Name != "" && !same && !math.IsNaN(o.X+o.Y+o.Z+o.Head) && math.Abs(o.X)+math.Abs(o.Y)+math.Abs(o.Z) < 1e6 {
			kept = append(kept, o)
		}
	}
	return kept
}

func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune("[]=\"\\", r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	return strings.TrimSpace(s)
}

func orteFile(splines, track string) string { return filepath.Join(splines, track+"@.orte.json") }

// Orte sind die Sprungpunkte, die für eine Map geladen sind.
func Orte(splines, track string) []Ort {
	var out []Ort
	if raw, err := os.ReadFile(orteFile(splines, track)); err != nil || json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

func SaveOrte(splines, track string, list []Ort) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(splines, 0o755); err != nil {
		return err
	}
	return os.WriteFile(orteFile(splines, track), raw, 0o644)
}

// Herkunft steht neben jeder Linie, die der Launcher aus der Sammlung holt.
type Herkunft struct {
	Name   string `json:"name"`
	Author string `json:"author"`
	Both   bool   `json:"both"` // Verkehr in beide Richtungen
}

func noteFile(line string) string {
	return strings.TrimSuffix(line, filepath.Ext(line)) + ".quelle.json"
}

func SaveHerkunft(line string, h Herkunft) error {
	raw, _ := json.Marshal(h)
	return os.WriteFile(noteFile(line), raw, 0o644)
}

func ReadHerkunft(line string) *Herkunft {
	h := &Herkunft{}
	if raw, err := os.ReadFile(noteFile(line)); err != nil || json.Unmarshal(raw, h) != nil {
		return nil
	}
	return h
}

// Ein Merker sorgt dafür, dass der Launcher eine Linie nicht noch einmal von
// selbst holt: Sie passt nicht, oder die eigene der Map soll bleiben.
func skipFile(splines, track, layout string) string {
	return filepath.Join(splines, track+"@"+layout+".ohne")
}

func SkipLine(splines, track, layout string, on bool) {
	if f := skipFile(splines, track, layout); on {
		os.MkdirAll(splines, 0o755)
		os.WriteFile(f, nil, 0o644)
	} else {
		os.Remove(f)
	}
}

// DropLine entfernt eine importierte Linie. Die eigene der Map bleibt.
func DropLine(splines, track, layout string) error {
	p, ok := ImportedSpline(splines, track, layout)
	if !ok {
		return errors.New("Für diese Map ist keine Linie geladen.")
	}
	ForgetLine(splines, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
	SkipLine(splines, track, layout, true)
	return nil
}

// ForgetLine räumt alles weg, was unter einem Namen („map@layout“) liegt.
func ForgetLine(splines, name string) {
	for _, e := range []string{".ai", ".aip", ".quelle.json"} {
		os.Remove(filepath.Join(splines, name+e))
	}
}
