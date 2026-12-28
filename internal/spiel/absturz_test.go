package spiel

import (
	"strings"
	"testing"
)

func TestCrash(t *testing.T) {
	name := func(id string) string { return strings.ToUpper(id) }
	load := "LOADING content/cars/ks_bmw_m4/bmw.kn5\nLOADING content/cars/mein-mod/x.kn5\nInit PyPlugin: chat\nInit PyPlugin:kaputte_app\n"
	for log, want := range map[string]string{
		"alles gut\nSHUTDOWN\n":              "",
		"":                                   "",
		"x\nACClient:: ACP_WRONG_PASSWORD\n": "Das Passwort für den Server stimmt nicht.",
		load + "Error, cannot initialize Post Processing, system/cfg/ppfilters/Nix.ini not found\r\n":    "Der Bildfilter „system/cfg/ppfilters/Nix.ini“ fehlt.",
		load + "[CSP SAYS] Shader ist zu alt\nmehr":                                                      "Der Custom Shaders Patch meldet: Shader ist zu alt",
		load + "Kunos Simulazioni: CRITICAL ERROR\nCANNOT LOCATE X\n":                                    "Das Spiel meldet: CANNOT LOCATE X",
		load + "COULD NOT FIND SUSPENSION OBJECT WHEEL_LF":                                               "Bei „MEIN-MOD“ fehlen Räder",
		load + "CRASH in:\nx\nPyTraceBack_Print":                                                         "Eine App im Spiel ist kaputt: kaputte_app.",
		load + "CRASH in:\n" + `c:\dev\engine.cpp (12): Curve::loadEncrypted`:                            "Die Daten von „MEIN-MOD“ sind kaputt.",
		load + "CRASH in:\nirgendwas":                                                                    "Der Grund steht nicht im Protokoll. Zuletzt geladen wurde „MEIN-MOD“.",
		"KEY_NOT_FOUND: [INFO] SCREEN_NAME":                                                              "Einem Auto fehlt",
		"INIReader: content/cars/weg_1/data/car.ini > KEY_NOT_FOUND: [INFO] SCREEN_NAME":                 "„WEG_1“ fehlt oder ist kaputt.",
		load + "CRASH in:\nstd::_Xinvalid_argument\nINIReader::getInt\nCarAvatar::initCommon":            "„MEIN-MOD“ braucht den Custom Shaders Patch.",
		load + "swapChain->Present failed\nCRASH in:\nAISpline::calculateNormals":                        "Die Grafikkarte ist ausgestiegen.",
		load + "ERROR: RaceManager :: Handshake FAILED\n" + load + "CRASH in:\nDriverModel::DriverModel": "Der Server hat nicht geantwortet",
	} {
		if got := Crash(log, name); !strings.HasPrefix(got, want) || want == "" && got != "" {
			t.Errorf("%q\n hat  %q\n soll %q", log, got, want)
		}
	}
}
