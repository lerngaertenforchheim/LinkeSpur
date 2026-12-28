package game

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// kreis baut eine Linie im Format des Spiels (7) oder der Werkzeuge (-1).
func kreis(version int32, x, z, radius float64) []byte {
	var b bytes.Buffer
	n := int32(400)
	w := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	w(version)
	w(n)
	if version == 7 {
		w([2]int32{0, n})
	}
	for i := int32(0); i < n; i++ {
		t := 2 * math.Pi * float64(i) / float64(n)
		w([5]float32{float32(x + radius*math.Cos(t)), 3, float32(z + radius*math.Sin(t)), 0, 0})
	}
	return b.Bytes()
}

func write(t *testing.T, body []byte, p ...string) {
	t.Helper()
	f := filepath.Join(p...)
	os.MkdirAll(filepath.Dir(f), 0o755)
	if err := os.WriteFile(f, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadLineBothVersions(t *testing.T) {
	for _, v := range []int32{7, -1} {
		p, err := readAI(kreis(v, 100, 50, 900))
		if err != nil || len(p) != 400 || p[0].X != 1000 || p[0].Z != 50 {
			t.Fatal(v, err, len(p), p[0])
		}
	}
	for _, bad := range [][]byte{nil, []byte("fast"), kreis(3, 0, 0, 9), kreis(7, 0, 0, 9)[:500]} {
		if _, err := readAI(bad); err == nil {
			t.Error("beschädigte Linie angenommen")
		}
	}
}

func TestPackLineForgetsTrack(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.aip"), filepath.Join(dir, "b.aip")
	config := "\xef\xbb\xbfTrack: fremde_map\r\nAuthor: Wer\r\nSplines:\r\n  - Name: fast_lane.ai\r\n"
	if err := PackLine(a, []Strich{{"fast_lane.ai", kreis(-1, 0, 0, 900)}, {"fast_lane2.ai", kreis(-1, 0, 0, 904)}}, []byte(config)); err != nil {
		t.Fatal(err)
	}
	if err := CopyLine(a, b); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(b)
	s, c, err := ReadLine(b, raw)
	if err != nil || len(s) != 2 || strings.Contains(string(c), "Track:") || !strings.Contains(string(c), "Author: Wer") || !strings.Contains(string(c), "Splines:") {
		t.Fatalf("%v %d %q", err, len(s), c)
	}
	write(t, []byte(config), dir, "ai", "config.yml")
	if err := CopyLine(filepath.Join(dir, "ai", "config.yml"), filepath.Join(dir, "neu", "config.yml")); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "neu", "config.yml")); strings.Contains(string(raw), "Track:") {
		t.Fatalf("%q", raw)
	}
}

func TestFitsComparesWithTheInstalledTrack(t *testing.T) {
	line := func(x float64) []Strich {
		return []Strich{{"a.ai", kreis(-1, x, 0, 900)}, {"b.ai", kreis(-1, x, 0, 904)}}
	}
	root := t.TempDir()
	base := filepath.Join(root, "content", "tracks", "m")
	if err := Fits(root, "m", "", line(0)); err != nil {
		t.Error("ohne Maßstab muss sie gelten:", err)
	}
	write(t, []byte("[PARAMETERS]\nWIDTH=1000\nHEIGHT=1000\nSCALE_FACTOR=2\nX_OFFSET=1000\nZ_OFFSET=1000\n"), base, "data", "map.ini")
	if err := Fits(root, "m", "", line(0)); err != nil {
		t.Error("liegt auf der Karte:", err)
	}
	if err := Fits(root, "m", "", line(9000)); err == nil {
		t.Error("liegt weit neben der Karte")
	}
	write(t, kreis(7, 0, 0, 900), base, "nord", "ai", "fast_lane.ai")
	if err := Fits(root, "m", "nord", line(3)); err != nil {
		t.Error("deckt sich mit der eigenen Linie:", err)
	}
	if err := Fits(root, "m", "nord", line(400)); err == nil {
		t.Error("ist verschoben, darf nicht passen")
	}
	if err := Fits(root, "m", "nord", []Strich{{"a.ai", []byte("kaputt")}}); err == nil {
		t.Error("kaputte Linie angenommen")
	}
}

func TestReadOrteSurvivesHandwriting(t *testing.T) {
	list := ReadOrte([]byte("\xef\xbb\xbf[TELEPORT_DESTINATIONS]\r\nPOINT_0= Erster Ort\r\nPOINT_0_GROUP = Parkplatz\r\nPOINT_0_POS =1.5, 2 ,-3\r\nPOINT_0_HEADING = 90 ; nach Westen\r\n" +
		"; Zweite Liste, zählt wieder von vorn\n\npoint_0 = Zweiter\nPOINT_0_POS = 40, 2, -3\nPOINT_7 = Ohne Platz\nPOINT_7_HEADING = 3\nPOINT_8_POS = 1, 2, 3\nPOINT_9 = Schief\nPOINT_9_POS = 1, 2\n" +
		"POINT_10 = Erster Ort\nPOINT_10_POS = 1.6, 2, -3\nPOINT_11 = Böse\" = ] name\\\nPOINT_11_POS = 9, 9, 9"))
	if len(list) != 3 {
		t.Fatalf("%+v", list)
	}
	if o := list[0]; o != (Ort{"Erster Ort", "Parkplatz", 1.5, 2, -3, 90}) {
		t.Errorf("%+v", o)
	}
	if list[1].Name != "Zweiter" || list[1].X != 40 || strings.ContainsAny(list[2].Name, "\"=]\\") {
		t.Errorf("%+v", list)
	}
}

func TestCommunityMatchesFolderNames(t *testing.T) {
	for id, want := range map[string]string{
		"shuto_revival_project_beta": "Shutoko Revival Project", "shuto_revival_project_beta_ptb": "Shutoko Revival Project", "ek_akina": "EK Akina",
		"90sgdsp_happogahara": "90sGDSP Happogahara", "ek_happogahara": "EK Happogahara", "pk_irohazaka": "Project Kaido Irohazaka", "ek_irohazaka": "EK Irohazaka",
		"ks_nordschleife": "Nordschleife", "la_canyons": "LA Canyons", "sheikhzayed": "Sheikh Zayed Road", "sterkfonteindam": "Sterkfonteindam Valley",
		"monza": "", "ks_nurburgring": "", "a7_kassel": "", "shuto_nacht": "", "imola": "", "akina": "",
	} {
		got := ""
		if l := Community(id); l != nil {
			got = l.Name
		}
		if got != want {
			t.Errorf("%s: %q statt %q", id, got, want)
		}
	}
	for _, l := range Sammlung {
		if o := l.offer(); o.KB < 1 || !o.Line && !o.Orte || l.Author == "" {
			t.Errorf("%s: %+v", l.Name, o)
		}
	}
}
