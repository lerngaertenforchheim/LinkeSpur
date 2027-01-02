package mods

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Job ist ein Eintrag in der Downloadliste des Launchers.
type Job struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	State    string  `json:"state"` // loading | queued | working | choose | done | exists | error | ignored
	Text     string  `json:"text"`
	Done     int64   `json:"done"`
	Total    int64   `json:"total"`
	Results  []Done  `json:"results"`
	Found    []Found `json:"-"`     // steht zur Auswahl
	Count    int     `json:"count"` // so viele sind es
	Speed    int64   `json:"speed"` // Bytes pro Sekunde
	Left     int64   `json:"left"`  // Sekunden
	Stall    bool    `json:"stall"` // gerade kommt nichts, es wird weiter versucht
	began    time.Time
	moved    time.Time // zuletzt kam etwas an
	file     string
	ext      string // Dateiendung, falls sie nicht im Titel steht
	delete   bool   // Datei gehört dem Launcher und kann danach weg
	only     map[string]bool
	replace  bool
	fromUser bool // ausdrücklich gewählt, dann auch Fehlschläge zeigen
	ask      bool // immer erst zeigen, was drin ist
	direct   bool // mit einem Klick bestellt, also ohne Rückfrage
	cancel   context.CancelFunc
	fetch    func(ctx context.Context, to string, progress func(done, total int64)) error
}

type Manager struct {
	Root     func() string
	Splines  string
	Dir      string        // eigener Downloadordner
	Changed  func()        // neue Inhalte im Spiel
	Level    func() *Level // Detailgrad für neue Mods
	Ask      func() string // vorher fragen: immer | mehrere | nie
	Frei     func() error  // darf der Shaders Patch jetzt getauscht werden
	mu       sync.Mutex
	jobs     []*Job
	next     int
	queue    chan *Job        // wartet aufs Einbauen
	loads    chan *Job        // wartet aufs Laden
	partial  map[string]int64 // laufende Browser-Downloads
	watching bool
}

func NewManager(root func() string, dir, splines string, changed func()) *Manager {
	m := &Manager{Root: root, Dir: dir, Splines: splines, Changed: changed, queue: make(chan *Job, 256), loads: make(chan *Job, 256), partial: map[string]int64{}}
	os.RemoveAll(dir)
	os.MkdirAll(dir, 0o755)
	go m.run()
	for range atOnce {
		go m.load()
	}
	return m
}

// atOnce ist, wie viel gleichzeitig geladen wird. Eingebaut wird einzeln: zwei
// Installationen in denselben Spielordner kämen sich in die Quere.
const atOnce = 3

type View struct {
	Jobs    []Job `json:"jobs"`
	Loading int64 `json:"loading"` // Bytes laufender Browser-Downloads
	Active  int   `json:"active"`
}

func (m *Manager) View() View {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := View{Jobs: []Job{}}
	for i := len(m.jobs) - 1; i >= 0; i-- {
		if x := *m.jobs[i]; x.State != "ignored" {
			if x.State == "loading" && time.Since(x.moved) > 8*time.Second {
				x.Stall, x.Speed, x.Left = true, 0, 0
			}
			v.Jobs = append(v.Jobs, x)
		}
	}
	for _, n := range m.partial {
		v.Loading += n
		v.Active++
	}
	return v
}

// Busy sagt, ob gerade etwas lädt oder installiert wird.
func (m *Manager) Busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.State == "loading" || j.State == "queued" || j.State == "working" || j.State == "choose" {
			return true
		}
	}
	return false
}

func (j *Job) active() bool {
	return j.State == "loading" || j.State == "queued" || j.State == "working"
}

func (m *Manager) add(j *Job) *Job {
	m.mu.Lock()
	if j.fetch != nil && j.only != nil { // zweimal geklickt: derselbe Mod läuft schon
		if i := slices.IndexFunc(m.jobs, func(x *Job) bool { return x.Title == j.Title && maps.Equal(x.only, j.only) && x.active() }); i >= 0 {
			defer m.mu.Unlock()
			return m.jobs[i]
		}
	}
	m.next++
	j.ID = m.next
	j.State = "queued"
	j.Results = []Done{}
	m.jobs = append(m.jobs, j)
	if len(m.jobs) > 200 {
		m.jobs = m.jobs[len(m.jobs)-200:]
	}
	to := m.queue
	if j.fetch != nil {
		to = m.loads
	}
	m.mu.Unlock()
	select {
	case to <- j:
	default:
		m.set(j, func() { j.State, j.Text = "error", "Zu viele Downloads auf einmal." })
	}
	return j
}

