package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/server"
)

// Die Map wechseln, ohne dass jemand neu beitreten muss: Der alte Server läuft
// weiter, bis für die neue Map alles bereitliegt, dann wird sie angesagt.

// countdown ist die Zeit zwischen Ansage und Wechsel.
var countdown = 20 * time.Second

// Switch bringt alle auf eine andere Map.
func (a *App) Switch(track, layout string) error {
	a.mu.Lock()
	s, lib := a.sess, a.lib
	if s == nil {
		a.mu.Unlock()
		return errors.New("Der Server läuft nicht.")
	}
	wish, now := s.wish, s.settings
	a.mu.Unlock()
	if track == now.Track && layout == now.Layout {
		return errors.New("Die Map läuft schon.")
	}
	if lib == nil || lib.Track(track) == nil || lib.Track(track).Layout(layout) == nil {
		return errors.New("Diese Map gibt es nicht.")
	}
	wish.Track, wish.Layout = track, layout
	if err := a.change(wish); err != nil {
		return err
	}
	a.store.edit(func(c *Config) { c.Settings.Track, c.Settings.Layout = track, layout })
	return nil
}

// Renew startet den Server mit den Einstellungen neu, die jetzt gespeichert sind.
func (a *App) Renew() error { return a.change(a.store.get().Settings) }

// Revert nimmt zurück, was seit dem Start umgestellt wurde. Das eigene Auto bleibt,
// wenn es auf dem Server steht.
func (a *App) Revert() {
	a.mu.Lock()
	s := a.sess
	if s == nil {
		a.mu.Unlock()
		return
	}
	was := s.wish
	a.mu.Unlock()
	a.store.edit(func(c *Config) {
		now, all := c.Settings, was.Garage()
		c.Settings = was
		c.Settings.Detail, c.Settings.OwnBrowser = now.Detail, now.OwnBrowser
		if now.Car != was.Car && slices.Contains(all, now.Car) {
			c.Settings.Car, c.Settings.Skin, c.Settings.Cars = now.Car, now.Skin, all
		}
	})
}

func (a *App) change(wish server.Settings) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.sess
	if st, _, _ := a.proc.State(); s == nil || s.ctx.Err() != nil || st != server.Running {
		return errors.New("Der Server läuft gerade nicht.")
	}
	if s.soon != nil {
		return errors.New("Es läuft schon ein Wechsel.")
	}
	l, err := draft(wish, a.root, a.lib)
	if err != nil {
		return err
	}
	if wish.Port == s.wish.Port && wish.HTTPPort == s.wish.HTTPPort { // die kennen die Freunde schon
		l.settings.Port, l.settings.HTTPPort = s.settings.Port, s.settings.HTTPPort
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.soon = &Soon{Track: wish.Track, Layout: wish.Layout, Name: mapName(a.lib, wish.Track, wish.Layout), stop: cancel}
	go a.bring(ctx, s, l, s.soon)
	return nil
}

func mapName(lib *game.Library, track, layout string) string {
	if lib != nil {
		if t := lib.Track(track); t != nil {
			if l := t.Layout(layout); l != nil && l.Name != "" {
				return l.Name
			}
			return t.Name
		}
	}
	return track
}

// bring bereitet den Wechsel vor, sagt ihn an und übergibt ihn der Wacht.
func (a *App) bring(ctx context.Context, s *session, l *ladung, soon *Soon) {
	defer soon.stop()
	off := func() {
		a.mu.Lock()
		if s.soon == soon {
			s.soon = nil
		}
		a.mu.Unlock()
	}
	if a.prepare(ctx, l) != nil {
		off()
		return
	}
	a.mu.Lock()
	wait, run, same := countdown, s.run, soon.Track == s.settings.Track && soon.Layout == s.settings.Layout
	if len(a.live.Players) == 0 {
		wait = 0
	}
	soon.At = time.Now().Add(wait).UnixMilli()
	a.mu.Unlock()
	if wait > 0 {
		in := int(wait.Seconds())
		r := server.Runde{Run: run, Next: &server.Naechste{Track: soon.Track, Layout: soon.Layout, Name: soon.Name, Same: same, In: in}}
		r.Announce(a.serverDir())
		text := fmt.Sprintf("say Neue Map in %d Sekunden: %s. Alle kommen automatisch mit.", in, soon.Name)
		if same {
			text = fmt.Sprintf("say Neustart in %d Sekunden. Alle kommen automatisch zurueck.", in)
		}
		a.rcon(s, text)
	}
	select {
	case <-time.After(wait):
	case <-ctx.Done():
		if s.ctx.Err() == nil { // der Host hat es sich anders überlegt
			server.Runde{Run: run}.Announce(a.serverDir())
			a.rcon(s, "say Der Wechsel ist abgesagt.")
			a.tell("", "Wechsel abgesagt.")
		}
		off()
		return
	}
	s.next <- l
}

