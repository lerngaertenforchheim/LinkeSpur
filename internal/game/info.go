package game

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Row ist eine Zeile im Datenblatt.
type Row [2]string

// Skin ist eine Lackierung.
type Skin struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Info ist das Datenblatt eines Autos oder einer Map. Was der Mod nicht
// angibt, fehlt darin.
type Info struct {
	Rows  []Row    `json:"rows"`
	Tags  []string `json:"tags"`
	Text  string   `json:"text"`
	Skins []Skin   `json:"skins"`
}

func (i *Info) add(label, value string) {
	if value = strings.TrimSpace(value); value != "" && value != "0" && value != "-" && value != "--" {
		i.Rows = append(i.Rows, Row{label, value})
	}
}

var (
	tagRe    = regexp.MustCompile(`<[^>]{0,200}>`)
	brRe     = regexp.MustCompile(`(?i)<br\s*/?>`)
	spaceRe  = regexp.MustCompile(`[ \t\r]+`)
	linesRe  = regexp.MustCompile(`\s*\n\s*`)
	figureRe = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
)

func prose(s string) string {
	s = brRe.ReplaceAllString(s, "\n")
	s = html.UnescapeString(tagRe.ReplaceAllString(s, " "))
	s = strings.TrimSpace(linesRe.ReplaceAllString(spaceRe.ReplaceAllString(s, " "), "\n"))
	if r := []rune(s); len(r) > 1800 {
		s = strings.TrimSpace(string(r[:1800])) + " …"
	}
	return s
}

// whole liest die erste ganze Zahl: "1,320 kg*" wird 1320.
func whole(s string) int {
	n, _ := strconv.Atoi(strings.NewReplacer(",", "", ".", "").Replace(numRe.FindString(s)))
	return n
}

// figure liest eine Zahl mit Nachkommastellen: "3.2s 0-100" wird "3,2".
func figure(s string) string {
	n := figureRe.FindString(s)
	return strings.Replace(n, ".", ",", 1)
}

func thousands(n int) string {
	if n <= 0 {
		return ""
	}
	s := strconv.Itoa(n)
	if len(s) > 4 {
		s = s[:len(s)-3] + "." + s[len(s)-3:]
	}
	return s
}

func with(n int, unit string) string {
	if n <= 0 {
		return ""
	}
	return thousands(n) + " " + unit
}

func megabytes(n int64) string {
	if n < 1<<20 {
		return ""
	}
	return thousands(int(n>>20)) + " MB"
}

func tagList(m map[string]any) []string {
	out := []string{}
	for _, t := range tags(m) {
		if t = strings.TrimSpace(strings.TrimPrefix(t, "#")); t != "" && len([]rune(t)) < 30 && len(out) < 8 {
			out = append(out, t)
		}
	}
	return out
}

// CarInfo liest das Datenblatt eines Autos.
func CarInfo(root string, c *Car) Info {
	dir := filepath.Join(root, "content", "cars", c.ID)
	i := Info{Rows: []Row{}, Tags: []string{}, Skins: []Skin{}}
	raw, _ := os.ReadFile(filepath.Join(dir, "ui", "ui_car.json"))
	m := parseLoose(raw)
	specs, _ := m["specs"].(map[string]any)
	i.add("Leistung", c.Power)
	i.add("Drehmoment", with(c.NM, "Nm"))
	i.add("Gewicht", with(c.KG, "kg"))
	i.add("Höchsttempo", with(c.Top, "km/h"))
	if v := figure(str(specs, "acceleration")); v != "" && v != "0" {
		i.add("0 auf 100", v+" s")
	}
	if t := CarTech(root, c.ID); t.Read {
		i.add("Antrieb", t.Drive)
		if t.Gears > 0 {
			i.add("Schaltung", fmt.Sprintf("%d Gänge, %s", t.Gears, map[bool]string{true: "H-Schaltung", false: "Wippen"}[t.HShifter]))
		}
	}
	if hp := whole(c.Power); hp > 0 && c.KG > 0 {
		i.add("Leistungsgewicht", strings.Replace(strconv.FormatFloat(float64(c.KG)/float64(hp), 'f', 1, 64), ".", ",", 1)+" kg/PS")
	}
	i.add("Marke", c.Brand)
	i.add("Klasse", c.Class)
	i.add("Baujahr", figure(str(m, "year")))
	i.add("Land", str(m, "country"))
	i.add("Farben", thousands(c.NSkins))
	i.add("Modellgröße", megabytes(c.Size))
	i.add("Mod von", clean(str(m, "author")))
	i.add("Version", clean(str(m, "version")))
	i.Tags, i.Text = tagList(m), prose(str(m, "description"))
	for _, s := range c.Skins {
		if len(i.Skins) >= 40 {
			break
		}
		if !isFile(filepath.Join(dir, "skins", s, "preview.jpg")) {
			continue
		}
		name := ""
		if raw, err := os.ReadFile(filepath.Join(dir, "skins", s, "ui_skin.json")); err == nil {
			name = clean(str(parseLoose(raw), "skinname"))
		}
		if name == "" {
			name = pretty(strings.TrimLeft(s, "0123456789_- "))
		}
		if strings.TrimSpace(name) == "" {
			name = s
		}
		i.Skins = append(i.Skins, Skin{s, name})
	}
	return i
}

