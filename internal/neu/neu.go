// Package neu holt neue Fassungen des Launchers von GitHub und tauscht das
// laufende Programm dagegen aus.
package neu

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"linkespur/internal/server"
)

// Von hier kommen neue Fassungen. Nummer ist die feste Nummer des Repos: Sie
// bleibt gleich, wenn Konto oder Repo umbenannt werden, und GitHub vergibt sie
// kein zweites Mal. Unter einem frei gewordenen Namen kann also niemand anders
// Fassungen unterschieben. Tests setzen beim Bauen eigene Werte ein.
var (
	Name   = "lerngaertenforchheim/LinkeSpur" // konto/repo
	Nummer = "1515804790"
	API    = "https://api.github.com/repositories/"
	Seite  = "https://github.com/"
)

const (
	programm = "LinkeSpur.exe"
	zettel   = "update.json" // Fassung, Größe und Prüfsumme, siehe veroeffentlichen.sh
)

// Da sagt, ob diese Fassung weiß, woher es neue gibt.
func Da() bool { return Nummer != "" && Name != "" }

// Ausgabe ist eine veröffentlichte Fassung.
type Ausgabe struct {
	Version string `json:"version"`
	Size    int64  `json:"size"`
	Sum     string `json:"sha256"`
	Text    string `json:"text"` // was neu ist, eine Zeile je Punkt
	URL     string `json:"-"`
}

var (
	form  = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){1,2}$`)
	summe = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Gueltig sagt, ob das eine Nummer für eine Fassung ist.
func Gueltig(v string) bool { return form.MatchString(v) }

// Neuer sagt, ob a neuer ist als b.
func Neuer(a, b string) bool {
	if !Gueltig(a) || !Gueltig(b) {
		return false
	}
	x, y := strings.Split(a+".0", "."), strings.Split(b+".0", ".")
	for i := range 3 {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

func (a *Ausgabe) pruefen() error {
	a.Sum = strings.ToLower(a.Sum)
	if !Gueltig(a.Version) || !summe.MatchString(a.Sum) || a.Size < 1 || a.Size > 1<<30 {
		return errors.New("die Angaben zur neuen Version sind unvollständig")
	}
	if r := []rune(strings.TrimSpace(a.Text)); len(r) > 3000 {
		a.Text = string(r[:3000])
	}
	return nil
}

// Neueste fragt nach der neuesten Fassung. Der erste Weg geht über die feste
// Nummer des Repos. Ist er zu, zum Beispiel nach zu vielen Anfragen, steht
// dasselbe noch in einer Datei bei der Fassung.
func Neueste(ctx context.Context) (*Ausgabe, error) {
	a, err := perNummer(ctx)
	if err == nil || ctx.Err() != nil {
		return a, err
	}
	if b, err2 := perLink(ctx); err2 == nil {
		return b, nil
	}
	return nil, err
}

func perNummer(ctx context.Context) (*Ausgabe, error) {
	var r struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Draft  bool   `json:"draft"`
		Pre    bool   `json:"prerelease"`
		Assets []struct {
			Name   string `json:"name"`
			State  string `json:"state"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
			URL    string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if _, err := holen(ctx, API+Nummer+"/releases/latest", &r); err != nil {
		return nil, err
	}
	a := &Ausgabe{Version: strings.TrimPrefix(r.Tag, "v"), Text: r.Body}
	exes := 0
	for _, x := range r.Assets {
		exact := strings.EqualFold(x.Name, programm)
		if !exact && !strings.HasSuffix(strings.ToLower(x.Name), ".exe") || x.State != "uploaded" {
			continue
		}
		if exes++; exact || a.URL == "" {
			a.URL, a.Size, a.Sum = x.URL, x.Size, strings.TrimPrefix(x.Digest, "sha256:")
		}
		if exact {
			exes = 1
			break
		}
	}
	if r.Draft || r.Pre || exes != 1 {
		return nil, errors.New("die neue Version ist noch nicht fertig hochgeladen")
	}
	return a, a.pruefen()
}

func perLink(ctx context.Context) (*Ausgabe, error) {
	a := &Ausgabe{}
	end, err := holen(ctx, Seite+Name+"/releases/latest/download/"+zettel, a)
	if err != nil {
		return nil, err
	}
	// GitHub leitet zum Speicher weiter, und dort steht die Nummer des Repos im
	// Pfad. Passt sie nicht, gehört der Name inzwischen jemand anderem.
	if !strings.Contains(end.Path, "/"+Nummer+"/") {
		return nil, errors.New("der Ort für neue Versionen gehört jemand anderem")
	}
	if err := a.pruefen(); err != nil {
		return nil, err
	}
	a.URL = Seite + Name + "/releases/download/v" + a.Version + "/" + programm
	return a, nil
}

// ErrNichts heißt: Dort ist noch gar nichts veröffentlicht.
var ErrNichts = errors.New("dort gibt es noch keine Version")

func sicher(u *url.URL) bool { return u.Scheme == "https" || u.Hostname() == "127.0.0.1" }

var client = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 5 || !sicher(r.URL) {
		return errors.New("unerwartete Weiterleitung")
	}
	return nil
}}

// holen liest JSON und sagt, wo es am Ende herkam.
func holen(ctx context.Context, link string, v any) (*url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LinkeSpur")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("GitHub ist nicht erreichbar")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, ErrNichts
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, errors.New("GitHub nimmt gerade keine Anfragen mehr an, versuch es in einer Stunde")
	default:
		return nil, fmt.Errorf("GitHub antwortet mit %s", resp.Status)
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(v) != nil {
		return nil, errors.New("GitHub antwortet unverständlich")
	}
	return resp.Request.URL, nil
}

// Laden holt eine Fassung nach to und prüft sie. Liegt sie dort schon, bleibt
// sie liegen.
func Laden(ctx context.Context, a *Ausgabe, to string, progress func(done, total int64)) error {
	if passt(to, a) != nil {
		if err := server.Download(ctx, a.URL, to, func(done, _ int64) {
			if progress != nil {
				progress(done, a.Size)
			}
		}); err != nil {
			os.Remove(to)
			return fmt.Errorf("Das Update ließ sich nicht laden: %w", err)
		}
		if err := passt(to, a); err != nil {
			os.Remove(to)
			return err
		}
	}
	os.Chmod(to, 0o755)
	if err := probe(ctx, to, a.Version); err != nil {
		os.Remove(to)
		return err
	}
	return nil
}

func passt(file string, a *Ausgabe) error {
	size, sum, err := pruefsumme(file)
	if err != nil {
		return errors.New("Dein Virenscanner hat das Update gleich wieder gelöscht. Lass Linke Spur dort zu und versuch es noch einmal.")
	}
	if size != a.Size || sum != a.Sum {
		return errors.New("Das Update kam beschädigt an. Versuch es noch einmal.")
	}
	return nil
}

func pruefsumme(file string) (int64, string, error) {
	f, err := os.Open(file)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return n, hex.EncodeToString(h.Sum(nil)), err
}
