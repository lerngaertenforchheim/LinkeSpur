package app

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"linkespur/internal/netz"
	"linkespur/internal/server"
)

// Als „AssettoServer“ gestartet spielt das Testprogramm selbst den Server. Was
// er dabei anstellt, steht im Drehbuch, eine Zeile je Start.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "AssettoServer" {
		fakeServer()
		return
	}
	netz.Lookups = nil
	hubAuf()
	beat = 50 * time.Millisecond
	Blink = func() { blinks.Add(1) }
	os.Exit(m.Run())
}

var blinks atomic.Int32

func fakeServer() {
	find := func(file, re string) string {
		raw, _ := os.ReadFile(file)
		if m := regexp.MustCompile(re).FindStringSubmatch(string(raw)); m != nil {
			return strings.TrimSpace(m[1])
		}
		return ""
	}
	note := func(file, line string) {
		f, _ := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		fmt.Fprintln(f, line)
		f.Close()
	}
	web, _ := strconv.Atoi(find("cfg/server_cfg.ini", `(?m)^HTTP_PORT=(\d+)`))
	rcon := find("cfg/extra_cfg.yml", `RconPort: (\d+)`)
	past, _ := os.ReadFile("../laeufe")
	book, _ := os.ReadFile("../drehbuch")
	lines := strings.Split(strings.TrimSpace(string(book)), "\n")
	turn := lines[min(strings.Count(string(past), "\n"), len(lines)-1)]
	note("../laeufe", fmt.Sprintf("%s %d bots=%s map=%s", turn, web, find("cfg/extra_cfg.yml", `EnableAi: (\w+)`), find("cfg/server_cfg.ini", `(?m)^TRACK=.*?([\w-]+)\r?$`)))
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	bar := strings.Repeat("═", 60)
	switch turn {
	case "haengt":
		<-stop
		return
	case "port":
		fmt.Println(bar + "\nThere is already a server running on the same ports.\n" + bar)
		os.Exit(1)
	case "linie":
		fmt.Println(bar + "\nNo AI splines found. Please put at least one\n" + bar)
		os.Exit(1)
	}
	mute := false
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("wwwroot"))))
	mux.HandleFunc("/api/details", func(w http.ResponseWriter, r *http.Request) {
		if mute {
			time.Sleep(time.Minute)
		}
		seats, _ := os.ReadFile("../plaetze")
		if len(seats) == 0 {
			seats = []byte(`{"Model":"auto","IsConnected":false,"IsEntryList":true}`)
		}
		fmt.Fprintf(w, `{"name":"x","track":"%s","trackBase":"%[1]s","port":1,"players":{"Cars":[%s]}}`, find("cfg/server_cfg.ini", `(?m)^TRACK=.*?([\w-]+)\r?$`), seats)
	})
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(web))
	if err != nil {
		panic(err)
	}
	go http.Serve(l, mux)
	c, err := net.Listen("tcp", "127.0.0.1:"+rcon)
	if err != nil {
		panic(err)
	}
	go func() {
		for {
			x, err := c.Accept()
			if err != nil {
				return
			}
			go func() {
				defer x.Close()
				for {
					var size int32
					if binary.Read(x, binary.LittleEndian, &size) != nil {
						return
					}
					b := make([]byte, size)
					io.ReadFull(x, b)
					if b[4] == 2 {
						note("../befehle", strings.TrimRight(string(b[8:]), "\x00"))
					}
					binary.Write(x, binary.LittleEndian, int32(10))
					x.Write(append(append([]byte{}, b[:4]...), 0, 0, 0, 0, 0, 0))
				}
			}()
		}
	}()
	fmt.Println("[12:00:00 INF] Server startup completed in 1ms")
	kind, arg, _ := strings.Cut(turn, " ")
	ms, _ := strconv.Atoi(arg)
	switch kind {
	case "stirbt":
		time.Sleep(time.Duration(ms) * time.Millisecond)
		os.Exit(3)
	case "speicher":
		time.Sleep(200 * time.Millisecond)
		fmt.Println("Fatal error. System.AccessViolationException: Attempted to read or write protected memory.")
		os.Exit(134)
	case "stumm":
		time.Sleep(time.Duration(ms) * time.Millisecond)
		mute = true
	case "ruft": // schreibt in den Chat, was in der Datei steht
		for n := 0; ; n++ {
			raw, _ := os.ReadFile("../chat")
			if all := strings.Split(strings.TrimSpace(string(raw)), "\n"); n < len(all) && all[n] != "" {
				fmt.Println("[12:00:00 INF] " + all[n])
			} else {
				n--
			}
			select {
			case <-stop:
				return
			case <-time.After(30 * time.Millisecond):
			}
		}
	}
	<-stop
}

