package app

import (
	"encoding/json"
	"slices"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/neu"
	"linkespur/internal/server"
	"linkespur/internal/tunnel"
)

// Lobby: Wer den Code eines Freundes hat, ist mit dessen Launcher verbunden,
// auch wenn gerade kein Server läuft. „Bereit“ heißt: Sobald der Server da ist,
// lädt der Launcher, was fehlt, und fährt los.

// Blink macht in der Taskleiste auf den Launcher aufmerksam.
var Blink = func() {}

// Mensch ist jemand in der Lobby.
type Mensch struct {
	Name  string `json:"name"`
	Stand string `json:"stand"`         // da | bereit | laedt | faehrt | woanders
	Pct   int    `json:"pct,omitempty"` // so weit ist das Laden
	V     string `json:"v,omitempty"`   // Fassung seines Launchers
}

// Raum ist, was ein Host seinen Freunden sagt.
type Raum struct {
	Name   string   `json:"name"`
	Server string   `json:"server"` // aus | startet | laeuft
	Map    string   `json:"map"`
	Leute  []Mensch `json:"leute"`
	Ruf    int64    `json:"ruf"` // neue Nummer: Der Host ruft alle
	V      string   `json:"v,omitempty"`
}

// gast ist ein verbundener Freund, aus Sicht des Hosts.
type gast struct {
	Mensch
	draht
}

// draht schickt etwas nur, wenn es neu ist, und ab und zu trotzdem.
type draht struct {
	ch   tunnel.Kanal
	last string
	at   time.Time
}

func (d *draht) send(v any) {
	if raw, _ := json.Marshal(v); d.ch != nil && (string(raw) != d.last || time.Since(d.at) > 20*time.Second) {
		d.last, d.at = string(raw), time.Now()
		d.ch.Write(raw)
	}
}

// hear liest mit, bis die Verbindung weg ist.
func hear[T any](ch tunnel.Kanal, got func(T)) {
	defer ch.Close()
	b := make([]byte, 64<<10)
	for {
		n, err := ch.Read(b)
		if err != nil {
			return
		}
		var v T
		if json.Unmarshal(b[:n], &v) == nil {
			got(v)
		}
	}
}

// clean lässt von außen nur durch, was in die Oberfläche passt.
func (m Mensch) clean() Mensch {
	if m.Name = clip(oneLine(m.Name)); m.Name == "" {
		m.Name = "Freund"
	}
	if !slices.Contains([]string{"bereit", "laedt", "faehrt", "woanders"}, m.Stand) {
		m.Stand = "da"
	}
	m.Pct = max(0, min(100, m.Pct))
	if !neu.Gueltig(m.V) {
		m.V = ""
	}
	return m
}

// welcome kümmert sich um einen Freund, bis er weg ist.
func (a *App) welcome(ch tunnel.Kanal) {
	g := &gast{Mensch{}.clean(), draht{ch: ch}}
	a.mu.Lock()
	a.guests = append(a.guests, g)
	a.mu.Unlock()
	hear(ch, func(m Mensch) {
		m = m.clean()
		a.hoert(m.V)
		a.mu.Lock()
		waits := m.Stand == "bereit" && g.Stand != "bereit" && a.sess == nil
		g.Mensch = m
		a.mu.Unlock()
		if waits {
			Blink()
		}
	})
	a.mu.Lock()
	a.guests = slices.DeleteFunc(a.guests, func(x *gast) bool { return x == g })
	a.mu.Unlock()
}

// attend hört einem Host zu, solange die Verbindung steht.
func (a *App) attend(l *link, c *tunnel.Client) {
	select {
	case ch := <-c.Lobby:
		a.mu.Lock()
		l.draht = draht{ch: ch}
		a.mu.Unlock()
		hear(ch, func(r Raum) {
			r.Name, r.Map = clip(oneLine(r.Name)), clip(oneLine(r.Map))
			r.Leute = append([]Mensch{}, r.Leute[:min(len(r.Leute), 30)]...)
			for i := range r.Leute {
				r.Leute[i] = r.Leute[i].clean()
			}
			a.mu.Lock()
			old := l.room
			l.room = &r
			calls := old != nil && old.Ruf != r.Ruf && !a.game.Running
			if calls {
				l.called = time.Now()
			}
			a.mu.Unlock()
			if old == nil || old.Server != r.Server {
				go a.refreshFriends()
			}
			if calls {
				Blink()
			}
			a.hoert(r.V)
		})
	case <-c.Done():
	case <-time.After(8 * time.Second):
	}
	a.mu.Lock() // ältere Launcher legen hier gleich wieder auf
	l.draht, l.room, l.old = draht{}, nil, true
	a.mu.Unlock()
	a.refreshFriends()
}

