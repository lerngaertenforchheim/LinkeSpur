package neu

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"linkespur/internal/server"
)

// Das Testprogramm spielt den Launcher selbst: Hinten angehängt steht, welche
// Fassung es ist und wie es sich benimmt.
type rolle struct {
	Version string
	Art     string // lebt | stirbt | haengt | spaet | falsch | hilflos
}

const marke = "\n#ROLLE"

func ich() (r rolle) {
	exe, _ := os.Executable()
	raw, _ := os.ReadFile(exe)
	if i := bytes.LastIndex(raw, []byte(marke+"{")); i > 0 {
		json.Unmarshal(raw[i+len(marke):], &r)
	}
	return r
}

func bauen(t *testing.T, to string, r rolle) {
	t.Helper()
	exe, _ := os.Executable()
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	end, _ := json.Marshal(r)
	raw = append(append(raw, marke...), end...)
	os.MkdirAll(filepath.Dir(to), 0o755)
	if err := os.WriteFile(to, raw, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestMain(m *testing.M) {
	r := ich()
	if r.Version == "" {
		os.Exit(m.Run())
	}
	anlauf, zuMachen, luft, sperre, gnade, hoch, takt = 300*time.Millisecond, 8*time.Second, 50*time.Millisecond, 3*time.Second, 600*time.Millisecond, 3*time.Second, 20*time.Millisecond
	fluechtig = func(string) bool { return false } // die Tests laufen selbst im Temp-Ordner
	args := os.Args[1:]
	switch {
	case len(args) == 2 && args[0] == "-probe":
		if r.Art == "falsch" || args[1] != r.Version {
			os.Exit(3)
		}
	case len(args) == 2 && args[0] == "-wechsel":
		if r.Art == "hilflos" { // als hätte ihn der Virenscanner beendet
			os.Exit(1)
		}
		Wechseln(args[1])
	case args[0] == "-seite": // ein zweites Fenster, das noch offen ist
		time.Sleep(4 * time.Second)
	default: // -data ORDNER [umsteigen]
		dir := args[1]
		f, _ := os.OpenFile(filepath.Join(dir, "log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		fmt.Fprintf(f, "%s %s\n", r.Version, strings.Join(args[2:], ","))
		f.Close()
		if len(args) > 2 && args[2] == "umsteigen" {
			if err := Umsteigen(dir, Neue(dir), r.Version, args[3], []string{"-data", dir, "ä b"}); err != nil {
				os.WriteFile(filepath.Join(dir, "fehler.txt"), []byte(err.Error()), 0o644)
				os.Exit(1)
			}
			time.Sleep(300 * time.Millisecond)
			return
		}
		switch r.Art {
		case "stirbt":
			os.Exit(2)
		case "haengt":
			time.Sleep(time.Minute)
		case "spaet":
			time.Sleep(1500 * time.Millisecond)
		}
		Lebt(dir, r.Version)
	}
}

func TestNeuer(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{
		{"2.2", "2.1", true}, {"2.10", "2.9", true}, {"2.2.1", "2.2", true}, {"3.0", "2.99.9", true}, {"2.2", "2.2", false},
		{"2.2.0", "2.2", false}, {"2.1", "2.2", false}, {"2.2", "2.2.1", false}, {"", "2.2", false}, {"2.x", "2.2", false},
		{"99", "2.2", false}, {"v2.3", "2.2", false}, {"2.3/../../x", "2.2", false}, {"2.3", "", false}, {"2.3.4.5", "2.2", false},
	} {
		if Neuer(x.a, x.b) != x.want {
			t.Errorf("Neuer(%q, %q) ist nicht %v", x.a, x.b, x.want)
		}
	}
}

// github spielt GitHub nach.
type github struct {
	api, link, id int // Antwort der beiden Wege und Nummer des Speichers
	tag, digest   string
	datei         []byte
	exe           string
	fertig        string
	entwurf       bool
	zettel        string
	wege          []string
}

func (g *github) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.wege = append(g.wege, r.URL.Path)
	host := "http://" + r.Host
	switch p := r.URL.Path; {
	case p == "/repositories/77/releases/latest":
		if g.api != 200 {
			w.WriteHeader(g.api)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": g.tag, "draft": g.entwurf, "prerelease": false, "body": "Neu eins\nNeu zwei", "assets": []any{
			map[string]any{"name": "LinkeSpur.zip", "state": "uploaded", "size": 5, "digest": "sha256:00", "browser_download_url": host + "/x"},
			map[string]any{"name": g.exe, "state": g.fertig, "size": len(g.datei), "digest": g.digest, "browser_download_url": host + "/laden/LinkeSpur.exe"},
		}})
	case p == "/ich/spur/releases/latest/download/update.json":
		if g.link != 200 {
			w.WriteHeader(g.link)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/github-production-release-asset/%d/abc", g.id), http.StatusFound)
	case strings.HasPrefix(p, "/github-production-release-asset/"):
		w.Write([]byte(g.zettel))
	case p == "/laden/LinkeSpur.exe", p == "/ich/spur/releases/download/v2.3/LinkeSpur.exe":
		w.Write(g.datei)
	default:
		w.WriteHeader(404)
	}
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func hub(t *testing.T) *github {
	b := []byte("ein Programm")
	g := &github{api: 200, link: 200, id: 77, tag: "v2.3", digest: "sha256:" + sum(b), datei: b, exe: "LinkeSpur.exe", fertig: "uploaded"}
	g.zettel = fmt.Sprintf(`{"version":"2.3","size":%d,"sha256":"%s","text":"Vom Zettel"}`, len(b), strings.ToUpper(sum(b)))
	s := httptest.NewServer(g)
	t.Cleanup(s.Close)
	n, m, a, p := Name, Nummer, API, Seite
	t.Cleanup(func() { Name, Nummer, API, Seite = n, m, a, p })
	Name, Nummer, API, Seite = "ich/spur", "77", s.URL+"/repositories/", s.URL+"/"
	return g
}

func TestNeueste(t *testing.T) {
	for _, x := range []struct {
		name, text, fehler string
		tun                func(*github)
	}{
		{"alles da", "Neu eins\nNeu zwei", "", func(*github) {}},
		{"anderer Dateiname", "Neu eins\nNeu zwei", "", func(g *github) { g.exe = "LinkeSpur.1.exe" }},
		{"ohne Prüfsumme gilt der Zettel", "Vom Zettel", "", func(g *github) { g.digest = "" }},
		{"zu viele Anfragen", "Vom Zettel", "", func(g *github) { g.api = 403 }},
		{"Störung", "Vom Zettel", "", func(g *github) { g.api = 502 }},
		{"noch nicht hochgeladen", "Vom Zettel", "", func(g *github) { g.fertig = "open" }},
		{"beide Wege zu", "", "keine Anfragen", func(g *github) { g.api, g.link = 403, 404 }},
		{"nichts veröffentlicht", "", ErrNichts.Error(), func(g *github) { g.api, g.link = 404, 404 }},
		{"Name gehört jemand anderem", "", "keine Anfragen", func(g *github) { g.api, g.id = 429, 78 }},
		{"Zettel ohne Prüfsumme", "", "antwortet mit 500", func(g *github) { g.api, g.zettel = 500, `{"version":"2.3","size":5}` }},
		{"Zettel mit Pfad statt Nummer", "", "antwortet mit 500", func(g *github) { g.api, g.zettel = 500, strings.Replace(g.zettel, "2.3", "2.3/../..", 1) }},
		{"Entwurf", "", "noch nicht fertig", func(g *github) { g.entwurf, g.link = true, 404 }},
		{"krumme Nummer", "", "unvollständig", func(g *github) { g.tag, g.link = "neu", 404 }},
	} {
		g := hub(t)
		x.tun(g)
		a, err := Neueste(context.Background())
		if x.fehler != "" {
			if err == nil || !strings.Contains(err.Error(), x.fehler) {
				t.Errorf("%s: %v statt %q", x.name, err, x.fehler)
			}
			continue
		}
		if err != nil || a.Version != "2.3" || a.Text != x.text || a.Size != int64(len(g.datei)) || a.Sum != sum(g.datei) {
			t.Errorf("%s: %+v %v", x.name, a, err)
			continue
		}
		to := filepath.Join(t.TempDir(), "neu.exe")
		if err := Laden(context.Background(), a, to, nil); err == nil || strings.Contains(err.Error(), "beschädigt") {
			t.Errorf("%s: %v, sollte erst beim Start scheitern", x.name, err) // es ist ja kein Programm
		}
		if _, err := os.Stat(to); err == nil {
			t.Errorf("%s: ein unbrauchbares Programm bleibt liegen", x.name)
		}
	}
}

func TestLaden(t *testing.T) {
	dir := t.TempDir()
	to := filepath.Join(dir, "neu.exe")
	bauen(t, filepath.Join(dir, "vorlage"), rolle{"2.3", "lebt"})
	raw, _ := os.ReadFile(filepath.Join(dir, "vorlage"))
	g := hub(t)
	g.datei, g.digest = raw, "sha256:"+sum(raw)
	a, err := Neueste(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var done, total int64
	if err := Laden(context.Background(), a, to, func(d, n int64) { done, total = d, n }); err != nil || done < 1 || done > a.Size || total != a.Size {
		t.Fatal(err, done, total, a.Size)
	}
	n := len(g.wege)
	if err := Laden(context.Background(), a, to, nil); err != nil || len(g.wege) != n {
		t.Fatal("liegt schon da, wird aber noch einmal geladen:", err)
	}
	// Unterwegs verändert
	b := *a
	b.Sum = sum([]byte("anders"))
	if err := Laden(context.Background(), &b, to, nil); err == nil || !strings.Contains(err.Error(), "beschädigt") {
		t.Fatal(err)
	}
	if _, err := os.Stat(to); err == nil {
		t.Fatal("die veränderte Datei bleibt liegen")
	}
	// Die Datei stimmt, ist aber eine andere Fassung als versprochen.
	b = *a
	b.Version = "2.4"
	if err := Laden(context.Background(), &b, to, nil); err == nil || !strings.Contains(err.Error(), "läuft auf diesem PC nicht") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Laden(ctx, a, to, nil); err == nil {
		t.Fatal("abgebrochen und trotzdem fertig")
	}
}

type stand struct{ exe, dir string }

// spielen lässt einen Launcher 2.2 auf 2.3 umsteigen und wartet, bis Ruhe ist.
func spielen(t *testing.T, neu rolle, vorher func(stand)) (s stand, log string) {
	t.Helper()
	base := t.TempDir()
	s = stand{filepath.Join(base, "Spiele ä & (1)", "Linke Spur (2).exe"), filepath.Join(base, "Daten ü", "update")}
	bauen(t, s.exe, rolle{"2.2", "lebt"})
	bauen(t, Neue(s.dir), neu)
	if vorher != nil {
		vorher(s)
	}
	out, err := exec.Command(s.exe, "-data", s.dir, "umsteigen", neu.Version).CombinedOutput()
	if err != nil {
		f, _ := os.ReadFile(filepath.Join(s.dir, "fehler.txt"))
		t.Fatalf("%v %s %s", err, out, f)
	}
	return s, s.warten(t)
}

func (s stand) warten(t *testing.T) string {
	t.Helper()
	last, seit := "", time.Now()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		raw, _ := os.ReadFile(filepath.Join(s.dir, "log.txt"))
		if now := string(raw) + Lesen(s.dir).Stand; now != last {
			last, seit = now, time.Now()
		} else if time.Since(seit) > 4*time.Second {
			break
		}
	}
	raw, _ := os.ReadFile(filepath.Join(s.dir, "log.txt"))
	return string(raw)
}

func (s stand) fassung(t *testing.T) string {
	t.Helper()
	for _, v := range []string{"2.2", "2.3"} {
		if exec.Command(s.exe, "-probe", v).Run() == nil {
			return v
		}
	}
	return "kaputt"
}

func (s stand) sauber(t *testing.T) {
	t.Helper()
	l, _ := os.ReadDir(filepath.Dir(s.exe))
	if len(l) != 1 {
		t.Errorf("im Ordner des Nutzers liegt mehr als das Programm: %v", l)
	}
}

func TestUmstieg(t *testing.T) {
	t.Parallel()
	s, log := spielen(t, rolle{"2.3", "lebt"}, nil)
	if p := Lesen(s.dir); s.fassung(t) != "2.3" || p.Stand != Getauscht || p.Von != "2.2" || log != "2.2 umsteigen,2.3\n2.3 ä b\n" {
		t.Fatalf("%s %+v\n%s", s.fassung(t), p, log)
	}
	s.sauber(t)
	// Und zurück: Die Kopie der alten Fassung ist jetzt die neue.
	if exec.Command(Alte(s.dir), "-probe", "2.2").Run() != nil {
		t.Fatal("die Kopie der alten Fassung fehlt")
	}
	os.Remove(Neue(s.dir))
	if err := kopie(Alte(s.dir), Neue(s.dir)); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(s.exe, "-data", s.dir, "umsteigen", "2.2").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	s.warten(t)
	if s.fassung(t) != "2.2" || exec.Command(Alte(s.dir), "-probe", "2.3").Run() != nil {
		t.Fatal("der Weg zurück klappt nicht")
	}
	s.sauber(t)
}

func TestNeueStirbt(t *testing.T) {
	t.Parallel()
	s, log := spielen(t, rolle{"2.3", "stirbt"}, nil)
	if p := Lesen(s.dir); s.fassung(t) != "2.2" || p.Stand != Zurueck || p.Grund == "" || log != "2.2 umsteigen,2.3\n2.3 ä b\n2.2 ä b\n" {
		t.Fatalf("%s %+v\n%s", s.fassung(t), p, log)
	}
	s.sauber(t)
}

func TestNeueHaengt(t *testing.T) {
	t.Parallel()
	s, log := spielen(t, rolle{"2.3", "haengt"}, nil)
	if p := Lesen(s.dir); s.fassung(t) != "2.2" || p.Stand != Zurueck || log != "2.2 umsteigen,2.3\n2.3 ä b\n2.2 ä b\n" {
		t.Fatalf("%s %+v\n%s", s.fassung(t), p, log)
	}
	s.sauber(t)
}

func TestNeueBrauchtLange(t *testing.T) {
	t.Parallel()
	if s, log := spielen(t, rolle{"2.3", "spaet"}, nil); s.fassung(t) != "2.3" || strings.Count(log, "\n") != 2 {
		t.Fatal(s.fassung(t), log)
	}
}

// Ein Fenster mit einer Mod-Seite ist dasselbe Programm und hält die Datei fest.
func TestZweitesFensterOffen(t *testing.T) {
	t.Parallel()
	var page *exec.Cmd
	s, _ := spielen(t, rolle{"2.3", "lebt"}, func(s stand) {
		page = exec.Command(s.exe, "-seite", "x")
		page.Start()
	})
	page.Wait()
	if s.fassung(t) != "2.3" {
		t.Fatal(s.fassung(t))
	}
}

// Lässt sich neben dem Programm nichts ablegen, bleibt alles, wie es ist.
func TestOrdnerGesperrt(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	s := stand{filepath.Join(base, "LinkeSpur.exe"), filepath.Join(base, "update")}
	bauen(t, s.exe, rolle{"2.2", "lebt"})
	bauen(t, Neue(s.dir), rolle{"2.3", "lebt"})
	os.MkdirAll(filepath.Join(s.exe+".neu", "voll"), 0o755)
	if exec.Command(s.exe, "-data", s.dir, "umsteigen", "2.3").Run() == nil {
		t.Fatal("kein Fehler")
	}
	raw, _ := os.ReadFile(filepath.Join(s.dir, "fehler.txt"))
	if s.fassung(t) != "2.2" || Lesen(s.dir).Stand != "" || !strings.HasPrefix(string(raw), base) {
		t.Fatal(s.fassung(t), Lesen(s.dir), string(raw))
	}
}

// Stirbt der Helfer gleich, bleibt der Launcher auf und sagt es.
func TestHelferStirbt(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	s := stand{filepath.Join(base, "da", "LinkeSpur.exe"), filepath.Join(base, "update")}
	bauen(t, s.exe, rolle{"2.2", "hilflos"})
	bauen(t, Neue(s.dir), rolle{"2.3", "lebt"})
	if exec.Command(s.exe, "-data", s.dir, "umsteigen", "2.3").Run() == nil {
		t.Fatal("kein Fehler")
	}
	raw, _ := os.ReadFile(filepath.Join(s.dir, "fehler.txt"))
	if s.fassung(t) != "2.2" || Lesen(s.dir).Stand != "" || !strings.Contains(string(raw), "Helfer") {
		t.Fatal(s.fassung(t), Lesen(s.dir), string(raw))
	}
	s.sauber(t)
}

// Wer mitten im Umstieg noch einmal klickt, startet nichts dazwischen.
func TestUnterwegs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Daten ü", "update")
	os.MkdirAll(dir, 0o755)
	p := Plan{Exe: "x", Stand: Wartet}
	if err := p.Merken(dir); err != nil {
		t.Fatal(err)
	}
	if Unterwegs(dir) {
		t.Error("ohne Helfer ist nichts unterwegs")
	}
	frei := melden(dir)
	if Unterwegs(dir) != (runtime.GOOS == "windows") || Unterwegs(t.TempDir()) {
		t.Error("der Helfer meldet sich nicht")
	}
	p.Stand = Getauscht
	p.Merken(dir)
	if Unterwegs(dir) {
		t.Error("die neue Fassung darf nicht warten")
	}
	p.Stand = Wartet
	p.Merken(dir)
	if frei(); Unterwegs(dir) {
		t.Error("der Helfer ist weg und sperrt noch")
	}
}

func TestSchreibschutz(t *testing.T) {
	t.Parallel()
	s, _ := spielen(t, rolle{"2.3", "lebt"}, func(s stand) { os.Chmod(s.exe, 0o555) })
	if s.fassung(t) != "2.3" {
		t.Fatal(s.fassung(t))
	}
}

// Was schon im Weg liegt, stört nicht.
func TestResteVonGestern(t *testing.T) {
	t.Parallel()
	s, _ := spielen(t, rolle{"2.3", "lebt"}, func(s stand) {
		os.WriteFile(s.exe+".neu", []byte("halb"), 0o644)
		os.WriteFile(s.exe+".alt", []byte("halb"), 0o644)
		os.WriteFile(lebtDatei(s.dir), []byte("2.3"), 0o644)
		os.WriteFile(planDatei(s.dir), []byte("{kaputt"), 0o644)
		os.WriteFile(Alte(s.dir), []byte("halb"), 0o444)
	})
	if s.fassung(t) != "2.3" || Lesen(s.dir).Stand != Getauscht {
		t.Fatal(s.fassung(t), Lesen(s.dir))
	}
}

func TestAusDerZip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Setenv("LINKESPUR_ZIP", "1")
		if _, err := Ort(); err != ErrZip {
			t.Fatal(err)
		}
		return
	}
	drin := filepath.Join(t.TempDir(), "LinkeSpur.exe") // liegt im Temp-Ordner
	os.WriteFile(drin, nil, 0o644)
	if !imTemp(drin) || imTemp(`C:\Spiele\Temp\LinkeSpur.exe`) || imTemp(os.TempDir()+`x\LinkeSpur.exe`) {
		t.Fatal("erkennt den Temp-Ordner nicht")
	}
}

