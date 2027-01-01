package app

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"linkespur/internal/grafik"
)

// Site ist eine Mod-Seite, die die Community empfiehlt.
type Site struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // cars | tracks | both
	Text  string `json:"text"`
	Note  string `json:"note"`
	Host  string `json:"host"`
	Cars  string `json:"-"`
	Maps  string `json:"-"`
	Click string `json:"-"`
}

var Sites = []Site{
	{ID: "overtake", Name: "OverTake", Kind: "both", Host: "overtake.gg", Note: "Kostenloses Konto nötig",
		Text: "Früher RaceDepartment. Die größte seriöse Sammlung, von der Community am häufigsten empfohlen.",
		Cars: "https://www.overtake.gg/downloads/categories/ac-cars.6/", Maps: "https://www.overtake.gg/downloads/categories/ac-tracks.8/"},
	{ID: "srp", Name: "Shutoko Revival Project", Kind: "tracks", Host: "shutokorevivalproject.com", Note: "Die No-Hesi-Autobahn",
		Text: "Die Stadtautobahn von Tokio. Die Map für Traffic-Server. Dort auf Download klicken und den Bedingungen zustimmen, installiert wird von selbst.",
		Maps: "https://shutokorevivalproject.com/"},
	{ID: "vosan", Name: "VOSAN", Kind: "both", Host: "vosan.co", Note: "Autos, Maps und Autopacks",
		Text: "Drift- und Straßenautos, Tougen und Driftstrecken.",
		Cars: "https://vosan.co/explore?type=cars", Maps: "https://vosan.co/explore"},
	{ID: "arcmite", Name: "Arcmite Collective", Kind: "both", Host: "arcmitecollective.com", Note: "Führt zum Ersteller",
		Text: "Von Hand ausgesuchte Mods mit Link zum jeweiligen Ersteller.",
		Cars: "https://arcmitecollective.com/", Maps: "https://arcmitecollective.com/"},
	{ID: "acclub", Name: "assettocorsa.club", Kind: "both", Host: "assettocorsa.club", Note: "Steckt schon im Katalog",
		Text: "Sammlung mit Autos und Maps, seit Jahren in den Foren verlinkt.",
		Cars: "https://assettocorsa.club/mods/auto", Maps: "https://assettocorsa.club/mods/tracks"},
}

// Tipp ist ein Filter oder Himmel, den die Community empfiehlt. Der Launcher
// bringt nichts davon mit, er führt zum Ersteller, baut ein und schaltet ein.
type Tipp struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"` // himmel | filter
	Text  string `json:"text"`
	Da    bool   `json:"da"`    // liegt schon im Spielordner
	Paket string `json:"paket"` // so heißt er dort
	ohne  bool   // sieht auch ohne Pure richtig aus
	mark  string // daran erkennt man ihn dort
	url   string
	login bool // Anmeldung klappt nur im eigenen Browser
}

var tipps = []Tipp{
	{ID: "pure", Name: "Pure", Kind: "himmel", mark: "pure", url: "https://www.patreon.com/c/peterboese/posts", login: true,
		Text: "Gilt als Pflicht für echtes Licht. Kostet Geld, gibt es nur beim Ersteller auf Patreon."},
	{ID: "cevitee", Name: "CEVITEE", Kind: "filter", mark: "cevitee", url: "https://www.patreon.com/cw/cevitee", login: true,
		Text: "Filmlook für Pure LCS. Kostet Geld, gibt es nur bei den Erstellern auf Patreon."},
	{ID: "sol", Name: "Sol", Kind: "himmel", mark: "sol", url: "https://www.overtake.gg/downloads/sol.24914/",
		Text: "Der Vorgänger von Pure. Kostenlos, läuft aber nicht mit Patch 0.2.10 oder neuer."},
	{ID: "modern", Name: "Modern", Kind: "filter", mark: "modern", ohne: true, url: "https://www.overtake.gg/downloads/modern-a-clean-and-lightweight-ppfilter.53499/",
		Text: "Kostenlos und schlicht. Läuft ohne Pure und ohne Sol."},
	{ID: "exquisite", Name: "Exquisite", Kind: "filter", mark: "exquisite", url: "https://www.overtake.gg/downloads/exquisite-pp-filter.48337/",
		Text: "Kostenlos und sehr beliebt, mit Einstellungen für Pure und Sol."},
	{ID: "natural", Name: "Natural Mod", Kind: "filter", mark: "naturalmod", url: "https://www.overtake.gg/downloads/natural-mod-pp-filter.4551/",
		Text: "Kostenlos und sehr beliebt. Braucht Pure, und Pure kostet."},
	{ID: "c13", Name: "C13 Aegis", Kind: "filter", mark: "c13", url: "https://www.overtake.gg/downloads/c13-aegis-post-processing-filter.59979/",
		Text: "Gilt als einer der besten. Für Pure gemacht."},
	{ID: "garry", Name: "GarryReal", Kind: "filter", mark: "garry", url: "https://www.overtake.gg/downloads/garryfreev1-0-post-processing-filter-for-pure-gamma.74461/",
		Text: "Kostenlose Fassung. Für Pure Gamma gemacht."},
	{ID: "sky", Name: "S K Y", Kind: "filter", mark: "sky", url: "https://www.overtake.gg/downloads/sky-pure-sol.53935/",
		Text: "Kostenlose Fassung. Geht mit Pure und mit Sol."},
	{ID: "revolution", Name: "Revolution", Kind: "filter", mark: "revolution", url: "https://www.overtake.gg/downloads/revolution-pp-filter.74846/",
		Text: "Kostenlose Fassung, von Zaniers."},
	{ID: "exilitay", Name: "Exilitay Lite", Kind: "filter", mark: "exilitay", url: "https://www.patreon.com/posts/exilitay-lite-v1-118031337", login: true,
		Text: "Kostenlose Fassung, liegt auf Patreon."},
}

