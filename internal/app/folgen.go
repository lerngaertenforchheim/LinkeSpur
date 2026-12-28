package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"linkespur/internal/server"
	"linkespur/internal/spiel"
)

// Wer über den Launcher mitfährt, bleibt dabei: Wechselt der Host die Map oder
// startet sein Server nach einem Absturz neu, geht es von allein weiter.

// ritt ist eine laufende Fahrt auf einem Server.
type ritt struct {
	id, car string // Freund (leer = eigener Server) und Auto
	run     string // Lauf des Servers, zu dem die Fahrt gehört
	since   time.Time
	seen    bool // das Spiel war schon da
	fails   int
	lost    time.Time // seit wann der Server weg ist
	leave   time.Time // dann wechselt er
}

// Folge zeigt der Oberfläche, dass es gleich auf einem neuen Lauf weitergeht.
type Folge struct {
	Name string `json:"name"` // nächste Map
	At   int64  `json:"at"`   // Unix-Zeit in Millisekunden
	Text string `json:"text"`
}

// Wie lange gewartet wird, bis ein verschwundener Server wieder da ist. Eine
// riesige Map rechnet beim ersten Mal minutenlang.
var patience = 10 * time.Minute

// escort begleitet die laufende Fahrt.
func (a *App) escort() {
	for {
		time.Sleep(tick)
		a.mu.Lock()
		r := a.ride
		a.mu.Unlock()
		if r != nil && !a.follow(r) {
			a.mu.Lock()
			if a.ride == r { // Join hat inzwischen vielleicht schon eine neue angelegt
				a.ride, a.folge = nil, nil
			}
			a.mu.Unlock()
		}
	}
}

var tick = 2500 * time.Millisecond

// where sagt, unter welcher Adresse der Server der Fahrt gerade zu finden ist.
// end heißt: Den gibt es nicht mehr.
func (a *App) whereTo(r *ritt) (f Friend, ok, end bool) {
	if r.id == "" {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.sess == nil {
			return f, false, true
		}
		return Friend{Host: "127.0.0.1", Port: a.sess.settings.HTTPPort, Password: a.sess.settings.Password}, true, false
	}
	list := a.store.get().Friends
	i := slices.IndexFunc(list, func(f Friend) bool { return f.ID == r.id })
	if i < 0 {
		return f, false, true
	}
	f, note := a.reach(list[i])
	return f, note == "", false
}

func (a *App) setFolge(f *Folge) { a.mu.Lock(); a.folge = f; a.mu.Unlock() }

// follow schaut einmal nach dem Stand der Fahrt. false heißt: Sie ist vorbei.
func (a *App) follow(r *ritt) bool {
	on := spiel.Running()
	r.seen = r.seen || on
	if !r.seen {
		return time.Since(r.since) < 3*time.Minute // lädt noch, oder jemand hat es abgebrochen
	}
	to, ok, end := a.whereTo(r)
	if end {
		return false
	}
	var now server.Runde
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if ok {
		ok = fetchJSON(ctx, to.base()+"/static/linkespur/runde.json", &now) == nil && now.Run != ""
	}
	cancel()
	switch {
	case ok && r.run == "": // Server mit einem älteren Launcher sagen nichts, dann gibt es auch nichts zu folgen
		r.run = now.Run
	case ok && now.Run != r.run:
		return a.rejoin(r, to, now.Run)
	case ok:
		r.fails, r.lost = 0, time.Time{}
		if n := now.Next; n == nil {
			r.leave = time.Time{}
			a.setFolge(nil)
		} else if r.leave.IsZero() {
			r.leave = time.Now().Add(time.Duration(n.In) * time.Second)
			text := "Gleich geht es auf der nächsten Map weiter."
			if n.Same {
				text = "Der Server startet gleich neu, du kommst automatisch zurück."
			}
			a.setFolge(&Folge{Name: clip(n.Name), At: r.leave.UnixMilli(), Text: text})
		}
	case r.run == "":
		return on
	default:
		if r.fails++; r.fails == 2 {
			r.lost = time.Now()
			name := ""
			a.mu.Lock()
			if a.folge != nil {
				name = a.folge.Name
			}
			a.mu.Unlock()
			a.setFolge(&Folge{Name: name, Text: "Der Server startet neu. Du kommst automatisch zurück."})
		}
	}
	if !r.lost.IsZero() {
		return time.Since(r.lost) < patience
	}
	// Spiel zu, Server noch da: ausgestiegen. Kurz vor einem Wechsel oder wenn der
	// Server gerade nicht antwortet, kann es auch daran liegen.
	return on || r.fails > 0 || !r.leave.IsZero() && time.Until(r.leave) < 4*time.Second
}