var beat = time.Second

// hall hält die Tür für Freunde auf und sagt ihnen, was sich geändert hat.
func (a *App) hall() {
	for ; ; time.Sleep(beat) {
		c := a.store.get()
		a.mu.Lock()
		on, open, idle := c.Invite != "" && c.Lobby && c.Settings.Direct, a.dir.host != nil, a.sess == nil
		a.mu.Unlock()
		if on && !open {
			a.openDirect(c.Settings.Port, c.Settings.HTTPPort, false)
		} else if !on && open && idle {
			a.closeDirectLater()
		}
		a.greetings(c)
		if id := a.ready(c); id != "" {
			go a.hop(id)
		}
	}
}

func (a *App) greetings(c Config) {
	st, _, _ := a.proc.State()
	jobs := a.mods.View().Jobs
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.nameAt) > time.Minute {
		a.name, a.nameAt = game.SteamName(), time.Now()
	}
	r := Raum{Name: a.name, Server: "aus", Ruf: a.ruf, V: Version}
	track, layout := c.Settings.Track, c.Settings.Layout
	if a.sess != nil && a.sess.ctx.Err() == nil {
		if r.Server = "startet"; st == server.Running {
			r.Server = "laeuft"
		}
		track, layout = a.sess.settings.Track, a.sess.settings.Layout
	}
	if a.lib != nil {
		if t := a.lib.Track(track); t != nil {
			if r.Map = t.Name; t.Layout(layout) != nil && t.Layout(layout).Name != "" {
				r.Map = t.Layout(layout).Name
			}
		}
	}
	for _, g := range a.guests {
		r.Leute = []Mensch{}
		for _, x := range a.guests {
			if x != g {
				r.Leute = append(r.Leute, x.Mensch)
			}
		}
		g.send(r)
	}
	var done, total int64
	for _, j := range jobs {
		if j.State == "loading" || j.State == "queued" || j.State == "working" {
			done, total = done+j.Done, total+max(j.Total, 1)
		}
	}
	for _, f := range c.Friends {
		l := a.links[f.Code]
		if f.Code == "" || l == nil {
			continue
		}
		m := Mensch{Name: a.name, Stand: "da", V: Version}
		switch {
		case a.game.Running || a.game.Coming:
			if m.Stand = "woanders"; a.at == f.ID {
				m.Stand = "faehrt"
			}
		case a.bereit == f.ID && total > 0:
			m.Stand, m.Pct = "laedt", int(done*100/total)
		case a.bereit == f.ID:
			m.Stand = "bereit"
		}
		l.send(m)
	}
}

// Ready merkt sich, dass es losgehen soll, sobald der Server dieses Freundes
// läuft. Ohne Nummer gilt es nicht mehr.
func (a *App) Ready(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.bereit, a.folge, a.stay = id, nil, ""
	for _, f := range a.store.get().Friends {
		if l := a.links[f.Code]; f.ID == id && l != nil {
			l.called = time.Time{}
		}
	}
}

// Call ruft alle Freunde, die da sind.
func (a *App) Call() { a.mu.Lock(); a.ruf = time.Now().UnixMilli(); a.mu.Unlock() }

// ready sagt, zu welchem Freund es jetzt losgeht.
func (a *App) ready(c Config) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.bereit == "" || a.hopping || a.game.Running || a.game.Coming {
		return ""
	}
	for _, f := range c.Friends {
		if f.ID != a.bereit {
			continue
		}
		on := a.friends[f.ID].Online
		if l := a.links[f.Code]; f.Code != "" && l != nil && l.room != nil {
			on = l.room.Server == "laeuft"
		}
		if !on {
			return ""
		}
		a.hopping = true
		return f.ID
	}
	a.bereit = "" // den gibt es nicht mehr
	return ""
}

// hop bringt dich auf den Server, für den du bereit bist.
func (a *App) hop(id string) {
	still := func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.bereit == id }
	say := func(text string) { a.setFolge(&Folge{Name: "Es geht los.", Text: text}) }
	say("Der Server läuft, du fährst gleich los.")
	var s FriendState
	for n := 0; n < 12 && still(); n++ { // die erste Antwort kommt einen Moment nach dem Start
		if s = a.visit(id); s.Online {
			break
		}
		time.Sleep(tick)
	}
	var err error
	if s.Locked && s.Password == "" {
		err = errPassword
	} else if err = a.fetchNeeds(id, still, say); err == nil && still() {
		err = a.Join(Ziel{ID: id, Any: true})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.hopping = false; a.bereit != id {
		return
	}
	a.bereit, a.folge = "", nil
	if err != nil {
		a.stay = sentence(err.Error())
	}
}
