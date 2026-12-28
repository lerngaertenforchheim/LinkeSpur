package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"linkespur/internal/mods"
	"linkespur/internal/server"
)

// PickMods lässt Dateien oder Ordner auswählen und zeigt danach, was drin ist.
func (a *App) PickMods(what string) error {
	var list []string
	switch what {
	case "files":
		list = pickFiles("Welche Mods importieren?", "Archive (*.zip, *.rar, *.7z)|*.zip;*.rar;*.7z|Alles|*.*", true)
	case "folder":
		if p := pickFolder("Ordner mit Mods oder einer zweiten Assetto-Installation"); p != "" {
			list = []string{p}
		}
	case "downloads":
		dir := mods.DownloadsDir()
		if list = mods.Sources(dir); len(list) == 0 {
			return errors.New("Im Downloads-Ordner liegt kein ZIP, RAR oder 7z.")
		}
		return a.mods.Import(list, false)
	default:
		return errors.New("Unbekannte Auswahl.")
	}
	if len(list) == 0 {
		return nil // abgebrochen
	}
	return a.mods.Import(list, true)
}

// preset liest Einstellungen aus einer Datei oder aus eingefügtem Text.
func (a *App) preset(path, text string) (server.Preset, string, error) {
	a.mu.Lock()
	lib := a.lib
	a.mu.Unlock()
	if text = strings.TrimSpace(text); text != "" {
		raw, err := server.Shared(text)
		if err != nil {
			return server.Preset{}, "", err
		}
		dir := filepath.Join(a.data, "start")
		os.MkdirAll(dir, 0o755)
		name := "profil.json"
		if strings.Contains(string(raw), "[SERVER]") {
			name = "server_cfg.ini"
		}
		path = filepath.Join(dir, name)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			return server.Preset{}, "", errors.New("Das ließ sich nicht zwischenspeichern.")
		}
	}
	if path == "" {
		l := pickFiles("Welche Einstellungen importieren?", "Einstellungen (server_cfg.ini, *.json)|server_cfg.ini;*.json|Alles|*.*", false)
		if len(l) == 0 {
			return server.Preset{}, "", nil
		}
		path = l[0]
	}
	p, err := server.ReadPreset(path, lib)
	return p, path, err
}

// Profile sind Einstellungen unter einem Namen.
type Profile struct {
	Name     string          `json:"name"`
	Settings server.Settings `json:"settings"`
}

// Fehlende Werte aus älteren Fassungen bekommen den Standard statt null.
func (p *Profile) UnmarshalJSON(raw []byte) error {
	type plain Profile
	v := plain{Settings: server.Defaults()}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	*p = Profile(v)
	return nil
}

func (a *App) SaveProfile(name string) error {
	name = clip(oneLine(name))
	if name == "" {
		return errors.New("Gib dem Profil einen Namen.")
	}
	a.store.edit(func(c *Config) {
		p := Profile{name, c.Settings}
		if i := slices.IndexFunc(c.Profiles, func(x Profile) bool { return strings.EqualFold(x.Name, name) }); i >= 0 {
			c.Profiles[i] = p
			return
		}
		c.Profiles = append(c.Profiles, p)
	})
	return nil
}

func (a *App) DropProfile(name string) {
	a.store.edit(func(c *Config) {
		c.Profiles = slices.DeleteFunc(c.Profiles, func(x Profile) bool { return x.Name == name })
	})
}

// LoadProfile stellt alles um. Was nur den Launcher angeht, bleibt.
func (a *App) LoadProfile(name string) error {
	ok := false
	a.store.edit(func(c *Config) {
		for _, p := range c.Profiles {
			if p.Name == name {
				old := c.Settings
				c.Settings = p.Settings
				c.Settings.Detail, c.Settings.OwnBrowser, c.Settings.Light = old.Detail, old.OwnBrowser, old.Light
				c.Settings.Normalize()
				ok = true
			}
		}
	})
	if !ok {
		return errors.New("Dieses Profil gibt es nicht mehr.")
	}
	return nil
}

// ResetSettings stellt den Auslieferungszustand her. Map, Autos, Name,
// Passwörter und Ports bleiben, damit danach nichts neu ausgesucht werden muss.
func (a *App) ResetSettings() {
	a.store.edit(func(c *Config) {
		old, s := c.Settings, server.Defaults()
		s.Name, s.Password, s.AdminPW, s.Welcome, s.Port, s.HTTPPort = old.Name, old.Password, old.AdminPW, old.Welcome, old.Port, old.HTTPPort
		s.Track, s.Layout, s.Mode, s.People, s.Car, s.Skin, s.Cars, s.TrafficCars = old.Track, old.Layout, old.Mode, old.People, old.Car, old.Skin, old.Cars, old.TrafficCars
		s.Detail, s.OwnBrowser, s.Light = old.Detail, old.OwnBrowser, old.Light
		s.Normalize()
		c.Settings = s
	})
}

// ShareText verpackt die Einstellungen in eine Zeile zum Verschicken.
func (a *App) ShareText(name string) string {
	c := a.store.get()
	s := c.Settings
	for _, p := range c.Profiles {
		if p.Name == name {
			s = p.Settings
		}
	}
	if name == "" {
		name = s.Name
	}
	return server.Share(name, s)
}
