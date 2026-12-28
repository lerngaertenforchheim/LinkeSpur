package game

import (
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func steamRoots() []string {
	var out []string
	add := func(k registry.Key, path, name string) {
		key, err := registry.OpenKey(k, path, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer key.Close()
		if v, _, err := key.GetStringValue(name); err == nil && v != "" {
			out = append(out, filepath.Clean(filepath.FromSlash(v)))
		}
	}
	add(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath")
	add(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath")
	add(registry.LOCAL_MACHINE, `SOFTWARE\Valve\Steam`, "InstallPath")
	for _, d := range []string{"C", "D", "E", "F", "G"} {
		out = append(out, d+`:\Program Files (x86)\Steam`, d+`:\Steam`, d+`:\SteamLibrary`)
	}
	return out
}

func hasContentManager() bool {
	key, err := registry.OpenKey(registry.CLASSES_ROOT, `acmanager\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	v, _, err := key.GetStringValue("")
	return err == nil && v != ""
}

func documents() string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil {
		return ""
	}
	return dir
}

// SteamID ist die Nummer des angemeldeten Steam-Kontos. Läuft Steam gerade
// nicht, zählt das Konto, das zuletzt angemeldet war.
func SteamID() string {
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam\ActiveProcess`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if n, _, err := k.GetIntegerValue("ActiveUser"); err == nil && n > 0 {
			return strconv.FormatUint(76561197960265728+n, 10)
		}
	}
	for _, dir := range steamRoots() {
		if raw, err := os.ReadFile(filepath.Join(dir, "config", "loginusers.vdf")); err == nil {
			if id := lastUser(string(raw)); id != "" {
				return id
			}
		}
	}
	return ""
}
