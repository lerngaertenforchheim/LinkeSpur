package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/grafik"
	"linkespur/internal/mods"
	"linkespur/internal/netz"
	"linkespur/internal/neu"
	"linkespur/internal/server"
	"linkespur/internal/spiel"
)

type App struct {
	mu        sync.Mutex
	store     *store
	data      string
	splines   string
	line      sync.Mutex // eine Traffic-Linie nach der anderen
	fetch     *Fetch
	root      string
	setup     game.Setup
	locks     []Sperre
	lib       *game.Library
	libN      int
	scanning  bool
	scanAgain bool
	proc      *server.Proc
	sess      *session
	rest      *nachlauf  // liefert nach dem Stoppen noch Mods an Freunde
	restMu    sync.Mutex // nur einer baut ihn ab
	step      step
	live      Live
	notice    string
	report    netz.Report
	fwd       netz.Forwarder
	wall      netz.Wall // was die Windows-Firewall mit dem Server macht
	friends   map[string]FriendState
	dir       gate
	links     map[string]*link
	wake      context.CancelFunc
	guests    []*gast // Freunde, deren Launcher mit diesem verbunden sind
	name      string  // so heißt du bei Steam
	nameAt    time.Time
	ruf       int64  // zuletzt alle gerufen
	bereit    string // sobald der Server dieses Freundes läuft, geht es los
	hopping   bool
	at        string // bei diesem Freund fährst du gerade
	mods      *mods.Manager
	seen      time.Time // letzter Abruf durch die Oberfläche
	blocked   []Port    // belegte Ports, an denen der Start gescheitert ist
	game      Spiel
	look      *grafik.Grafik
	wunsch    map[string]time.Time // über „Holen“ geöffnet, bis wann es noch zählt
	suche     int                  // nach NVIDIAs Datei für DLSS 5: 0 noch nie, 1 läuft, 2 war
	launched  time.Time            // Start an den Content Manager übergeben
	events    []Ereignis
	ride      *ritt  // Fahrt, die der Launcher begleitet
	folge     *Folge // gleich geht es woanders weiter
	stay      string // warum er nicht mitkommen konnte
	crash     string // warum das Spiel zuletzt ausgestiegen ist
	open      func(string) error
	shop      *katalog
	neu       Umstieg
	neueste   *neu.Ausgabe
	halt      context.CancelFunc // hört auf, die neue Fassung zu laden
	tipp      chan struct{}      // ein Freund hat eine neuere Fassung
	oben      sync.Once          // die Oberfläche ist da
	discord   discord            // Meldungen in einen Kanal
	Quit      func()             // schließt den Launcher
	Browse    func(string) error // zeigt eine Seite im Fenster des Launchers
	OnDrive   func()             // läuft nach „Reinfahren“ im Sparmodus
}

// New lädt die Einstellungen aus data und sucht das Spiel.
func New(data, root string) *App {
	a := &App{
		data: data, splines: filepath.Join(data, "traffic"), store: openStore(filepath.Join(data, "config.json")),
		proc: server.NewProc(), friends: map[string]FriendState{}, links: map[string]*link{}, report: netz.Report{State: "off"}, open: openExternal, tipp: make(chan struct{}, 1),
	}
	a.live = Live{Players: []Player{}}
	a.look = grafik.New(game.Docs, filepath.Join(data, "grafik.json"))
	a.look.Datei = a.neuralDatei
	a.proc.OnChat, a.proc.OnLap = a.chat, a.lap
	if root == "" {
		root = a.store.get().Root
	}
	if !game.Valid(root) {
		root = game.Find()
	}
	a.mods = mods.NewManager(func() string { a.mu.Lock(); defer a.mu.Unlock(); return a.root }, filepath.Join(data, "downloads"), a.splines, func() { a.angeholt(); a.Rescan() })
	a.mods.Level = func() *mods.Level {
		if l, ok := mods.Levels[a.store.get().Settings.Detail]; ok {
			return &l
		}
		return nil
	}
	a.mods.Ask = func() string { return a.store.get().Ask }
	a.mods.Frei = func() error {
		if spiel.Running() {
			return errSpiel
		}
		return nil
	}
	a.setRoot(root)
	a.shop = newKatalog(filepath.Join(data, "katalog"))
	a.tidyPictures()
	go a.mods.Watch(mods.DownloadsDir(), func() bool { return a.store.get().AutoInstall })
	go a.watchGame()
	go a.escort()
	go a.lookWall()
	go a.hall()
	go a.pflege()
	a.angekommen()
	go a.nachsehen()
	a.listen()
	go func() {
		for {
			a.mu.Lock()
			active := time.Since(a.seen) < 5*time.Second || a.bereit != ""
			a.mu.Unlock()
			if active {
				a.refreshFriends()
			}
			time.Sleep(8 * time.Second)
		}
	}()
	return a
}

