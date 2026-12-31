package grafik

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"linkespur/internal/grafik/grafiktest"
)

// Die echte Prüfung: Windows nimmt eine signierte Datei an, eine veränderte und
// eine nachgemachte nicht.
func TestWindowsPrueftDieSignatur(t *testing.T) {
	mod, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/sys").Output()
	if err != nil {
		t.Fatal(err)
	}
	signed := filepath.Join(strings.TrimSpace(string(mod)), "windows", "testdata", "ev-signed-file.exe")
	raw, err := os.ReadFile(signed)
	if err != nil {
		t.Fatal(err)
	}
	if !unversehrt(signed) {
		t.Fatal("echt signierte Datei abgelehnt")
	}
	raw[len(raw)/2-1]++
	changed := filepath.Join(t.TempDir(), "veraendert.exe")
	if err := os.WriteFile(changed, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if unversehrt(changed) {
		t.Fatal("veränderte Datei angenommen")
	}
	fake := filepath.Join(t.TempDir(), "nachgemacht.dll")
	if err := grafiktest.DLL(fake, "NVIDIA Corporation"); err != nil {
		t.Fatal(err)
	}
	if Original(fake) {
		t.Fatal("nachgemachte Unterschrift angenommen")
	}
}
