package mods

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
)

func picture(n int, alpha bool) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			i := m.PixOffset(x, y)
			m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = byte(x*255/n), byte(y*255/n), byte((x+y)*127/n), 255
			if alpha {
				m.Pix[i+3] = byte(x * 255 / n)
			}
		}
	}
	return m
}

// far ist der größte Farbabstand zweier gleich großer Bilder.
func far(a, b *image.NRGBA) int {
	most := 0
	for i := range a.Pix {
		d := int(a.Pix[i]) - int(b.Pix[i])
		most = max(most, d, -d)
	}
	return most
}

func TestTexture(t *testing.T) {
	for _, alpha := range []bool{false, true} {
		big := encodeDXT(picture(512, alpha))
		d, ok := parseDDS(big)
		if !ok || d.w != 512 || d.mips != 10 || (d.kind == "DXT5") != alpha {
			t.Fatal(d, ok)
		}
		if n := far(d.decode(big[d.head:]), picture(512, alpha)); n > 12 {
			t.Error("Packen zu ungenau:", n)
		}
		small := shrinkTexture(big, "lack.dds", 256) // Stufe fällt weg
		s, ok := parseDDS(small)
		if !ok || s.w != 256 || s.mips != 9 || !bytes.Equal(small[s.head:], big[d.head+d.size(0):]) {
			t.Error("Stufe falsch entfernt", s)
		}
		flat := append(header(big[:128], dds{w: 512, h: 512, mips: 1, block: d.block, kind: d.kind}), big[128:128+d.size(0)]...)
		re := shrinkTexture(flat, "lack.dds", 256) // ohne Stufen: neu gepackt
		r, ok := parseDDS(re)
		if !ok || r.w != 256 || far(r.decode(re[r.head:]), half(picture(512, alpha))) > 14 {
			t.Error("neu gepackt falsch", r)
		}
	}
	// Volle Deckkraft: DXT5 wird DXT1, die Farben bleiben gleich
	m := picture(64, true)
	b := encodeDXT(m)
	d, _ := parseDDS(b)
	for i := d.head; i < len(b); i += 16 {
		copy(b[i:], []byte{255, 255, 0, 0, 0, 0, 0, 0})
	}
	o := shrinkTexture(b, "x.dds", 2048)
	n, ok := parseDDS(o)
	if !ok || n.kind != "DXT1" || far(n.decode(o[n.head:]), d.decode(b[d.head:])) != 0 {
		t.Error("DXT1 weicht ab", n)
	}
	for _, bad := range [][]byte{nil, b[:100], b[:300], []byte("\x89PNGkaputt")} {
		if shrinkTexture(bad, "x", 16) != nil {
			t.Error("Kaputtes angefasst")
		}
	}
}

func TestSlim(t *testing.T) {
	dir := t.TempDir()
	tex := encodeDXT(picture(512, false))
	kn5 := append([]byte("sc6969"), 6, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 5, 0, 0, 0)
	kn5 = append(kn5, "a.dds"...)
	kn5 = append(le.AppendUint32(kn5, uint32(len(tex))), tex...)
	kn5 = append(kn5, "GEOMETRIE"...)
	put := func(rel string, b []byte) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, b, 0o644)
	}
	put("auto.kn5", kn5)
	put("kaputt.kn5", append([]byte("sc6969"), bytes.Repeat([]byte{255}, 50000)...))
	put("data.acd", []byte("physik"))
	put("vorlage.psd", make([]byte, 5000))
	for _, s := range []string{"a", "b", "c", "d"} {
		put("skins/"+s+"/lack.dds", tex)
	}
	s, err := slim(context.Background(), []string{dir}, []string{dir}, Level{256, 2}, nil)
	if err != nil || s.Skins != 2 || s.After >= s.Before/2 {
		t.Fatal(s, err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "auto.kn5"))
	if len(got) >= len(kn5) || !bytes.HasSuffix(got, []byte("GEOMETRIE")) || int(le.Uint32(got[31:])) != len(got)-35-9 {
		t.Error("Modell falsch geschrieben", len(got))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "kaputt.kn5")); len(b) != 50006 {
		t.Error("unlesbares Modell verändert")
	}
	x, _ := os.Stat(filepath.Join(dir, "skins/a/lack.dds"))
	y, _ := os.Stat(filepath.Join(dir, "skins/b/lack.dds"))
	if x == nil || y == nil || !os.SameFile(x, y) || x.Size() >= int64(len(tex)) {
		t.Error("gleiche Lacke nicht verbunden")
	}
	if _, err := os.Stat(filepath.Join(dir, "vorlage.psd")); err == nil {
		t.Error("PSD noch da")
	}
}
