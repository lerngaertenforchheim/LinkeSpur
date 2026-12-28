package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"linkespur/internal/neu"
	"linkespur/internal/server"
)

// hub spielt GitHub für alle Tests, damit keiner ins Netz geht.
var hub atomic.Pointer[http.HandlerFunc]

func hubAuf() {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f := hub.Load(); f != nil {
			(*f)(w, r)
			return
		}
		w.WriteHeader(404)
	}))
	neu.Name, neu.Nummer, neu.API, neu.Seite = "ich/spur", "77", s.URL+"/repositories/", s.URL+"/"
}

// ausgabe veröffentlicht eine Version.
func ausgabe(t *testing.T, version, exe, digest string) {
	if digest == "" {
		sum := sha256.Sum256([]byte(exe))
		digest = hex.EncodeToString(sum[:])
	}
	f := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repositories/77/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v%s","body":"- Eins\n- Zwei","assets":[{"name":"LinkeSpur.exe","state":"uploaded","size":%d,"digest":"sha256:%s","browser_download_url":"http://%s/x"}]}`, version, len(exe), digest, r.Host)
		case "/x":
			w.Write([]byte(exe))
		default:
			w.WriteHeader(404)
		}
	})
	hub.Store(&f)
	t.Cleanup(func() { hub.Store(nil) })
}

func (s buehne) neu() Umstieg { return s.State(true).Neu }

func TestUpdateWirdAngeboten(t *testing.T) {
	a, _ := testApp(t, `{"root":""}`) // Einstellungen von 2.1 kennen den Schalter noch nicht
	n := func() Umstieg { return a.State(true).Neu }
	if u := n(); !u.Da || !u.An || u.Version != "" || u.Neues == "" || u.Von != "" || u.Klemmt != "" || u.Alt != "" {
		t.Fatalf("%+v", u)
	}
	if err := a.Suchen(); err != nil || n().Zuletzt == 0 || n().Version != "" { // noch nichts veröffentlicht
		t.Fatal(err, n())
	}
	ausgabe(t, Version, "x", "")
	if err := a.Suchen(); err != nil || n().Version != "" {
		t.Fatal("bietet die eigene Version an", err, n())
	}
	ausgabe(t, "99.1", "x", "")
	if err := a.Suchen(); err != nil || n().Version != "99.1" || n().Text != "- Eins\n- Zwei" || n().Size != 1 || n().Weg {
		t.Fatal(err, n())
	}
	a.store.edit(func(c *Config) { c.Weg = "99.1" })
	if a.Suchen(); !n().Weg {
		t.Error("vergisst, dass die schon einmal weg musste")
	}
	// Ein Freund hat etwas Neueres: gleich fragen, aber nicht bei jedem Gruß.
	// Launcher aus anderen Tests fragen denselben Hub, deshalb zählt die Zeit.
	a.hoert("99.2")
	if len(a.tipp) != 0 {
		t.Error("fragt sofort wieder")
	}
	old := time.Now().Add(-time.Hour).Unix()
	a.mu.Lock()
	a.neu.Zuletzt = old
	a.mu.Unlock()
	for _, v := range []string{"99.1", "", "1.0", Version, "quatsch"} {
		a.hoert(v)
	}
	if time.Sleep(50 * time.Millisecond); n().Zuletzt != old || len(a.tipp) != 0 {
		t.Error("fragt ohne Grund")
	}
	a.hoert("99.2")
	for end := time.Now().Add(8 * time.Second); n().Zuletzt == old && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if n().Zuletzt == old {
		t.Error("fragt nicht nach")
	}
}

