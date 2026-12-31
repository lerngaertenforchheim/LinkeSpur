// Package game liest eine Assetto-Corsa-Installation ein.
package game

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Car struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Brand   string   `json:"brand"`
	Class   string   `json:"class"`
	Power   string   `json:"power"`
	NM      int      `json:"nm"`
	KG      int      `json:"kg"`
	Top     int      `json:"top"`  // Höchsttempo in km/h
	Size    int64    `json:"size"` // größtes 3D-Modell, grob ein Maß für die Last im Spiel
	Skins   []string `json:"-"`
	NSkins  int      `json:"skins"`
	Kunos   bool     `json:"kunos"`
	Traffic bool     `json:"traffic"`
	ACD     bool     `json:"acd"`
	Preview string   `json:"-"`
	HasPic  bool     `json:"pic"`
	broken  bool     // so lässt es sich nicht fahren
}

type Layout struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Length   string    `json:"length"`
	Pits     int       `json:"pits"`
	Spline   bool      `json:"spline"`
	Imported bool      `json:"imported"`         // Spline kommt aus dem Launcher, nicht aus dem Spiel
	Source   *Herkunft `json:"source,omitempty"` // Spline kommt aus der Sammlung der Server-Szene
	Simple   bool      `json:"simple"`           // die Map bringt nur eine Ideallinie mit, das ist eine einzige Spur
	Offer    *Offer    `json:"offer,omitempty"`  // das gibt es dort für diese Map
	HasPic   bool      `json:"pic"`
	HasMap   bool      `json:"map"`
	Preview  string    `json:"-"`
	Outline  string    `json:"-"`
}

// Bots sagt, ob hier Verkehr fahren kann. Eine Linie, die sich beim Start von
// selbst holen lässt, zählt mit.
func (l *Layout) Bots() bool {
	return l.Spline || l.Offer != nil && l.Offer.Line && !l.Offer.Skip
}

type Track struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Country string   `json:"country"`
	City    string   `json:"city"`
	Kunos   bool     `json:"kunos"`
	Orte    int      `json:"orte"` // geladene Sprungpunkte
	Layouts []Layout `json:"layouts"`
}

type Library struct {
	Cars   []Car   `json:"cars"`
	Tracks []Track `json:"tracks"`
	// Autos, denen Dateien fehlen. Das Spiel bricht bei ihnen ab, darum stehen
	// sie nirgends zur Wahl.
	Broken []string `json:"broken,omitempty"`
}

func (l *Library) Car(id string) *Car {
	for i := range l.Cars {
		if l.Cars[i].ID == id {
			return &l.Cars[i]
		}
	}
	return nil
}

func (l *Library) Track(id string) *Track {
	for i := range l.Tracks {
		if l.Tracks[i].ID == id {
			return &l.Tracks[i]
		}
	}
	return nil
}

func (t *Track) Layout(id string) *Layout {
	for i := range t.Layouts {
		if t.Layouts[i].ID == id {
			return &t.Layouts[i]
		}
	}
	return nil
}

func Valid(root string) bool {
	return root != "" && isDir(filepath.Join(root, "content", "cars")) && isDir(filepath.Join(root, "content", "tracks"))
}

// Scan liest alle Autos und Maps ein. splines ist der Ordner, in dem der
// Launcher importierte Traffic-Splines ablegt.
func Scan(root, splines string) (*Library, error) {
	lib := &Library{}
	carDirs, err := subdirs(filepath.Join(root, "content", "cars"))
	if err != nil {
		return nil, err
	}
	trackDirs, err := subdirs(filepath.Join(root, "content", "tracks"))
	if err != nil {
		return nil, err
	}
	cars := make([]*Car, len(carDirs))
	tracks := make([]*Track, len(trackDirs))
	parallel(len(carDirs), func(i int) { cars[i] = scanCar(root, carDirs[i]) })
	parallel(len(trackDirs), func(i int) { tracks[i] = scanTrack(root, splines, trackDirs[i]) })
	for _, c := range cars {
		switch {
		case c == nil:
		case c.broken:
			lib.Broken = append(lib.Broken, c.Name)
		default:
			lib.Cars = append(lib.Cars, *c)
		}
	}
	sort.Slice(lib.Broken, func(a, b int) bool { return less(lib.Broken[a], lib.Broken[b]) })
	for _, t := range tracks {
		if t != nil {
			lib.Tracks = append(lib.Tracks, *t)
		}
	}
	sort.Slice(lib.Cars, func(a, b int) bool { return less(lib.Cars[a].Name, lib.Cars[b].Name) })
	sort.Slice(lib.Tracks, func(a, b int) bool { return less(lib.Tracks[a].Name, lib.Tracks[b].Name) })
	return lib, nil
}

func less(a, b string) bool { return strings.ToLower(a) < strings.ToLower(b) }