// rejoin bringt den Fahrer auf den neuen Lauf.
func (a *App) rejoin(r *ritt, to Friend, run string) bool {
	a.mu.Lock()
	f := Folge{}
	if a.folge != nil {
		f = *a.folge
	}
	a.mu.Unlock()
	say := func(text string) { f.At, f.Text = 0, text; g := f; a.setFolge(&g) }
	give := func(text string) bool {
		a.mu.Lock()
		a.stay = text
		a.mu.Unlock()
		return false
	}
	still := func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.ride == r }
	say("Die neue Map ist da. Es geht gleich weiter.")
	var d details
	for n := 0; ; n++ { // die Infos kommen einen Moment nach der ersten Antwort
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := fetchJSON(ctx, to.base()+"/api/details", &d)
		cancel()
		if err == nil && d.Port != 0 {
			break
		}
		if n == 20 || !still() {
			return n < 20 && still()
		}
		time.Sleep(time.Second)
	}
	if spiel.Running() {
		spiel.Quit()
	}
	if r.id != "" {
		if err := a.fetchNeeds(r.id, still, say); err != nil {
			return give(err.Error())
		}
	}
	if !still() { // „Nicht mitkommen“
		return false
	}
	if err := a.Join(Ziel{ID: r.id, Car: r.car, Any: true}); err != nil {
		return give(sentence(err.Error()))
	}
	a.setFolge(nil)
	return true
}

// visit fragt den Server eines Freundes sofort ab.
func (a *App) visit(id string) FriendState {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	list := a.store.get().Friends
	i := slices.IndexFunc(list, func(f Friend) bool { return f.ID == id })
	if i < 0 {
		return FriendState{}
	}
	s := a.check(ctx, list[i])
	a.mu.Lock()
	a.friends[id] = s
	a.mu.Unlock()
	return s
}

// fetchNeeds lädt vom Freund, was für seine Map fehlt.
func (a *App) fetchNeeds(id string, still func() bool, say func(string)) error {
	asked := map[string]bool{}
	for began := time.Now(); time.Since(began) < time.Hour; time.Sleep(tick) {
		s := a.visit(id)
		if !s.Online {
			if s.Note != "" {
				return errors.New(s.Note)
			}
			if len(asked) == 0 {
				return errors.New("Der Server ist nicht mehr erreichbar.")
			}
			continue
		}
		must := s.must()
		if len(must) == 0 {
			return nil
		}
		var lack []string
		fresh := false
		for _, n := range must {
			if !n.Load {
				lack = append(lack, n.Name)
			} else if !asked[n.ID] {
				asked[n.ID], fresh = true, true
			}
		}
		if len(lack) > 0 {
			return fmt.Errorf("Dir fehlt noch: %s.", strings.Join(lack[:min(len(lack), 4)], ", "))
		}
		if fresh {
			if err := a.Load(id); err != nil {
				return err
			}
		} else if !a.mods.Busy() && !a.isScanning() {
			return errors.New("Die Mods ließen sich nicht laden. Versuch es unter „Fahren“, „Freunde“ noch einmal.")
		}
		say(fmt.Sprintf("Mods für die Map werden geladen, noch %d.", len(must)))
		if !still() {
			return errors.New("")
		}
	}
	return errors.New("Das Laden der Mods dauert zu lange.")
}

func (a *App) isScanning() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.scanning }

// Stay bleibt, wo man ist: Der Launcher startet nicht von allein ins Spiel.
func (a *App) Stay() {
	a.mu.Lock()
	a.ride, a.folge, a.stay, a.crash, a.bereit = nil, nil, "", "", ""
	a.mu.Unlock()
}
