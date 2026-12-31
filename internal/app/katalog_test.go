package app

import (
	"bytes"
	"image"
	"image/jpeg"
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
