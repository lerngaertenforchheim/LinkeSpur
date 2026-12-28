package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const bausteine = `LINKE SPUR: LIZENZEN

Darin stecken freie Bausteine. Danke an alle, die sie gebaut haben.

AssettoServer von compujuckel und Mitwirkenden: GNU AGPL 3.
  https://github.com/compujuckel/AssettoServer
  Der Launcher lädt das Programm beim ersten Start. Der Zusatz für den Verkehr
  (LinkeSpurVerkehr.dll) steht unter derselben Lizenz, sein Quelltext liegt im
  Quellcode unter internal/server/verkehr.
AssettoServer Community Releases von C1XTZ und Mitwirkenden: CC BY-SA 4.0.
  https://github.com/C1XTZ/AssettoServer-CommunityReleases
  Der Launcher lädt die Traffic-Linien auf Klick, unverändert.
Schrift Barlow von Jeremy Tribby: SIL Open Font License 1.1.
Bilder: selbst gerechnet. BMW M6 von tyrant monkey (CC0). Sportwagen von
  Yasutoshi Mori (CC BY 2.0, Farben und Materialien geändert), beide aus
  https://github.com/mmp/pbrt-v4-scenes
  Landschaft von Poly Haven (CC0), https://polyhaven.com
  CC BY 2.0: https://creativecommons.org/licenses/by/2.0/
`

// TestLizenzen hält web/lizenzen.txt auf dem Stand der Pakete, aus denen das
// Programm besteht. Neu schreiben:
//
//	LINKESPUR_SCHREIBEN=1 go test ./internal/app -run Lizenzen
func TestLizenzen(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go fehlt")
	}
	tool := func(args ...string) string {
		cmd := exec.Command("go", args...)
		cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(args, err)
		}
		return strings.TrimSpace(string(out))
	}
	type part struct{ name, file string }
	parts := []part{{"Go", filepath.Join(tool("env", "GOROOT"), "LICENSE")}, {"Barlow", "web/fonts/OFL.txt"}, {"AssettoServer, LinkeSpurVerkehr.dll", "../server/verkehr/LICENSE"}}
	seen := map[string]bool{}
	for _, l := range strings.Split(tool("list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Dir}}{{end}}{{end}}", "linkespur"), "\n") {
		name, dir, ok := strings.Cut(l, "\t")
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		list, _ := filepath.Glob(filepath.Join(dir, "LICENSE*"))
		more, _ := filepath.Glob(filepath.Join(dir, "webviewloader", "sdk", "LICENSE*"))
		found := false
		for _, f := range append(list, more...) {
			if x, err := os.Stat(f); err == nil && !x.IsDir() {
				if strings.Contains(f, "webviewloader") {
					name = "WebView2Loader.dll von Microsoft"
				}
				parts, found = append(parts, part{name, f}), true
			}
		}
		if !found {
			t.Error("keine Lizenz gefunden:", name)
		}
	}
	names, texts := map[string][]string{}, []string{} // gleiche Texte nur einmal
	for _, p := range parts {
		raw, err := os.ReadFile(p.file)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.TrimSpace(strings.TrimPrefix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\ufeff"))
		if names[text] == nil {
			texts = append(texts, text)
		}
		names[text] = append(names[text], p.name)
	}
	b := strings.Builder{}
	b.WriteString(bausteine)
	for _, text := range texts {
		b.WriteString("\n" + strings.Repeat("=", 78) + "\n" + strings.Join(names[text], "\n") + "\n" + strings.Repeat("=", 78) + "\n\n" + text + "\n")
	}
	want := b.String()
	if os.Getenv("LINKESPUR_SCHREIBEN") != "" {
		if err := os.WriteFile("web/lizenzen.txt", []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Die Go-Lizenz trägt eine Jahreszahl, die mit der Go-Version wandert. Es
	// zählt, dass jeder Baustein drinsteht.
	raw, _ := os.ReadFile("web/lizenzen.txt")
	have := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, p := range parts {
		if !strings.Contains(have, "\n"+p.name+"\n") {
			t.Error("fehlt in lizenzen.txt:", p.name)
		}
	}
	if !strings.HasPrefix(have, bausteine) {
		t.Error("der Kopf passt nicht")
	}
}