func parallel(n int, f func(int)) {
	var wg sync.WaitGroup
	ch := make(chan int)
	for w := 0; w < min(runtime.NumCPU()*2, 16); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				f(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		ch <- i
	}
	close(ch)
	wg.Wait()
}

var idRe = regexp.MustCompile(`^[\p{L}\p{N}_.\-+ ()&'!,#~\[\]]+$`)

// ValidID prüft Ordnernamen, bevor sie in Pfade oder INI-Dateien wandern.
func ValidID(id string) bool {
	return id != "" && len(id) < 128 && idRe.MatchString(id) && !strings.Contains(id, "..") &&
		strings.TrimSpace(id) == id && !strings.HasSuffix(id, ".")
}

func scanCar(root, id string) *Car {
	dir := filepath.Join(root, "content", "cars", id)
	if !ValidID(id) {
		return nil
	}
	c := &Car{ID: id, Name: id, Kunos: IsKunosCar(id), ACD: isFile(filepath.Join(dir, "data.acd"))}
	raw, err := os.ReadFile(filepath.Join(dir, "ui", "ui_car.json"))
	if err != nil {
		// Leere Ordner bleiben nach gelöschten Mods oft liegen.
		if !c.ACD && !isDir(filepath.Join(dir, "data")) {
			return nil
		}
	} else {
		m := parseLoose(raw)
		if n := str(m, "name"); n != "" {
			c.Name = n
		}
		c.Brand = str(m, "brand")
		c.Class = str(m, "class")
		if specs, ok := m["specs"].(map[string]any); ok {
			c.Power = power(str(specs, "bhp"))
			c.NM, c.KG, c.Top = whole(str(specs, "torque")), whole(str(specs, "weight")), whole(str(specs, "topspeed"))
			if c.Top < 20 || c.Top > 600 {
				c.Top = 0
			}
		} else {
			c.Power = power(str(m, "bhp"))
		}
		for _, t := range tags(m) {
			if strings.Contains(strings.ToLower(t), "traffic") {
				c.Traffic = true
			}
		}
		if strings.Contains(strings.ToLower(c.Class+" "+c.Brand), "traffic") {
			c.Traffic = true
		}
	}
	if strings.Contains(strings.ToLower(id), "traffic") {
		c.Traffic = true
	}
	c.Skins, _ = subdirs(filepath.Join(dir, "skins"))
	kept := c.Skins[:0]
	for _, s := range c.Skins {
		if ValidID(s) {
			kept = append(kept, s)
		}
	}
	c.Skins = kept
	c.NSkins = len(c.Skins)
	c.Size = carSize(dir)
	// Ohne 3D-Modell oder Physikdaten lädt das Spiel das Auto nicht.
	c.broken = c.Size == 0 || !c.ACD && !isFile(filepath.Join(dir, "data", "car.ini"))
	for _, s := range c.Skins {
		if p := filepath.Join(dir, "skins", s, "preview.jpg"); isFile(p) {
			c.Preview, c.HasPic = p, true
			break
		}
	}
	return c
}

var numRe = regexp.MustCompile(`\d+(?:[.,]\d{3})*`)

func power(s string) string {
	n := numRe.FindString(s)
	if n == "" || n == "0" {
		return ""
	}
	return n + " PS"
}

func scanTrack(root, splines, id string) *Track {
	dir := filepath.Join(root, "content", "tracks", id)
	if !ValidID(id) {
		return nil
	}
	t := &Track{ID: id, Kunos: IsKunosTrack(id), Orte: len(Orte(splines, id))}
	offer := Community(id).offer()
	ui := filepath.Join(dir, "ui")
	add := func(layout, uiDir string) {
		l := Layout{ID: layout}
		var m map[string]any
		if raw, err := os.ReadFile(filepath.Join(uiDir, "ui_track.json")); err == nil {
			m = parseLoose(raw)
		} else {
			return
		}
		l.Name = str(m, "name")
		l.Length = length(str(m, "length"))
		l.Pits, _ = strconv.Atoi(numRe.FindString(str(m, "pitboxes")))
		if t.Country == "" {
			t.Country = str(m, "country")
		}
		if t.City == "" {
			t.City = str(m, "city")
		}
		if p := filepath.Join(uiDir, "preview.png"); isFile(p) {
			l.Preview, l.HasPic = p, true
		}
		if p := filepath.Join(uiDir, "outline.png"); isFile(p) {
			l.Outline, l.HasMap = p, true
		}
		line, imported := ImportedSpline(splines, id, layout)
		l.Imported = imported
		if offer != nil {
			o := *offer
			o.Skip = isFile(skipFile(splines, id, layout))
			l.Offer = &o
		}
		if imported {
			l.Source = ReadHerkunft(line)
		}
		own := SplineDir(root, id, layout)
		l.Spline = imported || own != ""
		l.Simple = !imported && own != "" && single(own)
		if l.Name == "" {
			l.Name = pretty(id)
			if layout != "" {
				l.Name += " – " + pretty(layout)
			}
		}
		t.Layouts = append(t.Layouts, l)
	}
	add("", ui)
	subs, _ := subdirs(ui)
	for _, s := range subs {
		if ValidID(s) {
			add(s, filepath.Join(ui, s))
		}
	}
	if len(t.Layouts) == 0 {
		return nil
	}
	// Hat eine Map benannte Layouts, ist ui_track.json im Hauptordner meist nur
	// ein Überbleibsel. Ladbar ist sie nur, wenn es auch models.ini oder <id>.kn5 gibt.
	if len(t.Layouts) > 1 && t.Layouts[0].ID == "" &&
		!isFile(filepath.Join(dir, "models.ini")) && !isDir(filepath.Join(dir, "data")) {
		t.Layouts = t.Layouts[1:]
	}
	t.Name = groupName(t)
	return t
}

