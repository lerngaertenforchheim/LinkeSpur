package mods

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"linkespur/internal/game"
)

// target ist ein Teil eines Archivs, der sich installieren lässt.
type target struct {
	Kind   string // car | track | spline | config | grafik
	ID     string // Ordnername, bei spline "map@layout" oder leer
	Name   string // nur bei grafik
	prefix string // Pfad im Archiv, ohne Schrägstrich am Ende
	Full   bool   // kompletter Mod, nicht nur eine Ergänzung
	Size   int64
	Files  int
	marks  []string          // daran erkennt man ein Grafik-Paket im Spiel
	labels []string          // was darin steckt
	pick   map[string]string // einzelne Dateien und ihr Platz, sonst nil
}

func under(name, prefix string) (string, bool) {
	if prefix == "" {
		return name, true
	}
	if len(name) > len(prefix) && name[len(prefix)] == '/' && strings.EqualFold(name[:len(prefix)], prefix) {
		return name[len(prefix)+1:], true
	}
	return "", false
}

var junk = regexp.MustCompile(`(?i)[\s_.-]*(v?\d+(\.\d+)+|\(\d+\)|by .*)$`)

func idFromFile(archive string) string {
	id := strings.TrimSuffix(filepath.Base(archive), filepath.Ext(archive))
	id = strings.ToLower(strings.TrimSpace(junk.ReplaceAllString(id, "")))
	id = regexp.MustCompile(`[^a-z0-9_\-]+`).ReplaceAllString(id, "_")
	return strings.Trim(id, "_")
}

// analyze findet Autos, Maps, Traffic-Linien, CSP-Configs und Grafik-Pakete in
// einem Archiv, egal wie tief der Ersteller sie verschachtelt hat.
func analyze(items []item, archive string) []*target {
	if _, ok := patchIn(items); ok {
		return nil
	}
	found := map[string]*target{}
	add := func(kind, id, prefix string) {
		if !game.ValidID(id) {
			return
		}
		key := strings.ToLower(prefix)
		if found[key] == nil {
			found[key] = &target{Kind: kind, ID: id, prefix: prefix}
		}
	}
	inside := func(name string) bool {
		for _, t := range found {
			if _, ok := under(name, t.prefix); ok {
				return true
			}
		}
		return false
	}
	// 1. Saubere Archive mit content/cars/... und content/tracks/...
	for _, it := range items {
		if it.Dir {
			continue
		}
		seg := strings.Split(it.Name, "/")
		for i := 0; i+3 < len(seg); i++ {
			if !strings.EqualFold(seg[i], "content") {
				continue
			}
			switch strings.ToLower(seg[i+1]) {
			case "cars":
				add("car", seg[i+2], strings.Join(seg[:i+3], "/"))
			case "tracks":
				add("track", seg[i+2], strings.Join(seg[:i+3], "/"))
			}
			break
		}
	}
	// 2. Archive, in denen nur der Mod-Ordner steckt (oder nicht einmal der)
	for _, it := range items {
		low := strings.ToLower(it.Name)
		var root, kind string
		switch {
		case strings.HasSuffix("/"+low, "/ui/ui_car.json"):
			kind, root = "car", path.Dir(path.Dir(it.Name))
		case strings.HasSuffix("/"+low, "/ui/ui_track.json"):
			kind, root = "track", path.Dir(path.Dir(it.Name))
		case strings.HasSuffix(low, "/ui_track.json") && strings.EqualFold(path.Base(path.Dir(path.Dir(it.Name))), "ui"):
			kind, root = "track", path.Dir(path.Dir(path.Dir(it.Name)))
		default:
			continue
		}
		if inside(it.Name) {
			continue
		}
		if root == "." || root == "/" {
			add(kind, idFromFile(archive), "")
		} else {
			add(kind, path.Base(root), root)
		}
	}
	for _, it := range items {
		if it.Dir {
			continue
		}
		for _, t := range found {
			rel, ok := under(it.Name, t.prefix)
			if !ok {
				continue
			}
			t.Size += it.Size
			t.Files++
			low := strings.ToLower(rel)
			if t.Kind == "car" && !strings.Contains(low, "/") && (strings.HasSuffix(low, ".kn5") && low != "collider.kn5" || low == "data.acd") ||
				t.Kind == "track" && !strings.Contains(low, "/") && strings.HasSuffix(low, ".kn5") {
				t.Full = true
			}
		}
	}
	// 3. Filter und Himmel, aber nur ohne Mod daneben. Manche Autos bringen den
	// Filter ihrer Vorschaubilder mit, den will niemand im Spiel haben.
	var extra []*target
	if len(found) == 0 {
		extra = pakete(items)
	}
	// 4. Lose Traffic-Linien und CSP-Configs
	for _, it := range items {
		if it.Dir {
			continue
		}
		base := strings.ToLower(path.Base(it.Name))
		if base == "fast_lane.aip" || base == "fast_lane.ai" || strings.HasSuffix(base, ".aip") {
			owner := ownerOf(found, it.Name)
			if owner == nil {
				found["spline:"+it.Name] = &target{Kind: "spline", prefix: it.Name, Size: it.Size, Files: 1}
			} else if owner.Kind == "track" && !owner.Full {
				rel, _ := under(it.Name, owner.prefix)
				layout := ""
				if seg := strings.Split(rel, "/"); len(seg) > 2 {
					layout = seg[0]
				}
				found["spline:"+it.Name] = &target{Kind: "spline", ID: owner.ID + "@" + layout, prefix: it.Name, Size: it.Size, Files: 1}
			}
			continue
		}
		if i := strings.Index("/"+strings.ToLower(it.Name), "/extension/config/"); i >= 0 && strings.HasSuffix(base, ".ini") {
			pre := it.Name[:i+len("extension/config")]
			if slices.ContainsFunc(extra, func(t *target) bool { _, ok := t.rel(it.Name); return ok }) {
				continue // kommt mit dem Paket
			}
			key := strings.ToLower(pre)
			if found[key] == nil {
				found[key] = &target{Kind: "config", ID: "CSP-Config", prefix: pre}
			}
			found[key].Files++
			found[key].Size += it.Size
		}
	}
	out := []*target{}
	for _, t := range found {
		out = append(out, t)
	}
	order := map[string]int{"track": 0, "car": 1, "spline": 2, "config": 3}
	sort.Slice(out, func(a, b int) bool {
		if order[out[a].Kind] != order[out[b].Kind] {
			return order[out[a].Kind] < order[out[b].Kind]
		}
		return out[a].prefix < out[b].prefix
	})
	return append(out, extra...)
}

func ownerOf(found map[string]*target, name string) *target {
	for _, t := range found {
		if t.Kind == "car" || t.Kind == "track" {
			if _, ok := under(name, t.prefix); ok {
				return t
			}
		}
	}
	return nil
}
