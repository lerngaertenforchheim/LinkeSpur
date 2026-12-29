package app

// Discord-Meldungen: Wer für seinen Kanal einen Webhook anlegt und die Adresse
// unter „Allgemein“ einfügt, sieht dort, wann der Server läuft, wer kommt und
// wer einen Rekord fährt. Ohne Adresse geht nichts hinaus.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Nur an Discord selbst, sonst ließe sich der Launcher irgendwohin schicken.
var webhookRe = regexp.MustCompile(`^https://(?:ptb\.|canary\.)?discord(?:app)?\.com/api/webhooks/\d+/[\w-]+$`)

// Wer kurz raus und wieder rein geht, wird nicht noch einmal angesagt.
const wiederDa = 10 * time.Minute

type discord struct {
	mu    sync.Mutex
	queue chan string
	open  sync.WaitGroup       // was noch unterwegs ist
	seen  map[string]time.Time // was zuletzt angesagt wurde
}

// harmlos macht aus fremden Namen Text, der im Kanal nichts anrichtet.
func harmlos(s string) string {
	s = strings.ReplaceAll(oneLine(s), "://", " ")
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune("*_~`|>@<[]\\", r) {
			return -1
		}
		return r
	}, s)
	return clip(strings.TrimSpace(s))
}

// SetDiscord merkt sich die Adresse, wenn Discord sie annimmt. Leer heißt: aus.
func (a *App) SetDiscord(url string) error {
	url = strings.TrimSpace(url)
	if url != "" {
		if !webhookRe.MatchString(url) {
			return errors.New("Das ist keine Webhook-Adresse von Discord. Sie beginnt mit https://discord.com/api/webhooks/")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if _, err := senden(ctx, url, "Linke Spur ist mit diesem Kanal verbunden."); err != nil {
			return errors.New("Discord nimmt die Adresse nicht an: " + err.Error())
		}
	}
	a.store.edit(func(c *Config) { c.Discord = url })
	return nil
}

// senden schickt eine Meldung. wait sagt, wie lange Discord Ruhe will.
var senden = func(ctx context.Context, url, text string) (wait time.Duration, err error) {
	body, _ := json.Marshal(map[string]any{
		"username": "Linke Spur", "content": text,
		"allowed_mentions": map[string]any{"parse": []string{}}, // niemand wird angepingt
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("ungültige Adresse")
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return 0, errors.New("keine Verbindung") // der Fehlertext würde die Adresse verraten
	}
	res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		n, _ := strconv.ParseFloat(res.Header.Get("Retry-After"), 64)
		return time.Duration(max(1, min(10, n)) * float64(time.Second)), errors.New("zu viele Meldungen")
	}
	if res.StatusCode/100 != 2 {
		return 0, fmt.Errorf("Antwort %d", res.StatusCode)
	}
	return 0, nil
}

// announce reiht eine Meldung ein. Das hält nie auf, auch nicht unter a.mu.
func (a *App) announce(text string) {
	d := &a.discord
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.queue == nil {
		d.queue = make(chan string, 16)
		go a.deliver(d.queue)
	}
	d.open.Add(1)
	select {
	case d.queue <- text:
	default: // Stau: lieber eine Meldung weniger
		d.open.Done()
	}
}

func (a *App) deliver(queue chan string) {
	for text := range queue {
		if url := a.store.get().Discord; url != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			if wait, err := senden(ctx, url, text); err != nil && wait > 0 {
				time.Sleep(wait)
				senden(ctx, url, text)
			}
			cancel()
		}
		a.discord.open.Done()
	}
}

// flushDiscord wartet kurz, bis alles draußen ist, etwa beim Beenden.
func (a *App) flushDiscord(most time.Duration) {
	done := make(chan struct{})
	go func() { a.discord.open.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(most):
	}
}

// announceUp meldet den laufenden Server: beim ersten Mal mit Einladung, danach
// nur noch den Wechsel der Map. Ein Neustart nach einem Absturz bleibt still.
func (a *App) announceUp(s *session) {
	a.mu.Lock()
	set := s.settings
	where := mapName(s.lib, set.Track, set.Layout)
	key := set.Track + "|" + set.Layout
	before := s.said
	s.said, s.saidName = key, set.Name
	code := ""
	if set.Direct && a.dir.host != nil { // nur dann führt der Code auch zum Server
		code = a.dir.code
	}
	a.mu.Unlock()
	switch before {
	case key:
	case "":
		text := fmt.Sprintf("**%s** läuft: %s", harmlos(set.Name), harmlos(where))
		if code != "" {
			text += "\nMitfahren: in „Linke Spur“ unter „Fahren“, „Freunde“ einfügen: `" + code + "`"
		} else {
			text += "\nMitfahren: Einladung beim Host holen."
		}
		if set.Password != "" {
			text += "\nPasswort gibt es beim Host." // gehört nicht in einen Kanal
		}
		a.announce(text)
	default:
		a.announce("Neue Map: " + harmlos(where))
	}
}

// announceDown meldet das Ende, wenn der Server angesagt war.
func (a *App) announceDown(s *session) {
	a.mu.Lock()
	said, name := s.said, s.saidName
	s.said = ""
	a.mu.Unlock()
	if said != "" {
		a.announce("**" + harmlos(name) + "** ist aus.")
	}
}

// again sagt, ob das eben erst da war, und merkt es sich.
func (a *App) again(what string, within time.Duration) bool {
	d := &a.discord
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.seen == nil {
		d.seen = map[string]time.Time{}
	}
	last := d.seen[what]
	d.seen[what] = time.Now()
	return time.Since(last) < within
}

// announceJoin meldet, wer dazugekommen ist. Der Aufrufer hält a.mu.
func (a *App) announceJoin(name string, there int) {
	if a.again("da "+name, wiederDa) {
		return
	}
	a.announce(fmt.Sprintf("%s ist da. Auf dem Server: %d", harmlos(name), there))
}

// announceRecord meldet eine neue Bestmarke auf der Map.
func (a *App) announceRecord(art, name, where string, wert int) {
	var what string
	switch art {
	case Runden:
		what = fmt.Sprintf("Rundenzeit %d:%02d,%03d", wert/60000, wert/1000%60, wert%1000)
	case Punkte, Sprint, Lang, Drift:
		n := strconv.Itoa(wert)
		for i := len(n) - 3; i > 0; i -= 3 {
			n = n[:i] + "." + n[i:]
		}
		what = map[string]string{Punkte: "Endlos", Sprint: "Sprint", Lang: "Lang", Drift: "Drift"}[art] + " " + n + " Punkte"
	default: // Siege sind keine Bestmarke
		return
	}
	if a.again("rekord "+art+" "+name, 2*time.Minute) { // Chatflut bleibt aus dem Kanal
		return
	}
	a.announce(fmt.Sprintf("Neuer Rekord von %s auf %s: %s", harmlos(name), harmlos(where), what))
}
