package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/netz"
	"linkespur/internal/server"
	"linkespur/internal/tunnel"
)

// Need ist ein Auto oder eine Map, die zum Mitfahren fehlt.
type Need struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Why   string `json:"why"`  // missing | other
	Load  bool   `json:"load"` // Host bietet einen Download an
	Size  int64  `json:"size"`
	Kunos bool   `json:"kunos"`
	Site  string `json:"site"`  // darf nur von der offiziellen Seite kommen
	Extra bool   `json:"extra"` // nur eine andere Fassung, mitfahren geht trotzdem
}

// must ist, ohne was es wirklich nicht geht.
func (s FriendState) must() []Need {
	return slices.DeleteFunc(slices.Clone(s.Needs), func(n Need) bool { return n.Extra })
}

type FriendState struct {
	Friend
	Online   bool   `json:"online"`
	Checked  bool   `json:"checked"`
	Title    string `json:"title"`
	Track    string `json:"track"`
	Layout   string `json:"layout"`
	Mode     string `json:"mode"`
	Players  int    `json:"players"`
	Max      int    `json:"max"`
	Locked   bool   `json:"locked"`
	Launcher bool   `json:"launcher"`
	Needs    []Need `json:"needs"`
	Ping     int    `json:"ping"`
	Note     string `json:"note"`   // woran die direkte Verbindung hängt
	Raum     *Raum  `json:"raum"`   // sein Launcher ist offen
	Called   int64  `json:"called"` // er hat dich gerufen, Unix-Zeit in Millisekunden

	Seats   []Seat   `json:"seats"` // Autos mit freien Plätzen
	Drivers []string `json:"drivers"`
	Rules   []string `json:"rules"`
	Minutes int      `json:"minutes"`
	// So heißt die Map beim Gastgeber, auch wenn man sie selbst nicht hat.
	TrackName string `json:"trackName"`
	Weather   string `json:"weather"`
}

type info struct {
	Launcher int               `json:"launcher"`
	Track    string            `json:"track"`
	Layout   string            `json:"layout"`
	Mode     string            `json:"mode"`
	Packs    []server.Paket    `json:"packs"`
	Players  int               `json:"players"`
	ACD      map[string]string `json:"acd"`
	Sums     map[string]string `json:"sums"` // ab 1.7
	Strict   bool              `json:"strict"`
	Rules    []string          `json:"rules"`
	Names    map[string]string `json:"names"`
	Cars     []struct {        // Werte der Autos, ab 2.12
		ID    string `json:"id"`
		Power string `json:"power"`
		NM    int    `json:"nm"`
		KG    int    `json:"kg"`
	} `json:"cars"`
}

var remote = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 1},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func fetchJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := remote.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Antwort %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

func (f Friend) base() string {
	return "http://" + net.JoinHostPort(f.Host, strconv.Itoa(f.Port))
}

