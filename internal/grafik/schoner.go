package grafik

import (
	"os"
	"path/filepath"
	"strconv"
)

// Der Schoner nimmt bei großen Maps nur das zurück, was mit ihrer Größe teurer
// wird: Spiegelungen in die Ferne, Details und Bäume weit weg, Schattenweite
// und Gras. Der Look bleibt. Nach der Fahrt steht alles wieder wie vorher.

const (
	grosseMap = 300 << 20
	riesenMap = 900 << 20
)

// schonen: je Zeile ein Schlüssel und sein Höchstwert bei großen und bei
// riesigen Maps. Was schon darunter liegt, bleibt.
var schonen = [][5]string{
	{video, "CUBEMAP", "FARPLANE", "600", "400"},
	{video, "CUBEMAP", "FACES_PER_FRAME", "1", "1"},
	{video, "ASSETTOCORSA", "WORLD_DETAIL", "4", "3"},
	{adjust, "LODS", "TRACK_DISTANCE_MULT", "0.9", "0.75"},
	{adjust, "LODS", "TREES_DISTANCE_MULT", "0.8", "0.6"},
	{shadows, "BASIC", "AUTOMATIC_SPLITS_DISTANCE", "160", "120"},
	{grass, "BASIC", "QUALITY", "2", "1"},
}

// Schone läuft vor dem Start: Erst kommt zurück, was die letzte Map gesenkt
// hat, dann wird nach der Größe der neuen gesenkt. Mit 0 Bytes kommt nur alles
// zurück, etwa nach der Fahrt. Nur wer die Grafik dem Launcher gegeben hat, wird
// geschont.
func (g *Grafik) Schone(c Wahl, root string, bytes int64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	c.Normalize()
	gross := 0 // 0 klein, 1 groß, 2 riesig
	if !c.OhneSchoner && (c.Stufe != "" || c.Look != "") && bytes >= grosseMap {
		if gross = 1; bytes >= riesenMap {
			gross = 2
		}
	}
	old := g.notes()
	if gross == 0 && len(old.Karte) == 0 {
		return nil
	}
	dir, err := g.cfg()
	if err != nil {
		return err
	}
	s := neuerSatz(dir)
	if err := s.zurueck(old.Karte); err != nil {
		return err
	}
	next := merkzettel{Keys: old.Keys, Made: old.Made}
	for _, z := range schonen {
		if gross == 0 {
			break
		}
		file, sec, key, max := z[0], z[1], z[2], z[2+gross]
		b, err := s.sheet(file)
		if err != nil {
			return err
		}
		now, ok := b.get(sec, key)
		have := now
		if !ok { // nicht eingetragen: dann gilt, was der Patch ab Werk hat
			if file == video || root == "" {
				continue
			}
			raw, _ := os.ReadFile(filepath.Join(root, "extension", "config", filepath.Base(file)))
			var kennt bool
			if have, kennt = lies(raw).get(sec, key); !kennt {
				continue
			}
		}
		x, e1 := strconv.ParseFloat(have, 64)
		y, e2 := strconv.ParseFloat(max, 64)
		if e1 != nil || e2 != nil || x <= y {
			continue
		}
		e := eintrag{File: file, Sec: sec, Key: key, New: &max}
		if ok {
			e.Old = &now
		}
		b.set(sec, key, max)
		next.Karte = append(next.Karte, e)
	}
	return g.save(s, old, next)
}
