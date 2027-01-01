package app

import (
	"slices"
	"strings"
	"testing"
)

func TestFreieAutos(t *testing.T) {
	card := func(id, kind string) string {
		return `<li class="cx-card" data-id="1"><a class="cx-a" href="/mods/` + id + `"><span class="cx-kc k-` + kind + `">x</span><div class="cx-t">Aftershock 1997 Nissan Skyline</div><div class="cx-m">Nissan · 1997 · by Aftershock</div></a></li>`
	}
	l := parseArc(card("a", "car")+card("b", "track")+card("c", "other"), "free")
	if len(l) != 1 || l[0].ID != "a" || l[0].Country != "" || !slices.Equal(l[0].Tags, []string{"Nissan"}) || l[0].Year != "1997" {
		t.Fatalf("%+v", l)
	}
}

func TestWerteInDerListe(t *testing.T) {
	const viper = "bz-simworks-2017-dodge-viper-gtc-tuned-m-g-refresh-7e6c1288"
	alt := []Ware{{ID: viper, Specs: []string{}}, {ID: "chemflummi-alfa-romeo-4c-safety-car-1dda0a5a"}, {ID: "unbekannt"}}
	neu := mitWerten(alt)
	if !neu[0].Direct || !slices.Contains(neu[0].Specs, "923 PS") || len(alt[0].Specs) != 0 || alt[0].Direct {
		t.Fatalf("Viper: %+v", neu[0])
	}
	if !slices.Contains(neu[1].Specs, "293 PS") { // Datenblatt, nicht Fließtext
		t.Fatalf("Alfa: %+v", neu[1])
	}
	v := parseArcInfo(neu[1], `<div class="md-prose">capable of producing around 240 horsepower and 350 Nm</div>`)
	if !slices.Contains(v.Specs, "293 PS") || slices.ContainsFunc(v.Specs, func(s string) bool { return s == "243 PS" }) {
		t.Fatalf("Info: %v", v.Specs)
	}
	if neu[2].Specs != nil || neu[2].Note != "" {
		t.Fatalf("unbekannt: %+v", neu[2])
	}
	if got := dazu([]string{"1,2 km", "300 PS"}, []string{"343 PS", "400 Nm"}); strings.Join(got, ";") != "1,2 km;343 PS;400 Nm" {
		t.Fatal(got)
	}
}

// Jede Zeile der Tafel muss so aussehen, wie die Oberfläche sie liest.
func TestTafel(t *testing.T) {
	if len(tafel.Mod) < 100 || len(tafel.Serie) < 30 {
		t.Fatal("Tafel fehlt:", len(tafel.Mod), len(tafel.Serie))
	}
	for id, w := range tafel.Mod {
		if len(w) == 0 || einheit(w[0]) != "PS" {
			t.Error(id, w)
		}
	}
	for id, ps := range tafel.Serie {
		if einheit(ps) != "PS" || tafel.Mod[id] != nil {
			t.Error(id, ps)
		}
	}
}