func clean(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60]) + " …"
	}
	return s
}

// TrackInfo liest das Datenblatt einer Map-Variante.
func TrackInfo(root string, t *Track, l *Layout) Info {
	dir := filepath.Join(root, "content", "tracks", t.ID)
	i := Info{Rows: []Row{}, Tags: []string{}, Skins: []Skin{}}
	raw, _ := os.ReadFile(filepath.Join(dir, "ui", l.ID, "ui_track.json"))
	m := parseLoose(raw)
	i.add("Länge", l.Length)
	if w := str(m, "width"); w != "" {
		v := figureRe.FindAllString(w, 2)
		for n := range v {
			v[n] = strings.Replace(v[n], ".", ",", 1)
		}
		if len(v) > 0 && v[0] != "0" {
			i.add("Breite", strings.Join(v, " bis ")+" m")
		}
	}
	i.add("Boxen", thousands(l.Pits))
	i.add("Richtung", map[string]string{"clockwise": "Im Uhrzeigersinn", "counter-clockwise": "Gegen den Uhrzeigersinn", "counterclockwise": "Gegen den Uhrzeigersinn", "anticlockwise": "Gegen den Uhrzeigersinn", "a to b": "Von A nach B", "a-b": "Von A nach B", "point to point": "Von A nach B"}[strings.ToLower(str(m, "run"))])
	i.add("Bots", map[bool]string{true: "möglich", false: "Linie fehlt"}[l.Bots()])
	i.add("Varianten", map[bool]string{true: strconv.Itoa(len(t.Layouts))}[len(t.Layouts) > 1])
	i.add("Land", t.Country)
	i.add("Ort", t.City)
	i.add("Baujahr", figure(str(m, "year")))
	i.add("Mapgröße", megabytes(modelSize(dir)))
	i.add("Mod von", clean(str(m, "author")))
	i.add("Version", clean(str(m, "version")))
	i.Tags, i.Text = tagList(m), prose(str(m, "description"))
	return i
}

// modelSize zählt die 3D-Modelle eines Ordners zusammen.
func modelSize(dir string) int64 {
	ents, _ := os.ReadDir(dir)
	var sum int64
	for _, e := range ents {
		if strings.EqualFold(filepath.Ext(e.Name()), ".kn5") {
			if i, err := e.Info(); err == nil {
				sum += i.Size()
			}
		}
	}
	return sum
}

// carSize ist das größte Modell im Autoordner, die anderen sind Fernansichten.
func carSize(dir string) int64 {
	ents, _ := os.ReadDir(dir)
	var sizes []int64
	for _, e := range ents {
		if strings.EqualFold(filepath.Ext(e.Name()), ".kn5") && !strings.EqualFold(e.Name(), "collider.kn5") {
			if i, err := e.Info(); err == nil {
				sizes = append(sizes, i.Size())
			}
		}
	}
	if len(sizes) == 0 {
		return 0
	}
	sort.Slice(sizes, func(a, b int) bool { return sizes[a] > sizes[b] })
	return sizes[0]
}
