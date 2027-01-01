package app

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"linkespur/internal/mods"
	"linkespur/internal/server"
)

// Der Katalog zeigt die Mods von assettocorsa.club mit Bild und Daten im
// Launcher. Viele davon liegen dort als Archiv zum direkten Laden.
const (
	shop      = "https://assettocorsa.club/"
	shopFiles = "files.assettocorsaclub.com"
)

// Ware ist ein Mod im Katalog.
type Ware struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"` // cars | tracks
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Specs   []string `json:"specs"`
	Tags    []string `json:"tags"`
	Country string   `json:"country"`
	Likes   int      `json:"likes"`
	Pick    bool     `json:"pick"`   // Empfehlung der Seite
	Direct  bool     `json:"direct"` // lädt mit einem Klick, sonst öffnet sich der Browser
	By      string   `json:"by"`
	Year    string   `json:"year"`
	Price   string   `json:"price"`
	Cover   string   `json:"cover,omitempty"`
	Note    string   `json:"note,omitempty"` // woher die Werte stammen
}

// WareInfo ist die Einzelseite eines Mods.
type WareInfo struct {
	Ware
	Pics  int    `json:"pics"`
	Text  string `json:"text"`
	Host  string `json:"host"`
	link  string
	cover string
}

type katalog struct {
	dir   string
	mu    sync.Mutex
	lists map[string][]Ware
	infos map[string]WareInfo
	slots chan struct{} // höchstens vier Anfragen gleichzeitig
	locks map[string]chan struct{}
}

func newKatalog(dir string) *katalog {
	return &katalog{dir: dir, lists: map[string][]Ware{}, infos: map[string]WareInfo{}, slots: make(chan struct{}, 4), locks: map[string]chan struct{}{}}
}

var shopClient = &http.Client{Timeout: 25 * time.Second, CheckRedirect: sameShop}

