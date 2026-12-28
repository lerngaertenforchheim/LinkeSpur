package neu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Der Umstieg läuft über drei Programme: Der alte Launcher legt alles bereit und
// startet eine Kopie von sich als Helfer. Der Helfer wartet, bis der Launcher zu
// ist, tauscht die Datei, startet die neue Fassung und schaut, ob sie hochkommt.
// Kommt sie nicht hoch, holt er die alte zurück. Darum darf hier nur wenig
// stehen, und das muss sitzen: Es läuft immer der Helfer der alten Fassung.

// Plan liegt als Datei im Ordner des Umstiegs, damit alle drei wissen, woran sie
// sind. Unbekannte Felder stören keinen.
type Plan struct {
	Exe   string   `json:"exe"`  // das Programm, das der Nutzer startet
	Args  []string `json:"args"` // so war es gestartet
	Von   string   `json:"von"`
	Auf   string   `json:"auf"`
	PID   int      `json:"pid"`   // der alte Launcher
	Stand string   `json:"stand"` // siehe unten
	Grund string   `json:"grund,omitempty"`
}

const (
	Wartet    = "wartet"    // der Helfer ist unterwegs
	Getauscht = "getauscht" // die neue Fassung startet oder läuft
	Zurueck   = "zurueck"   // die neue kam nicht hoch, die alte läuft wieder
	Klemmt    = "klemmt"    // die Datei ließ sich nicht tauschen
)

// Ordner ist der Platz für den Umstieg im Datenordner.
func Ordner(data string) string { return filepath.Join(data, "update") }

func planDatei(dir string) string { return filepath.Join(dir, "plan.json") }
func lebtDatei(dir string) string { return filepath.Join(dir, "lebt.txt") }

// Neue ist die geladene Fassung, Alte die Kopie der vorigen.
func Neue(dir string) string { return filepath.Join(dir, "neu.exe") }
func Alte(dir string) string { return filepath.Join(dir, "alt.exe") }

// geduldig versucht etwas mehrmals: Virenscanner halten frische Dateien gern
// einen Moment fest.
func geduldig(mal int, f func() error) (err error) {
	for range mal {
		if err = f(); err == nil || errors.Is(err, fs.ErrNotExist) {
			return err
		}
		time.Sleep(takt)
	}
	return err
}

// Lesen holt den letzten Umstieg. Gab es keinen, ist er leer.
func Lesen(dir string) (p Plan) {
	geduldig(5, func() error {
		raw, err := os.ReadFile(planDatei(dir))
		if err == nil && json.Unmarshal(raw, &p) != nil {
			p = Plan{}
		}
		return err
	})
	return p
}

func (p Plan) Merken(dir string) error {
	raw, _ := json.MarshalIndent(p, "", " ")
	return geduldig(10, func() error {
		tmp := planDatei(dir) + ".tmp"
		if err := os.WriteFile(tmp, raw, 0o644); err != nil {
			return err
		}
		return os.Rename(tmp, planDatei(dir))
	})
}

// Unterwegs sagt, ob gerade ein Helfer tauscht. Wer jetzt noch einmal auf den
// Launcher klickt, startet nichts dazwischen: Er geht gleich von selbst auf.
func Unterwegs(dir string) bool { return Lesen(dir).Stand == Wartet && gemeldet(dir) }

// OrtFehler heißt: Der Launcher darf in seinem eigenen Ordner nichts ändern.
type OrtFehler struct {
	Dir string
	Err error
}

func (e OrtFehler) Error() string { return e.Dir + ": " + e.Err.Error() }
func (e OrtFehler) Unwrap() error { return e.Err }

// ErrZip heißt: Der Launcher läuft aus einer Zip, die nur kurz ausgepackt ist.
var ErrZip = errors.New("Der Launcher läuft direkt aus der Zip. Entpack ihn erst in einen eigenen Ordner und starte ihn dort.")

// fluechtig sagt, ob ein Programm nur kurz im Temp-Ordner liegt, zum Beispiel
// weil es aus einer Zip heraus angeklickt wurde.
var fluechtig = imTemp

