// Package app verbindet Oberfläche, Server, Mods und Netzwerk.
package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"linkespur/internal/grafik"
	"linkespur/internal/server"
)

type Friend struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Password string `json:"password"`
	Code     string `json:"code,omitempty"`  // direkte Verbindung
	Car      string `json:"car,omitempty"`   // damit fährst du dort
	Optik    string `json:"optik,omitempty"` // bei dieser Grafik wurde „eigene behalten“ gesagt
}

type Config struct {
	Invite      string                    `json:"invite,omitempty"` // Code für direkte Verbindungen
	Lobby       bool                      `json:"lobby"`            // Freunde sehen, wenn der Launcher offen ist
	Root        string                    `json:"root"`
	Settings    server.Settings           `json:"settings"`
	Friends     []Friend                  `json:"friends"`
	AutoInstall bool                      `json:"autoInstall"`
	Ask         string                    `json:"ask"` // vor dem Installieren fragen: immer | mehrere | nie
	Driver      Driver                    `json:"driver"`
	Grafik      grafik.Wahl               `json:"grafik"`
	Drives      map[string]Messung        `json:"drives"` // Grafikstufe → letzte Fahrt damit
	Profiles    []Profile                 `json:"profiles"`
	Scores      map[string]map[string]int `json:"scores,omitempty"` // bis 1.6: Map → Name → Punkte
	Boards      Tafeln                    `json:"boards"`
	Updates     bool                      `json:"updates"`             // von selbst nach neuen Fassungen sehen
	Weg         string                    `json:"weg,omitempty"`       // die Fassung wollte er nicht behalten
	Gelesen     string                    `json:"gelesen,omitempty"`   // das Neue an dieser Fassung kennt er
	Discord     string                    `json:"discord,omitempty"`   // Webhook für Meldungen, bleibt auf diesem PC
	NeuralDLL   string                    `json:"neuralDll,omitempty"` // NVIDIAs Datei für DLSS 5
}

type store struct {
	mu   sync.Mutex
	path string
	c    Config
}

func fresh() Config {
	return Config{Settings: server.Defaults(), Lobby: true, AutoInstall: true, Updates: true, Ask: "mehrere", Driver: defaultDriver(), Grafik: grafik.Nichts()}
}

func openStore(path string) *store {
	s := &store{path: path, c: fresh()}
	if raw, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(raw, &s.c) != nil {
			// Kaputte Datei aufheben und mit Standardwerten weitermachen
			os.Rename(path, path+".defekt")
			s.c = fresh()
		} else {
			var old struct {
				Settings map[string]json.RawMessage `json:"settings"`
			}
			json.Unmarshal(raw, &old)
			s.c.Settings.FromOld(old.Settings)
		}
	}
	s.c.Settings.Normalize()
	s.c.Driver.normalize()
	s.c.Grafik.Normalize()
	if !slices.Contains([]string{"immer", "mehrere", "nie"}, s.c.Ask) {
		s.c.Ask = "mehrere"
	}
	for track, list := range s.c.Scores {
		for name, n := range list {
			s.c.Boards, _ = s.c.Boards.with(Punkte, track, Rekord{Name: name, Wert: n})
		}
	}
	s.c.Scores = nil
	return s
}

func (s *store) get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.c
	c.Friends = append([]Friend{}, s.c.Friends...)
	c.Profiles = append([]Profile{}, s.c.Profiles...)
	return c
}

func (s *store) edit(f func(*Config)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.c)
	raw, err := json.MarshalIndent(s.c, "", "  ")
	if err != nil {
		return
	}
	os.MkdirAll(filepath.Dir(s.path), 0o755)
	tmp := s.path + ".neu"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		os.Rename(tmp, s.path)
	}
}
