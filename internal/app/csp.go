package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"linkespur/internal/game"
	"linkespur/internal/grafik"
	"linkespur/internal/mods"
	"linkespur/internal/server"
	"linkespur/internal/spiel"
)

// CSP ist der Custom Shaders Patch: was da ist und was es beim Ersteller gibt.
type CSP struct {
	Da      string         `json:"da"`
	Alt     bool           `json:"alt"` // zu alt für Server
	Gibt    []mods.Fassung `json:"gibt"`
	Vorher  string         `json:"vorher"`  // liegt in der Sicherung, leer: vorher war keiner da
	Zurueck bool           `json:"zurueck"` // es gibt eine Sicherung
}

func csp(s game.Setup, root string) CSP {
	c := CSP{Da: s.CSP, Alt: s.CSP != "" && !s.CSPOk, Gibt: mods.Fassungen}
	if root != "" {
		c.Vorher, c.Zurueck = mods.PatchVorher(root)
	}
	return c
}

var errSpiel = errors.New("Assetto Corsa läuft gerade. Beende es, dann klappt es.")

// Patch lädt eine offizielle Fassung vom Ersteller und baut sie ein.
func (a *App) Patch(version string) error {
	if _, err := a.stillRoot(); err != nil {
		return err
	}
	return a.mods.AddPatch(version, server.Download)
}

// stillRoot nennt den Spielordner, wenn dort gerade Dateien getauscht werden dürfen.
func (a *App) stillRoot() (string, error) {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	if root == "" {
		return "", errors.New("Wähl zuerst den Spielordner.")
	}
	if spiel.Running() {
		return "", errSpiel
	}
	return root, nil
}

// PatchBack holt die Fassung zurück, die vorher da war.
func (a *App) PatchBack() error {
	root, err := a.stillRoot()
	if err != nil {
		return err
	}
	if a.mods.Busy() {
		return errors.New("Es wird gerade noch etwas installiert. Gleich noch einmal.")
	}
	err = mods.PatchZurueck(root)
	a.Rescan()
	return err
}

// Satz ist ein bezahltes Paket aus der Community. Mitbringen darf der Launcher
// es nicht, aber einstellen, sobald es im Spielordner liegt.
type Satz struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Text   string   `json:"text"`
	Fehlt  []string `json:"fehlt"`  // leer heißt: alles da
	Himmel string   `json:"himmel"` // das stellt ein Klick ein
	Filter string   `json:"filter"`
}

func saetze(r grafik.Regal, patch string) []Satz {
	low := func(p grafik.Paket) string { return strings.ToLower(p.ID + " " + p.Name) }
	pick := func(list []grafik.Paket, ok func(string) bool) string {
		best := ""
		for _, p := range list {
			if ok(low(p)) && (best == "" || len(p.ID) < len(best)) {
				best = p.ID
			}
		}
		return best
	}
	has := func(all ...string) func(string) bool {
		return func(s string) bool {
			return !slices.ContainsFunc(all, func(w string) bool { return !strings.Contains(s, w) })
		}
	}
	lcs := pick(r.Himmel, has("pure", "lcs"))
	pure := Satz{ID: "pure", Name: "Pure", Fehlt: []string{}, Himmel: lcs,
		Text: "Himmel von Peter Boese, die LCS-Fassung mit Volumen-Wolken. Kostet Geld und FPS."}
	if pure.Himmel != "" {
		pure.Filter = pick(r.Filter, has("pure", "lcs"))
	} else if pure.Himmel = pick(r.Himmel, has("pure")); pure.Himmel != "" {
		pure.Filter = pick(r.Filter, func(s string) bool { return strings.Contains(s, "pure") && !strings.Contains(s, "lcs") })
	} else {
		pure.Fehlt = append(pure.Fehlt, "Pure")
	}
	cev := Satz{ID: "cevitee", Name: "CEVITEE", Fehlt: []string{}, Himmel: lcs, Filter: pick(r.Filter, has("cevitee")),
		Text: "Filmlook, der auf Pure LCS sitzt. Kostet extra und braucht eine starke Grafikkarte."}
	if !patchAb(patch, 0, 3, 0, 302) {
		cev.Fehlt = append(cev.Fehlt, "Custom Shaders Patch 0.3")
	}
	if lcs == "" {
		cev.Fehlt = append(cev.Fehlt, "Pure LCS")
	}
	if cev.Filter == "" {
		cev.Fehlt = append(cev.Fehlt, "CEVITEE")
	}
	return []Satz{pure, cev}
}

// patchAb sagt, ob eine Fassung wie „0.3.0-preview440“ mindestens so neu ist.
func patchAb(v string, major, minor, patch, preview int) bool {
	var a, b, c, p int
	head, tail, pre := strings.Cut(v, "-preview")
	if n, _ := fmt.Sscanf(head, "%d.%d.%d", &a, &b, &c); n < 2 {
		return false
	}
	if i := slices.Compare([]int{a, b, c}, []int{major, minor, patch}); i != 0 {
		return i > 0
	}
	if !pre {
		return true
	}
	fmt.Sscanf(tail, "%d", &p)
	return p >= preview
}