// Ort prüft, ob sich das eigene Programm überhaupt tauschen lässt.
func Ort() (exe string, err error) {
	if exe, err = os.Executable(); err != nil {
		return "", err
	}
	if fluechtig(exe) {
		return "", ErrZip
	}
	dir := filepath.Dir(exe)
	f, err := os.CreateTemp(dir, "linkespur-*.tmp")
	if err != nil {
		return "", OrtFehler{dir, err}
	}
	if err := errors.Join(f.Close(), os.Remove(f.Name())); err != nil {
		return "", OrtFehler{dir, err}
	}
	return exe, nil
}

// probe startet die Fassung kurz: Sie sagt nur, ob sie die richtige ist. So
// fallen kaputte und gesperrte Programme auf, bevor irgendetwas getauscht wird.
func probe(ctx context.Context, exe, version string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, exe, "-probe", version).Run()
	var ex *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ex) && ctx.Err() == nil:
		return errors.New("Die neue Version läuft auf diesem PC nicht. Du bleibst bei deiner.")
	}
	return errors.New("Windows lässt die neue Version nicht starten, meist wegen des Virenscanners. Lass Linke Spur dort zu und versuch es noch einmal.")
}

// Umsteigen legt die Fassung aus der Datei neu bereit und startet den Helfer.
// Danach muss sich der Launcher beenden.
func Umsteigen(dir, neu, von, auf string, args []string) error {
	exe, err := Ort()
	if err != nil {
		return err
	}
	// Erst die neue Fassung wegkopieren: Beim Weg zurück ist sie die alte Kopie.
	if err := kopie(neu, exe+".neu"); err != nil {
		os.Remove(exe + ".neu")
		return OrtFehler{filepath.Dir(exe), err}
	}
	if !strings.EqualFold(exe, Alte(dir)) { // sonst läuft gerade der Notbehelf, siehe unten
		if err := kopie(exe, Alte(dir)); err != nil {
			os.Remove(exe + ".neu")
			return OrtFehler{dir, err}
		}
	}
	os.Remove(lebtDatei(dir))
	p := Plan{Exe: exe, Args: args, Von: von, Auf: auf, PID: os.Getpid(), Stand: Wartet}
	if err := p.Merken(dir); err != nil {
		os.Remove(exe + ".neu")
		return OrtFehler{dir, err}
	}
	cmd := exec.Command(Alte(dir), "-wechsel", dir)
	cmd.Dir = dir
	if cmd.Start() == nil {
		zu := make(chan struct{})
		go func() { cmd.Wait(); close(zu) }()
		select {
		case <-time.After(anlauf):
			return nil // er wartet auf uns, so soll es sein
		case <-zu:
		}
	}
	os.Remove(exe + ".neu")
	p.Stand = ""
	p.Merken(dir)
	return errors.New("Windows lässt den Helfer für das Update nicht laufen, meist wegen des Virenscanners. Lass Linke Spur dort zu und versuch es noch einmal.")
}

// kopie schreibt eine Datei vollständig oder gar nicht.
func kopie(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	os.Chmod(to, 0o755) // Schreibschutz weg
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
		return err
	}
	n, want, err := pruefsumme(from)
	if err != nil {
		return err
	}
	if m, got, err := pruefsumme(to); err != nil || m != n || got != want {
		return errors.Join(errors.New("die Kopie ist nicht vollständig"), err)
	}
	return nil
}

// So lange wird gewartet. Tests stellen kürzer.
var (
	anlauf   = 1200 * time.Millisecond // so lange schaut der Launcher, ob der Helfer lebt
	zuMachen = 40 * time.Second        // bis der alte Launcher zu ist
	luft     = 1200 * time.Millisecond // bis sein Fenster ganz weg ist
	sperre   = 15 * time.Second        // bis Windows oder der Virenscanner die Datei loslässt
	gnade    = 12 * time.Second        // nach dem Ende der neuen Fassung
	hoch     = 4 * time.Minute         // bis die neue Fassung oben sein muss
	takt     = 200 * time.Millisecond
)

