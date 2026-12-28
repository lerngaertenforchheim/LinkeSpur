package server

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Status string

const (
	Stopped   Status = "stopped"
	Preparing Status = "preparing"
	Starting  Status = "starting"
	Running   Status = "running"
	Stopping  Status = "stopping"
	Failed    Status = "failed"
)

// Grund sagt, woran der Server gescheitert ist, soweit der Launcher daran etwas
// ändern kann.
type Grund string

const (
	Unklar   Grund = ""
	Belegt   Grund = "belegt"   // ein anderes Programm hat den Port
	Gesperrt Grund = "gesperrt" // Windows hält den Port zurück
	Linie    Grund = "linie"    // die Traffic-Linie fehlt oder ist kaputt
	Speicher Grund = "speicher" // die Zwischendatei der Linie ist nur halb geschrieben
	Software Grund = "software" // das Serverprogramm fehlt oder startet nicht
	Haengt   Grund = "haengt"   // läuft, rührt sich aber nicht mehr
	Zusatz   Grund = "zusatz"   // unser Zusatz für den Verkehr passt nicht
)

type Line struct {
	N     int    `json:"n"`
	Time  string `json:"time"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Proc ist der laufende AssettoServer.
type Proc struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	status  Status
	err     string
	why     Grund
	fatal   []string
	inBox   bool
	lines   []Line
	n       int
	started time.Time
	last    time.Time // letzte Zeile
	doing   string
	done    chan struct{}
	stop    bool

	Proxy  string // hier landet, was der Server unverschlüsselt aus dem Netz holen will
	OnChat func(slot int, name, text string)
	OnLap  func(name string, ms, cuts int)
}

func NewProc() *Proc { return &Proc{status: Stopped} }

func (p *Proc) State() (st Status, err string, since time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status, p.err, p.started
}

// Why sagt, woran der letzte Start gescheitert ist.
func (p *Proc) Why() (Grund, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.why, p.err
}

// Doing nennt den Schritt, an dem ein langer Start gerade sitzt.
func (p *Proc) Doing() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.doing
}

// Pulse ist das letzte Lebenszeichen: wann die letzte Zeile kam und wie viel
// Rechenzeit der Server bisher verbraucht hat.
func (p *Proc) Pulse() (line time.Time, cpu time.Duration) {
	p.mu.Lock()
	line, cmd := p.last, p.cmd
	p.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return line, 0
	}
	return line, cpuTime(cmd.Process.Pid)
}

func (p *Proc) Set(st Status, err string) {
	p.mu.Lock()
	p.status, p.err = st, err
	p.mu.Unlock()
}

// Ready trägt nach, dass der Server läuft, auch wenn er es selbst nicht gemeldet hat.
func (p *Proc) Ready() {
	p.mu.Lock()
	if p.status == Starting && p.cmd != nil {
		p.status = Running
	}
	p.mu.Unlock()
}

// Done schließt sich, sobald das laufende Serverprogramm weg ist.
func (p *Proc) Done() <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.done
}

func (p *Proc) Log(after int) []Line {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []Line{}
	for _, l := range p.lines {
		if l.N > after {
			out = append(out, l)
		}
	}
	return out
}

// PID ist die Nummer des laufenden Serverprogramms, 0 = läuft nicht.
func (p *Proc) PID() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *Proc) Start(dir string) error {
	cmd := exec.Command(Exe(dir))
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader("") // sonst wartet der Server nach einem Fehler auf einen Tastendruck
	cmd.Env = append(os.Environ(), "LINKESPUR_VERKEHR="+filepath.Join(dir, filepath.FromSlash(moveFile)))
	if p.Proxy != "" {
		// Der Server fragt bei jedem Start eine fremde Seite nach dem Standort und
		// wartet bis zu 100 Sekunden auf sie. Hier antwortet gleich der Launcher.
		cmd.Env = append(cmd.Env, "http_proxy="+p.Proxy, "HTTP_PROXY="+p.Proxy)
	}
	hide(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	p.mu.Lock()
	p.lines, p.fatal, p.inBox, p.stop = nil, nil, false, false
	p.status, p.err, p.why, p.doing = Starting, "", Unklar, ""
	p.last = time.Now()
	p.done = make(chan struct{})
	done := p.done
	p.mu.Unlock()
	hoeren()
	if err := cmd.Start(); err != nil {
		p.mu.Lock()
		p.status, p.why, p.err = Failed, Software, startError(err, dir)
		close(done)
		p.mu.Unlock()
		return err
	}
	tie(cmd)
	p.mu.Lock()
	p.cmd = cmd
	p.started = time.Now()
	p.mu.Unlock()
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			p.line(readable(sc.Bytes()))
		}
		io.Copy(io.Discard, out) // nach einer überlangen Zeile, sonst bliebe der Server beim Schreiben stehen
		err := cmd.Wait()
		p.mu.Lock()
		p.cmd = nil
		if p.stop {
			p.status, p.err = Stopped, ""
		} else {
			p.status = Failed
			var tail []string
			for _, l := range p.lines[max(0, len(p.lines)-40):] {
				tail = append(tail, l.Text)
			}
			p.why, p.err = explain(p.fatal, tail, err)
		}
		close(done)
		p.mu.Unlock()
	}()
	return nil
}

// readable macht aus einer Zeile des Servers lesbaren Text. Unter Windows
// schreibt er in der alten Zeichentabelle der Eingabeaufforderung, sonst UTF-8.
func readable(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	return fromConsole(b)
}

func (p *Proc) Stop() {
	p.mu.Lock()
	cmd, done := p.cmd, p.done
	p.stop = true
	if cmd == nil {
		if p.status != Preparing {
			p.status, p.err = Stopped, ""
		}
		p.mu.Unlock()
		return
	}
	p.status = Stopping
	p.mu.Unlock()
	interrupt(cmd)
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		cmd.Process.Kill()
		<-done
	}
	settled()
}

var (
	ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)
	lineRe = regexp.MustCompile(`^\[(\d\d:\d\d:\d\d) (\w{3})\] (.*)$`)
	chatRe = regexp.MustCompile(`^CHAT: (.+?) \((\d+)\): (.*)$`)
	lapRe  = regexp.MustCompile(`^Lap completed by (.+), (\d+) cuts, laptime (\d+):(\d+)\.(\d{3})`)
	barRe  = regexp.MustCompile(`^[═=]{20,}$`)
)

// Was bei großen Maps lange dauert, steht auch so im Launcher.
var slow = []struct{ log, text string }{
	{"Cached AI spline not found", "Traffic-Linie wird berechnet (nur beim ersten Mal)"},
	{"Adjacent lane detection", "Traffic-Linie wird berechnet (nur beim ersten Mal)"},
	{"Starting HTTP server", "Server macht auf"},
}

func (p *Proc) line(raw string) {
	raw = strings.TrimRight(ansiRe.ReplaceAllString(raw, ""), " \r")
	if raw == "" {
		return
	}
	p.mu.Lock()
	p.last = time.Now()
	if barRe.MatchString(raw) {
		p.inBox = !p.inBox
		p.mu.Unlock()
		return
	}
	l := Line{Text: raw}
	if m := lineRe.FindStringSubmatch(raw); m != nil {
		l.Time, l.Level, l.Text = m[1], m[2], m[3]
	}
	if p.inBox && len(p.fatal) < 6 {
		p.fatal = append(p.fatal, raw)
	}
	if p.status == Starting {
		for _, s := range slow {
			if strings.HasPrefix(l.Text, s.log) {
				p.doing = s.text
			}
		}
		if strings.HasPrefix(l.Text, "Server startup completed") {
			p.status, p.doing = Running, ""
		}
	}
	p.n++
	l.N = p.n
	p.lines = append(p.lines, l)
	if len(p.lines) > 400 {
		p.lines = p.lines[len(p.lines)-400:]
	}
	chat, lap := p.OnChat, p.OnLap
	p.mu.Unlock()
	if m := chatRe.FindStringSubmatch(l.Text); m != nil && chat != nil {
		slot, _ := strconv.Atoi(m[2])
		chat(slot, m[1], m[3])
	} else if m := lapRe.FindStringSubmatch(l.Text); m != nil && lap != nil {
		n := func(i int) int { v, _ := strconv.Atoi(m[i]); return v }
		lap(m[1], (n(3)*60+n(4))*1000+n(5), n(2))
	}
}

func hasAny(s string, list ...string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return strings.Contains(s, x) })
}

// explain macht aus der Fehlermeldung des Servers etwas Lesbares und sagt, was
// sich daran beheben lässt. fatal ist der Kasten am Ende, tail die letzten Zeilen.
func explain(fatal, tail []string, err error) (Grund, string) {
	msg := strings.Join(fatal, " ")
	low := strings.ToLower(msg + " " + strings.Join(tail, " "))
	low = strings.ReplaceAll(low, "loaded plugin "+strings.ToLower(plugin), "") // steht bei jedem Start da
	switch {
	// Windows meldet Netzfehler in der Sprache des Systems.
	case hasAny(low, "address already in use", "server running on the same ports", "only one usage of each socket", "nur jeweils einmal verwendet"):
		return Belegt, "Ein Port ist schon belegt. Unter „Hosten“, „Netz“ siehst du, von wem."
	case hasAny(low, "forbidden by its access permissions", "zugriffsrechte des sockets"):
		return Gesperrt, "Windows hält einen der Ports zurück. Nimm unter „Hosten“, „Netz“ einen anderen."
	case strings.Contains(low, strings.ToLower(plugin)):
		return Zusatz, "Der Verkehr mit Spurwechsel startet hier nicht."
	case hasAny(low, "accessviolationexception", "unsupported ai cache file version") || err != nil && hasAny(err.Error(), "0xc0000005", "segmentation fault"):
		return Speicher, "Die berechnete Traffic-Linie ist beschädigt."
	case hasAny(low, "no ai splines found", "no ai folder found"):
		return Linie, "Für diese Map fehlt die Traffic-Linie."
	case strings.Contains(low, "mismatched ai spline"):
		return Linie, "Die Traffic-Linie gehört zu einer anderen Map."
	case hasAny(low, "unknown spline version", "count of spline points does not match", "beyond the end of the stream", "central directory"):
		return Linie, "Die Traffic-Linie dieser Map ist beschädigt."
	case hasAny(low, "outofmemoryexception", "out of memory", "nicht genügend arbeitsspeicher"):
		return Unklar, "Dem PC ist der Arbeitsspeicher ausgegangen. Schließ andere Programme oder nimm weniger Verkehr."
	case hasAny(low, "badimageformatexception", "dllnotfoundexception", "could not load file or assembly", "failed to extract", "hostfxr", "failed to load the dll"):
		return Software, "Die Server-Software ist unvollständig."
	case msg != "":
		return Unklar, "Der Server ist ausgestiegen: " + msg
	case err != nil:
		return Unklar, "Der Server ist ausgestiegen (" + err.Error() + ")."
	}
	return Unklar, "Der Server hat sich beendet."
}

// startError erklärt, warum das Programm gar nicht erst losläuft.
func startError(err error, dir string) string {
	low := strings.ToLower(err.Error())
	switch {
	case hasAny(low, "virus", "unwanted software", "unerwünschte"):
		return "Dein Virenscanner blockiert den Server. Trag diesen Ordner als Ausnahme ein: " + dir
	case hasAny(low, "access is denied", "zugriff verweigert", "permission denied"):
		return "Windows lässt den Server nicht starten, oft ist das der Virenscanner. Trag diesen Ordner als Ausnahme ein: " + dir
	case hasAny(low, "cannot find", "no such file", "nicht finden", "not found"):
		return "Das Serverprogramm ist verschwunden. Oft hat es der Virenscanner gelöscht. Trag diesen Ordner als Ausnahme ein: " + dir
	}
	return "Der Server ließ sich nicht starten: " + err.Error()
}
