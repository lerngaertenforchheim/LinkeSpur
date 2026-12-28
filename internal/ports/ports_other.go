//go:build !windows

package ports

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Nur Windows hält Ports zurück. Für Tests steht hier, was netsh sagen würde.
func excluded(proto string) string {
	raw, _ := os.ReadFile(os.Getenv("LINKESPUR_NETSH_" + strings.ToUpper(proto)))
	return string(raw)
}

func sockets() ([]socket, error) {
	owner := map[string]int{}
	links, _ := filepath.Glob("/proc/[0-9]*/fd/*")
	for _, l := range links {
		if t, err := os.Readlink(l); err == nil && strings.HasPrefix(t, "socket:[") {
			owner[t[8:len(t)-1]], _ = strconv.Atoi(strings.Split(l, "/")[2])
		}
	}
	var out []socket
	for _, name := range []string{"tcp", "tcp6", "udp", "udp6"} {
		f, err := os.Open("/proc/net/" + name)
		if err != nil {
			continue
		}
		udp := strings.HasPrefix(name, "udp")
		for sc := bufio.NewScanner(f); sc.Scan(); {
			p := strings.Fields(sc.Text())
			if len(p) < 10 || !udp && p[3] != "0A" {
				continue
			}
			_, port, _ := strings.Cut(p[1], ":")
			n, err := strconv.ParseInt(port, 16, 32)
			if pid := owner[p[9]]; err == nil && pid > 0 {
				out = append(out, socket{port: int(n), pid: pid, udp: udp})
			}
		}
		f.Close()
	}
	return out, nil
}

func describe(pid int) Owner {
	p, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	return Owner{Name: filepath.Base(p), Path: p, System: pid == 1}
}

func kill(pid int) error {
	if syscall.Kill(pid, syscall.SIGTERM) != nil {
		return errors.New("Dieses Programm lässt sich nicht beenden.")
	}
	time.Sleep(200 * time.Millisecond)
	syscall.Kill(pid, syscall.SIGKILL)
	return nil
}