// Tipps sagt dazu, was davon schon da ist.
func Tipps(r grafik.Regal) []Tipp {
	out := slices.Clone(tipps)
	for i := range out {
		list := r.Filter
		if out[i].Kind == "himmel" {
			list = r.Himmel
		}
		for _, p := range list { // bei mehreren Spielarten die schlichteste
			s := strings.NewReplacer(" ", "", "_", "", "-", "").Replace(strings.ToLower(p.ID + " " + p.Name))
			if strings.Contains(s, out[i].mark) && (!out[i].Da || len(p.ID) < len(out[i].Paket)) {
				out[i].Da, out[i].Paket = true, p.ID
			}
		}
	}
	return out
}

func (a *App) openTipp(id string) error {
	i := slices.IndexFunc(tipps, func(t Tipp) bool { return t.ID == id })
	if i < 0 {
		return errors.New("Unbekannter Link.")
	}
	if t := tipps[i]; t.Kind == "filter" && t.ID != "cevitee" { // CEVITEE braucht seinen Satz aus Himmel und Filter
		a.mu.Lock()
		if a.wunsch == nil {
			a.wunsch = map[string]time.Time{}
		}
		a.wunsch[t.ID] = time.Now().Add(2 * time.Hour)
		a.mu.Unlock()
	}
	if tipps[i].login {
		return a.open(tipps[i].url)
	}
	return a.browse(tipps[i].url)
}

// angeholt schaltet den Filter ein, den man eben über „Holen“ geladen hat.
// Ist er für Pure gemacht und Pure fehlt, bleibt er aus: das Bild wäre falsch.
func (a *App) angeholt() {
	a.mu.Lock()
	root, offen := a.root, len(a.wunsch)
	a.mu.Unlock()
	if offen == 0 {
		return
	}
	r := a.look.Regal(root)
	pure := slices.ContainsFunc(r.Himmel, func(p grafik.Paket) bool { return p.Pure })
	neu := ""
	a.mu.Lock()
	for _, t := range Tipps(r) {
		bis, ok := a.wunsch[t.ID]
		if !ok || !t.Da {
			continue
		}
		delete(a.wunsch, t.ID)
		if time.Now().Before(bis) && (t.ohne || pure) {
			neu = t.Paket
		}
	}
	a.mu.Unlock()
	if neu == "" {
		return
	}
	w := a.store.get().Grafik
	w.Filter, w.Look = neu, "" // Filter und Look färben beide
	a.Paint(w)                 // klappt es nicht, bleibt der Knopf „Einschalten“
}

func siteURL(id, kind string) string {
	for _, s := range Sites {
		if s.ID == id {
			if kind == "tracks" && s.Maps != "" || s.Cars == "" {
				return s.Maps
			}
			return s.Cars
		}
	}
	return ""
}

// searchURL sucht über alle empfohlenen Seiten gleichzeitig.
func searchURL(q, kind string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	var hosts []string
	for _, s := range Sites {
		if s.Kind == "both" || s.Kind == kind {
			hosts = append(hosts, "site:"+s.Host)
		}
	}
	return "https://www.google.com/search?q=" + url.QueryEscape("assetto corsa "+q+" ("+strings.Join(hosts, " OR ")+")")
}

// pages sind einzelne Mod-Seiten, die im Launcher aufgehen, damit der Download
// gleich installiert wird. Die freien deutschen Autobahnen gibt es nur bei
// ihren Erstellern, darum führt der Launcher dorthin.
var pages = map[string]string{
	"bahn30":  "https://www.overtake.gg/downloads/autobahn.11469/",
	"bahn320": "https://www.overtake.gg/downloads/deutsche-autobahn-320km.90264/",
}

// official nennt die Seite, von der eine Map kommen muss. Das Shutoko Revival
// Project erlaubt das Weitergeben seiner Dateien nicht, nur den Link dorthin.
func official(track string) string {
	if strings.HasPrefix(strings.ToLower(track), "shuto_revival_project") {
		return "srp"
	}
	return ""
}

// Feste Adressen, die die Oberfläche öffnen darf.
var links = map[string]string{
	"cm":      "https://assettocorsa.club/content-manager.html",
	"csp":     "https://acstuff.club/patch/",
	"game":    "steam://install/244210",
	"splines": "https://discord.gg/uXEXRcSkyz",
	"lines":   "https://github.com/C1XTZ/AssettoServer-CommunityReleases",
	"server":  "https://github.com/compujuckel/AssettoServer",
	"vpn":     "https://tailscale.com/download/windows",
	"radmin":  "https://www.radmin-vpn.com/de/",
	"arc":     "https://arcmite.github.io/arc-website/guides/other/fps-guide.html",
}

// browse öffnet eine Mod-Seite im Launcher oder, wenn gewünscht, im Browser.
func (a *App) browse(link string) error {
	if a.Browse != nil && strings.HasPrefix(link, "https://") && !a.store.get().Settings.OwnBrowser {
		if a.Browse(link) == nil {
			return nil
		}
	}
	return a.open(link)
}
