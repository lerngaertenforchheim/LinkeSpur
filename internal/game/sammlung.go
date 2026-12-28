package game

import (
	"regexp"
	"strings"
)

// Linie ist eine fertige Traffic-Linie aus der Sammlung der Server-Szene:
// https://github.com/C1XTZ/AssettoServer-CommunityReleases, Lizenz CC BY-SA 4.0.
type Linie struct {
	Name   string
	Author string
	Files  []string
	Orte   []string // Sprungpunkte
	KB     int
	Both   bool // Verkehr in beide Richtungen
	match  *regexp.Regexp
}

// Offer sagt der Oberfläche, was es für eine Map zu holen gibt.
type Offer struct {
	Name   string `json:"name"`
	Author string `json:"author"`
	KB     int    `json:"kb"`
	Line   bool   `json:"line"`
	Orte   bool   `json:"orte"`
	Both   bool   `json:"both"`
	Skip   bool   `json:"skip"` // passt nicht oder ist abgewählt
}

func ai(dir string, files ...string) []string {
	for i, f := range files {
		files[i] = dir + "/ai/" + f
	}
	return files
}

func orte(dir string, files ...string) []string {
	for i, f := range files {
		files[i] = dir + "/Teleport Locations/" + f + ".txt"
	}
	return files
}

func re(s string) *regexp.Regexp { return regexp.MustCompile("(?i)" + s) }