func (m *Manager) set(j *Job, f func()) { m.mu.Lock(); f(); m.mu.Unlock() }

// AddFile installiert ein Archiv, das schon auf der Platte liegt.
func (m *Manager) AddFile(file, title string, own bool) *Job {
	return m.add(&Job{Title: title, file: file, delete: own, fromUser: true})
}

// AddFetch lädt erst und installiert dann.
func (m *Manager) AddFetch(title string, only map[string]bool, replace bool, fetch func(ctx context.Context, to string, progress func(done, total int64)) error) *Job {
	return m.add(&Job{Title: title, fetch: fetch, delete: true, only: only, replace: replace, fromUser: true, direct: true})
}

// AddURL lädt einen Direktlink.
func (m *Manager) AddURL(raw string, get func(ctx context.Context, url, to string, progress func(done, total int64)) error) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("Das ist kein gültiger Link.")
	}
	name := path.Base(u.Path)
	if !IsArchive(name) {
		return errors.New("Das ist kein Direktlink auf ein ZIP, RAR oder 7z. Öffne die Seite im Browser und klick dort auf Download, den Rest macht der Launcher.")
	}
	m.addLink(name, name, u.String(), get)
	return nil
}

// AddNamed lädt einen Direktlink und zeigt ihn unter einem lesbaren Namen.
func (m *Manager) AddNamed(title, link string, get func(ctx context.Context, url, to string, progress func(done, total int64)) error) error {
	m.mu.Lock()
	for _, j := range m.jobs {
		if j.Title == title && (j.State == "loading" || j.State == "queued" || j.State == "working") {
			m.mu.Unlock()
			return errors.New("Der Mod wird schon geladen.")
		}
	}
	m.mu.Unlock()
	u, err := url.Parse(link)
	if err != nil {
		return errors.New("Das ist kein gültiger Link.")
	}
	m.addLink(title, path.Base(u.Path), link, get)
	return nil
}

func (m *Manager) addLink(title, name, link string, get func(ctx context.Context, url, to string, progress func(done, total int64)) error) {
	m.add(&Job{Title: title, ext: filepath.Ext(name), delete: true, fromUser: true, direct: true, fetch: func(ctx context.Context, to string, p func(done, total int64)) error {
		return get(ctx, link, to, p)
	}})
}

// Replace wiederholt einen Job und ersetzt die vorhandenen Mods.
func (m *Manager) Replace(id int) error {
	m.mu.Lock()
	var j *Job
	for _, x := range m.jobs {
		if x.ID == id && x.State == "exists" {
			j = x
		}
	}
	if j == nil {
		m.mu.Unlock()
		return errors.New("Dieser Download ist nicht mehr da.")
	}
	only := map[string]bool{}
	for _, d := range j.Results {
		if d.Result == "exists" {
			only[d.Kind+":"+strings.ToLower(d.ID)] = true
		}
	}
	n := &Job{Title: j.Title, file: j.file, delete: j.delete, only: only, replace: true, fromUser: true}
	j.State = "ignored"
	m.mu.Unlock()
	m.add(n)
	return nil
}

// Dismiss nimmt einen Eintrag aus der Liste oder bricht ihn ab.
func (m *Manager) Dismiss(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.ID != id {
			continue
		}
		if j.cancel != nil {
			j.cancel()
		} else if j.delete && j.file != "" {
			os.Remove(j.file)
		}
		j.State = "ignored"
	}
}

func (m *Manager) run() {
	for j := range m.queue {
		m.mu.Lock()
		skip := j.State == "ignored"
		m.mu.Unlock()
		if !skip {
			m.work(j)
		}
	}
}

// progress schreibt mit, wie weit ein Job ist.
func (m *Manager) progress(j *Job) func(done, total int64) {
	return func(done, total int64) {
		m.set(j, func() {
			if done != j.Done {
				j.moved = time.Now()
			}
			j.Done, j.Total = done, total
			if s := time.Since(j.began).Seconds(); j.State == "loading" && s > 1 {
				j.Speed = int64(float64(done) / s)
				j.Left = 0
				if j.Speed > 0 && total > done {
					j.Left = (total-done)/j.Speed + 1
				}
			}
		})
	}
}

