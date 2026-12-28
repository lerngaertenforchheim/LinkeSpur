package server

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"linkespur/internal/game"
)

// Ort ist die Lage einer Map auf der Welt. Davon hängt ab, wann die Sonne wo
// steht. Fehlt sie, rechnet der Server in UTC, und mittags ist es dann dunkel.
type Ort struct {
	Lat, Lon float64
	Zone     string
}

// laender hilft, wenn eine Map nicht in der Liste des Shaders Patch steht und
// ihr Mod nur das Land nennt.
var laender = func() map[string]Ort {
	out := map[string]Ort{}
	for _, l := range strings.Split(`35.7 139.7 Asia/Tokyo japan|jp|jpn|日本
50.3 9 Europe/Berlin germany|deutschland|de
47.4 13.5 Europe/Vienna austria|österreich
46.8 8.3 Europe/Zurich switzerland|schweiz
44 11 Europe/Rome italy|italia|italien|san marino
46 3 Europe/Paris france|frankreich|corsica
43.7 7.4 Europe/Monaco monaco
40.4 -3.7 Europe/Madrid spain|españa|spanien
28.3 -16.5 Atlantic/Canary canary islands|tenerife
39.5 -8.5 Europe/Lisbon portugal
52 -1.5 Europe/London united kingdom|great britain|uk|gb|england|wales|scotland|northern ireland|isle of man
53 -7.5 Europe/Dublin ireland
52.2 5.3 Europe/Amsterdam netherlands|the netherlands|holland
50.5 5 Europe/Brussels belgium|belgien
49.8 6.1 Europe/Luxembourg luxembourg
52 19 Europe/Warsaw poland|polen|polska
49.8 15.5 Europe/Prague czech republic|czechia|tschechien
48.7 19.5 Europe/Bratislava slovakia
47.2 19.3 Europe/Budapest hungary|ungarn
46.1 14.8 Europe/Ljubljana slovenia
45.3 15.5 Europe/Zagreb croatia|kroatien
44.5 20.7 Europe/Belgrade serbia
45.6 25 Europe/Bucharest romania|rumänien
42.7 25 Europe/Sofia bulgaria
38.5 23 Europe/Athens greece|griechenland
39.5 32 Europe/Istanbul turkey|türkiye|türkei
50 30 Europe/Kiev ukraine
55.7 37.6 Europe/Moscow russia|russian federation|russland
56 10 Europe/Copenhagen denmark|dänemark
60.5 9 Europe/Oslo norway|norwegen
59 15.5 Europe/Stockholm sweden|schweden
61.5 25 Europe/Helsinki finland|finnland
58.7 25.5 Europe/Tallinn estonia
56.9 24.5 Europe/Riga latvia
55.3 24 Europe/Vilnius lithuania
35.5 -117 America/Los_Angeles united states|united states of america|usa|us|california|america
45 -75 America/Toronto canada
19.5 -99 America/Mexico_City mexico
-23.5 -46.6 America/Sao_Paulo brazil|brasil
-34.6 -58.5 America/Argentina/Buenos_Aires argentina
-33.5 -70.6 America/Santiago chile
-34 150 Australia/Sydney australia
-37.5 175 Pacific/Auckland new zealand
-26.5 28 Africa/Johannesburg south africa
31.5 -7.5 Africa/Casablanca morocco
31.2 121.5 Asia/Shanghai china
22.3 114.2 Asia/Hong_Kong hong kong
22.2 113.5 Asia/Macau macau|macao
24 121 Asia/Taipei taiwan
37 127.5 Asia/Seoul south korea|korea
14 100.7 Asia/Bangkok thailand
3 101.7 Asia/Kuala_Lumpur malaysia
1.3 103.8 Asia/Singapore singapore
-6.5 107 Asia/Jakarta indonesia
14.6 121 Asia/Manila philippines
28.5 77 Asia/Kolkata india
25 55.2 Asia/Dubai united arab emirates|uae|dubai|abu dhabi
26 50.5 Asia/Bahrain bahrain
25.4 51.3 Asia/Qatar qatar
21.6 39.1 Asia/Riyadh saudi arabia
40.4 49.8 Asia/Baku azerbaijan`, "\n") {
		f := strings.SplitN(l, " ", 4)
		o := Ort{Zone: f[2]}
		o.Lat, _ = strconv.ParseFloat(f[0], 64)
		o.Lon, _ = strconv.ParseFloat(f[1], 64)
		for _, name := range strings.Split(f[3], "|") {
			out[name] = o
		}
	}
	return out
}()

