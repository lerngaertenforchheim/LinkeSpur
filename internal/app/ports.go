package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"linkespur/internal/netz"
	"linkespur/internal/ports"
	"linkespur/internal/server"
)

// Port ist ein Port aus den Einstellungen und was gerade darauf läuft.
type Port struct {
	ports.State
	Which string `json:"which"` // port | httpPort | frei gewählter
	Label string `json:"label"`
	Mine  bool   `json:"mine"` // der eigene laufende Server
}

func (a *App) port(which string, n int) Port {
	p := Port{State: ports.Check(n), Which: which}
	switch which {
	case "port":
		p.Label = "Spiel"
	case "httpPort":
		p.Label = "Infos und Downloads"
		// Hier zählt nur TCP
		p.Owners = slices.DeleteFunc(p.Owners, func(o ports.Owner) bool { return o.Proto == "UDP" })
		if p.Held = strings.TrimSuffix(p.Held, " und UDP"); p.Held == "UDP" {
			p.Held = ""
		}
		p.Free = len(p.Owners) == 0 && p.Held == ""
	}
	pid := a.proc.PID()
	p.Mine = pid > 0 && slices.ContainsFunc(p.Owners, func(o ports.Owner) bool { return o.PID == pid })
	return p
}

// Ports zeigt die beiden Ports des Servers und auf Wunsch einen weiteren.
func (a *App) Ports(extra int) []Port {
	s := a.store.get().Settings
	out := []Port{a.port("port", s.Port), a.port("httpPort", s.HTTPPort)}
	if extra > 0 && extra < 65536 {
		out = append(out, a.port("", extra))
	}
	return out
}

// FreePort beendet das Programm, das einen Port belegt.
func (a *App) FreePort(port, pid int) error {
	if pid > 0 && pid == a.proc.PID() {
		return errors.New("Das ist dein eigener Server. Stoppe ihn über „Stoppen“.")
	}
	if err := ports.Free(port, pid); err != nil {
		return err
	}
	a.mu.Lock()
	a.blocked = slices.DeleteFunc(a.blocked, func(p Port) bool { return p.Port == port })
	done := len(a.blocked) == 0
	a.mu.Unlock()
	if st, _, _ := a.proc.State(); done && st == server.Failed {
		a.proc.Set(server.Stopped, "")
	}
	return nil
}

// NextPort nimmt für den Server den nächsten freien Port.
func (a *App) NextPort(which string) (server.Settings, error) {
	s := a.store.get().Settings
	switch which {
	case "port":
		s.Port = ports.Next(s.Port+1, s.HTTPPort)
	case "httpPort":
		s.HTTPPort = ports.Next(s.HTTPPort+1, s.Port)
	default:
		return s, errors.New("Diesen Port gibt es hier nicht.")
	}
	a.store.edit(func(c *Config) { c.Settings.Port, c.Settings.HTTPPort = s.Port, s.HTTPPort })
	a.mu.Lock()
	a.blocked = slices.DeleteFunc(a.blocked, func(p Port) bool { return p.Which == which })
	done := len(a.blocked) == 0
	a.mu.Unlock()
	if st, _, _ := a.proc.State(); done && st == server.Failed {
		a.proc.Set(server.Stopped, "")
	}
	return s, nil
}

// clearPorts sorgt vor dem Start dafür, dass beide Ports frei sind. Reste eines
// früheren Starts räumt der Launcher weg, fremden Programmen weicht er aus. Wer
// das Ausweichen abgeschaltet hat, entscheidet selbst.
func (a *App) clearPorts(dir string, s *session) error {
	own := strings.ToLower(filepath.Clean(dir)) + string(filepath.Separator)
	a.mu.Lock()
	want := []struct {
		which string
		n     *int
		other int
	}{{"port", &s.settings.Port, s.settings.HTTPPort}, {"httpPort", &s.settings.HTTPPort, s.settings.Port}}
	a.mu.Unlock()
	var busy []Port
	for i, x := range want {
		p := a.port(x.which, *x.n)
		for _, o := range p.Owners {
			if strings.HasPrefix(strings.ToLower(o.Path), own) {
				ports.Free(*x.n, o.PID)
				p = a.port(x.which, *x.n)
			}
		}
		if p.Free {
			continue
		}
		if !s.settings.AutoPort {
			busy = append(busy, p)
			continue
		}
		if i == 1 {
			x.other = s.settings.Port // der ist vielleicht gerade umgezogen
		}
		a.move(s, x.n, x.other, "ist belegt, "+who(p))
	}
	a.mu.Lock()
	a.blocked = busy
	a.mu.Unlock()
	if len(busy) == 0 {
		return nil
	}
	if len(busy[0].Owners) == 0 {
		return fault{server.Gesperrt, fmt.Sprintf("Port %d hält Windows zurück.", busy[0].Port)}
	}
	return fault{server.Belegt, fmt.Sprintf("Port %d ist belegt, %s.", busy[0].Port, who(busy[0]))}
}

func who(p Port) string {
	if len(p.Owners) == 0 {
		return "Windows hält ihn zurück"
	}
	return "und zwar durch " + p.Owners[0].Name
}

// move nimmt für diesen Lauf den nächsten freien Port. In den Einstellungen
// bleibt der alte stehen, beim nächsten Mal ist er vielleicht wieder frei.
func (a *App) move(s *session, port *int, other int, why string) {
	old, now := *port, ports.Next(*port+1, other)
	a.mu.Lock()
	*port = now
	a.mu.Unlock()
	a.tell("", fmt.Sprintf("Port %d %s. Der Server nimmt diesmal %d.", old, why, now))
}

// lookWall schaut nach, ob die Windows-Firewall den Server durchlässt.
func (a *App) lookWall() {
	w := netz.Firewall(server.Exe(a.serverDir()))
	a.mu.Lock()
	a.wall = w
	a.mu.Unlock()
}

// OpenWall gibt den Server in der Firewall frei.
func (a *App) OpenWall() error {
	if !server.Installed(a.serverDir()) {
		return errors.New("Starte den Server einmal, dann ist das Programm da.")
	}
	defer a.lookWall()
	return netz.OpenWall(server.Exe(a.serverDir()))
}
