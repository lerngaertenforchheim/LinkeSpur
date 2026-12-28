package grafik

import (
	"embed"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// FilterID ist der Ordner des Bildfilters im Custom Shaders Patch.
const FilterID = "linkespur"

//go:embed filter
var filterFiles embed.FS

// Look färbt das fertige Bild. Die Werte gehen an den Filter im Spiel und an
// die Vorschau im Launcher, beide rechnen dasselbe.
type Look struct {
	ID    string             `json:"id"`
	Name  string             `json:"name"`
	Text  string             `json:"text"`
	Werte map[string]float64 `json:"werte"`
}

// neutral lässt das Bild, wie es ist.
var neutral = map[string]float64{
	"LICHT": 1, "KONTRAST": 0, "FARBE": 1, "GRUEN": 0, "SCHWARZ": 0, "SCHEIN": 0, "SCHAERFE": 0, "VIGNETTE": 0, "KORN": 0, "SAUM": 0, "NACHT": 0, "DUNST": 0,
	"HOF": 0, "TIEFE": 0, "ROLLE": 0, "MATT": 0,
	"SCHATTEN_R": 1, "SCHATTEN_G": 1, "SCHATTEN_B": 1, "LICHTER_R": 1, "LICHTER_G": 1, "LICHTER_B": 1,
}

var Looks = []Look{
	{Brutal, "Brutal", "Knapp belichtet wie mit der Filmkamera: Auto scharf, Umgebung verwischt, Lampen glühen, nasse Straße spiegelt.", map[string]float64{
		"LICHT": 1.0, "KONTRAST": 0.42, "FARBE": 1.16, "GRUEN": 0.92, "SCHWARZ": 0.006, "SCHEIN": 0.7, "SCHAERFE": 0.35, "VIGNETTE": 0.32, "KORN": 0.03, "SAUM": 0.004, "NACHT": 0.2, "DUNST": 0.03,
		"HOF": 0.9, "TIEFE": 0.36, "ROLLE": 1, "MATT": 0.4,
		"SCHATTEN_R": 0.86, "SCHATTEN_G": 1.0, "SCHATTEN_B": 1.15, "LICHTER_R": 1.08, "LICHTER_G": 1.0, "LICHTER_B": 0.86}},
	{"echt", "Kamera", "Wie echt gefilmt: knapp belichtet, matte Farben, helles Licht läuft weich über die Kanten.", map[string]float64{
		"LICHT": 1.06, "KONTRAST": 0.28, "FARBE": 1.14, "GRUEN": 0.8, "SCHWARZ": 0.012, "SCHEIN": 0.4, "SCHAERFE": 0.25, "VIGNETTE": 0.2, "KORN": 0.03, "SAUM": 0.003, "NACHT": 0.35, "DUNST": 0.03,
		"HOF": 0.5, "TIEFE": 0.22, "ROLLE": 1, "MATT": 0.32,
		"SCHATTEN_R": 0.91, "SCHATTEN_G": 1.0, "SCHATTEN_B": 1.11, "LICHTER_R": 1.05, "LICHTER_G": 1.0, "LICHTER_B": 0.91}},
	{"abend", "Gold", "Tiefe Abendsonne: goldene Lichter, warmer Dunst, bei Tempo verwischt die Straße.", map[string]float64{
		"LICHT": 1.0, "KONTRAST": 0.2, "FARBE": 0.96, "GRUEN": 0.95, "SCHWARZ": 0.012, "SCHEIN": 0.6, "DUNST": 0.3, "SCHAERFE": 0.25, "VIGNETTE": 0.24, "KORN": 0.02, "SAUM": 0.003, "NACHT": 0.3,
		"SCHATTEN_R": 1.0, "SCHATTEN_G": 0.94, "SCHATTEN_B": 1.04, "LICHTER_R": 1.16, "LICHTER_G": 1.02, "LICHTER_B": 0.78}},
	{"kino", "Kino", "Kühle Schatten, warme Lichter, kräftiger Kontrast.", map[string]float64{
		"LICHT": 1.05, "KONTRAST": 0.6, "FARBE": 0.95, "GRUEN": 0.7, "SCHWARZ": 0.03, "SCHEIN": 0.5, "SCHAERFE": 0.3, "VIGNETTE": 0.36, "KORN": 0.05, "SAUM": 0.005, "NACHT": 0.35,
		"SCHATTEN_R": 0.8, "SCHATTEN_G": 1.0, "SCHATTEN_B": 1.22, "LICHTER_R": 1.12, "LICHTER_G": 1.0, "LICHTER_B": 0.84}},
	{"nacht", "Nacht", "Für Fahrten im Dunkeln: Lampen leuchten, die Straße bleibt gut zu sehen.", map[string]float64{
		"LICHT": 1.08, "KONTRAST": 0.3, "FARBE": 1.12, "GRUEN": 0.4, "SCHWARZ": 0.02, "SCHEIN": 0.95, "SCHAERFE": 0.3, "VIGNETTE": 0.24, "KORN": 0.03, "SAUM": 0.004, "NACHT": 0.9,
		"SCHATTEN_R": 0.86, "SCHATTEN_G": 0.95, "SCHATTEN_B": 1.24, "LICHTER_R": 1.05, "LICHTER_G": 0.99, "LICHTER_B": 0.96}},
	{"klar", "Klar", "Scharf und hell, ohne Filmeffekte. Bremslichter siehst du früher.", map[string]float64{
		"LICHT": 1.1, "KONTRAST": 0.25, "FARBE": 1.12, "GRUEN": 0.45, "SCHAERFE": 0.85, "NACHT": 0.75}},
}

func init() {
	for _, l := range Looks {
		for k, v := range neutral {
			if _, ok := l.Werte[k]; !ok {
				l.Werte[k] = v
			}
		}
	}
}

func findLook(id string) *Look {
	if i := slices.IndexFunc(Looks, func(l Look) bool { return l.ID == id }); i >= 0 {
		return &Looks[i]
	}
	return nil
}

// Mix rechnet die Stärke ein: 0 ist das Bild ohne Look, 100 der ganze Look.
func (l *Look) Mix(staerke int) map[string]float64 {
	out := map[string]float64{}
	for k, v := range l.Werte {
		out[k] = neutral[k] + (v-neutral[k])*float64(staerke)/100
	}
	return out
}

// lookSheet ist die Datei, aus der der Filter seine Werte liest.
func lookSheet(l *Look, c Wahl) string {
	w := l.Mix(c.Staerke)
	keys := make([]string, 0, len(w))
	for k := range w {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	fmt.Fprintf(&b, "[LOOK]\r\n; %s, %d %%\r\n", l.Name, c.Staerke)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\r\n", k, strconv.FormatFloat(w[k], 'f', 4, 64))
	}
	if l.ID == Brutal && c.Himmel == HimmelID {
		b.WriteString(c.Kamera.zeilen(c.Staerke))
	}
	return b.String()
}

func lookPath(cfg string) string {
	return filepath.Join(cfg, "extension", "state", "linkespur_look.ini")
}

// install legt den Filter ins Spiel, falls er fehlt oder älter ist.
func install(root string) error {
	return hinlegen(filterFiles, "filter", filepath.Join(root, "extension", "lua", "pp-filters", FilterID))
}

// Shader ist der Teil des Filters, den auch die Vorschau benutzt.
func Shader() string {
	raw, _ := filterFiles.ReadFile("filter/filter.fx")
	_, s, _ := strings.Cut(string(raw), "//<<<")
	s, _, _ = strings.Cut(s, "//>>>")
	return s
}
