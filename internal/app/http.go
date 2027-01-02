package app

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/grafik"
	"linkespur/internal/mods"
	"linkespur/internal/netz"
	"linkespur/internal/server"
	"linkespur/internal/spiel"
)

//go:embed web
var webFiles embed.FS

// Serve startet die Oberfläche, nur für diesen Rechner erreichbar. Zurück
// kommt die Adresse mit einem Schlüssel, ohne den niemand etwas auslösen kann.
func (a *App) Serve(port int) (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return "", err
	}
	b := make([]byte, 18)
	rand.Read(b)
	token := hex.EncodeToString(b)
	host := l.Addr().String()
	a.proc.Proxy = "http://" + host
	mux := a.routes()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Fremde Webseiten im Browser dürfen den Launcher nicht bedienen.
		if r.Host != host {
			http.Error(w, "falscher Host", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		if t := r.URL.Query().Get("t"); r.URL.Path == "/" && same(t, token) {
			http.SetCookie(w, &http.Cookie{Name: "ls", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie("ls")
		if err != nil || !same(c.Value, token) {
			http.Error(w, "Bitte über den Launcher öffnen.", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet {
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+host {
				http.Error(w, "fremde Seite", http.StatusForbidden)
				return
			}
			if a.geht() {
				reply(w, nil, errors.New("Der Launcher startet gerade neu."))
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
	go http.Serve(l, h)
	return "http://" + host + "/?t=" + token, nil
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		v = map[string]string{"error": err.Error()}
	} else if v == nil {
		v = map[string]bool{"ok": true}
	}
	json.NewEncoder(w).Encode(v)
}

func post[T any](f func(T) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "nur POST", http.StatusMethodNotAllowed)
			return
		}
		var v T
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&v); err != nil {
			reply(w, nil, errors.New("Ungültige Anfrage."))
			return
		}
		out, err := f(v)
		reply(w, out, err)
	}
}

type empty struct{}

func (a *App) routes() *http.ServeMux {
	m := http.NewServeMux()
	web, _ := fs.Sub(webFiles, "web")
	files := http.FileServer(http.FS(web))
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/fonts/") {
			w.Header().Set("Cache-Control", "max-age=86400")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
		files.ServeHTTP(w, r)
	})
	m.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		a.oben.Do(a.wach)
		reply(w, a.State(!r.URL.Query().Has("bg")), nil)
	})
	m.HandleFunc("/api/neu/suchen", post(func(empty) (any, error) { return nil, a.Suchen() }))
	m.HandleFunc("/api/neu/los", post(func(empty) (any, error) { return nil, a.Updaten() }))
	m.HandleFunc("/api/neu/stopp", post(func(empty) (any, error) { a.Abbrechen(); return nil, nil }))
	m.HandleFunc("/api/neu/zurueck", post(func(empty) (any, error) { return nil, a.Zurueck() }))
	m.HandleFunc("/api/neu/gelesen", post(func(empty) (any, error) { a.Gelesen(); return nil, nil }))
	m.HandleFunc("/api/neu/an", post(func(v struct{ On bool }) (any, error) {
		a.store.edit(func(c *Config) { c.Updates = v.On })
		return nil, nil
	}))
	m.HandleFunc("GET /api/katalog/{kind}", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.shop.List(r.Context(), r.PathValue("kind"))
		reply(w, v, err)
	})
	m.HandleFunc("GET /api/katalog/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.shop.Info(r.Context(), r.PathValue("kind"), r.PathValue("id"))
		reply(w, v, err)
	})
	m.HandleFunc("POST /api/katalog/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Order(r.Context(), r.PathValue("kind"), r.PathValue("id"))
		reply(w, v, err)
	})
	m.HandleFunc("GET /api/info/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v, err := a.info(r.PathValue("kind"), r.PathValue("id"), q.Get("layout"), q.Get("x"))
		reply(w, v, err)
	})
	m.HandleFunc("GET /api/library", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		lib := a.lib
		a.mu.Unlock()
		if lib == nil {
			lib = &game.Library{Cars: []game.Car{}, Tracks: []game.Track{}}
		}
		reply(w, lib, nil)
	})
	m.HandleFunc("GET /api/log", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("after"))
		reply(w, a.proc.Log(n), nil)
	})
	m.HandleFunc("GET /api/sites", func(w http.ResponseWriter, r *http.Request) { reply(w, Sites, nil) })
	m.HandleFunc("GET /img/{kind}/{id}", a.image)
	m.HandleFunc("GET /img/shot", a.shot)
	m.HandleFunc("GET /api/grafik", func(w http.ResponseWriter, r *http.Request) { reply(w, a.Bild(), nil) })
	m.HandleFunc("POST /api/grafik", post(func(w grafik.Wahl) (any, error) { return a.Paint(w) }))
	m.HandleFunc("POST /api/grafik/himmel", post(func(empty) (any, error) { return a.NewSky() }))
	m.HandleFunc("POST /api/grafik/dlss", post(func(v struct {
		Pick bool `json:"pick"`
	}) (any, error) {
		return a.FindDLSS(v.Pick)
	}))
	m.HandleFunc("POST /api/grafik/dlss/datei", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.DLSSDatei(r.Body)
		reply(w, v, err)
	})
	m.HandleFunc("GET /api/laune", func(w http.ResponseWriter, r *http.Request) { reply(w, a.Moods(), nil) })
	m.HandleFunc("POST /api/locks", post(func(empty) (any, error) { return a.Locks(), nil }))
	m.HandleFunc("POST /api/laune", post(func(v struct{ ID string }) (any, error) { return a.Mood(v.ID) }))
	m.HandleFunc("POST /api/csp", post(func(v struct{ Version string }) (any, error) { return nil, a.Patch(v.Version) }))
	m.HandleFunc("POST /api/csp/zurueck", post(func(empty) (any, error) { return nil, a.PatchBack() }))

	m.HandleFunc("/api/settings", post(func(s server.Settings) (any, error) {
		s.Normalize()
		a.store.edit(func(c *Config) { c.Settings = s })
		a.mu.Lock()
		lib := a.lib
		a.mu.Unlock()
		return map[string]any{"settings": s, "plan": server.MakePlan(s, lib)}, nil
	}))
	m.HandleFunc("/api/start", post(func(empty) (any, error) { return nil, a.Start() }))
	m.HandleFunc("/api/stop", post(func(empty) (any, error) { a.Stop(); return nil, nil }))
	m.HandleFunc("/api/switch", post(func(v struct{ Track, Layout string }) (any, error) { return nil, a.Switch(v.Track, v.Layout) }))
	m.HandleFunc("/api/switch/cancel", post(func(empty) (any, error) { a.CancelSwitch(); return nil, nil }))
	m.HandleFunc("/api/firewall", post(func(empty) (any, error) { return nil, a.OpenWall() }))
	m.HandleFunc("/api/renew", post(func(empty) (any, error) { return nil, a.Renew() }))
	m.HandleFunc("/api/revert", post(func(empty) (any, error) { a.Revert(); return nil, nil }))
	m.HandleFunc("/api/stay", post(func(empty) (any, error) { a.Stay(); return nil, nil }))
	m.HandleFunc("GET /api/raenge", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"namen": server.Rangnamen, "stufen": server.Raenge, "ich": game.SteamName()}, nil)
	})
	m.HandleFunc("GET /api/tafel", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Boards(r, r.URL.Query().Get("friend"))
		reply(w, v, err)
	})
	m.HandleFunc("/api/tafel/drop", post(func(v struct{ Track, Layout string }) (any, error) { a.DropBoard(v.Track, v.Layout); return nil, nil }))
	m.HandleFunc("/api/command", post(func(v struct{ Kind, Value string }) (any, error) { return nil, a.Command(v.Kind, v.Value) }))
	m.HandleFunc("/api/root", post(func(v struct{ Path string }) (any, error) {
		p := strings.Trim(strings.TrimSpace(v.Path), `"`)
		if p == "" {
			if p = pickFolder("Wo liegt Assetto Corsa? (Ordner „assettocorsa“)"); p == "" {
				return nil, nil
			}
		}
		// Auch ein Unterordner oder die Exe selbst ist in Ordnung.
		for i := 0; i < 4; i++ {
			if a.setRoot(p) {
				return nil, nil
			}
			p = filepath.Dir(p)
		}
		return nil, errors.New("Dort liegt kein Assetto Corsa. Gesucht ist der Ordner „assettocorsa“ mit „content“ darin.")
	}))
	m.HandleFunc("/api/rescan", post(func(empty) (any, error) { a.Rescan(); return nil, nil }))
	m.HandleFunc("/api/auto", post(func(v struct{ On bool }) (any, error) {
		a.store.edit(func(c *Config) { c.AutoInstall = v.On })
		return nil, nil
	}))

	m.HandleFunc("/api/friends/add", post(func(v struct{ Text, Name string }) (any, error) { return a.AddFriend(v.Text, v.Name) }))
	m.HandleFunc("/api/friends/edit", post(func(v struct {
		ID             string
		Name, Password *string
		Remove         bool
	}) (any, error) {
		a.EditFriend(v.ID, v.Name, v.Password, v.Remove)
		return nil, nil
	}))
	m.HandleFunc("/api/bereit", post(func(v struct{ ID string }) (any, error) { a.Ready(v.ID); return nil, nil }))
	m.HandleFunc("/api/code", post(func(empty) (any, error) {
		return map[string]string{"text": "Komm in meine Lobby. In „Linke Spur“ unter „Fahren“, „Freunde“ einfügen: " + a.Code()}, nil
	}))
	m.HandleFunc("/api/discord", post(func(v struct{ URL string }) (any, error) { return nil, a.SetDiscord(v.URL) }))
	m.HandleFunc("/api/rufen", post(func(empty) (any, error) { a.Call(); return nil, nil }))
	m.HandleFunc("/api/lobby", post(func(v struct{ On bool }) (any, error) {
		a.store.edit(func(c *Config) { c.Lobby = v.On })
		return nil, nil
	}))
	m.HandleFunc("/api/friends/retry", post(func(v struct{ ID string }) (any, error) { a.Retry(v.ID); return nil, nil }))
	m.HandleFunc("/api/friends/load", post(func(v struct{ ID string }) (any, error) { return nil, a.Load(v.ID) }))
	m.HandleFunc("/api/friends/car", post(func(v struct{ ID, Car string }) (any, error) {
		a.store.edit(func(c *Config) {
			for i := range c.Friends {
				if c.Friends[i].ID == v.ID && game.ValidID(v.Car) {
					c.Friends[i].Car = v.Car
				}
			}
		})
		return nil, nil
	}))
	m.HandleFunc("/api/join", post(func(z Ziel) (any, error) {
		if q := a.optikFrage(z); q != nil {
			return struct {
				Frage *Optikfrage `json:"frage"`
			}{q}, nil
		}
		if err := a.optikWahl(z); err != nil {
			return nil, err
		}
		err := a.Join(z)
		a.mu.Lock()
		defer a.mu.Unlock()
		return struct {
			Coming bool `json:"coming"`
		}{!a.launched.IsZero()}, err
	}))
	m.HandleFunc("/api/game/quit", post(func(empty) (any, error) { return nil, spiel.Quit() }))
	m.HandleFunc("/api/driver", post(func(d Driver) (any, error) {
		d.normalize()
		a.store.edit(func(c *Config) { c.Driver = d })
		return d, nil
	}))
	m.HandleFunc("GET /api/doctor", func(w http.ResponseWriter, r *http.Request) { reply(w, a.Doctor(r.URL.Query().Get("x")), nil) })

	m.HandleFunc("GET /api/ports", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("extra"))
		reply(w, a.Ports(n), nil)
	})
	m.HandleFunc("/api/ports/free", post(func(v struct{ Port, PID int }) (any, error) { return nil, a.FreePort(v.Port, v.PID) }))
	m.HandleFunc("/api/ports/next", post(func(v struct{ Which string }) (any, error) { return a.NextPort(v.Which) }))

	m.HandleFunc("/api/import/pick", post(func(v struct{ What string }) (any, error) { return nil, a.PickMods(v.What) }))
	m.HandleFunc("GET /api/import/offers", func(w http.ResponseWriter, r *http.Request) { reply(w, a.mods.Offers(), nil) })
	m.HandleFunc("/api/import/run", post(func(v struct{ Pick map[int][]string }) (any, error) {
		if len(v.Pick) == 0 {
			return nil, errors.New("Kreuz mindestens einen Mod an.")
		}
		for id, keys := range v.Pick {
			if err := a.mods.Choose(id, keys); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}))
	m.HandleFunc("/api/ask", post(func(v struct{ When string }) (any, error) {
		if !slices.Contains([]string{"immer", "mehrere", "nie"}, v.When) {
			return nil, errors.New("Unbekannte Auswahl.")
		}
		a.store.edit(func(c *Config) { c.Ask = v.When })
		return nil, nil
	}))

	m.HandleFunc("GET /api/presets", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		lib, root := a.lib, a.root
		a.mu.Unlock()
		reply(w, server.Presets(root, lib), nil)
	})
	m.HandleFunc("/api/presets/read", post(func(v struct{ Path, Text string }) (any, error) {
		p, path, err := a.preset(v.Path, v.Text)
		if err != nil || path == "" {
			return nil, err
		}
		return map[string]any{"path": path, "name": p.Name, "parts": p.Parts}, nil
	}))
	m.HandleFunc("/api/presets/apply", post(func(v struct {
		Path  string
		Parts []string
	}) (any, error) {
		if len(v.Parts) == 0 {
			return nil, errors.New("Kreuz mindestens einen Teil an.")
		}
		p, _, err := a.preset(v.Path, "")
		if err != nil {
			return nil, err
		}
		a.store.edit(func(c *Config) { p.Apply(&c.Settings, v.Parts) })
		return nil, nil
	}))
	m.HandleFunc("/api/profiles/save", post(func(v struct{ Name string }) (any, error) { return nil, a.SaveProfile(v.Name) }))
	m.HandleFunc("/api/profiles/load", post(func(v struct{ Name string }) (any, error) { return nil, a.LoadProfile(v.Name) }))
	m.HandleFunc("/api/profiles/drop", post(func(v struct{ Name string }) (any, error) { a.DropProfile(v.Name); return nil, nil }))
	m.HandleFunc("/api/profiles/share", post(func(v struct{ Name string }) (any, error) { return map[string]string{"text": a.ShareText(v.Name)}, nil }))
	m.HandleFunc("/api/profiles/reset", post(func(empty) (any, error) { a.ResetSettings(); return nil, nil }))

	m.HandleFunc("/api/open", post(func(v struct{ What, Kind, Query string }) (any, error) {
		switch v.What {
		case "search":
			u := searchURL(v.Query, v.Kind)
			if u == "" {
				return nil, errors.New("Wonach soll gesucht werden?")
			}
			return nil, a.browse(u)
		case "downloads":
			return nil, a.open(mods.DownloadsDir())
		case "backups":
			a.mu.Lock()
			p := filepath.Join(a.root, ".linkespur", "sicherung")
			a.mu.Unlock()
			os.MkdirAll(p, 0o755)
			return nil, a.open(p)
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(v.What, "lock:")); err == nil {
			a.mu.Lock()
			l := a.locks
			a.mu.Unlock()
			if n < 0 || n >= len(l) {
				return nil, errors.New("Der Ordner ist inzwischen frei.")
			}
			return nil, a.open(l[n].Path)
		}
		if id, ok := strings.CutPrefix(v.What, "tipp:"); ok {
			return nil, a.openTipp(id)
		}
		if u := links[v.What]; u != "" {
			return nil, a.open(u)
		}
		if u := pages[v.What]; u != "" {
			return nil, a.browse(u)
		}
		if u := siteURL(v.What, v.Kind); u != "" {
			return nil, a.browse(u)
		}
		return nil, errors.New("Unbekannter Link.")
	}))
	m.HandleFunc("/api/mods/url", post(func(v struct{ URL string }) (any, error) { return nil, a.mods.AddURL(v.URL, server.Download) }))
	m.HandleFunc("/api/mods/replace", post(func(v struct{ ID int }) (any, error) { return nil, a.mods.Replace(v.ID) }))
	m.HandleFunc("/api/mods/dismiss", post(func(v struct{ ID int }) (any, error) { a.mods.Dismiss(v.ID); return nil, nil }))
	m.HandleFunc("/api/mods/spline", post(func(v struct{ Track, Layout string }) (any, error) {
		err := mods.AssignSpline(a.splines, v.Track, v.Layout)
		if err != nil {
			return nil, errors.New(sentence(err.Error()))
		}
		a.Rescan()
		return nil, nil
	}))
	m.HandleFunc("/api/line", post(func(v struct {
		Track, Layout string
		Drop          bool
	}) (any, error) {
		if v.Drop {
			return nil, a.DropLine(v.Track, v.Layout)
		}
		return nil, a.FetchLine(v.Track, v.Layout)
	}))
	m.HandleFunc("POST /api/mods/upload", func(w http.ResponseWriter, r *http.Request) {
		err := a.mods.Save(r.URL.Query().Get("name"), r.Body)
		if err != nil {
			err = errors.New(sentence(err.Error()))
		}
		reply(w, nil, err)
	})
	return m
}

