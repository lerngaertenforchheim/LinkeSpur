package app

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"strings"
	"time"

	"linkespur/internal/neu"
)

// Was in dieser Fassung neu ist, eine Zeile je Punkt. Daraus wird auch der Text
// zur Fassung bei GitHub.
//
//go:embed neues.txt
var neues string

// Umstieg ist, was die Oberfläche über neue Fassungen wissen muss.
type Umstieg struct {
	Da      bool   `json:"da"`      // der Launcher weiß, woher es neue gibt
	An      bool   `json:"an"`      // er sieht von selbst nach
	Version string `json:"version"` // die wartet auf dich
	Text    string `json:"text"`    // das ist darin neu
	Size    int64  `json:"size"`
	Weg     bool   `json:"weg"`   // von der bist du schon einmal zurückgegangen
	Stand   string `json:"stand"` // leer | sucht | laedt | bereit | startet
	Done    int64  `json:"done"`
	Fehler  string `json:"fehler"`
	Zuletzt int64  `json:"zuletzt"` // Unix-Zeit der letzten Antwort
	Alt     string `json:"alt"`     // auf die geht es zurück
	Von     string `json:"von"`     // von der kommst du gerade
	Neues   string `json:"neues"`   // das ist in dieser Fassung neu
	Klemmt  string `json:"klemmt"`  // warum der letzte Umstieg nicht geklappt hat
}

func (a *App) umstiege() string { return neu.Ordner(a.data) }

// angekommen schaut beim Start, ob gerade umgestiegen wurde und wie es ausging.
func (a *App) angekommen() {
	dir, u := a.umstiege(), Umstieg{Da: neu.Da(), Neues: strings.TrimSpace(neues)}
	switch p := neu.Lesen(dir); {
	case p.Von == Version && (p.Stand == neu.Zurueck || p.Stand == neu.Klemmt):
		u.Klemmt = "Das Update auf " + p.Auf + " hat nicht geklappt. " + p.Grund + " Du fährst weiter mit " + Version + "."
		if p.Stand == neu.Zurueck { // die nicht gleich wieder anbieten
			a.store.edit(func(c *Config) { c.Weg = p.Auf })
		}
		p.Stand = "" // einmal sagen reicht
		p.Merken(dir)
	case p.Von == Version && p.Stand == neu.Wartet && !neu.Unterwegs(dir):
		u.Klemmt = "Das Update auf " + p.Auf + " hat nicht geklappt. Der Helfer wurde unterbrochen, vielleicht vom Virenscanner. Du fährst weiter mit " + Version + "."
		p.Stand = ""
		p.Merken(dir)
		neu.Aufraeumen(dir)
	case p.Auf == Version && (p.Stand == neu.Getauscht || p.Stand == neu.Wartet):
		if !neu.Neuer(Version, p.Von) {
			break // hier ging es zurück
		}
		if _, err := os.Stat(neu.Alte(dir)); err == nil {
			u.Alt = p.Von
		}
		if a.store.get().Gelesen != Version {
			u.Von = p.Von
		}
	}
	a.mu.Lock()
	a.neu = u
	a.mu.Unlock()
}

// wach läuft, sobald die Oberfläche zum ersten Mal nachfragt. Erst dann ist eine
// neue Fassung wirklich oben.
func (a *App) wach() {
	go neu.Lebt(a.umstiege(), Version)
	time.AfterFunc(time.Minute, func() {
		a.mu.Lock()
		idle := a.neu.Stand == "" || a.neu.Stand == "sucht"
		a.mu.Unlock()
		if idle {
			neu.Aufraeumen(a.umstiege())
		}
	})
}

// nachsehen fragt beim Start und danach alle sechs Stunden nach einer neuen
// Fassung. Hat ein Freund schon eine neuere, fragt es gleich.
func (a *App) nachsehen() {
	if !neu.Da() {
		return
	}
	for wait := 5 * time.Second; ; {
		select {
		case <-time.After(wait):
		case <-a.tipp:
		}
		wait = 6 * time.Hour
		if a.store.get().Updates && a.Suchen() != nil {
			wait = 30 * time.Minute
		}
	}
}

// hoert merkt sich, dass ein Freund eine neuere Fassung hat.
func (a *App) hoert(version string) {
	a.mu.Lock()
	fresh := neu.Neuer(version, Version) && version != a.neu.Version && time.Since(time.Unix(a.neu.Zuletzt, 0)) > 10*time.Minute
	a.mu.Unlock()
	if fresh {
		select {
		case a.tipp <- struct{}{}:
		default:
		}
	}
}

// Suchen fragt nach der neuesten Fassung.
func (a *App) Suchen() error {
	a.mu.Lock()
	if a.neu.Stand != "" || !a.neu.Da {
		a.mu.Unlock()
		return nil
	}
	a.neu.Stand = "sucht"
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	x, err := neu.Neueste(ctx)
	weg := a.store.get().Weg
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.neu.Stand != "sucht" { // inzwischen wurde geklickt
		return nil
	}
	a.neu.Stand = ""
	if err != nil && !errors.Is(err, neu.ErrNichts) {
		return errors.New(sentence(err.Error()))
	}
	a.neu.Zuletzt, a.neu.Fehler = time.Now().Unix(), ""
	a.neueste, a.neu.Version, a.neu.Text, a.neu.Size, a.neu.Weg = nil, "", "", 0, false
	if err == nil && neu.Neuer(x.Version, Version) {
		a.neueste, a.neu.Version, a.neu.Text, a.neu.Size, a.neu.Weg = x, x.Version, x.Text, x.Size, x.Version == weg
	}
	return nil
}

