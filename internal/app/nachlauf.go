// Nach dem Stoppen liefert der Launcher die Mod-Pakete selbst weiter, auf
// demselben Port. Der Spielserver, der sie sonst verschickt, ist dann schon
// beendet. So bricht bei Freunden kein Download ab, nur weil der Host den
// Server schließt.
package app

import (
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/hex"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"linkespur/internal/server"
)

// So lange ohne Anfrage, dann ist Schluss. Freunde melden sich nach einem
// Abbruch innerhalb von Sekunden wieder.
var lull = 90 * time.Second

type nachlauf struct {
	port   net.Listener
	web    *http.Server
	end    chan struct{}
	active atomic.Int32
	served atomic.Int32
	last   atomic.Int64 // Start oder Ende der letzten Anfrage, in Nanosekunden
}

// busy: Gerade lädt jemand, oder eben noch.
func (n *nachlauf) busy() bool {
	return n.active.Load() > 0 || n.served.Load() > 0 && time.Since(time.Unix(0, n.last.Load())) < 10*time.Second
}

// Sharing sagt, ob gerade ein Freund nach dem Stoppen noch Mods von dir lädt.
func (a *App) Sharing() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rest != nil && a.rest.busy()
}

// serveOn übernimmt den Port des gerade beendeten Servers. false heißt: Hier
// wird nichts mehr geliefert, Router und Tür können zu.
func (a *App) serveOn(s *session) bool {
	a.mu.Lock()
	old, up, packs, port, pass := a.rest != nil, s.routed[1] != 0, s.packs, s.settings.HTTPPort, s.settings.Password
	a.mu.Unlock()
	if old {
		return true // der von davor läuft noch
	}
	if !up || len(packs) == 0 {
		return false
	}
	n := &nachlauf{end: make(chan struct{})}
	if again(context.Background(), 5, func() (err error) {
		n.port, err = net.Listen("tcp", ":"+strconv.Itoa(port))
		return err
	}) != nil {
		return false
	}
	n.last.Store(time.Now().UnixNano())
	n.web = &http.Server{Handler: n.files(packs, pass), ReadHeaderTimeout: 10 * time.Second}
	a.mu.Lock()
	a.rest = n
	a.mu.Unlock()
	go n.web.Serve(n.port)
	go func() {
		for {
			select {
			case <-n.end:
				return
			case <-time.After(min(lull/4, time.Second)):
			}
			if n.active.Load() == 0 && time.Since(time.Unix(0, n.last.Load())) > lull {
				a.endRest(n)
				return
			}
		}
	}()
	return true
}

// endRest macht den Port wieder frei. Was dann noch lädt, wird getrennt und
// fängt beim Freund von selbst neu an. only nil: welcher auch immer läuft.
func (a *App) endRest(only *nachlauf) {
	a.restMu.Lock()
	defer a.restMu.Unlock()
	a.mu.Lock()
	n, next := a.rest, a.sess != nil && a.sess.ctx.Err() == nil
	if n == nil || only != nil && n != only {
		a.mu.Unlock()
		return
	}
	a.rest = nil
	a.mu.Unlock()
	close(n.end)
	n.port.Close()
	n.web.Close()
	if !next { // sonst gehören Router und Tür schon dem neuen Server
		a.fwd.Close()
		a.shutDoor()
	}
}

// files liefert die Pakete unter denselben Adressen und mit demselben Passwort
// wie der Spielserver, kann aber auch mitten in der Datei weitermachen.
func (n *nachlauf) files(packs []server.Paket, pass string) http.Handler {
	at := map[string]string{}
	for _, p := range packs {
		if p.Kind == "track" {
			at["/content/track"] = p.File
		} else {
			at["/content/car/"+p.ID] = p.File
		}
	}
	key := ""
	if pass != "" {
		h := sha1.Sum([]byte("tanidolizedhoatzin" + pass))
		key = hex.EncodeToString(h[:])
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file := at[r.URL.Path]
		if file == "" || r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		if key != "" && subtle.ConstantTimeCompare([]byte(strings.ToLower(r.URL.Query().Get("password"))), []byte(key)) != 1 {
			http.Error(w, "falsches Passwort", http.StatusUnauthorized)
			return
		}
		f, err := os.Open(file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.NotFound(w, r)
			return
		}
		n.active.Add(1)
		n.served.Add(1)
		defer func() {
			n.last.Store(time.Now().UnixNano())
			n.active.Add(-1)
		}()
		name := filepath.Base(file) // enthält eine Prüfsumme, gleicher Name heißt gleiche Datei
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("ETag", `"`+name+`"`)
		http.ServeContent(w, r, name, st.ModTime(), f)
	})
}
