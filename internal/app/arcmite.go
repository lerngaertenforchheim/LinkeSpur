package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Arcmite Collective ist die zweite Quelle des Katalogs: eine von Hand
// gepflegte Auswahl moderner Autos nach Marken. Die Downloads liegen bei den
// Erstellern, der Launcher öffnet deren Seite im Browser.
const arcmite = "https://arcmitecollective.com/"

// arcPages ordnet Listen des Katalogs den Seiten bei Arcmite zu.
var arcPages = map[string]string{
	"bmw": "brands/bmw", "audi": "brands/audi", "porsche": "brands/porsche", "mercedes": "brands/mercedes-benz", "ferrari": "brands/ferrari",
	"pagani": "brands/pagani", "lamborghini": "brands/lamborghini", "mclaren": "brands/mclaren", "nissan": "brands/nissan", "toyota": "brands/toyota",
	"honda": "brands/honda", "mazda": "brands/mazda", "ford": "brands/ford", "volkswagen": "brands/volkswagen",
	"hypercars": "cars/hypercars", "autobahn": "tracks/highway", "freeroam": "tracks/freeroam", "touge": "tracks/touge",
	// Die großen Sammellisten, für „Alle“ beim Aussuchen.
	"european": "cars/european", "jdm": "cars/jdm", "american": "cars/american", "classic": "cars/classic", "race": "cars/race",
	"best": "tracks/best", "drift": "tracks/drift", "laser": "tracks/laser-scanned",
	// Alles, was nichts kostet. Der Schrägstrich spart eine Weiterleitung, auf der
	// Seite stehen auch Maps und Zubehör.
	"free": "free/",
}

var (
	arcCard  = regexp.MustCompile(`(?s)<li class="cx-card"[^>]*>.*?</li>`)
	arcURL   = regexp.MustCompile(`href="/mods/([a-z0-9-]+)"`)
	arcCover = regexp.MustCompile(`/covers/([0-9a-f]{64}(?:\.still)?\.webp)`)
	arcTitle = regexp.MustCompile(`cx-t">([^<]*)`)
	arcMeta  = regexp.MustCompile(`cx-m">([^<]*)`)
	arcTag   = regexp.MustCompile(`cx-tag[^>]*>([^<]*)`)
	arcProse = regexp.MustCompile(`(?s)<div class="md-prose">(.*?)</div>`)
	arcLoad  = regexp.MustCompile(`<a class="pb-ic" href="(https?://[^"]+)"[^>]*aria-label="Open download page"`)
	arcBig   = regexp.MustCompile(`<img src="/covers/([0-9a-f]{64}(?:\.still)?\.webp)" srcset="`)
	yearRe   = regexp.MustCompile(`^(?:19|20)\d\d(?:–(?:19|20)?\d\d)?$`)
	coverRe  = regexp.MustCompile(`^[0-9a-f]{64}(\.still)?\.webp$`)
)