// belegt sagt, warum der Launcher gerade nicht neu starten darf.
func (a *App) belegt() string {
	running, _, guest := a.Busy()
	sharing := a.Sharing()
	busy := false
	for _, j := range a.mods.View().Jobs {
		busy = busy || j.State == "queued" || j.State == "loading" || j.State == "working"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case running:
		return "Dein Server läuft noch. Stopp ihn erst, dann geht das Update."
	case guest || a.game.Running || a.game.Coming:
		return "Assetto Corsa läuft noch. Mach es erst zu, dann geht das Update."
	case a.bereit != "":
		return "Du stehst gerade auf „Bereit“. Nimm das erst zurück, dann geht das Update."
	case sharing:
		return "Freunde laden gerade noch Mods von dir. Danach geht das Update."
	case busy || a.fetch != nil:
		return "Es lädt gerade noch etwas. Danach geht das Update."
	}
	return ""
}

// Updaten lädt die neue Fassung, prüft sie und steigt um.
func (a *App) Updaten() error {
	if why := a.belegt(); why != "" {
		return errors.New(why)
	}
	if _, err := neu.Ort(); err != nil {
		return errors.New(neuFehler(err))
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	x := a.neueste
	if x == nil || a.neu.Stand == "laedt" || a.neu.Stand == "startet" {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.neu.Stand, a.neu.Done, a.neu.Fehler, a.halt = "laedt", 0, "", cancel
	go a.umsteigen(ctx, x)
	return nil
}

// Abbrechen hört mit dem Laden auf.
func (a *App) Abbrechen() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.neu.Stand == "laedt" && a.halt != nil {
		a.halt()
	}
}

func (a *App) umsteigen(ctx context.Context, x *neu.Ausgabe) {
	stand := func(s, fehler string) { a.mu.Lock(); a.neu.Stand, a.neu.Fehler = s, fehler; a.mu.Unlock() }
	os.MkdirAll(a.umstiege(), 0o755)
	file := neu.Neue(a.umstiege())
	err := neu.Laden(ctx, x, file, func(done, _ int64) { a.mu.Lock(); a.neu.Done = done; a.mu.Unlock() })
	switch {
	case ctx.Err() != nil:
		stand("", "")
	case err != nil:
		stand("", sentence(err.Error()))
	case a.belegt() != "": // inzwischen fährt jemand, dann wartet es auf den nächsten Klick
		stand("bereit", "")
	default:
		a.tauschen(file, x.Version)
	}
}

// Zurueck geht auf die Fassung von vorher.
func (a *App) Zurueck() error {
	if why := a.belegt(); why != "" {
		return errors.New(why)
	}
	a.mu.Lock()
	alt, ok := a.neu.Alt, a.neu.Stand == "" || a.neu.Stand == "sucht" || a.neu.Stand == "bereit"
	a.mu.Unlock()
	if _, err := os.Stat(neu.Alte(a.umstiege())); alt == "" || err != nil {
		return errors.New("Die vorige Version ist nicht mehr da.")
	}
	if ok {
		a.store.edit(func(c *Config) { c.Weg = Version })
		go a.tauschen(neu.Alte(a.umstiege()), alt)
	}
	return nil
}

func (a *App) tauschen(file, version string) {
	a.mu.Lock()
	a.neu.Stand, a.neu.Fehler = "startet", ""
	a.mu.Unlock()
	if err := neu.Umsteigen(a.umstiege(), file, Version, version, os.Args[1:]); err != nil {
		a.mu.Lock()
		a.neu.Stand, a.neu.Fehler = "", neuFehler(err)
		a.mu.Unlock()
		return
	}
	time.Sleep(400 * time.Millisecond) // damit man sieht, was passiert
	if a.Quit != nil {
		a.Quit()
	}
}

// geht sagt, ob der Launcher gerade für eine andere Fassung zugeht. Dann fängt er
// nichts mehr an.
func (a *App) geht() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.neu.Stand == "startet"
}

// Gelesen räumt den Hinweis zur neuen Fassung weg.
func (a *App) Gelesen() {
	a.store.edit(func(c *Config) { c.Gelesen = Version })
	a.mu.Lock()
	a.neu.Von, a.neu.Klemmt = "", ""
	a.mu.Unlock()
}

func neuFehler(err error) string {
	var o neu.OrtFehler
	if errors.As(err, &o) {
		return "Das Update braucht Platz und Schreibrecht in " + o.Dir + ". " + grund(o.Err, shielded()) + " Oder schieb LinkeSpur.exe in einen anderen Ordner und starte ihn von dort."
	}
	return sentence(err.Error())
}
