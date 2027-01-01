package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"linkespur/internal/grafik"
	"linkespur/internal/server"
	"linkespur/internal/spiel"
)

// Jeder PC hat seine eigene Grafik, auch auf demselben Server. Vor dem Fahren
// sagt der Launcher, wo sie sich vom Gastgeber unterscheidet, und fragt, welche
// gelten soll. Und er hält an, wenn das eigene Bild weiß würde.

// Unterschied ist eine Sache, die beim Gastgeber anders eingestellt ist.
type Unterschied struct {
	Was  string `json:"was"`
	Host string `json:"host"`
	Ich  string `json:"ich"`
}

// Optikfrage ist, was vor dem Fahren zu klären ist.
type Optikfrage struct {
	Weiss  string        `json:"weiss,omitempty"`
	Anders []Unterschied `json:"anders,omitempty"`
	Fehlt  []string      `json:"fehlt,omitempty"` // das lässt sich nicht übernehmen
}

func vergleich(host, ich grafik.Optik) []Unterschied {
	var out []Unterschied
	add := func(was, h, i, hn, in string) {
		if !strings.EqualFold(h, i) {
			out = append(out, Unterschied{was, hn, in})
		}
	}
	oder := func(s string) string {
		if s == "" {
			return "keiner"
		}
		return s
	}
	add("Himmel", host.Himmel, ich.Himmel, host.HimmelName, ich.HimmelName)
	add("Filter", host.Filter, ich.Filter, host.FilterName, ich.FilterName)
	add("Look", host.Look, ich.Look, oder(host.LookName), oder(ich.LookName))
	return out
}

func optikMerk(host, ich grafik.Optik) string {
	return strings.Join([]string{host.Himmel, host.Filter, host.Look, ich.Himmel, ich.Filter, ich.Look}, "|")
}

func (a *App) optik() grafik.Optik {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	return a.look.Optik(a.store.get().Grafik, root)
}

// zeigeOptik sagt den Launchern der Mitfahrer, wie es hier aussieht.
func (a *App) zeigeOptik() {
	o := a.optik()
	o.Weiss = ""
	server.Publish(a.serverDir(), "optik.json", o)
}

// hostOptik holt, wie es beim Gastgeber aussieht, nil, wenn er das nicht sagt.
func (a *App) hostOptik(id string) (*grafik.Optik, Friend) {
	list := a.store.get().Friends
	i := slices.IndexFunc(list, func(f Friend) bool { return f.ID == id })
	if i < 0 {
		return nil, Friend{}
	}
	to, note := a.reach(list[i])
	if note != "" {
		return nil, list[i]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var o grafik.Optik
	if fetchJSON(ctx, to.base()+"/static/linkespur/optik.json", &o) != nil || o.Himmel == "" || o.Filter == "" {
		return nil, list[i]
	}
	o.Himmel, o.HimmelName, o.Filter, o.FilterName = clip(o.Himmel), clip(o.HimmelName), clip(o.Filter), clip(o.FilterName)
	o.Look, o.LookName, o.Weiss = clip(o.Look), clip(o.LookName), ""
	return &o, list[i]
}

func (a *App) uebernahme(host grafik.Optik) (grafik.Wahl, []string) {
	a.mu.Lock()
	root := a.root
	a.mu.Unlock()
	_, err := os.Stat(filepath.Join(root, "extension", "config"))
	return grafik.Uebernahme(a.store.get().Grafik, host, a.look.Regal(root), root != "" && err == nil)
}

// optikFrage ist nil, wenn einfach losgefahren werden kann.
func (a *App) optikFrage(z Ziel) *Optikfrage {
	if z.Optik != "" || spiel.Running() {
		return nil
	}
	ich := a.optik()
	q := &Optikfrage{Weiss: ich.Weiss}
	if z.ID != "" {
		if host, f := a.hostOptik(z.ID); host != nil && f.Optik != optikMerk(*host, ich) {
			if q.Anders = vergleich(*host, ich); len(q.Anders) > 0 {
				_, q.Fehlt = a.uebernahme(*host)
			}
		}
	}
	if q.Weiss == "" && len(q.Anders) == 0 {
		return nil
	}
	return q
}

// optikWahl setzt vor dem Fahren um, was bei der Frage angeklickt wurde:
// „host“ wie beim Gastgeber, „eigen“ die eigene, „so“ gar nichts ändern.
func (a *App) optikWahl(z Ziel) error {
	switch z.Optik {
	case "host":
		host, _ := a.hostOptik(z.ID)
		if host == nil {
			return errors.New("Der Gastgeber verrät seine Grafik gerade nicht.")
		}
		w, _ := a.uebernahme(*host)
		_, err := a.Paint(w)
		return err
	case "eigen":
		ich := a.optik()
		if ich.Weiss != "" {
			if _, err := a.Paint(ich.Heil(a.store.get().Grafik)); err != nil {
				return err
			}
			ich = a.optik()
		}
		if host, _ := a.hostOptik(z.ID); host != nil {
			a.store.edit(func(c *Config) {
				for i := range c.Friends {
					if c.Friends[i].ID == z.ID {
						c.Friends[i].Optik = optikMerk(*host, ich)
					}
				}
			})
		}
	}
	return nil
}
