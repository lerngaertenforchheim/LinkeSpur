package grafik

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// Brutal ist der Look, der im eigenen Himmel mit der eigenen Kamera läuft.
const Brutal = "brutal"

// Kamera sind die Regler dazu. Die Ansichten gehen mit jedem Look.
type Kamera struct {
	Hell   int    `json:"hell"`   // Belichtung in Dritteln einer Blende, -6 bis 6
	Wisch  int    `json:"wisch"`  // so stark verwischt die Umgebung, 0 bis 150 Prozent
	Nass   string `json:"nass"`   // Straße glänzt: nie, regen oder immer
	Hinten bool   `json:"hinten"` // tiefe Verfolgerkamera
	Kopf   bool   `json:"kopf"`   // im Cockpit bewegt sich der Kopf
}

func (k *Kamera) normalize() {
	if k.Nass == "" { // noch nie eingestellt
		k.Hell, k.Wisch, k.Nass = 0, 100, "regen"
	}
	k.Hell = max(-6, min(6, k.Hell))
	k.Wisch = max(0, min(150, k.Wisch))
	if k.Nass != "nie" && k.Nass != "immer" {
		k.Nass = "regen"
	}
}

// eigeneKamera sagt, ob die Kamera des Launchers das Bild macht. In der Brille
// und auf drei Bildschirmen kann sie es nicht.
func (c Wahl) eigeneKamera(mode string) bool {
	return c.Look == Brutal && c.Himmel == HimmelID && (mode == "" || mode == "DEFAULT")
}

// zeilen stehen mit im Blatt des Looks, die Kamera liest sie auch mitten in der Fahrt.
func (k Kamera) zeilen(staerke int) string {
	nass := map[string]int{"nie": 0, "regen": 1, "immer": 2}[k.Nass]
	return fmt.Sprintf("KAM_AN=1\r\nKAM_EV=%.4f\r\nKAM_WISCH=%.2f\r\nKAM_NASS=%d\r\nKAM_KRAFT=%.2f\r\nKAM_KORN=1\r\n", float64(k.Hell)/3, float64(k.Wisch)/100, nass, float64(staerke)/100)
}

// kameraStufe sagt, wie fein sie rechnet.
type kameraStufe struct {
	taps, schritte, tropfen int
	strahlen, saum          bool
}

func (k kameraStufe) lua() string {
	return fmt.Sprintf("{taps = %d, schritte = %d, tropfen = %d, strahlen = %t, saum = %t}", k.taps, k.schritte, k.tropfen, k.strahlen, k.saum)
}

func kameraFuer(stufe string) kameraStufe {
	switch stufe {
	case "sparsam":
		return kameraStufe{6, 8, 1, false, false}
	case "schoen":
		return kameraStufe{12, 16, 2, true, true}
	case "foto":
		return kameraStufe{18, 24, 3, true, true}
	}
	return kameraStufe{8, 10, 1, true, false}
}

//go:embed ansicht
var ansichten embed.FS

// ansicht nennt zu jedem Ordner hier den Ort im Patch.
var ansicht = map[string]string{"hinten": "chaser-camera", "kopf": "cockpit-camera"}

// installAnsicht legt eine der beiden Ansichten ins Spiel, falls sie fehlt oder älter ist.
func installAnsicht(root, name string) error {
	return hinlegen(ansichten, path.Join("ansicht", name), filepath.Join(root, "extension", "lua", ansicht[name], FilterID))
}

// hinlegen schreibt die Dateien aus dem Launcher in dir, aber nur, was sich geändert hat.
func hinlegen(von embed.FS, ordner, dir string) error {
	return fs.WalkDir(von, ordner, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := von.ReadFile(p)
		if err != nil {
			return err
		}
		to := filepath.Join(dir, path.Base(p))
		if old, err := os.ReadFile(to); err == nil && string(old) == string(raw) {
			return nil
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, raw, 0o644)
	})
}