// check fragt einen Server ab und vergleicht seinen Inhalt mit der eigenen
// Installation.
func (a *App) check(ctx context.Context, f Friend) FriendState {
	s := FriendState{Friend: f, Checked: true, Needs: []Need{}, Seats: []Seat{}, Drivers: []string{}, Rules: []string{}}
	to, note := a.reach(f)
	if note != "" {
		s.Note = note
		return s
	}
	f, s.Friend = to, to
	start := time.Now()
	var d details
	if err := fetchJSON(ctx, f.base()+"/api/details?guid="+game.SteamID(), &d); err != nil {
		return s
	}
	s.Ping = int(time.Since(start).Milliseconds())
	s.Online, s.Title, s.Locked = true, clip(d.Name), d.Pass
	s.Track, s.Layout = d.where()
	s.Max, s.Minutes, s.Weather = d.Max, d.minutes(), d.Weather
	for _, c := range d.Players.Cars {
		if c.IsConnected {
			s.Players++
			s.Drivers = append(s.Drivers, clip(c.DriverName))
		}
	}
	var in info
	if fetchJSON(ctx, f.base()+"/static/linkespur/info.json", &in) == nil && in.Launcher > 0 {
		s.Launcher = true
		s.Track, s.Layout, s.Mode, s.Max = in.Track, in.Layout, in.Mode, in.Players
	} else {
		in = info{ACD: map[string]string{}}
		for _, c := range d.Players.Cars {
			in.ACD[c.Model] = ""
		}
		var content struct {
			Cars map[string]struct {
				Direct bool `json:"direct"`
			} `json:"cars"`
			Track struct {
				Direct bool `json:"direct"`
			} `json:"track"`
		}
		if json.Unmarshal(d.Content, &content) == nil {
			for id, c := range content.Cars {
				if c.Direct {
					in.Packs = append(in.Packs, server.Paket{Kind: "car", ID: id})
				}
			}
			if content.Track.Direct {
				in.Packs = append(in.Packs, server.Paket{Kind: "track", ID: s.Track})
			}
		}
	}
	a.mu.Lock()
	lib, root := a.lib, a.root
	a.mu.Unlock()
	names := map[string]string{}
	for id, n := range in.Names {
		names[id] = clip(n)
	}
	s.TrackName = names[s.Track]
	for _, r := range in.Rules[:min(len(in.Rules), 12)] {
		s.Rules = append(s.Rules, clip(r))
	}
	s.Seats = seats(d, lib, names)
	for i := range s.Seats { // wer das Auto nicht hat, sieht die Werte vom Server
		for _, c := range in.Cars {
			if c.ID == s.Seats[i].ID && s.Seats[i].Werte == "" {
				s.Seats[i].Werte = werte(clip(c.Power), c.NM, c.KG)
			}
		}
	}
	s.Needs = needs(in, s.Track, s.Layout, lib, root)
	for i, n := range s.Needs {
		if s.Needs[i].Name = names[n.ID]; s.Needs[i].Name == "" {
			s.Needs[i].Name = n.ID
		}
	}
	return s
}

func needs(in info, track, layout string, lib *game.Library, root string) []Need {
	out := []Need{}
	if lib == nil {
		return out
	}
	add := func(kind, id, why string) {
		if !game.ValidID(id) {
			return
		}
		n := Need{Kind: kind, ID: id, Why: why}
		n.Kunos = kind == "car" && game.IsKunosCar(id) || kind == "track" && game.IsKunosTrack(id)
		if kind == "track" {
			n.Site = official(id)
		}
		for _, p := range in.Packs {
			if p.Kind == kind && p.ID == id && !n.Kunos && n.Site == "" {
				n.Load, n.Size = true, p.Size
			}
		}
		out = append(out, n)
	}
	if t := lib.Track(track); t == nil || (layout != "" && t.Layout(layout) == nil) {
		add("track", track, "missing")
	}
	for id, sum := range in.ACD {
		if s := in.Sums[id]; s != "" {
			sum = s
		}
		c := lib.Car(id)
		if c == nil {
			add("car", id, "missing")
		} else if sum != "" && c.ACD && !c.Kunos && server.HashFile(filepath.Join(root, "content", "cars", id, "data.acd")) != sum {
			add("car", id, "other")
			if n := len(out) - 1; n >= 0 && out[n].ID == id {
				out[n].Extra = in.Sums != nil && !in.Strict // so ein Server wirft deshalb niemanden raus
			}
		}
	}
	slices.SortStableFunc(out, func(x, y Need) int { return cmp.Or(cmp.Compare(y.Kind, x.Kind), cmp.Compare(x.ID, y.ID)) })
	return out
}

// where sagt, auf welcher Map und Variante ein Server läuft.
func (d details) where() (track, layout string) {
	full := server.Plain(d.Track)
	if track = server.Plain(d.TrackBase); track != "" { // auch bei Maps mit Bindestrich im Namen eindeutig
		return track, strings.TrimPrefix(strings.TrimPrefix(full, track), "-")
	}
	track, layout, _ = strings.Cut(full, "-")
	return track, layout
}

func clip(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80])
	}
	return s
}

