package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"linkespur/internal/game"
	"linkespur/internal/server"
)

// Die Sammlung der Server-Szene auf genau dem Stand, der hier geprüft ist.
var sammlung = "https://raw.githubusercontent.com/C1XTZ/AssettoServer-CommunityReleases/80112f49d4a49809d832317175c53096cbbb58dd/"

// Fetch ist eine Traffic-Linie, die gerade geladen wird.
type Fetch struct {
	Track  string `json:"track"`
	Layout string `json:"layout"`
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
}

func init() {
	if u := os.Getenv("LINKESPUR_SAMMLUNG"); u != "" {
		sammlung = u
	}
}

// fetchLine holt Traffic-Linie und Sprungpunkte für eine Map und legt sie so
// ab, dass der Server sie findet. line ist aus, wenn nur die Orte fehlen.
func (a *App) fetchLine(ctx context.Context, root, track, layout string, line bool, set func(done, total int64)) error {
	l := game.Community(track)
	if l == nil || !game.ValidID(track) || layout != "" && !game.ValidID(layout) {
		return errors.New("Für diese Map gibt es nichts in der Sammlung.")
	}
	a.line.Lock()
	defer a.line.Unlock()
	tmp := filepath.Join(a.data, "downloads", "linie.tmp")
	defer os.Remove(tmp)
	past, total := int64(0), int64(l.KB)<<10
	get := func(f string) ([]byte, error) {
		parts := strings.Split(f, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		if err := os.MkdirAll(filepath.Dir(tmp), 0o755); err != nil {
			return nil, err
		}
		err := server.Download(ctx, sammlung+strings.Join(parts, "/"), tmp, func(done, _ int64) { set(min(past+done, total), total) })
		if err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(tmp)
		past += int64(len(raw))
		return raw, err
	}
	fail := func(err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Die Traffic-Linie ließ sich nicht laden: %w", err)
	}
	if len(l.Orte) > 0 && len(game.Orte(a.splines, track)) == 0 {
		var all []byte
		for _, f := range l.Orte {
			raw, err := get(f)
			if err != nil {
				return fail(err)
			}
			all = append(append(all, raw...), '\n')
		}
		if err := game.SaveOrte(a.splines, track, game.ReadOrte(all)); err != nil {
			return fail(err)
		}
	}
	if !line || len(l.Files) == 0 {
		return nil
	}
	var spuren []game.Strich
	var config []byte
	for _, f := range l.Files {
		raw, err := get(f)
		if err != nil {
			return fail(err)
		}
		s, c, err := game.ReadLine(path.Base(f), raw)
		if err != nil {
			return fail(err)
		}
		spuren = append(spuren, s...)
		if c != nil {
			config = c
		}
	}
	if err := game.Fits(root, track, layout, spuren); err != nil {
		game.SkipLine(a.splines, track, layout, true) // nicht bei jedem Start wieder laden
		return err
	}
	name := track + "@" + layout
	game.ForgetLine(a.splines, name)
	to := filepath.Join(a.splines, name+".aip")
	if err := game.PackLine(to, spuren, config); err != nil {
		return fail(err)
	}
	game.SkipLine(a.splines, track, layout, false)
	return game.SaveHerkunft(to, game.Herkunft{Name: l.Name, Author: l.Author, Both: l.Both})
}

// FetchLine ist der Knopf in der Oberfläche.
func (a *App) FetchLine(track, layout string) error {
	a.mu.Lock()
	if a.fetch != nil {
		a.mu.Unlock()
		return errors.New("Es wird schon eine Linie geladen.")
	}
	root := a.root
	a.fetch = &Fetch{Track: track, Layout: layout}
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.fetch = nil; a.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	err := a.fetchLine(ctx, root, track, layout, true, func(done, total int64) {
		a.mu.Lock()
		a.fetch = &Fetch{track, layout, done, total}
		a.mu.Unlock()
	})
	a.rescanTrack(track)
	return err
}

// DropLine geht zurück zur Linie, die die Map selbst mitbringt.
func (a *App) DropLine(track, layout string) error {
	if !game.ValidID(track) || layout != "" && !game.ValidID(layout) {
		return errors.New("Unbekannte Map.")
	}
	if err := game.DropLine(a.splines, track, layout); err != nil {
		return err
	}
	a.rescanTrack(track)
	return nil
}

// bringLine sorgt vor dem Start dafür, dass Linie und Orte da sind. Ohne Linie
// gibt es keinen Verkehr. Bringt die Map eine einzelne Spur mit, geht es zur
// Not mit der weiter, und ohne Orte sowieso.
func (a *App) bringLine(ctx context.Context, l *ladung) error {
	c := game.Community(l.settings.Track)
	if c == nil {
		return nil
	}
	places := len(c.Orte) > 0 && l.settings.Mode != "race" && len(game.Orte(a.splines, l.settings.Track)) == 0
	if !l.plan.Fetch && !places {
		return nil
	}
	text := "Traffic-Linie wird geladen"
	limit := 10 * time.Minute
	if !l.plan.Fetch {
		text, limit = "Sprungpunkte werden geladen", 10*time.Second
	}
	one, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	err := a.fetchLine(one, l.root, l.settings.Track, l.settings.Layout, l.plan.Fetch, a.setStep(text))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	a.rescanTrack(l.settings.Track)
	if err != nil && l.plan.Fetch && game.SplineDir(l.root, l.settings.Track, l.settings.Layout) == "" {
		return err
	}
	a.mu.Lock()
	l.plan.Both = err == nil && l.plan.Both
	a.mu.Unlock()
	return nil
}