func (m *Manager) fail(j *Job, err error) {
	m.set(j, func() {
		if j.State != "ignored" {
			j.State, j.Text = "error", sentence(err)
		}
	})
}

var errNoGame = errors.New("Assetto Corsa wurde noch nicht gefunden")

func (m *Manager) load() {
	for j := range m.loads {
		if m.download(j) {
			m.queue <- j
		}
	}
}

// download holt die Datei eines Jobs. true heißt: Sie liegt da und will
// eingebaut werden.
func (m *Manager) download(j *Job) bool {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.mu.Lock()
	if j.State == "ignored" { // abgebrochen, bevor er dran war
		m.mu.Unlock()
		return false
	}
	fetch := j.fetch
	j.cancel, j.State, j.Text, j.began, j.moved = cancel, "loading", "", time.Now(), time.Now()
	m.mu.Unlock()
	defer m.set(j, func() { j.cancel = nil })
	if m.Root() == "" {
		m.fail(j, errNoGame)
		return false
	}
	ext := strings.ToLower(j.ext)
	if !IsArchive("x" + ext) {
		ext = ".zip"
	}
	to := filepath.Join(m.Dir, fmt.Sprintf("%d-%d%s", time.Now().UnixNano(), j.ID, ext))
	if err := fetch(ctx, to, m.progress(j)); err != nil {
		os.Remove(to)
		m.fail(j, fmt.Errorf("Download abgebrochen: %w", err))
		return false
	}
	m.mu.Lock()
	gone := j.State == "ignored"
	if !gone {
		j.file, j.fetch, j.cancel = to, nil, nil
		j.State, j.Text, j.Speed, j.Left = "queued", "Wird gleich eingebaut", 0, 0
	}
	m.mu.Unlock()
	if gone {
		os.Remove(to)
	}
	return !gone
}

func (m *Manager) work(j *Job) {
	ctx, cancel := context.WithCancel(context.Background())
	m.set(j, func() { j.cancel = cancel })
	defer func() {
		cancel()
		m.set(j, func() { j.cancel = nil })
	}()
	progress := m.progress(j)
	root := m.Root()
	if root == "" {
		m.fail(j, errNoGame)
		return
	}
	if m.askFirst(ctx, j, root) {
		return
	}
	m.set(j, func() {
		if j.State != "ignored" { // gerade abgebrochen: bleibt abgebrochen
			j.State, j.Text, j.Done, j.Total = "working", "", 0, 0
		}
	})
	var level *Level
	if m.Level != nil {
		level = m.Level()
	}
	var saved Saving
	shrink := func() { m.set(j, func() { j.Text, j.Done, j.Total = "Wird verkleinert", 0, 0 }) }
	res, skipped, err := Install(ctx, j.file, Options{Level: level, Shrink: shrink, Saved: &saved, Root: root, Splines: m.Splines, Replace: j.replace, Only: j.only, Progress: progress, Frei: m.Frei})
	changed, exists := false, false
	for _, d := range res {
		switch d.Result {
		case "exists":
			exists = true
		case "new", "replaced", "added":
			changed = true
		}
	}
	keep := exists
	m.set(j, func() {
		j.Results = append(j.Results, res...)
		switch {
		case err != nil && errors.Is(err, ErrNothing) && !j.fromUser:
			j.State = "ignored" // irgendein anderes ZIP aus dem Downloads-Ordner
		case err != nil:
			if j.State != "ignored" {
				j.State, j.Text = "error", sentence(err)
			}
		case exists:
			j.State = "exists"
		default:
			j.State = "done"
		}
		if j.State != "error" {
			j.Text = saved.String()
		}
		if skipped > 0 && err == nil {
			j.Text = fmt.Sprintf("%d Dateien ausgelassen (Programme oder ungültige Namen).", skipped)
		}
	})
	if j.delete && !keep {
		os.Remove(j.file)
	}
	if changed && m.Changed != nil {
		m.Changed()
	}
}

func sentence(err error) string {
	r := []rune(err.Error())
	if len(r) == 0 {
		return ""
	}
	s := strings.ToUpper(string(r[0])) + string(r[1:])
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "!") {
		s += "."
	}
	return s
}

