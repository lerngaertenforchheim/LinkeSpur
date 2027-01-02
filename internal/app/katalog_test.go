package app

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"strconv"
	"strings"
	"testing"
)

const shopPage = `<li class="cx-card" data-id="1"><a class="cx-a" href="/mods/lamorte-2015-2018-bmw-m4-f82-pack-24cec2cb"><div><img src="/covers/cb66a79020c32b01c29f115828fadcb362d54e03a171850f9196e426a852cdf1.webp"><span class="cx-tag">Under $10</span></div><div class="cx-t">LaMorte 2015 - 2018 BMW M4 F82 [Pack]</div><div class="cx-m">BMW&nbsp;· 2015–2018&nbsp;· by LaMorte</div></a></li>
<li class="cx-card" data-id="2"><a class="cx-a" href="/mods/gmp-bmw-m5-e60-1"><div class="cx-t">GMP BMW M5 E60 Y&#39;s Factory</div><div class="cx-m">BMW&nbsp;· by GMP</div></a></li>`

func TestParseArc(t *testing.T) {
	// Autos, die Geld kosten, fallen weg. Bei Maps bleiben sie, nach den freien.
	if l := parseArc(shopPage, "bmw"); len(l) != 1 || l[0].Name != "BMW M5 E60 Y's Factory" || l[0].By != "GMP" || l[0].Direct {
		t.Fatalf("%+v", l)
	}
	l := parseArc(shopPage, "autobahn")
	if len(l) != 2 || l[0].Price != "" {
		t.Fatal(l)
	}
	if l[1].Price != "Under $10" || l[1].Year != "2015–2018" || !coverRe.MatchString(l[1].Cover) {
		t.Errorf("%+v", l[1])
	}
}

func TestGeil(t *testing.T) {
	const id = "chemflummi-2023-ferrari-296-gt3-7799b30c"
	l := parseArc(`<li class="cx-card" data-id="3"><a class="cx-a" href="/mods/`+id+`"><div class="cx-t">Chemflummi Ferrari 296 GT3</div><div class="cx-m">Ferrari&nbsp;· by Chemflummi</div></a></li>`, "ferrari")
	if len(l) != 1 || l[0].Name != "Ferrari 296 GT3" || !l[0].Direct {
		t.Fatalf("%+v", l)
	}
	// Auf der Seite steht ein Link für den Browser, geladen wird die Datei selbst.
	v := parseArcInfo(l[0], `<a class="pb-ic" href="https://chemflummi.com/mods/ferrari-296-gt3" aria-label="Open download page"></a>`)
	if !v.Direct || v.Host != "drive.google.com" || v.link != geil[id].file {
		t.Errorf("%+v %q", v, v.link)
	}
}

func TestSchaufenster(t *testing.T) {
	list, err := newKatalog(t.TempDir()).List(context.Background(), "geil") // ohne Netz
	if err != nil || len(list) != len(schaufenster) {
		t.Fatal(len(list), err)
	}
	seen := map[string]bool{}
	for _, w := range list {
		v, err := schauInfo(w)
		if err != nil || w.Name == "" || seen[w.ID] {
			t.Fatal(w.ID, w.Name, err)
		}
		seen[w.ID] = true
		// Ein Klick heißt Google Drive, alles andere geht beim Ersteller auf.
		if w.Direct != (v.Host == "drive.google.com") || v.Direct != w.Direct || !strings.HasPrefix(v.link, "https://") {
			t.Error(w.Name, v.Host, v.link)
		}
		if !coverRe.MatchString(w.Cover) && !(strings.HasPrefix(w.Cover, "https://chemflummi.com/") && strings.HasSuffix(w.Cover, "-800.webp")) &&
			!strings.HasPrefix(w.Cover, "https://public-files.gumroad.com/") {
			t.Error(w.Name, "Bild", w.Cover)
		}
	}
	for _, s := range schaufenster {
		if _, direkt := geil[s.id]; direkt == (s.seite != "") {
			t.Error(s.id, "entweder Direktlink oder Seite")
		}
		werte := strings.Fields(s.werte)
		if len(werte) != len(einheiten) {
			t.Error(s.id, "fünf Werte erwartet:", s.werte)
		}
		for _, v := range werte {
			if _, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64); err != nil && v != "-" {
				t.Error(s.id, "keine Zahl:", v)
			}
		}
	}
	for id := range geil {
		if !seen[id] {
			t.Error(id, "fehlt im Schaufenster")
		}
	}
}

func TestParseArcInfo(t *testing.T) {
	v := parseArcInfo(Ware{ID: "x"}, `<a class="pb-ic" href="https://www.patreon.com/a?b=1&amp;c=2" rel="x" aria-label="Open download page"></a><div class="md-prose"><p>Ein <b>Text</b></p></div>`)
	if v.Host != "patreon.com" || v.link != "https://www.patreon.com/a?b=1&c=2" || v.Text != "Ein Text" {
		t.Errorf("%+v %q", v, v.link)
	}
	if v = parseArcInfo(Ware{ID: "x"}, `<a class="pb-ic" href="javascript:alert(1)" aria-label="Open download page"></a>`); v.link != arcmite+"mods/x" {
		t.Error(v.link)
	}
}

func TestDirectList(t *testing.T) {
	if len(direct) < 100 || !direct["cars/bmw-m5-e60"] || !direct["tracks/shuto-expressway-c1"] {
		t.Error("direkt.json unvollständig:", len(direct))
	}
}

func TestShrink(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1600, 900)), nil)
	out, err := shrink(b.Bytes(), 520, studio)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || c.Width != 520 || c.Height < 290 || c.Height > 294 {
		t.Error(c, err)
	}
	if m, _ := jpeg.Decode(bytes.NewReader(out)); m != nil {
		if r, _, _, _ := m.At(1, 1).RGBA(); r>>8 < 20 || r>>8 > 40 {
			t.Error("schwarzer Hintergrund nicht aufgehellt:", r>>8)
		}
	}
	if _, err := shrink([]byte("kein Bild"), 520, plain); err == nil {
		t.Error("kaputtes Bild nicht erkannt")
	}
}

func TestProseWerte(t *testing.T) {
	for text, want := range map[string]string{
		"produces 473 horsepower and 406 lb-ft of torque; a 0–100 km/h acceleration time of approximately 3.9 seconds and a limited top speed of 250 km/h": "480 PS|550 Nm|250 km/h|3,9 s",
		"a staggering 373 kW (507 PS; 500 hp) at 7,750 rpm and 520 N⋅m (384 lb⋅ft). From 0 to 100 km/h (0-62 mph) in 4.7 seconds":                          "507 PS|520 Nm|4,7 s",
		"delivers 425 horsepower, achieving a 0 to 60 mph sprint in 4.1 seconds. It weighs 3,530 pounds":                                                   "431 PS|1601 kg|4,1 s bis 96",
		"A legendary car with an 8,000 RPM redline and weight savings of 110 kg.":                                                                          "",
	} {
		if got := strings.Join(proseWerte(text), "|"); got != want {
			t.Errorf("%q: %q, erwartet %q", text[:20], got, want)
		}
	}
}