func (k *katalog) get(ctx context.Context, link string) ([]byte, error) {
	select {
	case k.slots <- struct{}{}:
		defer func() { <-k.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LinkeSpur/"+Version)
	resp, err := shopClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Antwort %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func folder(kind string) string {
	if kind == "cars" {
		return "auto"
	}
	return "tracks"
}

// List liefert eine Liste des Katalogs: „cars“, „tracks“, „arc-…“ für eine
// Marke oder Map-Art bei Arcmite oder „geil“ für das Schaufenster.
func (k *katalog) List(ctx context.Context, kind string) ([]Ware, error) {
	if kind == "geil" {
		return schauListe(), nil
	}
	if key, ok := strings.CutPrefix(kind, "arc-"); ok {
		if page := arcPages[key]; page != "" {
			list, err := k.cached(ctx, kind, arcmite+page, func(p string) []Ware { return parseArc(p, key) })
			return mitWerten(list), err
		}
	} else if kind == "cars" || kind == "tracks" {
		return k.cached(ctx, kind, shop+"mods/"+folder(kind), func(p string) []Ware { return parseShop(p, kind) })
	}
	return nil, errors.New("Unbekannte Liste.")
}

//go:embed direkt.json
var directRaw []byte

// direct sind die Mods, die auf dem Dateiserver der Seite selbst liegen. Der
// Stand wird mitgeliefert, damit der Launcher nicht jede Seite abfragen muss.
var direct = func() map[string]bool {
	var ids []string
	json.Unmarshal(directRaw, &ids)
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}()

var (
	itemRe  = regexp.MustCompile(`<div class="item[^"]*">`)
	itemURL = regexp.MustCompile(`href="mods/(auto|tracks)/([A-Za-z0-9][A-Za-z0-9._-]*)\.html"`)
	altRe   = regexp.MustCompile(`<img src="assets/[^"]+/menu\.\w+" alt="([^"]*)"`)
	verRe   = regexp.MustCompile(`(?i)<p>\s*version:?\s*([^<]*)`)
	tagRe   = regexp.MustCompile(`class="tag(\w+)"`)
	liRe    = regexp.MustCompile(`<li>([^<]*)</li>`)
	likeRe  = regexp.MustCompile(`<span like-id="\d+">(\d+)`)
	picRe   = regexp.MustCompile(`<img src="assets/template/images/(?:auto|tracks)/[^"]+/large/image(\d+)\.jpg"`)
	loadRe  = regexp.MustCompile(`(?s)<p class="download">\s*<a href="([^"]+)"`)
	paraRe  = regexp.MustCompile(`(?s)<p>(.*?)</p>`)
	brRe    = regexp.MustCompile(`(?i)<br\s*/?>\s*`)
	anyTag  = regexp.MustCompile(`<[^>]*>`)
	blanks  = regexp.MustCompile(`[ \t\r\n]+`)
	specRe  = regexp.MustCompile(`^([\d.,/+~<>-]+)\s*(kg|HP|Nm|km/h)$`)
)

var countries = map[string]string{
	"3australia": "Australien", "3brazil": "Brasilien", "3britan": "Großbritannien", "3canada": "Kanada", "3france": "Frankreich",
	"3germany": "Deutschland", "3italy": "Italien", "3japan": "Japan", "3russia": "Russland", "3spain": "Spanien", "3sweden": "Schweden",
	"3uae": "Emirate", "3usa": "USA",
}

var shopTags = map[string]string{
	"14wd": "Allrad", "1ff": "Frontantrieb", "1fr": "Heckantrieb", "1mr": "Mittelmotor", "1rr": "Heckmotor",
	"2mt": "Handschaltung", "2seq": "Sequenziell", "4ring": "Rundkurs", "4sprint": "Von A nach B", "6drift": "Drift", "6f1": "Formel 1",
	"6hillclimb": "Bergstrecke", "6karting": "Kart", "6rally": "Rallye", "6topspeed": "Vollgas", "7city": "Stadt",
	"7gravelsnow": "Schotter und Schnee", "7historic": "Historisch", "7oval": "Oval", "8openwheels": "Formelwagen", "8pack": "Autopaket",
}

func text(s string) string {
	return strings.TrimSpace(blanks.ReplaceAllString(html.UnescapeString(anyTag.ReplaceAllString(s, " ")), " "))
}

func first(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return text(m[1])
	}
	return ""
}

func parseShop(page, kind string) []Ware {
	parts := itemRe.Split(page, -1)
	var out []Ware
	for _, p := range parts[1:] {
		m := itemURL.FindStringSubmatch(p)
		if m == nil || m[1] != folder(kind) {
			continue
		}
		w := Ware{ID: m[2], Kind: kind, Name: first(altRe, p), Version: first(verRe, p), Specs: []string{}, Tags: []string{}}
		if w.Name == "" {
			continue
		}
		w.Direct = direct[kind+"/"+w.ID]
		w.Likes, _ = strconv.Atoi(first(likeRe, p))
		w.facts(p)
		out = append(out, w)
	}
	slices.SortStableFunc(out, func(a, b Ware) int {
		if a.Direct != b.Direct {
			return b2i(b.Direct) - b2i(a.Direct)
		}
		return b.Likes - a.Likes
	})
	return out
}

// facts liest Etiketten und Daten, die auf Liste und Einzelseite gleich aussehen.
func (w *Ware) facts(p string) {
	for _, t := range tagRe.FindAllStringSubmatch(p, -1) {
		switch {
		case countries[t[1]] != "":
			w.Country = countries[t[1]]
		case shopTags[t[1]] != "":
			w.Tags = append(w.Tags, shopTags[t[1]])
		case t[1] == "9accchoice":
			w.Pick = true
		}
	}
	for _, l := range liRe.FindAllStringSubmatch(p, -1) {
		v := text(l[1])
		if n, ok := strings.CutPrefix(v, "Lenght:"); ok { // so steht es auf der Seite
			n = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(n), "km"))
			if strings.ContainsAny(n, "0123456789") {
				w.Specs = append(w.Specs, strings.ReplaceAll(strings.TrimLeft(n, "-~>"), ".", ",")+" km")
			}
		} else if m := specRe.FindStringSubmatch(v); m != nil && strings.ContainsAny(m[1], "0123456789") {
			w.Specs = append(w.Specs, m[1]+" "+strings.Replace(m[2], "HP", "PS", 1))
		}
	}
	if f, ok := vertippt[w.ID]; ok {
		if i := slices.Index(w.Specs, f[0]); i >= 0 {
			w.Specs[i] = f[1]
		}
	}
}

// vertippt berichtigt Zahlen, die auf der Seite offensichtlich falsch stehen.
var vertippt = map[string][2]string{"bmw-m5-e34": {"2650 kg", "1650 kg"}}

func (k *katalog) find(ctx context.Context, kind, id string) (Ware, error) {
	list, err := k.List(ctx, kind)
	if err != nil {
		return Ware{}, err
	}
	for _, w := range list {
		if w.ID == id {
			return w, nil
		}
	}
	return Ware{}, errors.New("Diesen Mod gibt es im Katalog nicht mehr.")
}