func (a *App) setRoot(root string) bool {
	if !game.Valid(root) {
		a.mu.Lock()
		a.setup = game.Inspect(a.root)
		a.mu.Unlock()
		return false
	}
	root = filepath.Clean(root)
	a.mu.Lock()
	a.root = root
	a.mu.Unlock()
	mods.CleanTemp(root)
	if a.store.get().Root != root {
		a.store.edit(func(c *Config) { c.Root = root })
	}
	a.Rescan()
	return true
}

// rescanTrack liest nur eine Map neu ein.
func (a *App) rescanTrack(id string) {
	a.mu.Lock()
	root, lib, busy := a.root, a.lib, a.scanning
	a.mu.Unlock()
	if lib == nil || busy {
		a.Rescan()
		return
	}
	t := game.ScanTrack(root, a.splines, id)
	a.mu.Lock()
	defer a.mu.Unlock()
	if t == nil || a.lib != lib {
		return
	}
	next := *lib
	next.Tracks = slices.Clone(lib.Tracks)
	for i := range next.Tracks {
		if next.Tracks[i].ID == id {
			next.Tracks[i] = *t
		}
	}
	a.lib = &next
	a.libN++
}

// Rescan liest Autos und Maps im Hintergrund neu ein.
func (a *App) Rescan() {
	a.mu.Lock()
	if a.scanning {
		a.scanAgain = true
		a.mu.Unlock()
		return
	}
	a.scanning = true
	root := a.root
	a.mu.Unlock()
	go func() {
		for {
			setup := game.Inspect(root)
			var lib *game.Library
			if setup.Found {
				lib, _ = game.Scan(root, a.splines)
			}
			a.mu.Lock()
			a.setup = setup
			if lib != nil {
				a.lib = lib
				a.libN++
			}
			if !a.scanAgain {
				a.scanning = false
				a.mu.Unlock()
				break
			}
			a.scanAgain = false
			root = a.root
			a.mu.Unlock()
		}
		a.Locks()
		a.firstSetup()
		a.refreshFriends()
	}()
}

// firstSetup wählt beim ersten Start etwas Fahrbares aus, damit „Fahren“ sofort geht.
func (a *App) firstSetup() {
	a.mu.Lock()
	lib := a.lib
	a.mu.Unlock()
	if lib == nil {
		return
	}
	s := a.store.get().Settings
	if s.Track != "" || len(s.Garage()) > 0 {
		return
	}
	pick := func(needSpline bool) bool {
		for _, t := range lib.Tracks {
			for _, l := range t.Layouts {
				if needSpline && (!l.Bots() || t.Kunos) {
					continue
				}
				if l.Pits >= 8 || !needSpline {
					s.Track, s.Layout = t.ID, l.ID
					return true
				}
			}
		}
		return false
	}
	if !pick(true) {
		s.Mode = "cruise"
		pick(false)
	}
	for _, own := range []bool{true, false} {
		for _, c := range lib.Cars {
			if len(s.Cars) < 4 && c.Kunos != own && !c.Traffic && c.HasPic {
				s.Cars = append(s.Cars, c.ID)
			}
		}
	}
	s.Normalize()
	a.store.edit(func(c *Config) {
		if c.Settings.Track == "" {
			c.Settings = s
		}
	})
}

