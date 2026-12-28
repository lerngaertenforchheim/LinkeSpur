// Package ports findet heraus, welches Programm einen Port belegt, und
// beendet es auf Wunsch.
package ports

import (
	"errors"
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"time"
)

// Owner ist ein Programm, das auf einem Port lauscht.
type Owner struct {
	PID    int    `json:"pid"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Proto  string `json:"proto"`  // TCP, UDP oder TCP und UDP
	System bool   `json:"system"` // gehört zu Windows und bleibt unangetastet
	Self   bool   `json:"self"`   // der Launcher selbst
}

// State beschreibt einen Port.
type State struct {
	Port   int     `json:"port"`
	Free   bool    `json:"free"`
	Held   string  `json:"held"` // TCP, UDP oder TCP und UDP: hält Windows zurück, auch wenn dort nichts läuft
	Owners []Owner `json:"owners"`
}

type socket struct {
	port, pid int
	udp       bool
}

// Check sagt, ob der Port frei ist und wer ihn sonst hat. Es wird nur
// nachgesehen, nicht selbst gelauscht: Sonst fragt die Windows-Firewall nach
// dem Launcher statt nach dem Server.
func Check(port int) State {
	s := State{Port: port, Owners: []Owner{}}
	list, err := sockets()
	if err != nil {
		s.Free = !answers(port)
		return s
	}
	for _, x := range list {
		if x.port != port {
			continue
		}
		proto := "TCP"
		if x.udp {
			proto = "UDP"
		}
		if i := slices.IndexFunc(s.Owners, func(o Owner) bool { return o.PID == x.pid }); i >= 0 {
			if s.Owners[i].Proto != proto {
				s.Owners[i].Proto = "TCP und UDP"
			}
			continue
		}
		o := describe(x.pid)
		o.PID, o.Proto, o.Self = x.pid, proto, x.pid == os.Getpid()
		s.Owners = append(s.Owners, o)
	}
	switch tcp, udp := held(excluded("tcp"), port), held(excluded("udp"), port); {
	case tcp && udp:
		s.Held = "TCP und UDP"
	case tcp:
		s.Held = "TCP"
	case udp:
		s.Held = "UDP"
	}
	s.Free = len(s.Owners) == 0 && s.Held == ""
	return s
}

var rangeRe = regexp.MustCompile(`(?m)^[ \t]*(\d+)[ \t]+(\d+)[ \t\r]*$`)

// held sucht den Port in den Bereichen, die Windows für Hyper-V, WSL oder
// Docker zurückhält. Dort kann kein Programm lauschen. Zeilen mit Stern hat
// jemand selbst angelegt, damit genau das nicht passiert. Die sind benutzbar.
func held(list string, port int) bool {
	for _, m := range rangeRe.FindAllStringSubmatch(list, -1) {
		from, _ := strconv.Atoi(m[1])
		to, _ := strconv.Atoi(m[2])
		if port >= from && port <= to {
			return true
		}
	}
	return false
}

func answers(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 250*time.Millisecond)
	if err == nil {
		c.Close()
	}
	return err == nil
}

// Free beendet ein Programm, aber nur, wenn es wirklich diesen Port hat.
func Free(port, pid int) error {
	i := slices.IndexFunc(Check(port).Owners, func(o Owner) bool { return o.PID == pid })
	if i < 0 {
		return errors.New("Dieses Programm hat den Port gar nicht mehr.")
	}
	switch o := Check(port).Owners[i]; {
	case o.Self:
		return errors.New("Das ist der Launcher selbst.")
	case o.System:
		return errors.New("Das gehört zu Windows. Nimm einen anderen Port.")
	}
	if err := kill(pid); err != nil {
		return err
	}
	for range 30 {
		if !slices.ContainsFunc(Check(port).Owners, func(o Owner) bool { return o.PID == pid }) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("Das Programm hat sich nicht beendet.")
}

// Next sucht ab start den nächsten freien Port, der nicht in not steht.
func Next(start int, not ...int) int {
	for p := max(1024, start); p < 65536; p++ {
		if !slices.Contains(not, p) && Check(p).Free {
			return p
		}
	}
	return start
}
