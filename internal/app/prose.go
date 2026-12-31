package app

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Arcmite nennt Leistung und Co. nur im englischen Fließtext. Gezählt wird die
// erste Nennung, das ist meist die Grundfassung.
var (
	proseLeistung = regexp.MustCompile(`(?i)\b(\d{1,2},\d{3}|\d{2,4})[ -]?(?:metric )?(horsepower|bhp|hp|PS|kW)\b`)
	proseMoment   = regexp.MustCompile(`(?i)\b(\d{1,2},\d{3}|\d{2,4})[ -]?(lb[-·⋅. ]?ft|pound[- ]feet|N[·⋅.]?m\b|newton[- ]?met(?:er|re)s)`)
	proseGewicht  = regexp.MustCompile(`(?i)\b(?:weighs|weighing|weight of|weighs in at)[^0-9.]{0,30}?(\d{1,2},\d{3}|\d{3,4})[ -]?(kg|kilograms|lbs|pounds)\b`)
	proseSpitze   = regexp.MustCompile(`(?i)(?:top|maximum) speed[^0-9.]{0,40}?(\d{3})\s?(km/h|mph)`)
	proseSprint   = regexp.MustCompile(`(?i)\b0\s?(?:-|–|to)\s?(100\s?km/h|62\s?mph|60\s?mph)(?:\s*\([^)]*\))?[^0-9]{0,60}?(\d{1,2}(?:\.\d{1,2})?)[ -]?(?:seconds|sec\b|s\b)`)
)

// proseWerte macht daraus die Angaben, die die Oberfläche als Balken zeigt.
func proseWerte(s string) []string {
	var out []string
	zahl := func(t string) float64 {
		v, _ := strconv.ParseFloat(strings.ReplaceAll(t, ",", ""), 64)
		return v
	}
	add := func(v, min, max float64, unit string) {
		if v >= min && v <= max {
			out = append(out, strconv.Itoa(int(math.Round(v)))+" "+unit)
		}
	}
	if m := proseLeistung.FindStringSubmatch(s); m != nil {
		f := 1.01387 // hp
		switch strings.ToLower(m[2]) {
		case "ps":
			f = 1
		case "kw":
			f = 1.35962
		}
		add(zahl(m[1])*f, 40, 2500, "PS")
	}
	if m := proseMoment.FindStringSubmatch(s); m != nil {
		f := 1.0 // Nm
		if u := strings.ToLower(m[2]); strings.HasPrefix(u, "lb") || strings.HasPrefix(u, "pound") {
			f = 1.35582
		}
		add(zahl(m[1])*f, 50, 2500, "Nm")
	}
	if m := proseGewicht.FindStringSubmatch(s); m != nil {
		f := 1.0 // kg
		if u := strings.ToLower(m[2]); u == "lbs" || u == "pounds" {
			f = 0.45359
		}
		add(zahl(m[1])*f, 500, 3500, "kg")
	}
	if m := proseSpitze.FindStringSubmatch(s); m != nil {
		f := 1.0 // km/h
		if strings.EqualFold(m[2], "mph") {
			f = 1.609344
		}
		add(zahl(m[1])*f, 100, 500, "km/h")
	}
	if m := proseSprint.FindStringSubmatch(s); m != nil {
		if v := zahl(m[2]); v >= 1.5 && v <= 20 {
			sprint := strings.Replace(m[2], ".", ",", 1) + " s"
			if strings.HasPrefix(m[1], "60") {
				sprint += " bis 96" // 60 mph sind 96 km/h
			}
			out = append(out, sprint)
		}
	}
	return out
}
