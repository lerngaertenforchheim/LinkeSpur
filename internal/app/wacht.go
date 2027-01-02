package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/ports"
	"linkespur/internal/server"
)

// Die Wacht hält den Server am Leben: Sie startet ihn, merkt, wenn er abstürzt
// oder hängt, ändert, was sich ändern lässt, und startet ihn wieder.

// fault ist ein Fehler, bei dem der Launcher weiß, woran es liegt.
type fault struct {
	why  server.Grund
	text string
}

func (f fault) Error() string { return f.text }

// Ereignis ist etwas, das beim Hosten passiert ist und das man wissen will.
type Ereignis struct {
	At   int64  `json:"at"`
	Art  string `json:"art"` // "" | gut | schlecht
	Text string `json:"text"`
}

func (a *App) tell(art, text string) {
	a.mu.Lock()
	a.tellLocked(art, text)
	a.mu.Unlock()
}

func (a *App) tellLocked(art, text string) {
	a.events = append(append([]Ereignis{}, a.events[max(0, len(a.events)-39):]...), Ereignis{time.Now().Unix(), art, text})
}

// greet schreibt auf, wer gekommen und wer gegangen ist. Der Aufrufer hält a.mu.
func (a *App) greet(old, now []Player) {
	has := func(list []Player, name string) bool {
		for _, p := range list {
			if p.Name == name {
				return true
			}
		}
		return false
	}
	for _, p := range now {
		if !has(old, p.Name) {
			a.tellLocked("gut", p.Name+" ist da.")
			a.announceJoin(p.Name, len(now))
		}
	}
	for _, p := range old {
		if !has(now, p.Name) {
			a.tellLocked("", p.Name+" ist weg.")
		}
	}
}

// guard lässt den Server laufen, bis jemand ihn stoppt oder nichts mehr hilft.
func (a *App) guard(s *session) error {
	for {
		err := a.once(s)
		if err == nil {
			err = a.watch(s)
		}
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		switch {
		case err == errNext: // neue Map, der alte Server ist schon beendet
		case a.heal(s, err):
		case s.before != nil:
			a.tell("schlecht", sentence(err.Error())+" Es geht zurück auf die vorige Map.")
			a.adopt(s, s.before)
			a.mu.Lock()
			s.before = nil
			a.mu.Unlock()
		default:
			return err
		}
	}
}

var errNext = errors.New("neue Map")

// again versucht etwas mehrmals. Unter Windows hält oft ein Virenscanner eine
// Datei für einen Moment fest.
func again(ctx context.Context, times int, f func() error) error {
	for i := 1; ; i++ {
		err := f()
		if err == nil || i == times || ctx.Err() != nil {
			return err
		}
		time.Sleep(time.Duration(i) * 150 * time.Millisecond)
	}
}

// once startet das Serverprogramm und kommt zurück, wenn es läuft.
func (a *App) once(s *session) error {
	dir := a.serverDir()
	a.mu.Lock()
	a.live.OK, a.live.Players = false, []Player{}
	a.mu.Unlock()
	a.setStep(map[bool]string{true: "Server startet", false: "Server startet neu"}[s.run == ""])
	a.freeLinks()
	a.endRest(nil) // der Port wird gebraucht
	if err := a.clearPorts(dir, s); err != nil {
		return err
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fault{server.Unklar, "Windows lässt keine Verbindungen zu: " + err.Error()}
	}
	a.mu.Lock()
	s.rcon, s.run, s.up = l.Addr().(*net.TCPAddr).Port, randomHex(6), time.Time{}
	a.mu.Unlock()
	l.Close()
	server.Swept(dir)
	if err := again(s.ctx, 6, func() error {
		return server.Write(server.Lauf{
			Dir: dir, Root: s.root, Splines: a.splines, Settings: s.settings, Plan: s.plan, Lib: s.lib, Packs: s.packs, Maps: s.maps,
			Admin: s.admin, Steam: game.SteamID(), Run: s.run, Rcon: s.rcon, Stiff: s.stiff,
		})
	}); err != nil {
		return fault{server.Unklar, "Der Serverordner lässt sich nicht beschreiben: " + err.Error()}
	}
	a.writeBoard(s.settings.Track, s.settings.Layout)
	a.zeigeOptik()
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	if a.proc.Start(dir) != nil {
		why, text := a.proc.Why()
		return fault{why, text}
	}
	if s.ctx.Err() != nil { // „Stopp“ kam, während das Programm gerade startete
		a.proc.Stop()
		return s.ctx.Err()
	}
	return a.await(s)
}