type buehne struct {
	*App
	t    *testing.T
	data string
}

// onStage baut einen Launcher mit nachgebautem Server auf.
func onStage(t *testing.T, book string, change func(*server.Settings)) buehne {
	a, data := testApp(t, "")
	dir := filepath.Join(data, "server")
	os.MkdirAll(dir, 0o755)
	self, _ := os.Executable()
	if err := os.Symlink(self, server.Exe(dir)); err != nil {
		t.Skip(err)
	}
	write(t, filepath.Join(dir, "version.txt"), server.Version)
	write(t, filepath.Join(data, "drehbuch"), book)
	port := 20000 + os.Getpid()%5000 + len(t.Name())*17
	a.store.edit(func(c *Config) {
		s := &c.Settings
		s.Mode, s.Track, s.Car, s.Cars = "cruise", "meine-map", "auto", []string{"auto"}
		s.Port, s.HTTPPort, s.UPnP, s.Direct = port, port+1, false, false
		if change != nil {
			change(s)
		}
	})
	t.Cleanup(a.Stop)
	return buehne{a, t, data}
}

func (s buehne) runs() []string {
	raw, _ := os.ReadFile(filepath.Join(s.data, "laeufe"))
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func (s buehne) story() string {
	out := ""
	for _, e := range s.State(true).Events {
		out += e.Text + "\n"
	}
	return out
}

func (s buehne) until(what string, ok func() bool) {
	s.t.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	st, msg, _ := s.proc.State()
	s.t.Fatalf("%s: %s %q\n%s\n%s", what, st, msg, strings.Join(s.runs(), "\n"), s.story())
}

func (s buehne) alive() bool { x := s.State(true); return x.Status == server.Running && x.Live.OK }

func TestComesBackAfterCrash(t *testing.T) {
	s := onStage(t, "speicher\nstirbt 700\nok", nil)
	write(t, filepath.Join(s.data, "server/cache/x.aic"), "halb")
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	seen := map[server.Status]bool{}
	s.until("läuft wieder", func() bool {
		seen[s.State(true).Status] = true
		return len(s.runs()) == 3 && s.alive()
	})
	if seen[server.Failed] || seen[server.Stopped] {
		t.Error("zwischendurch sah es aus, als sei der Server weg", seen)
	}
	if left, _ := filepath.Glob(filepath.Join(s.data, "server/cache/*.aic")); len(left) > 0 {
		t.Error("kaputte Zwischendatei liegt noch da")
	}
	if e := s.story(); !strings.Contains(e, "neu berechnen") || !strings.Contains(e, "startet ihn neu") {
		t.Error(e)
	}
	s.Stop()
	s.until("gestoppt", func() bool { return s.State(true).Status == server.Stopped })
	if err := s.Start(); err != nil {
		t.Error("Neustart gleich danach:", err)
	}
}

func TestGivesUpWithReason(t *testing.T) {
	s := onStage(t, "stirbt 50", nil)
	s.Start()
	s.until("gibt auf", func() bool { return s.State(true).Status == server.Failed })
	if n := len(s.runs()); n < 2 || n > 4 {
		t.Error("Versuche:", n)
	}
	if x := s.State(true); !strings.Contains(x.Error, "ausgestiegen") || x.Active != nil {
		t.Errorf("%+v", x.Error)
	}
}

func TestFrozenServerIsReplaced(t *testing.T) {
	a, b := stillStart, stillRun
	stillStart, stillRun = 3*time.Second, time.Second
	local.Timeout = 300 * time.Millisecond
	defer func() { stillStart, stillRun, local.Timeout = a, b, 4*time.Second }()
	s := onStage(t, "haengt\nstumm 500\nok", nil)
	s.Start()
	s.until("ersetzt", func() bool { return len(s.runs()) == 3 && s.alive() })
	if e := s.story(); !strings.Contains(e, "aufgehängt") || !strings.Contains(e, "nicht mehr geantwortet") {
		t.Error(e)
	}
}

func TestMovesToFreePort(t *testing.T) {
	s := onStage(t, "port\nok", nil)
	set := s.store.get().Settings
	l, err := net.Listen("tcp", ":"+strconv.Itoa(set.HTTPPort))
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	s.Start()
	s.until("ausgewichen", func() bool { return len(s.runs()) == 2 && s.alive() })
	x := s.State(true)
	if x.Active.HTTPPort == set.HTTPPort || x.Settings.HTTPPort != set.HTTPPort || x.Changed {
		t.Error(x.Active.HTTPPort, x.Settings.HTTPPort, x.Changed)
	}
}

func TestSwitchesMapAndGoesBack(t *testing.T) {
	old := countdown
	countdown = 600 * time.Millisecond
	defer func() { countdown = old }()
	s := onStage(t, "ruft\nok\nstirbt 50\nstirbt 50\nstirbt 50\nok", nil)
	for _, id := range []string{"zweite-map", "dritte"} {
		write(t, filepath.Join(s.root, "content/tracks", id, "ui/ui_track.json"), `{"name":"`+strings.ToUpper(id)+`","pitboxes":"20"}`)
	}
	n := s.State(true).LibN
	s.Rescan()
	s.until("eingelesen", func() bool { return s.State(true).LibN > n })
	write(t, filepath.Join(s.data, "plaetze"), `{"Model":"auto","DriverName":"Ada","IsConnected":true,"IsEntryList":true},{"Model":"auto","DriverName":"Bo","IsConnected":true,"IsEntryList":true}`)
	s.Start()
	s.until("läuft", func() bool { return s.alive() && len(s.State(true).Live.Players) == 2 })
	info := s.State(true)
	want := 0
	for _, m := range info.Maps {
		if m.Track == "zweite-map" {
			want = m.N
		}
	}
	if len(info.Maps) != 3 || want == 0 {
		t.Fatalf("%+v", info.Maps)
	}
	first := s.sess.run
	// Eine von zwei Stimmen reicht nicht, dieselbe zweimal auch nicht.
	write(t, filepath.Join(s.data, "chat"), fmt.Sprintf("CHAT: Ada (0): Map %d\nCHAT: Ada (0): map %d: egal\n", want, want))
	s.until("gezählt", func() bool { return s.State(true).Votes[want] == 1 })
	time.Sleep(200 * time.Millisecond)
	if s.State(true).Soon != nil {
		t.Fatal("wechselt schon nach einer Stimme")
	}
	write(t, filepath.Join(s.data, "chat"), fmt.Sprintf("CHAT: Ada (0): Map %d\nCHAT: Ada (0): map %d: egal\nCHAT: Bo (1): Map %d\n", want, want, want))
	s.until("angesagt", func() bool {
		raw, _ := os.ReadFile(filepath.Join(s.data, "server/wwwroot/linkespur/runde.json"))
		return strings.Contains(string(raw), `"next":{"track":"zweite-map"`) && strings.Contains(string(raw), first)
	})
	s.until("gewechselt", func() bool { return len(s.runs()) == 2 && s.alive() })
	x := s.State(true)
	if !strings.Contains(s.runs()[1], "map=zweite-map") || s.sess.run == first || x.Soon != nil || x.Settings.Track != "zweite-map" || x.Changed || len(x.Votes) != 0 {
		t.Fatalf("%v %+v", s.runs(), x.Soon)
	}
	said, _ := os.ReadFile(filepath.Join(s.data, "befehle"))
	if !strings.Contains(string(said), "1 von 2 Stimmen") || !strings.Contains(string(said), "ZWEITE-MAP. Alle kommen") {
		t.Errorf("%s", said)
	}
	if s.Switch("zweite-map", "") == nil || s.Switch("fehlt", "") == nil {
		t.Error("unsinniger Wechsel geht")
	}
	// Die dritte Map stürzt immer ab: zurück auf die zweite.
	s.until("bewährt", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.sess.before == nil })
	if err := s.Switch("dritte", ""); err != nil {
		t.Fatal(err)
	}
	s.until("zurück", func() bool { r := s.runs(); return len(r) == 6 && s.alive() })
	if r := s.runs(); !strings.Contains(r[2], "map=dritte") || !strings.Contains(r[5], "map=zweite-map") || !strings.Contains(s.story(), "vorige Map") {
		t.Fatal(strings.Join(r, "\n"), s.story())
	}
	// Absagen
	if err := s.Switch("dritte", ""); err != nil {
		t.Fatal(err)
	}
	s.until("angekündigt", func() bool { x := s.State(true).Soon; return x != nil && x.At > 0 })
	s.CancelSwitch()
	s.until("abgesagt", func() bool { return s.State(true).Soon == nil && strings.Contains(s.story(), "abgesagt") })
	if len(s.runs()) != 6 {
		t.Error("trotzdem gewechselt")
	}
}
