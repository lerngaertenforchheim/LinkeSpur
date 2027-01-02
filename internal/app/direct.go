package app

import (
	"context"
	"time"

	"linkespur/internal/tunnel"
)

// Direkte Verbindungen zwischen Launchern. Damit kommen Freunde auch rein,
// wenn der Router keine Portfreigabe zulässt.

type gate struct { // Gastgeber
	host  *tunnel.Host
	code  string
	ports [2]int
	stop  context.CancelFunc
	end   *time.Timer
}

type link struct { // Gast, eine Verbindung je Code
	c     *tunnel.Client
	busy  bool
	stop  context.CancelFunc // bricht den laufenden Versuch ab
	again bool               // und fängt gleich noch einmal an
	err   string
	fails int
	next  time.Time

	draht         // zum Launcher des Hosts
	room    *Raum // was er zuletzt gesagt hat
	old     bool  // sein Launcher kennt noch keine Lobby
	called  time.Time
	loading int // so viele Downloads laufen gerade über diese Verbindung
}

// Direct sagt der Oberfläche, wie es um die direkte Verbindung steht.
type Direct struct {
	Ready bool   `json:"ready"`
	Peers int    `json:"peers"`
	Error string `json:"error"`
}

// Code ist deine Einladung. Sie bleibt immer dieselbe.
func (a *App) Code() (code string) {
	a.store.edit(func(c *Config) {
		if c.Invite == "" {
			c.Invite = tunnel.NewCode()
		}
		code = c.Invite
	})
	return code
}

// openDirect macht den Launcher für Freunde erreichbar. door lässt sie auch zum
// Server durch.
func (a *App) openDirect(game, web int, door bool) {
	code := a.Code()
	ports := [2]int{game, web}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dir.end != nil {
		a.dir.end.Stop()
		a.dir.end = nil
	}
	if a.dir.host != nil && a.dir.ports == ports {
		if door {
			a.dir.host.Door(true)
		}
		return
	}
	if a.dir.stop != nil {
		a.dir.stop()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.dir = gate{host: tunnel.Serve(ctx, code, game, web, a.welcome), code: code, ports: ports, stop: cancel}
	a.dir.host.Door(door)
}

// shutDoor lässt nach dem Ende des Servers niemanden mehr durch. Die
// Verbindungen selbst bleiben für die Lobby stehen.
func (a *App) shutDoor() {
	c := a.store.get()
	a.mu.Lock()
	if a.dir.host != nil {
		a.dir.host.Door(false)
	}
	a.mu.Unlock()
	if !c.Lobby || !c.Settings.Direct {
		a.closeDirectLater()
	}
}

// closeDirectLater lässt die Verbindungen kurz stehen, damit ein Neustart
// (anderes Auto, andere Map) niemanden rauswirft.
func (a *App) closeDirectLater() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dir.host == nil || a.dir.end != nil {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(90*time.Second, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.dir.end == t {
			a.dir.stop()
			a.dir = gate{}
		}
	})
	a.dir.end = t
}

// reach gibt die Adresse, unter der der Server eines Freundes erreichbar ist.
// Solange eine direkte Verbindung noch fehlt, steht in note, woran es liegt.
func (a *App) reach(f Friend) (out Friend, note string) {
	if f.Code == "" {
		return f, ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.links[f.Code]
	if l == nil {
		l = &link{}
		a.links[f.Code] = l
	}
	if l.c != nil {
		select {
		case <-l.c.Done():
			l.c, l.next = nil, time.Time{}
		default:
			if l.room == nil && !l.old {
				return f, "Verbinde direkt …"
			}
			if l.room != nil && l.room.Server != "laeuft" {
				if l.room.Server == "startet" {
					return f, "Der Server startet gerade."
				}
				if l.loading == 0 { // beim Laden liefert sein Launcher noch weiter
					l.c.Shut()
				}
				return f, "Der Server ist aus."
			}
			host, port, err := l.c.Open(a.sess != nil)
			if err != nil {
				return f, err.Error()
			}
			f.Host, f.Port = host, port
			return f, ""
		}
	}
	if !l.busy && time.Now().After(l.next) {
		l.busy = true
		go a.dial(f.Code, l)
	}
	if l.busy && l.err == "" {
		return f, "Verbinde direkt …"
	}
	return f, l.err
}

func (a *App) dial(code string, l *link) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	a.mu.Lock()
	l.stop, l.again = cancel, false
	a.mu.Unlock()
	c, err := tunnel.Dial(ctx, code)
	cancel()
	a.mu.Lock()
	gone := a.links[code] != l
	if l.again && err != nil && !gone {
		a.mu.Unlock()
		a.dial(code, l)
		return
	}
	l.busy = false
	if err != nil {
		l.err = err.Error()
		// Immer seltener versuchen, der Vermittlungsdienst zählt die Anfragen.
		l.next = time.Now().Add(min(30*time.Second<<min(l.fails, 5), 10*time.Minute))
		l.fails++
	} else {
		l.c, l.err, l.fails, l.room, l.old = c, "", 0, nil, false
	}
	a.mu.Unlock()
	switch {
	case gone && c != nil:
		c.Close()
	case c != nil:
		go a.attend(l, c)
		fallthrough
	default:
		a.refreshFriends()
	}
}

// listen wartet auf Freunde, deren Launcher gerade aufgeht.
func (a *App) listen() {
	var codes []string
	for _, f := range a.store.get().Friends {
		if f.Code != "" {
			codes = append(codes, f.Code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	if a.wake != nil {
		a.wake()
	}
	a.wake = cancel
	a.mu.Unlock()
	tunnel.Wake(ctx, codes, func(code string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		l := a.links[code]
		if l == nil {
			l = &link{}
			a.links[code] = l
		}
		l.err, l.fails = "", 0
		if l.busy { // fragt gerade jemanden, der es noch nicht hören konnte
			if l.again = true; l.stop != nil {
				l.stop()
			}
		} else if l.c == nil {
			l.busy = true
			go a.dial(code, l)
		}
	})
}

// hold hält die Ports zu einem Host offen, solange von dort geladen wird. Auch
// wenn sein Server gerade aus ist, liefert sein Launcher die Mods noch zu Ende.
func (a *App) hold(code string) (release func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	l := a.links[code]
	if l == nil {
		return func() {}
	}
	l.loading++
	if l.c != nil {
		l.c.Open(a.sess != nil)
	}
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		l.loading--
	}
}

// freeLinks gibt vor dem Start des eigenen Servers die Ports frei, auf denen
// hier die Server der Freunde zu erreichen sind.
func (a *App) freeLinks() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, l := range a.links {
		if l.c != nil && !a.game.Running {
			l.c.Shut()
		}
	}
}

// Retry versucht die Verbindung zu einem Freund sofort noch einmal.
func (a *App) Retry(id string) {
	for _, f := range a.store.get().Friends {
		if f.ID == id {
			a.mu.Lock()
			if l := a.links[f.Code]; l != nil {
				l.next, l.err = time.Time{}, ""
			}
			a.mu.Unlock()
		}
	}
	go a.refreshFriends()
}

func (a *App) unlink(code string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if l := a.links[code]; l != nil && l.c != nil {
		l.c.Close()
	}
	delete(a.links, code)
}