func TestUpdateWartet(t *testing.T) {
	s := onStage(t, "ok", nil)
	ausgabe(t, "99.1", "x", "")
	if err := s.Suchen(); err != nil {
		t.Fatal(err)
	}
	want := func(what string) {
		t.Helper()
		if err := s.Updaten(); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%q: %v", what, err)
		}
		if err := s.Zurueck(); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%q: %v", what, err)
		}
		if s.neu().Stand != "" {
			t.Error("fängt trotzdem an")
		}
	}
	s.mu.Lock()
	s.bereit = "x"
	s.mu.Unlock()
	want("Bereit")
	s.mu.Lock()
	s.bereit, s.fetch = "", &Fetch{}
	s.mu.Unlock()
	want("lädt gerade noch")
	s.mu.Lock()
	s.fetch = nil
	s.mu.Unlock()
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	want("Server läuft noch")
	s.until("läuft", func() bool { return s.State(true).Status == server.Running })
	want("Server läuft noch")
	s.Stop()
	s.until("steht", func() bool { return s.State(true).Status == server.Stopped })
	if err := s.Zurueck(); err == nil || !strings.Contains(err.Error(), "nicht mehr da") {
		t.Error(err)
	}
}

func TestUpdateKaputt(t *testing.T) {
	s := onStage(t, "ok", nil)
	quit := atomic.Bool{}
	s.Quit = func() { quit.Store(true) }
	for _, x := range []struct{ exe, digest, want string }{
		{"beschädigt", strings.Repeat("ab", 32), "kam beschädigt an"},
		{"kein Programm", "", "nicht starten"},
	} {
		ausgabe(t, "99.1", x.exe, x.digest)
		if err := s.Suchen(); err != nil {
			t.Fatal(err)
		}
		if err := s.Updaten(); err != nil {
			t.Fatal(err)
		}
		s.until("Fehler", func() bool { return s.neu().Fehler != "" })
		if u := s.neu(); !strings.Contains(u.Fehler, x.want) || u.Stand != "" || u.Version != "99.1" || quit.Load() {
			t.Errorf("%s: %+v", x.exe, u)
		}
		if _, err := os.Stat(neu.Neue(s.umstiege())); err == nil {
			t.Error("die Datei bleibt liegen")
		}
	}
}

// Ein Klick zählt auch, wenn der Launcher gerade nachsieht.
func TestKlickBeimNachsehen(t *testing.T) {
	a, _ := testApp(t, "")
	ausgabe(t, "99.1", "kein Programm", "")
	if err := a.Suchen(); err != nil {
		t.Fatal(err)
	}
	good, wait, asked := *hub.Load(), make(chan struct{}), make(chan struct{}, 9)
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/latest") {
			asked <- struct{}{}
			<-wait
		}
		good(w, r)
	})
	hub.Store(&slow)
	done := make(chan error)
	go func() { done <- a.Suchen() }()
	<-asked
	if u := a.State(true).Neu; u.Stand != "sucht" || u.Version != "99.1" {
		t.Fatalf("%+v", u)
	}
	if err := a.Updaten(); err != nil || a.State(true).Neu.Stand == "sucht" {
		t.Fatal("der Klick geht verloren", err)
	}
	for end := time.Now().Add(5 * time.Second); a.State(true).Neu.Fehler == "" && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	close(wait)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if u := a.State(true).Neu; !strings.Contains(u.Fehler, "nicht starten") || u.Stand != "" {
		t.Errorf("die späte Antwort wischt den Fehler weg: %+v", u)
	}
}

// Geht der Launcher gleich zu, fängt er nichts mehr an.
func TestNichtsMehrAnfangen(t *testing.T) {
	a, _ := testApp(t, "")
	url, err := a.Serve(0)
	if err != nil {
		t.Fatal(err)
	}
	base, token, _ := strings.Cut(url, "/?t=")
	ask := func() string {
		r, _ := http.NewRequest("POST", base+"/api/profiles/reset", strings.NewReader("{}"))
		r.AddCookie(&http.Cookie{Name: "ls", Value: token})
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}
	if s := ask(); !strings.Contains(s, "ok") {
		t.Fatal(s)
	}
	a.mu.Lock()
	a.neu.Stand = "startet"
	a.mu.Unlock()
	if s := ask(); !strings.Contains(s, "startet gerade neu") {
		t.Fatal(s)
	}
}

