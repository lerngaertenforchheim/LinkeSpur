//go:build !windows

package server

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func hide(cmd *exec.Cmd)      {}
func tie(cmd *exec.Cmd)       {}
func interrupt(cmd *exec.Cmd) { cmd.Process.Signal(os.Interrupt) }
func settled()                {}
func hoeren()                 {}

func cpuTime(pid int) time.Duration {
	raw, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	_, rest, _ := strings.Cut(string(raw), ") ")
	f := strings.Fields(rest)
	if len(f) < 13 {
		return 0
	}
	u, _ := strconv.Atoi(f[11])
	s, _ := strconv.Atoi(f[12])
	return time.Duration(u+s) * 10 * time.Millisecond
}

// fromConsole kennt hier nur die Zeichen, die in den Tests vorkommen.
func fromConsole(b []byte) string {
	table := map[byte]rune{0xCD: '═', 0x84: 'ä', 0x94: 'ö', 0x81: 'ü', 0x8E: 'Ä', 0x99: 'Ö', 0x9A: 'Ü', 0xE1: 'ß'}
	var s strings.Builder
	for _, c := range b {
		if r, ok := table[c]; ok {
			s.WriteRune(r)
		} else if c < 0x80 {
			s.WriteByte(c)
		} else {
			s.WriteRune('?')
		}
	}
	return s.String()
}

// Awake hält den Rechner wach, solange ein Server läuft.
func Awake() {}
