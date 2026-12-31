package grafik

// DLSS 5 kann der Custom Shaders Patch ab 0.3.1 selbst. Ihm fehlt nur NVIDIAs
// Datei. Die gibt NVIDIA nicht einzeln heraus, sie liegt bei Spielen, die
// DLSS 5 mitbringen. Beim Laden prüft der Patch selbst, ob sie von NVIDIA
// unterschrieben ist. Veränderte Fassungen aus dem Netz nimmt er nicht.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NeuralName ist NVIDIAs Datei für DLSS 5.
const NeuralName = "nvngx_dlssnr.dll"

var rtxName = regexp.MustCompile(`(?i)\bRTX\s*([2-5]0)[5-9]0\b`)

// RTX nennt die Reihe der Grafikkarte: 20 bis 50, 0 wenn es keine RTX ist.
func (p PC) RTX() int {
	m := rtxName.FindStringSubmatch(p.GPU)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// NeuralPfad sagt, ob das eine brauchbare Datei für DLSS 5 ist. Zeichen, die in
// einer INI etwas anderes bedeuten, gehen nicht.
func NeuralPfad(p string) bool {
	if !filepath.IsAbs(p) || !strings.EqualFold(filepath.Base(p), NeuralName) || strings.ContainsAny(p, ",;\"\r\n") {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// Ordner mit Spielinhalten: dort liegt die Datei nie, dafür Zehntausende andere.
var ohneDLL = map[string]bool{"content": true, "paks": true, "movies": true, "sound": true, "sounds": true, "textures": true, "localization": true}

// FindNeural sucht NVIDIAs Original der Reihe nach in diesen Ordnern,
// höchstens bis zur Frist.
func FindNeural(orte []string, frist time.Time) string {
	for _, ort := range orte {
		found := ""
		filepath.WalkDir(ort, func(p string, d fs.DirEntry, err error) error {
			switch {
			case time.Now().After(frist):
				return fs.SkipAll
			case err != nil:
				return nil // gesperrte Ordner überspringen
			case d.IsDir():
				rel, _ := filepath.Rel(ort, p)
				if p != ort && (ohneDLL[strings.ToLower(d.Name())] || strings.Count(rel, string(filepath.Separator)) >= 8) {
					return fs.SkipDir
				}
			case strings.EqualFold(d.Name(), NeuralName) && NeuralPfad(p) && Original(p):
				found = p
				return fs.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

// KannDLSS sagt, ob der eingebaute Patch DLSS 5 kennt.
func KannDLSS(root string) bool {
	raw, err := os.ReadFile(filepath.Join(root, "extension", "config", filepath.Base(adjust)))
	if err != nil || root == "" {
		return false
	}
	_, ok := lies(raw).get("NEURAL_RENDERING", "DLSS_NR_DLL")
	return ok
}
