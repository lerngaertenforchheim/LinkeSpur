package server

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Als „Server“ läuft das Testprogramm selbst, nur unter anderem Namen.
func TestMain(m *testing.M) {
	mode := os.Getenv("LINKESPUR_ATTRAPPE")
	if mode == "" {
		os.Exit(m.Run())
	}
	fmt.Println("[12:00:00 INF] AssettoServer")
	bar := bytes.Repeat([]byte{0xCD}, 40) // ═ in der Zeichentabelle der Eingabeaufforderung
	switch mode {
	case "port":
		os.Stdout.Write(append(append(append(bar, "\r\nDer Zugriff auf einen Socket war aufgrund der Zugriffsrechte des Sockets unzul\x84ssig.\r\n"...), bar...), "\r\n"...))
		os.Exit(1)
	case "lang":
		fmt.Println(strings.Repeat("x", 3<<20))
		os.Exit(3)
	}
	sig := make(chan os.Signal, 1)
	if mode == "taub" {
		signal.Ignore(os.Interrupt)
	} else {
		signal.Notify(sig, os.Interrupt)
	}
	fmt.Println("[12:00:01 INF] Server startup completed in 1s")
	select {
	case <-sig:
	case <-time.After(30 * time.Second):
	}
	time.Sleep(300 * time.Millisecond) // Fahrer abmelden, Dateien schreiben
	wd, _ := os.Getwd()
	os.WriteFile(filepath.Join(wd, "sauber.txt"), []byte("ja"), 0o644)
	os.Exit(0)
}

func attrappe(t *testing.T, mode string) (*Proc, string) {
	t.Helper()
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	in, _ := os.Open(self)
	defer in.Close()
	out, err := os.OpenFile(Exe(dir), os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(out, in)
	out.Close()
	t.Setenv("LINKESPUR_ATTRAPPE", mode)
	p := NewProc()
	if err := p.Start(dir); err != nil {
		t.Fatal(err)
	}
	return p, dir
}

func bis(t *testing.T, p *Proc, want Status) {
	t.Helper()
	for range 400 {
		if st, _, _ := p.State(); st == want {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	st, e, _ := p.State()
	t.Fatalf("Stand %s (%s), gewollt %s: %+v", st, e, want, p.Log(0))
}

func TestServerStopsCleanly(t *testing.T) {
	for n := range 2 { // auch der nächste muss Strg+C noch hören
		p, dir := attrappe(t, "brav")
		bis(t, p, Running)
		if p.PID() == 0 {
			t.Error("keine Nummer")
		}
		begin := time.Now()
		p.Stop()
		if st, e, _ := p.State(); st != Stopped || e != "" {
			t.Errorf("%d: %s %s", n, st, e)
		}
		if _, err := os.Stat(filepath.Join(dir, "sauber.txt")); err != nil {
			t.Errorf("%d: Der Server durfte nicht zu Ende schreiben.", n)
		}
		if d := time.Since(begin); d > 5*time.Second {
			t.Errorf("%d: %s bis zum Stopp", n, d)
		}
	}
}

func TestDeafServerIsKilled(t *testing.T) {
	p, dir := attrappe(t, "taub")
	bis(t, p, Running)
	p.Stop()
	if st, _, _ := p.State(); st != Stopped || p.PID() != 0 {
		t.Errorf("läuft noch: %s", st)
	}
	if _, err := os.Stat(filepath.Join(dir, "sauber.txt")); err == nil {
		t.Error("Der sollte nichts gehört haben.")
	}
}

func TestReasonFromTheConsole(t *testing.T) {
	p, _ := attrappe(t, "port")
	bis(t, p, Failed)
	if why, text := p.Why(); why != Gesperrt {
		t.Errorf("%q %s: %+v", why, text, p.Log(0))
	}
	if l := p.Log(0); !strings.Contains(l[len(l)-1].Text, "unzulässig") {
		t.Errorf("Umlaute verloren: %+v", l)
	}
	p, _ = attrappe(t, "lang")
	bis(t, p, Failed) // hinge fest, wenn die lange Zeile den Leser anhielte
}

func TestMissingServer(t *testing.T) {
	p := NewProc()
	if err := p.Start(t.TempDir()); err == nil {
		t.Fatal("gestartet?")
	}
	if why, text := p.Why(); why != Software || !strings.Contains(text, "verschwunden") {
		t.Errorf("%s auf %s: %s", why, runtime.GOOS, text)
	}
}