// Busy sagt beim Schließen, was dann abbrechen würde: der eigene Server mit
// seinen Fahrern oder die direkte Verbindung, über die du gerade fährst.
func (a *App) Busy() (running bool, players int, guest bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, f := range a.store.get().Friends {
		l := a.links[f.Code]
		guest = guest || f.ID == a.at && l != nil && l.c != nil && a.game.Running
	}
	return a.sess != nil, len(a.live.Players), guest
}

func (a *App) Shutdown() {
	a.Stop()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		a.mu.Lock()
		over := a.sess == nil
		a.mu.Unlock()
		if over {
			break
		}
	}
	a.flushDiscord(3 * time.Second) // „Server ist aus“ soll noch ankommen
	a.endRest(nil)
	a.fwd.Close()
	os.RemoveAll(filepath.Join(a.data, "downloads"))
}

type Invite struct {
	netz.Addr
	Code string `json:"code"`
	Text string `json:"text"`
}

// State ist alles, was die Oberfläche im Sekundentakt braucht.
type State struct {
	Setup    game.Setup          `json:"setup"`
	Locks    []Sperre            `json:"locks"` // hier darf der Launcher nicht schreiben
	LibN     int                 `json:"libN"`
	Scanning bool                `json:"scanning"`
	Status   server.Status       `json:"status"`
	Sharing  bool                `json:"sharing"` // Server aus, Freunde laden noch
	Error    string              `json:"error"`
	Since    int64               `json:"since"`
	Step     step                `json:"step"`
	Settings server.Settings     `json:"settings"`
	Active   *server.Settings    `json:"active"` // Einstellungen des laufenden Servers
	Plan     server.Plan         `json:"plan"`
	Live     Live                `json:"live"`
	Notice   string              `json:"notice"`
	Net      netz.Report         `json:"net"`
	Wall     netz.Wall           `json:"wall"`
	Invites  []Invite            `json:"invites"`
	Direct   Direct              `json:"direct"`
	Friends  []FriendState       `json:"friends"`
	Lobby    []Mensch            `json:"lobby"`   // Freunde, deren Launcher gerade offen ist
	Open     bool                `json:"open"`    // Freunde dürfen sehen, dass du da bist
	Discord  bool                `json:"discord"` // Meldungen gehen an einen Kanal; die Adresse bleibt hier
	Bereit   string              `json:"bereit"`  // für diesen Freund
	Game     Spiel               `json:"game"`
	Blocked  []Port              `json:"blocked"`
	Driver   Driver              `json:"driver"`
	Profiles []string            `json:"profiles"`
	Ask      string              `json:"ask"`
	Mods     mods.View           `json:"mods"`
	Auto     bool                `json:"autoInstall"`
	Folder   string              `json:"folder"`
	Loose    bool                `json:"loose"` // eine Traffic-Linie wartet auf Zuordnung
	Fetch    *Fetch              `json:"fetch"`
	Boards   map[string][]Rekord `json:"boards"` // Bestenlisten der Map
	Events   []Ereignis          `json:"events"`
	Soon     *Soon               `json:"soon"`   // angesagter Wechsel
	Folge    *Folge              `json:"follow"` // als Mitfahrer
	Stay     string              `json:"stay"`
	Crash    string              `json:"crash"`
	Maps     []server.Wahl       `json:"maps"`    // stehen im Spiel zur Wahl
	Votes    map[int]int         `json:"votes"`   // Nummer der Map → Stimmen
	Changed  bool                `json:"changed"` // eingestellt ist etwas anderes, als gerade läuft
	Server   bool                `json:"server"`  // Server-Software ist da
	Version  string              `json:"version"`
	Neu      Umstieg             `json:"neu"`
}