var partRe = regexp.MustCompile(`(?i)^(.*)\.part0*(\d+)\.rar$`)

func isPartial(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".crdownload", ".part", ".partial", ".opdownload":
		return true
	}
	return false
}

// Watch beobachtet den Downloads-Ordner. Was beim Start schon da liegt, bleibt
// unberührt. Neue Archive werden geprüft, und nur Assetto-Mods installiert.
func (m *Manager) Watch(dir string, enabled func() bool) {
	if dir == "" {
		return
	}
	type seen struct {
		size int64
		mod  time.Time
		same int
		done bool
	}
	known := map[string]*seen{}
	read := func() []os.DirEntry { e, _ := os.ReadDir(dir); return e }
	for _, e := range read() {
		if i, err := e.Info(); err == nil {
			known[e.Name()] = &seen{size: i.Size(), mod: i.ModTime(), done: true}
		}
	}
	for range time.Tick(1500 * time.Millisecond) {
		partial := map[string]int64{}
		present := map[string]bool{}
		for _, e := range read() {
			name := e.Name()
			present[name] = true
			if e.IsDir() || (!IsArchive(name) && !isPartial(name)) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			k := known[name]
			if k == nil {
				k = &seen{size: -1}
				known[name] = k
			}
			if k.size != info.Size() || !k.mod.Equal(info.ModTime()) {
				// Neu oder gerade überschrieben
				k.size, k.mod, k.same, k.done = info.Size(), info.ModTime(), 0, false
			} else {
				k.same++
			}
			if isPartial(name) {
				if !k.done && k.same < 40 {
					partial[name] = info.Size()
				}
				continue
			}
			if k.done || k.same < 2 || info.Size() == 0 {
				continue
			}
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				continue // der Browser hält die Datei noch fest
			}
			f.Close()
			k.done = true
			if !enabled() {
				continue
			}
			file := filepath.Join(dir, name)
			if p := partRe.FindStringSubmatch(name); p != nil {
				if p[2] != "1" {
					m.retryParts(filepath.Join(dir, p[1]))
					continue
				}
			}
			m.add(&Job{Title: name, file: file})
		}
		for n := range known {
			if !present[n] {
				delete(known, n)
			}
		}
		m.mu.Lock()
		m.partial = partial
		m.mu.Unlock()
	}
}

// retryParts versucht ein mehrteiliges RAR erneut, sobald ein Teil dazukommt.
func (m *Manager) retryParts(base string) {
	m.mu.Lock()
	var again *Job
	for _, j := range m.jobs {
		if p := partRe.FindStringSubmatch(j.file); p != nil && p[1] == base && j.State == "error" {
			j.State = "ignored"
			again = &Job{Title: j.Title, file: j.file}
		}
	}
	m.mu.Unlock()
	if again != nil {
		m.add(again)
	}
}

// Save schreibt einen in das Fenster gezogenen Mod weg und installiert ihn.
func (m *Manager) Save(name string, r io.Reader) error {
	name = safeRel(path.Base(slash(name)))
	if name == "" || !(IsArchive(name) || strings.HasSuffix(strings.ToLower(name), ".aip") || strings.HasSuffix(strings.ToLower(name), ".ai")) {
		return errors.New("Zieh ein ZIP, RAR, 7z oder eine Traffic-Linie (.aip, .ai) hier rein.")
	}
	to := filepath.Join(m.Dir, fmt.Sprintf("%d-%s", time.Now().UnixNano(), name))
	if err := write(to, r); err != nil {
		os.Remove(to)
		return err
	}
	if !IsArchive(name) {
		defer os.Remove(to)
		dir, err := os.MkdirTemp(m.Dir, "linie")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if err := move(to, filepath.Join(dir, "fast_lane"+strings.ToLower(filepath.Ext(name)))); err != nil {
			return err
		}
		d, err := placeSpline(&target{Kind: "spline"}, dir, Options{Splines: m.Splines})
		if err != nil {
			return err
		}
		m.mu.Lock()
		m.next++
		m.jobs = append(m.jobs, &Job{ID: m.next, Title: name, State: "done", Results: []Done{*d}})
		m.mu.Unlock()
		if m.Changed != nil {
			m.Changed()
		}
		return nil
	}
	m.AddFile(to, name, true)
	return nil
}
