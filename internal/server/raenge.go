package server

import (
	"fmt"
	"strings"
)

// Ränge fürs Überholen. Sie stehen im Spiel und im Launcher, deshalb nur hier.
var Rangnamen = []string{"Fahrschüler", "Sonntagsfahrer", "Pendler", "Vielfahrer", "Drängler", "Raser", "Linke Spur"}

// Raenge nennt je Spielart die Punkte, ab denen der nächste Rang beginnt.
// Geeicht an nachgestellten Fahrten: ohne einen Crash bringen drei Minuten mit
// 160 km/h etwa 130.000 Punkte, mit 190 etwa 450.000, mit 230 gut eine Million.
var Raenge = map[string][]int{
	"sprint": {10_000, 40_000, 100_000, 200_000, 400_000, 800_000},
	"lang":   {30_000, 120_000, 350_000, 800_000, 1_500_000, 3_000_000},
	"endlos": {20_000, 100_000, 300_000, 1_000_000, 2_500_000, 6_000_000},
}

// pointsScript gibt dem Skript für die Punkte die Ränge mit.
func pointsScript(s Settings) []byte {
	s = s.strafen()
	list := func(v []int) string { return strings.Trim(strings.ReplaceAll(fmt.Sprint(v), " ", ", "), "[]") }
	head := fmt.Sprintf("local REGELN = { crash = \"%s\", leben = %d, raenge = { sprint = { %s }, lang = { %s }, endlos = { %s } }, namen = { \"%s\" } }\n",
		s.CrashCost, s.Lives, list(Raenge["sprint"]), list(Raenge["lang"]), list(Raenge["endlos"]), strings.Join(Rangnamen, `", "`))
	return append([]byte(head), punkte...)
}
