package spiel

import (
	"regexp"
	"strings"
	"unicode"
)

// Woran man im Protokoll des Spiels erkennt, warum es ausgestiegen ist. Die
// Merkmale sind dieselben, auf die auch der Content Manager achtet
// (github.com/gro-ove/actools). $1 steht für den Fund, AUTO für das Auto, das
// zuletzt geladen wurde.
var signs = []struct {
	re   *regexp.Regexp
	text string
}{
	{re(`ACClient:: ACP_WRONG_PASSWORD`), "Das Passwort für den Server stimmt nicht."},
	{re(`ACP_NO_SLOTS_AVAILABLE`), "Auf dem Server war kein Platz mehr frei. Nimm ein anderes Auto."},
	{re(`ERROR: RaceManager :: Handshake FAILED`), "Der Server hat nicht geantwortet oder dich nicht reingelassen."},
	{re(`KEY_NOT_FOUND: \[INFO\] SCREEN_NAME`), "AUTO fehlt oder ist kaputt. Lade den Mod neu."},
	{re(`(?i)E_OUTOFMEMORY|8007000E`), "Der Speicher war voll. Nimm unter „Grafik“ eine Stufe darunter und weniger Autos."},
	{re(`swapChain->Present failed`), "Die Grafikkarte ist ausgestiegen. Aktualisiere ihren Treiber, nimm eine Grafikstufe darunter, und lass sie nicht übertaktet laufen."},
	{re(`ERROR: Cannot create suspension type`), "AUTO braucht ein neueres Spiel oder einen neueren Custom Shaders Patch."},
	{re(`COULD NOT FIND SUSPENSION OBJECT WHEEL_`), "Bei AUTO fehlen Räder im Modell. Der Mod ist kaputt."},
	{re(`Error, cannot initialize Post Processing, ([^\r\n]+?) not found`), "Der Bildfilter „$1“ fehlt. Such dir unter „Grafik“ einen anderen aus."},
	{re(`\[CSP SAYS\] ([^\r\n]+)`), "Der Custom Shaders Patch meldet: $1"},
	{re(`CRITICAL ERROR\s*CANNOT HAVE 0 CARS`), "Das Spiel hat kein Auto bekommen. Such dir ein anderes aus."},
	{re(`CRITICAL ERROR\s*([^\r\n]+)`), "Das Spiel meldet: $1"},
	{re(`(?s)CRASH in:.*PyTraceBack_Print`), "Eine App im Spiel ist kaputt: APP. Schalte sie im Content Manager aus."},
	{re(`(?s)CRASH in:.*INIReader::getInt.*CarAvatar::initCommon`), "AUTO braucht den Custom Shaders Patch."},
	{re(`(?s)CRASH in:.*SkyBox::updateCloudsGeneration`), "Dem Wetter fehlen die Wolken. Such dir unter „Grafik“ einen anderen Himmel aus."},
	{re(`(?s)CRASH in:.*DriverModel::DriverModel`), "Bei AUTO fehlt der Fahrer. Der Mod ist kaputt."},
	{re(`(?s)CRASH in:.*KGLTexture::initSize`), "Eine Textur hat das falsche Format, wahrscheinlich bei AUTO."},
	{re(`(?s)CRASH in:.*CarAvatar::resetMultVolume`), "Der Sound von AUTO ist kaputt."},
	{re(`(?s)CRASH in:.*AISpline::(?:getPointWithOffset|calculateNormals)`), "Der Map fehlt eine Fahrlinie. Lade sie neu."},
	{re(`(?s)CRASH in:.*(?:\\engine\.cpp|Curve::loadEncrypted|\\drivetrain\.cpp|\\analoginstruments\.cpp|\\digitalinstruments\.cpp)`), "Die Daten von AUTO sind kaputt. Lade den Mod neu."},
	{re(`CRASH in:`), "Der Grund steht nicht im Protokoll. Zuletzt geladen wurde AUTO."},
}

var (
	carRe = re(`\bcontent[/\\]cars[/\\]([\w.-]+)`)
	appRe = re(`\bInit PyPlugin:([^\r\n]+)`)
)

func re(s string) *regexp.Regexp { return regexp.MustCompile(s) }

// Crash liest aus dem Protokoll des Spiels, warum es ausgestiegen ist. Leer
// heißt: Es wurde ganz normal beendet. name macht aus einem Ordner einen Namen.
func Crash(log string, name func(car string) string) string {
	for _, s := range signs {
		m := s.re.FindStringSubmatchIndex(log)
		if m == nil {
			continue
		}
		last := func(x *regexp.Regexp, none string) string {
			all := x.FindAllStringSubmatch(log[:m[1]], -1)
			if len(all) == 0 {
				return none
			}
			return strings.TrimSpace(all[len(all)-1][1])
		}
		out := string(s.re.ExpandString(nil, s.text, log, m))
		if strings.Contains(out, "AUTO") {
			car := last(carRe, "")
			if car != "" {
				car = "„" + name(car) + "“"
			} else {
				car = "einem Auto"
			}
			out = strings.ReplaceAll(out, "AUTO", car)
		}
		out = strings.TrimSpace(strings.ReplaceAll(out, "APP", last(appRe, "welche, steht dort nicht")))
		r := []rune(out)
		if r[0] = unicode.ToUpper(r[0]); len(r) > 240 {
			r = append(r[:240], '…')
		}
		return string(r)
	}
	return ""
}
