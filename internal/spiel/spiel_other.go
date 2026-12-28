//go:build !windows

package spiel

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

var begin = time.Now()

// look liest in Tests einen Stand aus einer Datei.
func look() Stand {
	s := Stand{State: "aus"}
	if raw, err := os.ReadFile(os.Getenv("LINKESPUR_SPIEL")); err == nil {
		json.Unmarshal(raw, &s)
		s.clutch, s.fuel = 1, float32(s.Fuel)
		s.packet = int(time.Since(begin).Seconds() * float64(s.FPS) * 2)
	}
	return s
}

func Running() bool { return look().Running }

func Quit() error {
	if f := os.Getenv("LINKESPUR_SPIEL"); f != "" && os.Remove(f) == nil {
		return nil
	}
	return errors.New("Assetto Corsa läuft gerade nicht.")
}
