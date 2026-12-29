package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"linkespur/internal/server"
	"linkespur/internal/tunnel"
)

const hook = "https://discord.com/api/webhooks/123/geheim-Teil_1"

// kanal fängt ab, was sonst an Discord ginge.
func kanal(t *testing.T) func() []string {
	var mu sync.Mutex
	var got []string
	old := senden
	senden = func(_ context.Context, _, text string) (time.Duration, error) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, text)
		return 0, nil
	}
	t.Cleanup(func() { senden = old })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
}

func TestDiscordOnlyTakesWebhooks(t *testing.T) {
	sent := kanal(t)
	a, _ := testApp(t, "")
	for _, bad := range []string{
		"http://discord.com/api/webhooks/1/a", "https://discord.com.woanders.de/api/webhooks/1/a",
		"https://woanders.de/api/webhooks/1/a", "https://discord.com/api/webhooks/1/a?x=1",
		"https://discord.com@woanders.de/api/webhooks/1/a", "https://discord.com/api/webhooks/1/a/b",
	} {
		if a.SetDiscord(bad) == nil {
			t.Error("angenommen:", bad)
		}
	}
	if len(sent()) != 0 || a.store.get().Discord != "" {
		t.Fatal("es ging etwas hinaus")
	}
	if err := a.SetDiscord(" " + hook + " "); err != nil {
		t.Fatal(err)
	}
	if a.store.get().Discord != hook || len(sent()) != 1 {
		t.Fatal("nicht gemerkt oder nicht begrüßt")
	}
	raw, _ := json.Marshal(a.State(true))
	if !strings.Contains(string(raw), `"discord":true`) || strings.Contains(string(raw), "geheim-Teil_1") {
		t.Fatal("die Adresse gehört nicht in den Stand")
	}
	a.SetDiscord("")
	a.announce("still")
	a.flushDiscord(time.Second)
	if got := sent(); len(got) != 0 {
		t.Fatal("aus heißt aus:", got)
	}
}

func TestDiscordSaysWhatHappens(t *testing.T) {
	sent := kanal(t)
	a, _ := testApp(t, "")
	if err := a.SetDiscord(hook); err != nil {
		t.Fatal(err)
	}
	a.flushDiscord(time.Second)
	sent()
	all := func() string { a.flushDiscord(time.Second); return strings.Join(sent(), "\n--\n") }

	set := server.Defaults()
	set.Name, set.Track, set.Password = "Nachts @everyone", "meine-map", "streng-geheim"
	// ctx und cancel wie bei einem echten Lauf: der Treff schaut nebenher nach dem Server.
	s := &session{ladung: ladung{lib: a.lib, settings: set}, ctx: context.Background(), cancel: func() {}}
	a.mu.Lock()
	a.sess, a.dir.host = s, nil
	a.mu.Unlock()

	a.announceUp(s)
	got := all()
	if !strings.Contains(got, "**Nachts everyone** läuft: Meine Map") || strings.Contains(got, "streng-geheim") || !strings.Contains(got, "Passwort gibt es beim Host") {
		t.Fatal(got)
	}
	a.announceUp(s) // Neustart nach einem Absturz
	if got := all(); got != "" {
		t.Fatal(got)
	}
	s.settings.Track = "andere"
	a.announceUp(s)
	if got := all(); got != "Neue Map: andere" {
		t.Fatal(got)
	}
	s.settings.Track = "meine-map"

	a.mu.Lock()
	a.announceJoin("Max `böse` <@1> http://x", 1)
	a.announceJoin("Max `böse` <@1> http://x", 1)
	a.mu.Unlock()
	if got := all(); got != "Max böse 1 http x ist da. Auf dem Server: 1" {
		t.Fatal(got)
	}

	// Nur eine neue Bestmarke wird gemeldet.
	a.record(Sprint, "Max", 12345, nil)
	if got := all(); got != "Neuer Rekord von Max auf Meine Map: Sprint 12.345 Punkte" {
		t.Fatal(got)
	}
	a.record(Sprint, "Tom", 400, nil) // nur Zweiter
	a.record(Duelle, "Tom", 1, nil)
	if got := all(); got != "" {
		t.Fatal(got)
	}
	a.record(Runden, "Max", 83456, nil)
	if got := all(); got != "Neuer Rekord von Max auf Meine Map: Rundenzeit 1:23,456" {
		t.Fatal(got)
	}
	a.record(Sprint, "Max", 13000, nil) // gleich noch einmal: der Kanal bleibt ruhig
	if got := all(); got != "" {
		t.Fatal(got)
	}

	// Den Code gibt es nur, wenn er wirklich zum Server führt.
	for _, open := range []bool{true, false} {
		s.said = ""
		a.mu.Lock()
		s.settings.Direct, a.dir.host, a.dir.code = open, new(tunnel.Host), "TEST-CODE"
		a.mu.Unlock()
		a.announceUp(s)
		a.mu.Lock()
		a.dir.host, a.dir.code = nil, ""
		a.mu.Unlock()
		if got := all(); strings.Contains(got, "TEST-CODE") != open || !strings.Contains(got, "läuft") {
			t.Fatal(open, got)
		}
	}

	a.announceDown(s)
	a.announceDown(s)
	if got := all(); got != "**Nachts everyone** ist aus." {
		t.Fatal(got)
	}
	a.mu.Lock()
	a.sess = nil
	a.mu.Unlock()
}

func TestDiscordPost(t *testing.T) {
	var body map[string]any
	status := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/weiter" {
			t.Error("Umleitung verfolgt")
		}
		json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Retry-After", "2")
		w.Header().Set("Location", "/weiter")
		w.WriteHeader(status)
	}))
	defer srv.Close()
	if _, err := senden(context.Background(), srv.URL, "hallo"); err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(body); string(raw) != `{"allowed_mentions":{"parse":[]},"content":"hallo","username":"Linke Spur"}` {
		t.Fatal(string(raw))
	}
	status = http.StatusTooManyRequests
	if wait, err := senden(context.Background(), srv.URL, "x"); err == nil || wait != 2*time.Second {
		t.Fatal(wait, err)
	}
	for _, status = range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusNotFound} {
		if _, err := senden(context.Background(), srv.URL, "x"); err == nil {
			t.Fatal(status)
		}
	}
}

// Durch einen ganzen Lauf: einmal angesagt, ein Absturz bleibt still, am Ende „aus“.
func TestDiscordThroughARun(t *testing.T) {
	sent := kanal(t)
	s := onStage(t, "stirbt 700\nok", nil)
	if err := s.SetDiscord(hook); err != nil {
		t.Fatal(err)
	}
	s.flushDiscord(time.Second)
	sent()
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	s.until("läuft wieder", func() bool { return len(s.runs()) == 2 && s.alive() })
	s.Shutdown() // wie beim Schließen des Fensters
	got := sent()
	if len(got) != 2 || !strings.Contains(got[0], "läuft: Meine Map") || !strings.Contains(got[1], "ist aus") {
		t.Fatal(strings.Join(got, "\n--\n"))
	}
}
