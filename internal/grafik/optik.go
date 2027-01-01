package grafik

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Optik ist, was auf zwei PCs am selben Server verschieden aussehen kann.
// Uhrzeit und Wetter gehören nicht dazu, die kommen vom Server.
type Optik struct {
	Himmel     string `json:"himmel"` // Ordner des Wetter-Stils, „base“ ohne eigenen
	HimmelName string `json:"himmelName"`
	Filter     string `json:"filter"` // Datei des Filters, „default“ ohne eigenen
	FilterName string `json:"filterName"`
	Look       string `json:"look"` // eigener Look, leer: keiner
	LookName   string `json:"lookName"`
	Weiss      string `json:"weiss,omitempty"` // warum das Bild hier überstrahlt
}

// Optik liest, wie Assetto Corsa gerade aussehen würde.
func (g *Grafik) Optik(c Wahl, root string) Optik {
	r := g.Regal(root)
	o := Optik{Himmel: cmp.Or(r.HimmelAn, "base"), Filter: cmp.Or(r.FilterAn, "default")}
	o.HimmelName, o.FilterName = o.Himmel, strings.TrimSpace(strings.ReplaceAll(o.Filter, "_", " "))
	if i := slices.IndexFunc(r.Filter, func(p Paket) bool { return strings.EqualFold(p.ID, o.Filter) }); i >= 0 {
		o.FilterName = r.Filter[i].Name
	}
	da := o.Himmel == "base" || o.Himmel == HimmelID
	if i := slices.IndexFunc(r.Himmel, func(p Paket) bool { return strings.EqualFold(p.ID, o.Himmel) }); i >= 0 {
		o.HimmelName, da = r.Himmel[i].Name, true
	}
	switch o.Himmel {
	case "base":
		o.HimmelName = "Standard"
	case HimmelID:
		o.HimmelName = "Linke Spur"
	}
	if strings.EqualFold(o.Filter, "default") {
		o.FilterName = "Standard"
	}
	if l := findLook(c.Look); l != nil {
		o.Look, o.LookName = l.ID, l.Name
	}
	nach := true // ohne Nachbearbeitung tut auch ein falscher Filter nichts
	if dir, err := g.cfg(); err == nil {
		raw, _ := os.ReadFile(filepath.Join(dir, video))
		an, _ := lies(raw).get("POST_PROCESS", "ENABLED")
		nach = an != "0"
	}
	switch {
	case nach && isPure(o.Filter) && !isPure(o.Himmel+" "+o.HimmelName):
		o.Weiss = "Dein Filter „" + o.FilterName + "“ braucht Pure. Ohne Pure wird das Bild weiß."
	case root != "" && !da:
		o.Weiss = "Dein Himmel „" + o.HimmelName + "“ liegt nicht im Spielordner. Das Bild kann viel zu hell werden."
	}
	return o
}

// Heil ist die Wahl, mit der das Bild nicht mehr überstrahlt.
func (o Optik) Heil(c Wahl) Wahl {
	if isPure(o.Filter) && !isPure(o.Himmel+" "+o.HimmelName) {
		c.Filter = "default"
		return c
	}
	c.Himmel = "base"
	return c
}

// Uebernahme stellt c so ein, wie es bei h aussieht. fehlt nennt, was dafür
// nicht da ist; dann bleibt es bei einer Wahl, mit der das Bild nicht weiß wird.
func Uebernahme(c Wahl, h Optik, r Regal, patch bool) (out Wahl, fehlt []string) {
	out = c
	hat := func(list []Paket, id string) (string, bool) {
		i := slices.IndexFunc(list, func(p Paket) bool { return strings.EqualFold(p.ID, id) })
		if i < 0 {
			return "", false
		}
		return list[i].ID, true
	}
	if id, ok := hat(r.Himmel, h.Himmel); ok {
		out.Himmel = id
	} else if h.Himmel == "base" || h.Himmel == HimmelID && r.Eigen {
		out.Himmel = h.Himmel
	} else {
		fehlt = append(fehlt, "Himmel „"+cmp.Or(h.HimmelName, h.Himmel)+"“")
	}
	if id, ok := hat(r.Filter, h.Filter); ok {
		out.Filter = id
	} else {
		out.Filter = "default"
		if !strings.EqualFold(h.Filter, "default") {
			fehlt = append(fehlt, "Filter „"+cmp.Or(h.FilterName, h.Filter)+"“")
		}
	}
	if h.Look == "" {
		out.Look = ""
	} else if findLook(h.Look) != nil && patch {
		out.Look = h.Look
	} else {
		fehlt = append(fehlt, "Look „"+cmp.Or(h.LookName, h.Look)+"“")
	}
	himmel := out.Himmel
	if himmel == "" { // bleibt, was gerade läuft
		himmel = r.HimmelAn
	}
	if isPure(out.Filter) && !isPure(himmel) {
		out.Filter = "default"
	}
	return out, fehlt
}