// Sammlung nennt die Maps, für die es etwas gibt. Der Ordnername entscheidet,
// ob die Linie wirklich passt, prüft erst Fits an der Map selbst.
var Sammlung = []Linie{
	{"Shutoko Revival Project", "Gunja, compu", ai("Shutoko Revival Project", "fast_lane.aip"),
		orte("Shutoko Revival Project", "Shutoko Revival Project (Official)", "Shutoko Revival Project (Optional)"), 5369, false, re(`^shuto_revival_project`)},
	{"90sGDSP Happogahara", "eazy", ai("90sGDSP - Happogahara", "fast_lane.aip"), nil, 661, true, re(`90sgdsp.*happo`)},
	{"90sGDSP Sakanotsuji", "Langloush", ai("90sGDSP - Sakanotsuji", "fast_lane.ai", "fast_lane_.ai"), nil, 2451, true, re(`90sgdsp.*sakano`)},
	{"Battenbergring", "srinoob, Lay Jeno", ai("Battenbergring", "fast_lane.aip"), nil, 298, true, re(`battenberg`)},
	{"EK Akagi", "Langloush", ai("EK - Akagi", "fast_lane.ai", "fast_lane_.ai"), nil, 6039, true, re(`^ek_.*akagi`)},
	{"EK Akina", "Langloush", ai("EK - Akina", "fast_lane.ai"), nil, 3750, false, re(`^ek_.*akina`)},
	{"EK Happogahara", "Langloush", ai("EK - Happogahara", "fast_lane.ai", "fast_lane_.ai"), nil, 4357, true, re(`^ek_.*happo`)},
	{"EK Irohazaka", "Langloush", ai("EK - Irohazaka", "fast_lane.ai", "fast_lane_.ai"), nil, 3399, true, re(`^ek_.*iroha`)},
	{"EK Momiji", "Langloush", ai("EK - Momiji", "fast_lane.ai", "fast_lane_.ai"), nil, 5506, true, re(`^ek_.*momiji`)},
	{"EK Myogi", "Langloush", ai("EK - Myogi", "fast_lane.ai", "fast_lane_.ai"), nil, 5573, true, re(`^ek_.*myogi`)},
	{"EK Nagao", "Langloush", ai("EK - Nagao", "fast_lane.ai"), nil, 3980, false, re(`^ek_.*nagao`)},
	{"EK Nanamagari", "Langloush", ai("EK - Nanamagari", "fast_lane.ai", "fast_lane_.ai"), nil, 8110, true, re(`^ek_.*nanamagari`)},
	{"EK Sadamine", "Langloush", ai("EK - Sadamine", "fast_lane.ai", "fast_lane_.ai"), nil, 5225, true, re(`^ek_.*sadamine`)},
	{"EK Tsubaki", "Langloush", ai("EK - Tsubaki", "fast_lane.ai", "fast_lane2.ai"), nil, 4941, true, re(`^ek_.*tsubaki`)},
	{"EK Tsuchisaka", "Langloush", ai("EK - Tsuchisaka", "fast_lane.ai", "fast_lane_.ai"), nil, 9360, true, re(`^ek_.*tsuchi`)},
	{"EK Tsukuba Fruits Line", "Langloush", ai("EK - Tsukuba Fruits Line", "fast_lane.ai", "fast_lane_.ai"), nil, 8345, true, re(`^ek_.*(tsukuba|fruit)`)},
	{"Fonteny", "srinoob", ai("Fonteny", "fast_lane_fonteny_inner.ai", "fast_lane_fonteny_outer.ai"), nil, 3019, true, re(`fonteny`)},
	{"Kameishi Touge", "guilleRATSTYLE", ai("Kameishi Touge", "fast_lane1.ai", "fast_lane2.ai", "fast_lane3.ai"), nil, 4735, true, re(`kameishi`)},
	{"Kotor Trojica", "srinoob", ai("Kotor Trojica", "fast_lane_downhill.ai", "fast_lane_uphill.ai"), nil, 4277, true, re(`kotor|trojica`)},
	{"MK Shimonagawa", "srinoob, Lay Jeno", ai("MK - Shimonagawa", "fast_lane.aip"), nil, 369, true, re(`^mk_.*shimonagawa`)},
	{"MK Ugase City", "srinoob, Lay Jeno", ai("MK - Ugase City", "fast_lane.aip"), nil, 522, true, re(`^mk_.*ugase`)},
	{"Murree Monal", "srinoob, Lay Jeno", ai("Murree Monal", "fast_lane.aip"), nil, 3585, true, re(`murree`)},
	{"Naruto Skyline", "srinoob, Lay Jeno", ai("Nsuka Naruto Skyline", "fast_lane.aip"), nil, 710, true, re(`naruto_sky`)},
	{"Nordschleife", "plot3sale", ai("Nordschleife - Kunos", "fast_lane.ai"), nil, 17292, false, re(`^ks_nordschleife$`)},
	{"Project Kaido Irohazaka", "eazy", ai("Project Kaido - Irohazaka", "fast_lane.aip"), nil, 2672, false, re(`^pk_.*iroha`)},
	{"Provence Alps", "guilleRATSTYLE", ai("SimTraxx - Provence Alps", "fast_lane.ai", "fast_lane1.ai"), nil, 12558, true, re(`provence.*alps`)},
	{"Sheikh Zayed Road", "Mr. OEM +", ai("Sheikh Zayed", "fast_lane.aip"), nil, 1761, true, re(`sheikh.?zayed`)},
	{"Soyo Osaka", "srinoob, Lay Jeno", ai("Soyo - Osaka", "fast_lane.aip"), nil, 1134, true, re(`^soyo_.*osaka`)},
	{"Sterkfonteindam Valley", "srinoob, VictorC", []string{"Sterkfonteindam Valley/ai/Server/fast_lane.aip"},
		orte("Sterkfonteindam Valley", "Sterkfonteindam v2"), 2544, true, re(`sterkfontein`)},
	{"Bella Vista Route", "alissonwk", nil, orte("Bella Vista Route", "Bella Vista Route"), 8, false, re(`bella.?vista`)},
	{"FDR Drive", "JonnyBravo", nil, orte("FDR Drive", "FDR Drive"), 4, false, re(`fdr.?drive|^fdr`)},
	{"LA Canyons", "alissonwk", nil, orte("La Canyons", "La Canyons"), 5, false, re(`la_?canyons`)},
	{"Pacific Coast Highway", "alissonwk", nil, orte("Pacific Coast Highway", "Pacific Coast Highway"), 2, false, re(`pacific.?coast`)},
	{"Targa Florio", "loqqq", nil, orte("Targa Florio", "Targa Florio"), 4, false, re(`targa.?florio`)},
}

// Community sucht zu einem Ordnernamen, was es in der Sammlung gibt.
func Community(track string) *Linie {
	for i := range Sammlung {
		if Sammlung[i].match.MatchString(strings.TrimSpace(track)) {
			return &Sammlung[i]
		}
	}
	return nil
}

func (l *Linie) offer() *Offer {
	if l == nil {
		return nil
	}
	return &Offer{Name: l.Name, Author: l.Author, KB: l.KB, Line: len(l.Files) > 0, Orte: len(l.Orte) > 0, Both: l.Both}
}
