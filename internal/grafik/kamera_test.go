package grafik

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnCameraRunsOnlyWithItsLook(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni, extra: "[MOTION_BLUR]\r\nENABLED=1\r\n"})
	w.regal()
	w.wetter()
	before := w.all()
	c := Nichts()
	c.Stufe, c.Look, c.Himmel = "schoen", Brutal, HimmelID
	c.Kamera.Hell, c.Kamera.Wisch, c.Kamera.Nass = -2, 130, "immer"
	set := func() {
		t.Helper()
		if err := w.g.Apply(c, w.root); err != nil {
			t.Fatal(err)
		}
	}
	const blatt = "extension/state/linkespur_look.ini"
	set()
	for k, want := range map[string]string{"KAM_AN": "1", "KAM_EV": "-0.6667", "KAM_WISCH": "1.30", "KAM_NASS": "2", "KAM_KRAFT": "0.80"} {
		value(t, w.read(blatt), "LOOK", k, want)
	}
	value(t, w.read(video), "EFFECTS", "MOTION_BLUR", "0") // die Kamera verwischt selbst
	value(t, w.read(extra), "MOTION_BLUR", "ENABLED", "0")
	if s := w.stil("weather.lua"); !strings.Contains(s, "'linkespur/himmel', 'linkespur/kamera'") {
		t.Error("Die Kamera ist nicht eingehängt.")
	}
	if s := w.stil("linkespur/werte.lua"); !strings.Contains(s, "kamera = {taps = 12, schritte = 16, tropfen = 2, strahlen = true, saum = true}") {
		t.Errorf("Werte: %s", s)
	}
	for _, f := range []string{"kamera.lua", "kamera.fx"} {
		if w.stil("linkespur/"+f) == "" {
			t.Errorf("%s fehlt im Spiel.", f)
		}
	}

	c.Himmel = "" // ohne den eigenen Himmel gibt es nur den Filter
	set()
	if strings.Contains(w.read(blatt), "KAM_") {
		t.Error("Ohne den eigenen Himmel läuft die Kamera nicht.")
	}
	value(t, w.read(video), "EFFECTS", "MOTION_BLUR", "6")
	c.Himmel, c.Look = HimmelID, "echt"
	set()
	if strings.Contains(w.read(blatt), "KAM_") {
		t.Error("Die Kamera gehört nur zu „Brutal“.")
	}
	c.Look = "" // Original: auch mitten in der Fahrt hört sie auf
	set()
	if w.read(blatt) != "" {
		t.Error("Ohne Look muss das Blatt weg sein, sonst läuft die Kamera weiter.")
	}
	if err := w.g.Undo(w.root); err != nil {
		t.Fatal(err)
	}
	equal(t, before, w.all(), "nach dem Zurücknehmen")

	// Auf drei Bildschirmen kann sie es nicht, dann verwischt das Spiel.
	drei := neu(t, map[string]string{video: strings.Replace(videoIni, "MODE=DEFAULT", "MODE=TRIPLE", 1)})
	drei.wetter()
	c = Nichts()
	c.Stufe, c.Look, c.Himmel = "schnell", Brutal, HimmelID
	if err := drei.g.Apply(c, drei.root); err != nil {
		t.Fatal(err)
	}
	value(t, drei.read(video), "EFFECTS", "MOTION_BLUR", "6")
}

func TestViewsAreInstalledAndTakenBack(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni, nacken: "[SCRIPT]\r\nIMPLEMENTATION=mein\r\n"})
	before := w.all()
	c := Nichts()
	c.Kamera.Hinten, c.Kamera.Kopf = true, true
	if err := w.g.Apply(c, w.root); err != nil {
		t.Fatal(err)
	}
	value(t, w.read(jagd), "BASIC", "ENABLED", "1")
	value(t, w.read(jagd), "BASIC", "IMPLEMENTATION", FilterID)
	value(t, w.read(nacken), "BASIC", "ENABLED", "1")
	value(t, w.read(nacken), "SCRIPT", "IMPLEMENTATION", FilterID)
	lua := filepath.Join(w.root, "extension", "lua")
	for _, f := range []string{"chaser-camera/linkespur/camera.lua", "chaser-camera/linkespur/manifest.ini", "chaser-camera/linkespur/settings.ini", "cockpit-camera/linkespur/cockpit.lua"} {
		if !isFile(filepath.Join(lua, filepath.FromSlash(f))) {
			t.Errorf("%s fehlt.", f)
		}
	}
	// Ein Update des Patches räumt den Ordner leer: vor dem Start wieder hinlegen.
	os.RemoveAll(lua)
	w.g.Refresh(c, w.root)
	if !isFile(filepath.Join(lua, "chaser-camera", "linkespur", "camera.lua")) {
		t.Error("Die Kamera fehlt nach dem Update.")
	}
	if err := w.g.Undo(w.root); err != nil {
		t.Fatal(err)
	}
	equal(t, before, w.all(), "nach dem Zurücknehmen")

	// In der Brille bewegt sich der echte Kopf.
	vr := neu(t, map[string]string{video: strings.Replace(videoIni, "MODE=DEFAULT", "MODE=OPENVR", 1)})
	if err := vr.g.Apply(c, vr.root); err != nil {
		t.Fatal(err)
	}
	value(t, vr.read(nacken), "BASIC", "ENABLED", "")
	value(t, vr.read(jagd), "BASIC", "ENABLED", "1")
}

func TestCameraNoteIsRead(t *testing.T) {
	w := neu(t, map[string]string{video: videoIni})
	cfg := filepath.Join(w.docs, "cfg")
	to := merkDatei(cfg, "kamera")
	os.MkdirAll(filepath.Dir(to), 0o755)
	for text, want := range map[string]string{"ok": "", "probe 1": "", "probe 2": "zweimal", "fehler kamera.lua:9: boom": "boom"} {
		os.WriteFile(to, []byte(text), 0o644)
		if s := w.g.Look(); (s.Linse == "") != (want == "") || !strings.Contains(s.Linse, want) || s.Wolken != "" {
			t.Errorf("%q → %q, Himmel %q", text, s.Linse, s.Wolken)
		}
	}
	w.g.Nochmal()
	if w.g.Look().Linse != "" {
		t.Error("„Nochmal“ gilt auch für die Kamera.")
	}
}

func TestCameraKeysMatchTheScript(t *testing.T) {
	lua, _ := himmelDateien.ReadFile("himmel/kamera.lua")
	for _, l := range strings.Split(strings.TrimSpace(Nichts().Kamera.zeilen(80)), "\r\n") {
		if k, _, _ := strings.Cut(l, "="); !strings.Contains(string(lua), k+" = ") {
			t.Errorf("Die Kamera kennt %s nicht.", k)
		}
	}
	for _, s := range Stufen {
		for _, f := range strings.Split(strings.Trim(kameraFuer(s.ID).lua(), "{}"), ", ") {
			if k, _, _ := strings.Cut(f, " ="); !strings.Contains(string(lua), "W."+k) {
				t.Errorf("Die Kamera benutzt %s nicht.", k)
			}
		}
	}
}
