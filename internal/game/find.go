package game

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Setup beschreibt, was auf dem Rechner zum Online-Fahren vorhanden ist.
type Setup struct {
	Root     string `json:"root"`
	Found    bool   `json:"found"`
	CM       bool   `json:"cm"`
	CSP      string `json:"csp"`
	CSPBuild int    `json:"cspBuild"`
	CSPOk    bool   `json:"cspOk"`
}

// MinCSP ist Version 0.2.0, die AssettoServer für Traffic mindestens will.
const MinCSP = 2651

func Inspect(root string) Setup {
	s := Setup{Root: root, Found: Valid(root), CM: hasContentManager()}
	if !s.Found {
		return s
	}
	if !isFile(filepath.Join(root, "dwrite.dll")) {
		return s
	}
	f, err := os.Open(filepath.Join(root, "extension", "config", "data_manifest.ini"))
	if err != nil {
		return s
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		v, _, _ = strings.Cut(v, ";")
		switch strings.TrimSpace(k) {
		case "SHADERS_PATCH":
			s.CSP = strings.TrimSpace(v)
		case "SHADERS_PATCH_BUILD":
			s.CSPBuild, _ = strconv.Atoi(strings.TrimSpace(v))
		}
	}
	s.CSPOk = s.CSPBuild >= MinCSP
	return s
}

var vdfPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)

// Libraries nennt die Spieleordner aller Steam-Bibliotheken.
func Libraries() (out []string) {
	for _, steam := range steamRoots() {
		libs := []string{steam}
		if raw, err := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf")); err == nil {
			for _, m := range vdfPath.FindAllStringSubmatch(string(raw), -1) {
				libs = append(libs, strings.ReplaceAll(m[1], `\\`, `\`))
			}
		}
		for _, l := range libs {
			if dir := filepath.Join(l, "steamapps", "common"); !slices.Contains(out, dir) {
				out = append(out, dir)
			}
		}
	}
	return out
}

// Find sucht das Spiel in allen Steam-Bibliotheken.
func Find() string {
	for _, common := range Libraries() {
		if root := filepath.Join(common, "assettocorsa"); Valid(root) {
			return root
		}
	}
	return ""
}

var steamUser = regexp.MustCompile(`(?s)"(7656119\d{10})"\s*\{([^}]*)\}`)

var steamName = regexp.MustCompile(`(?i)"PersonaName"\s*"((?:[^"\\]|\\.)*)"`)

// userName ist der Name, den dieses Konto bei Steam trägt. So heißt man auch
// auf dem Server.
func userName(vdf, id string) string {
	for _, m := range steamUser.FindAllStringSubmatch(vdf, -1) {
		if n := steamName.FindStringSubmatch(m[2]); m[1] == id && n != nil {
			return strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(n[1])
		}
	}
	return ""
}

// SteamName ist der eigene Name im Spiel, oder leer.
func SteamName() string {
	id := SteamID()
	for _, dir := range steamRoots() {
		if raw, err := os.ReadFile(filepath.Join(dir, "config", "loginusers.vdf")); err == nil && id != "" {
			if name := userName(string(raw), id); name != "" {
				return name
			}
		}
	}
	return ""
}

// lastUser liest aus loginusers.vdf, wer zuletzt bei Steam angemeldet war.
func lastUser(vdf string) string {
	all := steamUser.FindAllStringSubmatch(vdf, -1)
	for _, m := range all {
		if regexp.MustCompile(`(?i)"MostRecent"\s*"1"`).MatchString(m[2]) {
			return m[1]
		}
	}
	if len(all) == 1 {
		return all[0][1]
	}
	return ""
}
