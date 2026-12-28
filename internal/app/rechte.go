package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"linkespur/internal/game"
)

// Sperre ist ein Ordner, in den der Launcher schreiben muss, aber nicht darf.
type Sperre struct {
	Name string `json:"name"` // was darum nicht klappt
	Path string `json:"path"`
	Text string `json:"text"`
}

// sperren legt überall kurz eine Datei an und nimmt sie wieder weg. shield heißt:
// Windows lässt fremde Programme nicht an geschützte Ordner.
func sperren(root, docs, data string, shield bool) []Sperre {
	out := []Sperre{}
	for _, d := range [][]string{
		{"Autos installieren", root, "content", "cars"},
		{"Maps installieren", root, "content", "tracks"},
		{"Patch und Himmel einbauen", root, "extension"},
		{"Grafik einstellen", docs, "cfg"},
		{"Einstellungen merken", data},
	} {
		dir := filepath.Join(d[1:]...)
		if i, err := os.Stat(dir); d[1] == "" || err != nil || !i.IsDir() {
			continue // gibt es noch nicht
		}
		if err := probe(dir); err != nil {
			out = append(out, Sperre{d[0], dir, grund(err, shield)})
		}
	}
	return out
}

func probe(dir string) error {
	f, err := os.CreateTemp(dir, "linkespur-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.WriteString("Probe")
	return errors.Join(err, f.Close(), os.Remove(f.Name()))
}

func grund(err error, shield bool) string {
	switch {
	case full(err):
		return "Das Laufwerk ist voll."
	case shield: // meldet sich mal als „kein Zugriff“, mal als „nicht gefunden“
		return "Windows sperrt hier fremde Programme aus. Öffne Windows-Sicherheit, Viren- & Bedrohungsschutz, Ransomware-Schutz verwalten, und lass Linke Spur dort durch den überwachten Ordnerzugriff."
	case errors.Is(err, fs.ErrPermission):
		return "Windows lässt den Launcher hier nicht schreiben. Rechtsklick auf den Ordner, Eigenschaften, Sicherheit, Bearbeiten: Gib deinem Konto Vollzugriff."
	}
	s := err.Error()
	return "Hier lässt sich nichts ablegen: " + strings.Trim(s[strings.LastIndex(s, ": ")+1:], " .") + "."
}

// Locks prüft neu, wo der Launcher nicht schreiben darf.
func (a *App) Locks() []Sperre {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	l := sperren(root, game.Docs(), a.data, shielded())
	a.mu.Lock()
	a.locks = l
	a.mu.Unlock()
	return l
}