func parseArc(page, kind string) []Ware {
	out := []Ware{}
	for _, c := range arcCard.FindAllString(page, -1) {
		m := arcURL.FindStringSubmatch(c)
		if m == nil || kind == "free" && !strings.Contains(c, "k-car") {
			continue
		}
		w := Ware{ID: m[1], Kind: "arc-" + kind, Name: first(arcTitle, c), Specs: []string{}, Tags: []string{}, Price: first(arcTag, c)}
		covers := arcCover.FindAllStringSubmatch(c, -1)
		for _, v := range covers { // ein Standbild ist leichter als eine Animation
			if w.Cover == "" || strings.Contains(v[1], ".still") {
				w.Cover = v[1]
			}
		}
		for n, part := range strings.Split(first(arcMeta, c), "·") {
			part = strings.TrimSpace(part)
			by, isBy := strings.CutPrefix(part, "by ")
			switch {
			case part == "":
			case isBy:
				w.By = by
			case yearRe.MatchString(part):
				w.Year = part
			case strings.HasSuffix(part, " km"):
				w.Specs = append(w.Specs, strings.Replace(part, ".", ",", 1))
			case strings.HasSuffix(part, " layouts"):
				w.Specs = append(w.Specs, strings.TrimSuffix(part, "layouts")+"Varianten")
			case n == 0 && !strings.HasPrefix(arcPages[kind], "tracks/"): // die Marke
				w.Tags = append(w.Tags, part)
			default:
				w.Country = part
			}
		}
		// Im Titel steht der Ersteller noch einmal vorn.
		for _, p := range []string{w.By + "'s ", w.By + "´s ", w.By + " ", "Unknown "} {
			if n := strings.TrimPrefix(w.Name, p); n != w.Name && len(p) > 1 && len(n) > 3 {
				w.Name = n
				break
			}
		}
		if n := strings.TrimPrefix(w.Name, w.Year+" "); w.Year != "" && len(n) > 3 {
			w.Name = n
		}
		if g, ok := geil[w.ID]; ok {
			w.Name, w.Direct = g.name, true
		}
		// Ein Auto, das Geld kostet, kann man nicht fahren. Maps bleiben stehen.
		if w.Price != "" && !strings.HasPrefix(arcPages[kind], "tracks/") {
			continue
		}
		out = append(out, w)
	}
	// Kostenloses zuerst
	slices.SortStableFunc(out, func(a, b Ware) int { return b2i(a.Price != "") - b2i(b.Price != "") })
	return out
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func parseArcInfo(w Ware, page string) WareInfo {
	v := WareInfo{Ware: w, Pics: 1, cover: w.Cover}
	if m := arcBig.FindStringSubmatch(page); m != nil {
		v.cover = m[1] // die Fassung in voller Größe
	}
	if m := arcProse.FindStringSubmatch(page); m != nil {
		v.Text = text(m[1])
	}
	if werte := proseWerte(v.Text); len(werte) > 0 {
		if _, ok := datenblatt[w.ID]; ok { // geht dem Fließtext vor
			v.Specs = dazu(werte, w.Specs)
		} else {
			v.Specs = dazu(w.Specs, werte)
			if w.Note == "" || slices.ContainsFunc(werte, func(x string) bool { return einheit(x) == "PS" }) {
				v.Note = "Werte aus der Beschreibung des Mods."
			}
		}
	}
	if m := arcLoad.FindStringSubmatch(page); m != nil {
		if u, err := url.Parse(strings.ReplaceAll(m[1], "&amp;", "&")); err == nil && u.Host != "" {
			v.link, v.Host = u.String(), strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	if g, ok := geil[w.ID]; ok {
		v.link, v.Host = g.file, "drive.google.com"
	}
	if v.link == "" {
		v.link, v.Host = arcmite+"mods/"+w.ID, "arcmitecollective.com"
	}
	return v
}

// cached lädt eine Liste und hebt sie einen Tag lang auf. Ist die Seite nicht
// erreichbar, tut es auch ein älterer Stand.
func (k *katalog) cached(ctx context.Context, name, link string, parse func(string) []Ware) ([]Ware, error) {
	k.mu.Lock()
	lock := k.locks[name]
	if lock == nil {
		lock = make(chan struct{}, 1)
		k.locks[name] = lock
	}
	k.mu.Unlock()
	select { // nicht zweimal gleichzeitig laden
	case lock <- struct{}{}:
		defer func() { <-lock }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	k.mu.Lock()
	have := k.lists[name]
	k.mu.Unlock()
	if have != nil {
		return have, nil
	}
	file := filepath.Join(k.dir, name+".json")
	var list []Ware
	st, err := os.Stat(file)
	if raw, rerr := os.ReadFile(file); err == nil && rerr == nil && json.Unmarshal(raw, &list) != nil {
		list = nil
	}
	if len(list) == 0 || time.Since(st.ModTime()) > 24*time.Hour {
		raw, err := k.get(ctx, link)
		var fresh []Ware
		if err == nil {
			fresh = parse(string(raw))
		}
		if len(fresh) > 0 {
			list = fresh
			os.MkdirAll(k.dir, 0o755)
			out, _ := json.Marshal(list)
			os.WriteFile(file, out, 0o644)
		} else if len(list) == 0 {
			return nil, errors.New("Der Katalog ist gerade nicht erreichbar. Die anderen Seiten gehen trotzdem.")
		}
	}
	k.mu.Lock()
	k.lists[name] = list
	k.mu.Unlock()
	return list, nil
}

var shopHosts = map[string]bool{"assettocorsa.club": true, "arcmitecollective.com": true, "chemflummi.com": true}

func sameShop(r *http.Request, via []*http.Request) error {
	if len(via) > 4 || !shopHosts[r.URL.Host] || r.URL.Scheme != "https" {
		return errors.New("unerwartete Weiterleitung")
	}
	return nil
}