// info liefert das Datenblatt eines installierten Autos oder einer Map.
func (a *App) info(kind, id, layout, now string) (any, error) {
	a.mu.Lock()
	lib, root, build := a.lib, a.root, a.setup.CSPBuild
	a.mu.Unlock()
	if lib != nil {
		if c := lib.Car(id); c != nil && kind == "car" {
			return struct {
				game.Info
				Notes []game.Note `json:"notes"`
			}{game.CarInfo(root, c), a.carNotes(root, id, build, now)}, nil
		}
		if t := lib.Track(id); t != nil && kind == "track" {
			if l := t.Layout(layout); l != nil {
				return game.TrackInfo(root, t, l), nil
			}
		}
	}
	return nil, errors.New("Dazu gibt es keine Angaben.")
}

func (a *App) image(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	lib, root := a.lib, a.root
	a.mu.Unlock()
	id, file := r.PathValue("id"), ""
	if kind, ok := strings.CutPrefix(r.PathValue("kind"), "shop-"); ok {
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		a.thumb(w, r, "shop|"+kind+"|"+id+"|"+strconv.Itoa(n), plain, func(ctx context.Context) ([]byte, error) { return a.shop.Picture(ctx, kind, id, n) })
		return
	}
	if lib != nil {
		switch kind := r.PathValue("kind"); kind {
		case "car":
			if c := lib.Car(id); c != nil {
				file = c.Preview
				if s := r.URL.Query().Get("skin"); s != "" && slices.Contains(c.Skins, s) {
					file = filepath.Join(root, "content", "cars", c.ID, "skins", s, "preview.jpg")
				}
			}
		case "track", "map":
			if t := lib.Track(id); t != nil {
				if l := t.Layout(r.URL.Query().Get("layout")); l != nil {
					file = l.Preview
					if kind == "map" {
						file = l.Outline
					}
				}
			}
		}
	}
	if file == "" {
		http.NotFound(w, r)
		return
	}
	if r.PathValue("kind") == "map" { // Umriss mit Transparenz, klein genug
		w.Header().Set("Cache-Control", "max-age=3600")
		http.ServeFile(w, r, file)
		return
	}
	// Autos bleiben wie im Spiel, auf Schwarz. Das künstliche Studio (studio.go)
	// lief bei dunklem Lack ins Auto, das sah halb geladen aus.
	a.thumb(w, r, fileKey(file), plain, func(context.Context) ([]byte, error) { return os.ReadFile(file) })
}