// Grenzen, ab denen ein Server als aufgehängt gilt.
var (
	stillStart = 45 * time.Second // beim Start: keine neue Zeile und keine Rechenzeit
	longStart  = 12 * time.Minute // riesige Maps auf langsamen PCs
	stillRun   = 75 * time.Second // im Betrieb: keine Antwort
)

// await wartet, bis der Server wirklich da ist. Große Maps rechnen beim ersten
// Mal minutenlang, deshalb zählt nicht die Zeit, sondern ob noch etwas passiert.
func (a *App) await(s *session) error {
	begin, moved, looked := time.Now(), time.Now(), time.Now()
	line, cpu := a.proc.Pulse()
	hits, doing := 0, ""
	for {
		select {
		case <-s.ctx.Done():
			a.proc.Stop()
			return s.ctx.Err()
		case <-a.proc.Done():
		case <-time.After(200 * time.Millisecond):
		}
		switch st, _, _ := a.proc.State(); st {
		case server.Running:
			return nil
		case server.Failed, server.Stopped:
			why, text := a.proc.Why()
			return fault{why, text}
		}
		if d := a.proc.Doing(); d != doing {
			doing = d
			a.setStep(d)
		}
		if time.Since(looked) > 2*time.Second {
			looked = time.Now()
			if l, c := a.proc.Pulse(); l.After(line) || c > cpu+200*time.Millisecond {
				line, cpu, moved = l, c, looked
			}
			// Zweites Zeichen: Er antwortet schon, hat es aber nicht gemeldet.
			if time.Since(begin) > 6*time.Second && a.answers(s) {
				if hits++; hits > 1 {
					a.proc.Ready()
				}
			}
		}
		if time.Since(moved) > stillStart || time.Since(begin) > longStart {
			a.proc.Stop()
			return fault{server.Haengt, "Der Server hat sich beim Starten aufgehängt."}
		}
	}
}

func (a *App) answers(s *session) bool {
	r, err := local.Get(fmt.Sprintf("http://127.0.0.1:%d/static/linkespur/runde.json", s.settings.HTTPPort))
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == 200
}

// watch begleitet den laufenden Server und kommt zurück, wenn er weg ist.
func (a *App) watch(s *session) error {
	a.mu.Lock()
	s.up = time.Now()
	set, routed := s.settings, s.routed
	s.routed = [2]int{set.Port, set.HTTPPort}
	fresh := routed != s.routed
	a.mu.Unlock()
	if set.Direct {
		a.openDirect(set.Port, set.HTTPPort, true)
	}
	if fresh {
		go a.openRouter(s.ctx, s, set)
	}
	a.tell("gut", "Server läuft.")
	a.announceUp(s)
	gone, proven, restored := a.proc.Done(), false, false
	wall := time.Time{}
	sky, fails, lost := time.Now(), 0, time.Time{}
	for {
		if st, _, _ := a.proc.State(); st != server.Running {
			why, text := a.proc.Why()
			return fault{why, text}
		}
		server.Awake()
		if time.Since(wall) > 15*time.Second { // Windows fragt beim ersten Start, die Antwort kommt erst danach
			wall = time.Now()
			go a.lookWall()
		}
		if a.poll(s) {
			fails = 0
			if !restored {
				restored = true
				a.restore(s)
			}
			if !proven && time.Since(s.up) > 10*time.Second {
				proven = true
				server.Proven(a.serverDir())
				a.mu.Lock()
				s.before = nil
				a.mu.Unlock()
			}
			a.rushHour(s)
			a.mu.Lock()
			every := s.settings.WeatherEvery
			a.mu.Unlock()
			if every > 0 && time.Since(sky) > time.Duration(every)*time.Minute {
				sky = time.Now()
				a.nextWeather(s)
			}
			a.rotate(s)
		} else {
			if fails == 0 {
				lost = time.Now()
			}
			fails++
			if fails == 3 {
				a.mu.Lock()
				a.live.OK = false
				a.mu.Unlock()
			}
			if fails >= 5 && time.Since(lost) > stillRun {
				a.proc.Stop()
				return fault{server.Haengt, "Der Server hat nicht mehr geantwortet."}
			}
		}
		wait := a.pace()
		if fails > 0 {
			wait = 1500 * time.Millisecond
		}
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case n := <-s.next:
			a.proc.Stop()
			a.adopt(s, n)
			return errNext
		case <-gone:
		case <-time.After(wait):
		}
	}
}

// restore stellt nach jedem Start wieder her, was live verstellt war, beim
// ersten auch die eigene Regenstärke.
func (a *App) restore(s *session) {
	a.rainLater(s, time.Second)
	a.mu.Lock()
	by := a.live.Density
	a.mu.Unlock()
	if by < 1 && s.plan.Traffic > 0 {
		a.rcon(s, fmt.Sprintf("set Extra.AiParams.TrafficDensity %.2f", by*s.rush))
	}
}

