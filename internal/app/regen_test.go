package app

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// Die eigene Regenstärke zählt nur, wenn das Wetter überhaupt Regen bringt.
func TestRainOnlyWhenItRains(t *testing.T) {
	for _, x := range []struct {
		weather    string
		want, show int
	}{{"Clear", 80, 0}, {"Rain", 0, 60}, {"Rain", 80, 80}, {"LightRain", 0, 30}, {"Snow", 50, 0}} {
		if got := rainAt(x.weather, x.want); got != x.show {
			t.Errorf("%s mit %d: %d statt %d", x.weather, x.want, got, x.show)
		}
	}
	if got := rainCmd(50); got != "setrain 0.50 0.50 0.20" {
		t.Error(got)
	}
}

// Nach einem Neustart gilt weiter, was zuletzt am Regler stand.
func TestRainComesBackAfterRestart(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan string, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			for _, id := range []byte{1, 2} { // Anmeldung, dann der Befehl
				var n int32
				if binary.Read(c, binary.LittleEndian, &n) != nil {
					break
				}
				b := make([]byte, n)
				io.ReadFull(c, b)
				if id == 2 {
					got <- strings.TrimRight(string(b[8:]), "\x00")
				}
				binary.Write(c, binary.LittleEndian, []int32{10, int32(id), 0})
				c.Write([]byte{0, 0})
			}
			c.Close()
		}
	}()
	s := &session{ctx: context.Background(), rcon: l.Addr().(*net.TCPAddr).Port}
	a := &App{sess: s, live: Live{Weather: "Rain", Rain: 90}}
	a.restore(s)
	select {
	case cmd := <-got:
		if cmd != "setrain 0.90 0.90 0.36" {
			t.Fatal(cmd)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("kein Befehl")
	}
}