func (k *katalog) Info(ctx context.Context, kind, id string) (WareInfo, error) {
	w, err := k.find(ctx, kind, id)
	if err != nil {
		return WareInfo{}, err
	}
	k.mu.Lock()
	v, ok := k.infos[kind+"/"+id]
	k.mu.Unlock()
	if ok {
		return v, nil
	}
	if kind == "geil" {
		return schauInfo(w)
	}
	arc := strings.HasPrefix(kind, "arc-")
	link := shop + "mods/" + folder(kind) + "/" + w.ID + ".html"
	if arc {
		link = arcmite + "mods/" + w.ID
	}
	raw, err := k.get(ctx, link)
	if err != nil {
		return WareInfo{}, errors.New("Die Seite dieses Mods ist gerade nicht erreichbar.")
	}
	if arc {
		v = parseArcInfo(w, string(raw))
	} else {
		v = parseWare(w, string(raw))
	}
	k.mu.Lock()
	k.infos[kind+"/"+id] = v
	k.mu.Unlock()
	return v, nil
}

func parseWare(w Ware, page string) WareInfo {
	v := WareInfo{Ware: w}
	v.Direct = false
	for _, m := range picRe.FindAllStringSubmatch(page, -1) {
		if n, _ := strconv.Atoi(m[1]); n > v.Pics && n < 20 {
			v.Pics = n
		}
	}
	at := loadRe.FindStringSubmatchIndex(page)
	if at == nil {
		return v
	}
	if u, err := url.Parse(html.UnescapeString(page[at[2]:at[3]])); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		u.Scheme = "https"
		v.link, v.Host = u.String(), strings.TrimPrefix(u.Hostname(), "www.")
		v.Direct = u.Host == shopFiles && mods.IsArchive(u.Path)
	}
	rest, _, _ := strings.Cut(page[at[1]:], `<div class="footer"`)
	var paras []string
	for _, m := range paraRe.FindAllStringSubmatch(rest, -1) {
		var lines []string
		for _, l := range brRe.Split(m[1], -1) {
			if l = text(l); l != "" {
				lines = append(lines, l)
			}
		}
		if len(lines) > 0 {
			paras = append(paras, strings.Join(lines, "\n"))
		}
	}
	v.Text = strings.Join(paras, "\n\n")
	if r := []rune(v.Text); len(r) > 2500 {
		v.Text = string(r[:2500]) + " …"
	}
	return v
}

// Picture holt das Bild eines Mods.
func (k *katalog) Picture(ctx context.Context, kind, id string, n int) ([]byte, error) {
	w, err := k.find(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	if kind == "geil" {
		cover := w.Cover
		if coverRe.MatchString(cover) {
			return k.get(ctx, arcmite+"covers/"+cover)
		}
		if n > 0 { // groß, für die Bühne
			cover = strings.Replace(cover, "-800.webp", "-1600.webp", 1)
		}
		return k.get(ctx, cover)
	}
	if strings.HasPrefix(kind, "arc-") {
		cover := w.Cover // klein, für Listen
		if n > 0 {
			if v, err := k.Info(ctx, kind, id); err == nil {
				cover = v.cover
			}
		}
		if !coverRe.MatchString(cover) {
			return nil, errors.New("kein Bild")
		}
		return k.get(ctx, arcmite+"covers/"+cover)
	}
	base := shop + "assets/template/images/" + folder(kind) + "/" + w.ID + "/"
	raw, err := k.get(ctx, fmt.Sprintf("%slarge/image%d.jpg", base, max(1, min(n, 20))))
	if err != nil && n <= 1 && ctx.Err() == nil {
		raw, err = k.get(ctx, base+"menu.jpg")
	}
	return raw, err
}

// Order lädt und installiert einen Mod aus dem Katalog. Liegt er auf einer
// fremden Seite, geht stattdessen der Browser auf; dann übernimmt die
// Überwachung des Downloads-Ordners.
func (a *App) Order(ctx context.Context, kind, id string) (any, error) {
	v, err := a.shop.Info(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	if v.link == "" {
		return map[string]string{"opened": "assettocorsa.club"}, a.browse(shop + "mods/" + folder(kind) + "/" + v.ID + ".html")
	}
	if !v.Direct {
		return map[string]string{"opened": v.Host}, a.browse(v.link)
	}
	get := server.Download
	if _, ok := geil[v.ID]; ok {
		get = fromDrive
	}
	return map[string]bool{"loading": true}, a.mods.AddNamed(v.Name, v.link, get)
}