// Wechseln ist die Arbeit des Helfers.
func Wechseln(dir string) {
	frei := sync.OnceFunc(melden(dir))
	defer frei()
	p := Lesen(dir)
	if p.Stand != Wartet || p.Exe == "" {
		return
	}
	if !warten(p.PID, zuMachen) {
		os.Remove(p.Exe + ".neu")
		p.Stand, p.Grund = Klemmt, "Der Launcher ging nicht zu."
		p.Merken(dir)
		return
	}
	time.Sleep(luft)
	if tauschen(p.Exe) != nil {
		os.Remove(p.Exe + ".neu")
		p.Stand, p.Grund = Klemmt, "Windows gibt "+filepath.Base(p.Exe)+" nicht frei."
		p.Merken(dir)
		frei()
		if _, err := starten(p); err != nil {
			zurNot(dir, p)
		}
		return
	}
	p.Stand = Getauscht
	p.Merken(dir)
	frei()
	grund := zusehen(dir, p)
	if grund == "" {
		return
	}
	// Zurück. Der Helfer selbst ist die alte Fassung.
	p.Stand, p.Grund = Zurueck, grund
	p.Merken(dir)
	if kopie(Alte(dir), p.Exe+".neu") == nil && tauschen(p.Exe) == nil {
		if _, err := starten(p); err == nil {
			return
		}
	}
	os.Remove(p.Exe + ".neu")
	zurNot(dir, p)
}

// zurNot startet die Kopie der alten Fassung. So steht niemand ohne Launcher da,
// selbst wenn an seinem Platz nichts mehr geht.
func zurNot(dir string, p Plan) {
	p.Exe = Alte(dir)
	starten(p)
}

func starten(p Plan) (*exec.Cmd, error) {
	cmd := exec.Command(p.Exe, p.Args...)
	cmd.Dir = filepath.Dir(p.Exe)
	return cmd, cmd.Start()
}

// zusehen startet die neue Fassung und wartet auf ihr Lebenszeichen. Zurück
// kommt, woran es lag, wenn keins kommt.
func zusehen(dir string, p Plan) string {
	cmd, err := starten(p)
	if err != nil {
		return "Windows hat die neue Version nicht gestartet."
	}
	ende := make(chan struct{})
	go func() { cmd.Wait(); close(ende) }()
	start, tot := time.Now(), time.Time{}
	for ; ; time.Sleep(takt) {
		if raw, err := os.ReadFile(lebtDatei(dir)); err == nil && string(raw) == p.Auf {
			return ""
		}
		select {
		case <-ende:
			if tot.IsZero() {
				tot = time.Now()
			}
			if time.Since(tot) > gnade {
				return "Die neue Version ging sofort wieder zu."
			}
		default:
			if time.Since(start) > hoch {
				cmd.Process.Kill()
				<-ende
				return "Die neue Version hat sich nicht gemeldet."
			}
		}
	}
}

// tauschen setzt die bereitgelegte Datei an die Stelle des Programms.
func tauschen(exe string) (err error) {
	neu, weg := exe+".neu", exe+".alt"
	for end := time.Now().Add(sperre); ; time.Sleep(takt) {
		os.Chmod(exe, 0o755)
		if err = os.Rename(neu, exe); err == nil {
			return nil
		}
		// Läuft das Programm noch in einem zweiten Fenster, lässt es sich nicht
		// ersetzen, aber umbenennen.
		os.Remove(weg)
		if os.Rename(exe, weg) == nil {
			if err = os.Rename(neu, exe); err == nil {
				os.Remove(weg)
				return nil
			}
			for n := 0; os.Rename(weg, exe) != nil && n < 50; n++ {
				time.Sleep(takt)
			}
		}
		if time.Now().After(end) {
			return fmt.Errorf("tauschen: %w", err)
		}
	}
}

// Lebt ist das Lebenszeichen: Die Oberfläche der neuen Fassung ist da.
func Lebt(dir, version string) {
	if p := Lesen(dir); p.Auf == version && slices.Contains([]string{Wartet, Getauscht}, p.Stand) {
		geduldig(100, func() error { return os.WriteFile(lebtDatei(dir), []byte(version), 0o644) })
	}
}

// Aufraeumen nimmt weg, was ein Umstieg liegen lässt. Die Kopie der vorigen
// Fassung bleibt für den Weg zurück.
func Aufraeumen(dir string) {
	os.Remove(Neue(dir))
	if exe, err := os.Executable(); err == nil {
		os.Remove(exe + ".neu")
		os.Remove(exe + ".alt")
	}
}