// heal entscheidet nach einem Absturz oder missglückten Start, was zu ändern
// ist. false heißt: Hier weiß der Launcher nicht weiter.
func (a *App) heal(s *session, err error) bool {
	var f fault
	if !errors.As(err, &f) {
		return false
	}
	a.mu.Lock()
	ran := time.Duration(0)
	if !s.up.IsZero() { // er lief schon: Was live verstellt wurde, gilt weiter
		ran = time.Since(s.up)
		s.settings.Minutes, s.settings.Weather, s.settings.Speed, s.settings.Grip = a.live.Minutes, a.live.Weather, a.live.Speed, a.live.Grip
		s.clock, s.clockAt, s.rush = a.live.Minutes, time.Now(), s.settings.Rush(a.live.Minutes)
	}
	a.mu.Unlock()
	if ran > 10*time.Minute { // lief lange gut, dann zählt Altes nicht mehr
		s.tries = map[server.Grund]int{}
	}
	s.tries[f.why]++
	n, all := s.tries[f.why], 0
	for _, x := range s.tries {
		all += x
	}
	if all > 6 {
		return false
	}
	dir := a.serverDir()
	bots := s.plan.Traffic > 0
	what := "Der Launcher startet ihn neu."
	switch f.why {
	case server.Belegt, server.Gesperrt:
		if n > 3 || !s.settings.AutoPort {
			return false
		}
		// Welcher der beiden es war, sagt der Server nicht. Sieht keiner belegt
		// aus, ziehen beide um.
		if ports.Check(s.settings.Port).Free && ports.Check(s.settings.HTTPPort).Free {
			if n == 1 { // vielleicht war es nur der dritte, der interne, und der ist beim nächsten Mal ein anderer
				return true
			}
			a.move(s, &s.settings.Port, s.settings.HTTPPort, "ist belegt")
			a.move(s, &s.settings.HTTPPort, s.settings.Port, "ist belegt")
		}
		return true
	case server.Linie:
		if !bots {
			return false
		}
		a.withoutBots(&s.ladung, f.text)
		return true
	case server.Software:
		if n > 1 {
			return false
		}
		a.tell("schlecht", sentence(f.text)+" Die Server-Software wird neu geladen.")
		os.Remove(filepath.Join(dir, "version.txt"))
		if err := a.install(s.ctx); err != nil {
			a.tell("schlecht", sentence(err.Error()))
			return false
		}
		return true
	case server.Zusatz:
		if s.stiff {
			return false
		}
		a.stiffen(s)
		a.tell("schlecht", sentence(f.text)+" Die Bots bleiben deshalb in ihrer Spur.")
		return true
	case server.Speicher:
		server.Forget(dir)
		what = "Der Launcher lässt sie neu berechnen."
	default:
		if ran < time.Minute && n == 1 {
			server.Forget(dir)
		}
	}
	switch {
	case ran > 10*time.Minute, n == 1:
		a.tell("schlecht", sentence(f.text)+" "+what)
	case n == 2 && !s.stiff && s.settings.Moves(s.plan):
		a.stiffen(s)
		a.tell("schlecht", sentence(f.text)+" Nächster Versuch ohne Spurwechsel der Bots.")
	case n <= 3 && bots:
		a.withoutBots(&s.ladung, f.text)
	case n == 2:
		a.tell("schlecht", sentence(f.text)+" "+what)
	default:
		return false
	}
	return true
}

// stiffen lässt unseren Zusatz weg. Dann bleibt jeder Bot in seiner Spur.
func (a *App) stiffen(s *session) {
	a.mu.Lock()
	s.stiff, a.live.Lanes = true, -1
	a.mu.Unlock()
}

// withoutBots lässt den Verkehr weg, wenn der Server sonst gar nicht laufen würde.
func (a *App) withoutBots(l *ladung, why string) {
	set := l.settings
	set.Mode = "cruise"
	plan := server.MakePlan(set, l.lib)
	a.mu.Lock()
	l.settings, l.plan = set, plan
	a.mu.Unlock()
	a.tell("schlecht", sentence(why)+" Der Server läuft deshalb ohne Bots.")
}

// rcon schickt dem Server einen Befehl. Kommt keine Verbindung zustande, ist er
// vielleicht nur gerade beschäftigt.
func (a *App) rcon(s *session, cmd string) error {
	return again(s.ctx, 3, func() error {
		a.mu.Lock()
		port := s.rcon
		a.mu.Unlock()
		_, err := server.Rcon(port, s.admin, cmd)
		return err
	})
}
