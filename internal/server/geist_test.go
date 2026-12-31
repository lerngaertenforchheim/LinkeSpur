package server

import (
	"strings"
	"testing"
)

// Wer in die richtige Richtung fährt, darf nicht als Geisterfahrer bestraft
// werden: Die Strafe des Spiels ist überall aus, außer der Host will sie.
func TestNoFalseWrongWayPenalty(t *testing.T) {
	for _, mode := range []string{"traffic", "cruise", "race"} {
		s := Defaults()
		s.Mode = mode
		if !strings.Contains(cspExtra(s, nil, nil), "ALLOW_WRONG_WAY = 1") {
			t.Error(mode, ": Strafe ist an, obwohl niemand sie gewählt hat")
		}
		s.WrongWay = false
		if strings.Contains(cspExtra(s, nil, nil), "ALLOW_WRONG_WAY") {
			t.Error(mode, ": Strafe gewählt, aber aus")
		}
	}
}