func (a *App) AddFriend(text, name string) (Friend, error) {
	var host, pw string
	var port int
	code, isCode := tunnel.Find(text)
	if isCode {
		pw = netz.Password(text)
	} else {
		var err error
		if host, port, pw, err = netz.ParseInvite(text); err != nil {
			return Friend{}, err
		}
	}
	b := make([]byte, 5)
	rand.Read(b)
	f := Friend{ID: hex.EncodeToString(b), Name: clip(strings.TrimSpace(name)), Host: host, Port: port, Password: pw, Code: code}
	a.store.edit(func(c *Config) {
		for i, x := range c.Friends {
			if x.Host == host && x.Port == port && x.Code == code {
				if pw != "" {
					c.Friends[i].Password = pw
				}
				if f.Name != "" {
					c.Friends[i].Name = f.Name
				}
				f = c.Friends[i]
				return
			}
		}
		c.Friends = append([]Friend{f}, c.Friends...)
	})
	a.listen()
	a.Retry(f.ID)
	return f, nil
}

func (a *App) EditFriend(id string, name, password *string, remove bool) {
	if remove {
		for _, f := range a.store.get().Friends {
			if f.ID == id && f.Code != "" {
				defer func() { a.unlink(f.Code); a.listen() }()
			}
		}
	}
	a.store.edit(func(c *Config) {
		for i, f := range c.Friends {
			if f.ID != id {
				continue
			}
			if remove {
				c.Friends = append(c.Friends[:i:i], c.Friends[i+1:]...)
				return
			}
			if name != nil {
				c.Friends[i].Name = clip(strings.TrimSpace(*name))
			}
			if password != nil {
				c.Friends[i].Password = clip(strings.TrimSpace(*password))
			}
			return
		}
	})
}

// refreshFriends fragt alle gespeicherten Server gleichzeitig ab.
func (a *App) refreshFriends() {
	list := a.store.get().Friends
	res := make([]FriendState, len(list))
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for i, f := range list {
		wg.Add(1)
		go func() { defer wg.Done(); res[i] = a.check(ctx, f) }()
	}
	wg.Wait()
	a.mu.Lock()
	for _, r := range res {
		a.friends[r.ID] = r
	}
	a.mu.Unlock()
}

// friendList mischt gespeicherte Freunde mit dem letzten Abfrageergebnis.
func (a *App) friendList(c Config) []FriendState {
	out := []FriendState{}
	for _, f := range c.Friends {
		s, ok := a.friends[f.ID]
		if !ok {
			s = FriendState{Needs: []Need{}, Seats: []Seat{}, Drivers: []string{}, Rules: []string{}}
		}
		s.Friend = f
		if l := a.links[f.Code]; f.Code != "" && l != nil && l.room != nil {
			r := *l.room
			s.Raum = &r
			if time.Since(l.called) < 2*time.Minute {
				s.Called = l.called.UnixMilli()
			}
		}
		out = append(out, s)
	}
	return out
}

// Load holt fehlende Mods direkt vom Host.
func (a *App) Load(id string) error {
	a.mu.Lock()
	s, ok := a.friends[id]
	a.mu.Unlock()
	if !ok || !s.Online {
		return errors.New("Der Server ist gerade nicht erreichbar.")
	}
	n := 0
	for _, need := range s.Needs {
		if !need.Load || need.Kunos {
			continue
		}
		n++
		u := s.base() + "/content/track"
		if need.Kind == "car" {
			u = s.base() + "/content/car/" + url.PathEscape(need.ID)
		}
		if s.Password != "" {
			h := sha1.Sum([]byte("tanidolizedhoatzin" + s.Password))
			u += "?password=" + hex.EncodeToString(h[:])
		}
		title, code := need.ID, s.Code
		a.mods.AddFetch(title, map[string]bool{need.Kind + ":" + strings.ToLower(need.ID): true}, need.Why == "other",
			func(ctx context.Context, to string, p func(done, total int64)) error {
				defer a.hold(code)()
				return server.DownloadDirect(ctx, u, to, p)
			})
	}
	if n == 0 {
		return errors.New("Der Host bietet diese Mods nicht zum Laden an. Such sie im Mods-Bereich.")
	}
	return nil
}
