package game

import (
	"fmt"
	"os"
	"path/filepath"
)

// Where liest aus dem Mod, in welchem Land eine Map liegt und welche
// Koordinaten er nennt. Oft steht dort nur der Platzhalter "lat", "lon".
func Where(root, track string) (country string, tags []string) {
	ui := filepath.Join(root, "content", "tracks", track, "ui")
	dirs := []string{ui}
	list, _ := os.ReadDir(ui)
	for _, e := range list {
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(ui, e.Name()))
		}
	}
	for _, d := range dirs {
		raw, err := os.ReadFile(filepath.Join(d, "ui_track.json"))
		if err != nil {
			continue
		}
		m := parseLoose(raw)
		if country == "" {
			country = str(m, "country")
		}
		if g, ok := m["geotags"].([]any); ok && len(g) == 2 && tags == nil {
			if a, b := fmt.Sprint(g[0]), fmt.Sprint(g[1]); numRe.MatchString(a) && numRe.MatchString(b) {
				tags = []string{a, b}
			}
		}
	}
	return country, tags
}