func TestAngekommen(t *testing.T) {
	a, data := testApp(t, "")
	dir := filepath.Join(data, "update")
	os.MkdirAll(dir, 0o755)
	arrive := func(p neu.Plan) Umstieg {
		if err := p.Merken(dir); err != nil {
			t.Fatal(err)
		}
		a.angekommen()
		return a.State(true).Neu
	}
	if u := arrive(neu.Plan{Von: "0.9", Auf: Version, Stand: neu.Getauscht}); u.Von != "0.9" || u.Alt != "" || u.Klemmt != "" {
		t.Errorf("%+v", u)
	}
	write(t, neu.Alte(dir), "x")
	if u := arrive(neu.Plan{Von: "0.9", Auf: Version, Stand: neu.Getauscht}); u.Von != "0.9" || u.Alt != "0.9" {
		t.Errorf("%+v", u)
	}
	if a.Gelesen(); a.State(true).Neu.Von != "" {
		t.Error("bleibt stehen")
	}
	if u := arrive(neu.Plan{Von: "0.9", Auf: Version, Stand: neu.Getauscht}); u.Von != "" || u.Alt != "0.9" {
		t.Errorf("zeigt es beim nächsten Start noch einmal: %+v", u)
	}
	if u := arrive(neu.Plan{Von: "99.1", Auf: Version, Stand: neu.Getauscht}); u.Von != "" || u.Alt != "" {
		t.Errorf("nach dem Weg zurück: %+v", u)
	}
	if u := arrive(neu.Plan{Von: "0.8", Auf: "0.9", Stand: neu.Getauscht}); u.Von != "" || u.Alt != "" {
		t.Errorf("von Hand ausgetauscht: %+v", u)
	}
	if u := arrive(neu.Plan{Von: "0.9", Auf: Version, Stand: neu.Wartet}); u.Alt != "0.9" || u.Klemmt != "" {
		t.Errorf("der Helfer kam nicht zum Schreiben: %+v", u)
	}
	for _, stand := range []string{neu.Wartet, neu.Klemmt, neu.Zurueck} {
		u := arrive(neu.Plan{Von: Version, Auf: "99.1", Stand: stand, Grund: "Darum."})
		if !strings.Contains(u.Klemmt, "99.1") || strings.Contains(u.Klemmt, "Darum.") == (stand == neu.Wartet) || (a.store.get().Weg == "99.1") != (stand == neu.Zurueck) {
			t.Errorf("%s: %+v %q", stand, u, a.store.get().Weg)
		}
		if a.angekommen(); a.State(true).Neu.Klemmt != "" {
			t.Error("sagt es zweimal")
		}
	}
	// Das Lebenszeichen kommt nur, wenn wirklich gerade umgestiegen wurde.
	alive := func() bool { _, err := os.Stat(filepath.Join(dir, "lebt.txt")); return err == nil }
	if neu.Lebt(dir, Version); alive() {
		t.Error("lebt ohne Grund")
	}
	arrive(neu.Plan{Von: "0.9", Auf: Version, Stand: neu.Getauscht})
	a.wach()
	for end := time.Now().Add(3 * time.Second); !alive() && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if !alive() {
		t.Error("kein Lebenszeichen")
	}
	raw, _ := json.Marshal(a.State(true))
	if !strings.Contains(string(raw), `"neu":{"da":true,"an":true`) {
		t.Error("fehlt im Stand für die Oberfläche")
	}
}

func TestNeuesPasstInsFenster(t *testing.T) {
	list := strings.Split(strings.TrimSpace(neues), "\n")
	if len(list) < 1 || len(list) > 8 {
		t.Error(len(list), "Punkte")
	}
	for _, l := range list {
		if n := len([]rune(l)); n < 10 || n > 170 {
			t.Errorf("%d Zeichen: %s", n, l)
		}
	}
	for _, f := range []string{"../../winres/winres.json", "../../LIESMICH.txt", "../grafik/filter/manifest.ini"} {
		if raw, err := os.ReadFile(f); err != nil || !strings.Contains(string(raw), Version) {
			t.Errorf("in %s steht nicht %s", f, Version)
		}
	}
}