// State beschreibt alles, was die Oberfläche zeigt. watched ist falsch, wenn
// das Fenster nur im Hintergrund liegt.
func (a *App) State(watched bool) State {
	c := a.store.get()
	st, msg, since := a.proc.State()
	view := a.mods.View()
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.sess == nil && (st == server.Running || st == server.Starting), a.sess != nil && a.sess.ctx.Err() != nil:
		st = server.Stopping // der Server hört gerade auf
	case a.sess != nil && (st == server.Failed || st == server.Stopped || st == server.Stopping):
		st, msg = server.Preparing, "" // abgestürzt oder Map-Wechsel, die Wacht startet ihn neu
	}
	if watched {
		if time.Since(a.seen) > 5*time.Second {
			go a.refreshFriends()
		}
		a.seen = time.Now()
	}
	s := State{
		Setup: a.setup, Locks: a.locks, LibN: a.libN, Scanning: a.scanning, Status: st, Error: msg, Step: a.step, Settings: c.Settings,
		Plan: server.MakePlan(c.Settings, a.lib), Live: a.live, Notice: a.notice, Net: a.report, Wall: a.wall, Invites: []Invite{},
		Friends: a.friendList(c), Mods: view, Auto: c.AutoInstall, Folder: mods.DownloadsDir(),
		Server: server.Installed(filepath.Join(a.data, "server")), Version: Version,
		Lobby: []Mensch{}, Open: c.Lobby, Discord: c.Discord != "", Bereit: a.bereit, Neu: a.neu,
		Sharing: a.rest != nil && a.rest.busy(), Game: a.game, Blocked: append([]Port{}, a.blocked...), Driver: c.Driver, Profiles: []string{}, Ask: c.Ask, Fetch: a.fetch,
	}
	s.Neu.An = c.Updates
	for _, p := range c.Profiles {
		s.Profiles = append(s.Profiles, p.Name)
	}
	for _, e := range []string{".ai", ".aip"} {
		if _, err := os.Stat(filepath.Join(a.splines, "_offen"+e)); err == nil {
			s.Loose = true
		}
	}
	for _, g := range a.guests {
		s.Lobby = append(s.Lobby, g.Mensch)
	}
	if h := a.dir.host; h != nil {
		s.Direct.Ready, s.Direct.Peers, s.Direct.Error = h.Status()
	}
	s.Events, s.Folge, s.Stay, s.Crash, s.Maps, s.Votes = append([]Ereignis{}, a.events...), a.folge, a.stay, a.crash, []server.Wahl{}, map[int]int{}
	track, layout := c.Settings.Track, c.Settings.Layout
	if x := a.sess; x != nil {
		active := x.settings
		s.Active, track, layout = &active, active.Track, active.Layout
		s.Since = since.Unix()
		if x.soon != nil {
			soon := *x.soon
			s.Soon = &soon
		}
		s.Maps = append(s.Maps, x.maps...)
		for _, n := range x.votes {
			s.Votes[n]++
		}
		s.Changed = !c.Settings.Same(x.wish)
		if st == server.Running {
			s.Invites = a.invites(active)
		}
	}
	s.Boards = c.Boards.at(track, layout, 20)
	return s
}

