package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"linkespur/internal/server"
	"linkespur/internal/tunnel"
)

// briefkasten spielt den Vermittlungsdienst nach.
func briefkasten(t *testing.T) string {
	var mu sync.Mutex
	msgs := map[string][]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			msgs[strings.Trim(r.URL.Path, "/")] = append(msgs[strings.Trim(r.URL.Path, "/")], string(b))
			mu.Unlock()
			return
		}
		at := map[string]int{}
		topics := strings.Split(strings.Trim(strings.TrimSuffix(r.URL.Path, "/json"), "/"), ",")
		mu.Lock()
		for _, x := range topics {
			if r.URL.Query().Get("since") != "all" {
				at[x] = len(msgs[x])
			}
		}
		mu.Unlock()
		io.WriteString(w, `{"event":"open"}`+"\n")
		for ; r.Context().Err() == nil; time.Sleep(20 * time.Millisecond) {
			mu.Lock()
			for _, x := range topics {
				for ; at[x] < len(msgs[x]); at[x]++ {
					io.WriteString(w, `{"event":"message","id":"x","message":"`+msgs[x][at[x]]+`"}`+"\n")
				}
			}
			mu.Unlock()
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(func() { s.CloseClientConnections() })
	return s.URL
}

// Zwei Launcher: Der Gast sieht den Host ohne Server, sagt „Bereit“ und fährt
// von allein los, sobald der Server läuft.
func TestLobby(t *testing.T) {
	t.Setenv("LINKESPUR_LOOP", "1")
	t.Setenv("LINKESPUR_BOX", briefkasten(t))
	t.Setenv("LINKESPUR_STEAM", "76561190000000001")
	h := onStage(t, "ok", func(s *server.Settings) { s.Direct = true })
	links := filepath.Join(h.data, "links.txt")
	g := onStage(t, "ok", nil)
	t.Setenv("LINKESPUR_OPENLOG", links)
	code := tunnel.NewCode()
	f, err := g.AddFriend("Komm rein: "+code, "")
	if err != nil {
		t.Fatal(err)
	}
	friend := func() FriendState { return g.State(true).Friends[0] }
	g.until("sucht", func() bool { return friend().Note != "" })
	h.store.edit(func(c *Config) { c.Invite = code }) // jetzt geht der Launcher des Hosts auf
	g.until("sieht den Host", func() bool { return friend().Raum != nil })
	h.until("sieht den Gast", func() bool { l := h.State(true).Lobby; return len(l) == 1 && l[0].Stand == "da" })
	if l := h.State(true).Lobby; l[0].V != Version || friend().Raum.V != Version {
		t.Error("die Versionen kommen nicht an", l[0].V, friend().Raum.V)
	}
	if r := friend().Raum; r.Server != "aus" || r.Map != "Meine Map" || friend().Online {
		t.Fatalf("%+v", r)
	}
	blinks.Store(0)
	g.Ready(f.ID)
	h.until("bereit", func() bool { return h.State(true).Lobby[0].Stand == "bereit" })
	if blinks.Load() != 1 || g.State(true).Bereit != f.ID {
		t.Error("niemand merkt es", blinks.Load())
	}
	if err := h.Start(); err != nil {
		t.Fatal(err)
	}
	g.until("fährt los", func() bool {
		raw, _ := os.ReadFile(links)
		return strings.Contains(string(raw), "acmanager://race/config")
	})
	if x := g.State(true); x.Bereit != "" || x.Stay != "" || x.Folge != nil || !x.Friends[0].Online {
		t.Errorf("%q %q %+v", x.Bereit, x.Stay, x.Folge)
	}
	h.until("losgefahren", func() bool { return h.State(true).Lobby[0].Stand == "faehrt" })
	g.mu.Lock()
	g.launched = time.Time{}
	g.mu.Unlock()
	h.until("wieder da", func() bool { return h.State(true).Lobby[0].Stand == "da" })
	h.Call()
	g.until("hört den Ruf", func() bool { return friend().Called > 0 })
	h.Stop()
	g.until("Server aus", func() bool { f := friend(); return f.Raum != nil && f.Raum.Server == "aus" && !f.Online })
	// Der Gast macht selbst einen Server auf, mit denselben Ports.
	p := h.store.get().Settings
	g.store.edit(func(c *Config) { c.Settings.Port, c.Settings.HTTPPort = p.Port, p.HTTPPort })
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	g.until("eigener Server", g.alive)
	if a := g.State(true).Active; a.Port != p.Port || a.HTTPPort != p.HTTPPort {
		t.Error("der eigene Launcher hielt die Ports fest:", a.Port, a.HTTPPort)
	}
	// Nicht mehr sichtbar sein: Der Gast fliegt raus.
	h.store.edit(func(c *Config) { c.Lobby = false })
	h.until("Tür zu", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.dir.end != nil })
}
