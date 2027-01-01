package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"linkespur/internal/game"
)

func TestPresets(t *testing.T) {
	l := lib(20, true, 3)
	root := t.TempDir()
	dir := filepath.Join(root, "server", "presets", "SERVER_00")
	os.MkdirAll(dir, 0o755)
	put := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.ReplaceAll(body, "\n", "\r\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("server_cfg.ini", "\xef\xbb\xbf[SERVER]\nNAME=Abendrunde\nCARS=auto0;auto1\nCONFIG_TRACK=\nTRACK=csp/2651/../D/../map\nSUN_ANGLE=48.00\nPASSWORD=\nUDP_PORT=9700\nTCP_PORT=9700\nHTTP_PORT=8090\n"+
		"ABS_ALLOWED=1\nTC_ALLOWED=0\nSTABILITY_ALLOWED=0\nAUTOCLUTCH_ALLOWED=1\nFUEL_RATE=100\nDAMAGE_MULTIPLIER=50\nTYRE_WEAR_RATE=200\nALLOWED_TYRES_OUT=2\nMAX_CLIENTS=18\n"+
		"[PRACTICE]\nTIME=10\n[QUALIFY]\nTIME=8\n[RACE]\nLAPS=0\nTIME=30\nWAIT_TIME=45\n[DYNAMIC_TRACK]\nSESSION_START=96\n[WEATHER_0]\nGRAPHICS=sol_05_Broken Clouds_type=18_time=0\nBASE_TEMPERATURE_AMBIENT=19\n")
	put("entry_list.ini", "[CAR_0]\nMODEL=auto0\nBALLAST=40\n[CAR_1]\nMODEL=auto1\nBALLAST=5\n[CAR_2]\nMODEL=auto1\nBALLAST=0\n[CAR_3]\nMODEL=fremd\n[CAR_4]\nMODEL=traffic_x\nAI=fixed\n")
	found := Presets(root, l)
	if len(found) != 1 || found[0].Name != "Abendrunde" {
		t.Fatalf("%+v", found)
	}
	p, err := ReadPreset(found[0].Path, l)
	if err != nil {
		t.Fatal(err)
	}
	s := p.Settings
	if s.Track != "map" || s.Minutes != 16*60 || s.Weather != "BrokenClouds" || s.Temp != 19 || s.TempAuto || s.Mode != "race" || s.RaceBy != "time" || s.RaceMinutes != 30 ||
		s.Quali != 8 || s.Warmup != 10 || s.Port != 9700 || s.HTTPPort != 8090 || s.TC != 0 || s.Stability || s.TyreWear != 200 || s.Grip != 96 || s.Cuts != "runde" ||
		strings.Join(s.Cars, " ") != "auto0 auto1 fremd" || strings.Join(s.TrafficCars, " ") != "traffic_x" || s.People != 4 || s.Tune["auto0"].Ballast != 40 || len(s.Tune) != 1 {
		t.Fatalf("%+v", s)
	}
	if !strings.Contains(p.Parts[1].Text, "1 davon") {
		t.Fatal(p.Parts)
	}
	mine := Defaults()
	mine.Car, mine.Password, mine.Track = "auto1", "geheim", "alt"
	p.Apply(&mine, []string{"autos", "netz", "regeln"})
	if mine.Track != "alt" || mine.Car != "auto1" || mine.Name != "Abendrunde" || mine.Password != "geheim" || mine.Mode != "traffic" || mine.TC != 2 {
		t.Fatalf("%+v", mine)
	}

	// Eigene Profile kommen vollständig zurück, nur die Passwörter nicht.
	mine.Speed, mine.AdminPW, mine.AFK = 120, "geheim1234", 5
	line := Share("Meins", mine)
	if len(line) > 1500 {
		t.Fatalf("%d Zeichen, das passt in keine Chatnachricht", len(line))
	}
	raw, err := Shared("Hier, nimm das: " + line + "\nviel Spaß")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Shared(line[:len(line)-40]); err == nil {
		t.Fatal("abgeschnittenen Text angenommen")
	}
	put("profil.json", string(raw))
	p, err = ReadPreset(filepath.Join(dir, "profil.json"), l)
	if err != nil || p.Name != "Meins" || len(p.Parts) != 8 {
		t.Fatal(err, p.Parts)
	}
	back := Defaults()
	p.Apply(&back, []string{"map", "autos", "ablauf", "verkehr", "physik", "himmel", "regeln", "netz"})
	if back.Speed != 120 || back.AFK != 5 || back.Car != "auto1" || back.Password != "" || back.AdminPW != "" {
		t.Fatalf("%+v", back)
	}
	put("quatsch.json", "{}")
	if _, err := ReadPreset(filepath.Join(dir, "quatsch.json"), l); err == nil {
		t.Fatal("fremdes JSON angenommen")
	}
	if _, err := ReadPreset(t.TempDir(), l); err == nil {
		t.Fatal("leeren Ordner angenommen")
	}
}

func TestOwnCarOnlyForMe(t *testing.T) {
	lib := &game.Library{Cars: []game.Car{{ID: "meins", Skins: []string{"a"}}, {ID: "x", Skins: []string{"a"}}, {ID: "y", Skins: []string{"a"}}},
		Tracks: []game.Track{{ID: "t", Layouts: []game.Layout{{ID: "", Pits: 30}}}}}
	s := Settings{Track: "t", Car: "meins", Cars: []string{"x", "y"}, People: 8, Mode: "cruise", OwnOnly: true}
	p := MakePlan(s, lib)
	count := map[string]int{}
	for _, e := range entries(s, p, lib) {
		count[e.Model]++
	}
	if !p.OwnOnly || count["meins"] != 1 || count["x"] < 4 || count["y"] < 4 || count["meins"]+count["x"]+count["y"] != p.Players {
		t.Fatalf("%+v %v", p, count)
	}
	s.Cars = nil // das einzige Auto bleibt für alle da
	if p = MakePlan(s, lib); p.OwnOnly || p.Players < 8 {
		t.Fatalf("%+v", p)
	}
}
