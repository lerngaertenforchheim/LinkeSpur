package grafik

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Paket ist ein Filter für die Nachbearbeitung oder ein Himmel für den Custom
// Shaders Patch, so wie er im Spielordner liegt.
type Paket struct {
	ID   string `json:"id"` // Datei ohne .ini oder Ordner
	Name string `json:"name"`
	Pure bool   `json:"pure"` // gehört zum Wetter-Mod Pure
}

// Regal ist alles, was davon da ist, und was gerade gilt.
type Regal struct {
	Filter   []Paket `json:"filter"`
	Himmel   []Paket `json:"himmel"`
	Eigen    bool    `json:"eigen"` // der eigene Himmel geht hier
	FilterAn string  `json:"filterAn"`
	HimmelAn string  `json:"himmelAn"`
}

func ppfilters(root string) string { return filepath.Join(root, "system", "cfg", "ppfilters") }
func styles(root string) string    { return filepath.Join(root, "extension", "weather") }

// isPure erkennt, was zu Pure gehört. C13 und GarryReal gibt es nur dafür.
func isPure(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "pure") || strings.Contains(s, "c13") || strings.Contains(s, "garry")
}

// brauchbar sagt, ob ein Name heil durch eine ini-Datei kommt.
func brauchbar(id string) bool {
	return id != "" && len(id) <= 120 && !strings.ContainsAny(id, "\r\n;=[]/\\\"") && strings.TrimSpace(id) == id && id != "." && id != ".."
}

func sorted(list []Paket) []Paket {
	slices.SortFunc(list, func(a, b Paket) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return list
}

func filter(root string) []Paket {
	out := []Paket{}
	if root == "" {
		return out
	}
	files, _ := os.ReadDir(ppfilters(root))
	for _, f := range files {
		ext := filepath.Ext(f.Name())
		id := strings.TrimSuffix(f.Name(), ext)
		if f.IsDir() || !strings.EqualFold(ext, ".ini") || !brauchbar(id) {
			continue
		}
		out = append(out, Paket{id, strings.Join(strings.Fields(strings.ReplaceAll(id, "_", " ")), " "), isPure(id)})
	}
	return sorted(out)
}

func himmel(root string) []Paket {
	out := []Paket{}
	if root == "" {
		return out
	}
	dirs, _ := os.ReadDir(styles(root))
	for _, d := range dirs {
		if d.Name() == HimmelID || strings.HasSuffix(d.Name(), ".neu") {
			continue
		}
		if _, err := os.Stat(filepath.Join(styles(root), d.Name(), "weather.lua")); err != nil || !brauchbar(d.Name()) {
			continue
		}
		raw, _ := os.ReadFile(filepath.Join(styles(root), d.Name(), "manifest.ini"))
		name, _ := lies(raw).get("ABOUT", "NAME")
		if name = strings.TrimSpace(name); name == "" || len(name) > 60 {
			name = d.Name()
		}
		out = append(out, Paket{d.Name(), name, isPure(d.Name() + name)})
	}
	return sorted(out)
}

// Regal sieht nach, was im Spielordner liegt.
func (g *Grafik) Regal(root string) Regal {
	r := Regal{Filter: filter(root), Himmel: himmel(root), Eigen: HimmelGeht(root)}
	g.mu.Lock()
	defer g.mu.Unlock()
	dir, err := g.cfg()
	if err != nil {
		return r
	}
	read := func(file, sec, key string) string {
		raw, _ := os.ReadFile(file)
		s, _ := lies(raw).get(sec, key)
		return s
	}
	r.FilterAn = read(filepath.Join(dir, video), "POST_PROCESS", "FILTER")
	if r.HimmelAn = read(filepath.Join(dir, filepath.FromSlash(weather)), "BASIC", "IMPLEMENTATION"); r.HimmelAn == "" {
		r.HimmelAn = read(filepath.Join(root, "extension", "config", filepath.Base(weather)), "BASIC", "IMPLEMENTATION")
	}
	return r
}

// Prune nimmt aus der Wahl, was es im Spielordner nicht (mehr) gibt.
func (c *Wahl) Prune(root string) {
	if c.Filter != "" && !slices.ContainsFunc(filter(root), func(p Paket) bool { return p.ID == c.Filter }) {
		c.Filter = ""
	}
	if c.Himmel == HimmelID && HimmelGeht(root) {
		return
	}
	if c.Himmel != "" && !slices.ContainsFunc(himmel(root), func(p Paket) bool { return p.ID == c.Himmel }) {
		c.Himmel = ""
	}
}