var (
	degreeRe = regexp.MustCompile(`\d+(?:[.,]\d+)?`)
	minusRe  = regexp.MustCompile(`(?i)^\s*-|(^|[^a-z])[sw]($|[^a-z])|south|west`)
)

// degrees versteht 50.33, -6.9, 52 25.054 und 50° 20′ 8″ S.
func degrees(s string) float64 {
	v := 0.0
	for i, n := range degreeRe.FindAllString(s, 3) {
		f, _ := strconv.ParseFloat(strings.Replace(n, ",", ".", 1), 64)
		v += f / math.Pow(60, float64(i))
	}
	if minusRe.MatchString(s) {
		return -v
	}
	return v
}

// trackParams ist die Liste der Orte, die dem Shaders Patch beiliegt.
func trackParams(root, dir string) []byte {
	raw, err := os.ReadFile(filepath.Join(root, "extension", "config", "data_track_params.ini"))
	if err != nil {
		raw, _ = os.ReadFile(filepath.Join(dir, "cfg", "data_track_params.ini"))
	}
	return raw
}

// findOrt sucht die Lage einer Map. listed heißt: Sie steht schon in der Liste.
func findOrt(params []byte, root, track string) (o Ort, listed bool) {
	o = Ort{50.3, 9, "Europe/Berlin"}
	if m := regexp.MustCompile(`(?ms)^\[` + regexp.QuoteMeta(track) + `\](.*?)(^\[|\z)`).FindSubmatch(params); m != nil {
		get := func(key string) string {
			if v := regexp.MustCompile(`(?m)^` + key + `\s*=\s*([^;\s]+)`).FindSubmatch(m[1]); v != nil {
				return string(v[1])
			}
			return ""
		}
		a, err := strconv.ParseFloat(get("LATITUDE"), 64)
		b, err2 := strconv.ParseFloat(get("LONGITUDE"), 64)
		if err == nil && err2 == nil {
			o = Ort{a, b, get("TIMEZONE")}
		}
		return o, true
	}
	country, tags := game.Where(root, track)
	land, known := laender[strings.ToLower(country)]
	if known {
		o = land
	}
	if len(tags) == 2 {
		if a, b := degrees(tags[0]), degrees(tags[1]); math.Abs(a) <= 90 && math.Abs(b) <= 180 && (a != 0 || b != 0) {
			if o.Lat, o.Lon = a, b; !known || math.Abs(b-land.Lon) > 15 {
				o.Zone = "Etc/GMT" // hier zählt das Vorzeichen umgekehrt
				if h := int(math.Round(b / 15)); h != 0 {
					o.Zone += fmt.Sprintf("%+d", -h)
				}
			}
		}
	}
	return o, false
}

// addOrt trägt eine Map nach, die in der Liste fehlt.
func addOrt(path, root, track string) error {
	raw, err := os.ReadFile(path)
	if err != nil || strings.ContainsAny(track, "[];#=") {
		return nil // ohne Liste holt sich der Server die neueste selbst
	}
	o, listed := findOrt(raw, root, track)
	if listed {
		return nil
	}
	raw = append(bytes.TrimRight(raw, "\r\n\t "), fmt.Sprintf("\r\n\r\n[%s]\r\nNAME=%s\r\nLATITUDE=%.4f\r\nLONGITUDE=%.4f\r\nTIMEZONE=%s\r\n", track, track, o.Lat, o.Lon, o.Zone)...)
	return os.WriteFile(path, raw, 0o644)
}