// Der Helfer tut nichts, wenn nichts bereitliegt.
func TestHelferOhnePlan(t *testing.T) {
	dir := t.TempDir()
	Wechseln(dir)
	Plan{Exe: filepath.Join(dir, "x.exe"), Stand: Getauscht}.Merken(dir)
	Wechseln(dir)
	if l, _ := os.ReadDir(dir); len(l) != 1 {
		t.Fatal(l)
	}
}

type mitAusweis struct{ key string }

func (m mitAusweis) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "api.github.com" {
		r = r.Clone(r.Context())
		r.Header.Set("Authorization", "Bearer "+m.key)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// TestEchtesGitHub fragt nach dem Veröffentlichen, ob die neue Fassung auf
// beiden Wegen ankommt.
func TestEchtesGitHub(t *testing.T) {
	if os.Getenv("LINKESPUR_GITHUB") == "" {
		t.Skip("nur nach dem Veröffentlichen")
	}
	if !Da() {
		t.Fatal("kein Repo eingetragen")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	if key := os.Getenv("GH_TOKEN"); key != "" { // die Rechner von GitHub teilen sich eine Adresse und wären sonst oft gesperrt
		old := client.Transport
		client.Transport = mitAusweis{key}
		defer func() { client.Transport = old }()
	}
	want, err := os.ReadFile("../app/version.go")
	if err != nil {
		t.Fatal(err)
	}
	for name, ask := range map[string]func(context.Context) (*Ausgabe, error){"Nummer": perNummer, "Zettel": perLink} {
		a, err := ask(ctx)
		neu := func() bool { return err == nil && strings.Contains(string(want), `"`+a.Version+`"`) }
		for n := 0; n < 6 && !neu(); n++ { // GitHub braucht manchmal einen Moment
			time.Sleep(10 * time.Second)
			a, err = ask(ctx)
		}
		if !neu() {
			t.Error(name, "bietet die neue Version nicht an:", a, err)
			continue
		}
		t.Logf("%s: %+v", name, *a)
		to := filepath.Join(t.TempDir(), "neu.exe")
		if err := server.Download(ctx, a.URL, to, nil); err != nil {
			t.Error(name, err)
		} else if err := passt(to, a); err != nil {
			t.Error(name, err)
		}
	}
}
