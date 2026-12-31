package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"linkespur/internal/grafik"
	"linkespur/internal/grafik/grafiktest"
)

// Die Datei wird hineingezogen: NVIDIAs Original bleibt, alles andere nicht.
func TestDLSSDateiAblegen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows prüft die echte Signatur, die lässt sich nicht nachmachen")
	}
	a, data := testApp(t, "")
	upload := func(signer string) (int, string) {
		p := filepath.Join(t.TempDir(), "x.dll")
		if err := grafiktest.DLL(p, signer); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(p)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/grafik/dlss/datei", bytes.NewReader(raw)))
		return w.Code, w.Body.String()
	}
	if code, body := upload("Irgendwer"); code == http.StatusOK || !strings.Contains(body, "nicht NVIDIAs Original") {
		t.Fatal(code, body)
	}
	if a.neuralDatei() != "" {
		t.Fatal("fremde Datei übernommen")
	}
	upload("NVIDIA Corporation") // Spiel fehlt im Test, die Datei bleibt trotzdem
	ziel := filepath.Join(data, "dlss", grafik.NeuralName)
	if a.neuralDatei() != ziel {
		t.Fatalf("%q statt %q", a.neuralDatei(), ziel)
	}
	if rest, _ := filepath.Glob(filepath.Join(data, "dlss", "neu-*")); len(rest) > 0 {
		t.Fatal("Reste:", rest)
	}
	upload("Irgendwer") // ein späterer Fehlgriff ersetzt das Original nicht
	if !grafik.Original(a.neuralDatei()) {
		t.Fatal("Original überschrieben")
	}
}