// invites baut für jede Adresse dieses Rechners eine fertige Einladung. Die
// Adresse, die am ehesten klappt, steht vorn.
func (a *App) invites(s server.Settings) []Invite {
	var addrs []netz.Addr
	pub := netz.Addr{IP: a.report.Public, Kind: "internet", Name: "Internet"}
	usable := pub.IP != "" && a.report.State != "shared"
	if usable {
		addrs = append(addrs, pub)
	}
	list := netz.Local()
	for _, k := range []string{"vpn", "lan"} {
		for _, x := range list {
			if x.Kind == k {
				addrs = append(addrs, x)
			}
		}
	}
	mapName := s.Track
	if a.lib != nil {
		if t := a.lib.Track(s.Track); t != nil {
			mapName = t.Name
		}
	}
	out := []Invite{}
	if a.dir.host != nil {
		text := fmt.Sprintf("%s ist online! Map: %s\nIm Launcher unter „Fahren“, „Freunde“ einfügen: %s", s.Name, mapName, a.dir.code)
		if s.Password != "" {
			text += "\nPasswort: " + s.Password
		}
		out = append(out, Invite{netz.Addr{Kind: "direct", Name: "Direkt"}, a.dir.code, text})
	}
	for _, x := range addrs {
		code, err := netz.Code(x.IP, s.HTTPPort)
		if err != nil {
			continue
		}
		text := fmt.Sprintf("%s ist online! Map: %s\nCode für den Launcher: %s", s.Name, mapName, code)
		if s.Password != "" {
			text += "\nPasswort: " + s.Password
		}
		text += "\nOhne Launcher: " + netz.WebLink(x.IP, s.HTTPPort)
		out = append(out, Invite{x, code, text})
	}
	return out
}