// SplineDir liefert den ai-Ordner einer Map, falls dort eine brauchbare
// Traffic-Linie liegt.
func SplineDir(root, track, layout string) string {
	base := filepath.Join(root, "content", "tracks", track)
	var dirs []string
	if layout != "" {
		dirs = append(dirs, filepath.Join(base, layout, "ai"))
	}
	dirs = append(dirs, filepath.Join(base, "ai"))
	for _, d := range dirs {
		for _, f := range []string{"fast_lane.aip", "fast_lane.ai"} {
			if st, err := os.Stat(filepath.Join(d, f)); err == nil && !st.IsDir() && st.Size() > 200 {
				return d
			}
		}
	}
	return ""
}

// single: In diesem Ordner liegt nur eine Spur.
func single(dir string) bool {
	if isFile(filepath.Join(dir, "fast_lane.aip")) {
		return false
	}
	more, _ := filepath.Glob(filepath.Join(dir, "fast_lane*.ai"))
	return len(more) < 2
}

// ScanTrack liest eine einzelne Map neu ein.
func ScanTrack(root, splines, id string) *Track { return scanTrack(root, splines, id) }

func ImportedSpline(splines, track, layout string) (string, bool) {
	if splines == "" {
		return "", false
	}
	names := []string{track + "@" + layout, track + "@"}
	for _, n := range names {
		for _, ext := range []string{".aip", ".ai"} {
			p := filepath.Join(splines, n+ext)
			if isFile(p) {
				return p, true
			}
		}
	}
	return "", false
}

func groupName(t *Track) string {
	if len(t.Layouts) == 1 {
		return t.Layouts[0].Name
	}
	pre := t.Layouts[0].Name
	for _, l := range t.Layouts[1:] {
		for !strings.HasPrefix(strings.ToLower(l.Name), strings.ToLower(pre)) {
			r := []rune(pre)
			pre = string(r[:len(r)-1])
		}
	}
	// Nicht mitten im Wort abschneiden.
	for _, l := range t.Layouts {
		if len(l.Name) > len(pre) && pre != "" && !strings.ContainsAny(l.Name[len(pre):len(pre)+1], " -–:,(_/") &&
			!strings.HasSuffix(pre, " ") {
			if i := strings.LastIndexAny(pre, " "); i > 0 {
				pre = pre[:i]
			} else {
				pre = ""
			}
			break
		}
	}
	pre = strings.TrimRight(pre, " -–:,(_/|")
	if len([]rune(pre)) < 3 {
		return pretty(t.ID)
	}
	return pre
}

var lenRe = regexp.MustCompile(`(?i)([\d.,]+)\s*(km|m)?`)

func length(s string) string {
	m := lenRe.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	n := strings.Trim(m[1], ".,")
	unit := strings.ToLower(m[2])
	plain := strings.NewReplacer(",", "", ".", "").Replace(n)
	if plain == "" {
		return ""
	}
	if unit == "km" {
		return strings.ReplaceAll(n, ".", ",") + " km"
	}
	v, err := strconv.ParseFloat(plain, 64)
	if err != nil || v == 0 {
		return ""
	}
	if v < 100 { // steht schon in Kilometern da, nur ohne Einheit
		return strings.ReplaceAll(n, ".", ",") + " km"
	}
	return strings.Replace(strings.TrimSuffix(strconv.FormatFloat(v/1000, 'f', 1, 64), ".0"), ".", ",", 1) + " km"
}

func pretty(id string) string {
	id = strings.TrimPrefix(id, "ks_")
	parts := strings.FieldsFunc(id, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	for i, p := range parts {
		r := []rune(p)
		parts[i] = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	if len(parts) == 0 {
		return id
	}
	return strings.Join(parts, " ")
}

func subdirs(dir string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() || (e.Type()&os.ModeSymlink != 0 && isDir(filepath.Join(dir, e.Name()))) || e.Type()&os.ModeIrregular != 0 {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

func isDir(p string) bool  { st, err := os.Stat(p); return err == nil && st.IsDir() }
func isFile(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