// adopt stellt den Lauf auf die neue Ladung um.
func (a *App) adopt(s *session, l *ladung) {
	a.mu.Lock()
	defer a.mu.Unlock()
	old := s.ladung
	s.ladung, s.before = *l, &old
	s.soon, s.votes, s.tries, s.up = nil, map[int]int{}, map[server.Grund]int{}, time.Time{}
	a.notice = ""
	a.begin(s)
	a.tellLocked("", "Neue Map: "+mapName(l.lib, l.settings.Track, l.settings.Layout)+".")
}

// CancelSwitch sagt einen angekündigten Wechsel ab.
func (a *App) CancelSwitch() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := a.sess; s != nil && s.soon != nil {
		s.soon.stop()
	}
}

// rotate wechselt nach der eingestellten Zeit von allein zur nächsten Map.
func (a *App) rotate(s *session) {
	every := time.Duration(s.settings.MapEvery) * time.Minute
	if every == 0 || time.Since(s.up) < every || time.Since(s.turn) < every || len(s.maps) < 2 {
		return
	}
	a.mu.Lock()
	s.turn = time.Now()
	n := leading(s.votes)
	a.mu.Unlock()
	if n == 0 { // niemand hat gewählt: die nächste in der Reihe
		for _, m := range s.maps {
			if m.Track == s.settings.Track && m.Layout == s.settings.Layout {
				n = m.N
			}
		}
		n = n%len(s.maps) + 1
	}
	if m := s.maps[n-1]; m.Track != s.settings.Track || m.Layout != s.settings.Layout {
		a.Switch(m.Track, m.Layout)
	}
}

// leading ist die Map mit den meisten Stimmen, bei Gleichstand die kleinere Nummer.
func leading(votes map[int]int) (best int) {
	count := map[int]int{}
	for _, n := range votes {
		count[n]++
	}
	for n, c := range count {
		if best == 0 || c > count[best] || c == count[best] && n < best {
			best = n
		}
	}
	return best
}

var voteRe = regexp.MustCompile(`(?i)^map\s+(\d{1,2})\b`)

// chat liest mit, was für den Launcher bestimmt ist: Stimmen und Rekorde. Der
// Aufruf kommt aus der Ausgabe des Servers und darf sie nicht aufhalten.
func (a *App) chat(slot int, name, text string) {
	text = strings.TrimSpace(text)
	if m := voteRe.FindStringSubmatch(text); m != nil {
		n, _ := strconv.Atoi(m[1])
		go a.vote(slot, n)
		return
	}
	a.boast(name, text)
}

// vote zählt eine Stimme. Will mehr als die Hälfte dieselbe Map, wird gewechselt.
func (a *App) vote(slot, n int) {
	a.mu.Lock()
	s := a.sess
	if s == nil || !s.settings.MapVote || s.soon != nil || n < 1 || n > len(s.maps) {
		a.mu.Unlock()
		return
	}
	m := s.maps[n-1]
	if m.Track == s.settings.Track && m.Layout == s.settings.Layout {
		a.mu.Unlock()
		a.rcon(s, "say Diese Map laeuft schon.")
		return
	}
	s.votes[slot] = n
	here := map[int]bool{slot: true}
	for _, p := range a.live.Players {
		here[p.Slot] = true
	}
	for who := range s.votes {
		if !here[who] {
			delete(s.votes, who)
		}
	}
	count := 0
	for _, v := range s.votes {
		if v == n {
			count++
		}
	}
	need := len(here)/2 + 1
	a.mu.Unlock()
	if count < need {
		a.rcon(s, fmt.Sprintf("say Map %d %s: %d von %d Stimmen. Mitstimmen: Map %d in den Chat.", n, m.Name, count, need, n))
		return
	}
	a.tell("gut", fmt.Sprintf("Abgestimmt: %s.", m.Name))
	if err := a.Switch(m.Track, m.Layout); err != nil {
		a.rcon(s, "say "+err.Error())
	}
}
