package mods

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func list(t *testing.T, file, root string) string {
	t.Helper()
	got, err := Inspect(context.Background(), file, root)
	if err != nil {
		return err.Error()
	}
	var s []string
	for _, f := range got {
		x := f.Key + "=" + f.Name
		if f.Have {
			x += "(da)"
		}
		if !f.Full {
			x += "(teil)"
		}
		s = append(s, x)
	}
	sort.Strings(s)
	return strings.Join(s, " ")
}

func TestInspect(t *testing.T) {
	root := gameDir(t)
	put(t, root, "content/cars/altes/alt.kn5", "x")
	pack := prefixed("content/cars/Neues/", car)
	for k, v := range prefixed("content/cars/altes/", car) {
		pack[k] = v
	}
	pack["content/cars/fehlt/skins/neu/livery.png"] = "nur ein Skin zu einem Auto, das hier fehlt"
	pack["content/cars/ks_porsche_911_gt3_r_2016/ks.kn5"] = "Original"
	if got := list(t, zipOf(t, "paket.zip", pack), root); got != "car:altes=Test(da) car:neues=Test" {
		t.Fatal(got)
	}
	inner := zipOf(t, "innen.zip", prefixed("innen_auto/", car))
	raw, _ := os.ReadFile(inner)
	if got := list(t, zipOf(t, "aussen.zip", map[string]string{"innen.zip": string(raw), "liesmich.txt": "x"}), root); got != "car:innen_auto=Test" {
		t.Fatal(got)
	}
	if got := list(t, zipOf(t, "urlaub.zip", map[string]string{"bild.jpg": "x"}), root); got != ErrNothing.Error() {
		t.Fatal(got)
	}

	// Ordner: der Mod selbst, eine Sammlung und eine zweite Installation
	dir := t.TempDir()
	for k, v := range car {
		put(t, dir, "Mein.Auto v2/"+k, v)
	}
	if got := list(t, filepath.Join(dir, "Mein.Auto v2"), root); got != "car:mein.auto v2=Test" {
		t.Fatal(got)
	}
	if got := list(t, dir, root); got != "car:mein.auto v2=Test" {
		t.Fatal(got)
	}
	second := gameDir(t)
	for k, v := range car {
		put(t, second, "content/cars/zweites/"+k, v)
		put(t, second, "content/cars/ks_porsche_911_gt3_r_2016/"+k, v)
	}
	put(t, second, "extension/config/cars/x.ini", "gehört dem Patch")
	if got := list(t, second, root); got != "car:zweites=Test" {
		t.Fatal(got)
	}
}

func wait(t *testing.T, m *Manager, state string) Job {
	t.Helper()
	for range 200 {
		for _, j := range m.View().Jobs {
			if j.State == state {
				return j
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s fehlt: %+v", state, m.View().Jobs)
	return Job{}
}

func TestChoose(t *testing.T) {
	root := gameDir(t)
	put(t, root, "content/cars/eins/alt.kn5", "alt")
	pack := map[string]string{}
	for _, id := range []string{"eins", "zwei", "drei"} {
		for k, v := range prefixed("content/cars/"+id+"/", car) {
			pack[k] = v
		}
	}
	m := NewManager(func() string { return root }, filepath.Join(t.TempDir(), "dl"), filepath.Join(t.TempDir(), "linien"), nil)
	var ask atomic.Value
	ask.Store("mehrere")
	m.Ask = func() string { return ask.Load().(string) }
	dir := t.TempDir()
	os.Rename(zipOf(t, "paket.zip", pack), filepath.Join(dir, "paket.zip"))
	os.Rename(zipOf(t, "urlaub.zip", map[string]string{"bild.jpg": "x"}), filepath.Join(dir, "urlaub.zip"))
	if m.Import([]string{root}, true) == nil || m.Import([]string{filepath.Join(root, "content", "cars", "eins")}, true) == nil {
		t.Fatal("der eigene Spielordner darf nicht importiert werden")
	}
	if err := m.Import([]string{dir}, true); err != nil {
		t.Fatal(err)
	}
	j := wait(t, m, "choose")
	if o := m.Offers(); len(o) != 1 || len(o[0].Found) != 3 || j.Count != 3 {
		t.Fatalf("%+v", o)
	}
	if m.Choose(j.ID, nil) == nil || m.Choose(j.ID, []string{"car:fremd"}) == nil {
		t.Fatal("leere Auswahl angenommen")
	}
	if err := m.Choose(j.ID, []string{"car:eins", "car:zwei"}); err != nil {
		t.Fatal(err)
	}
	j = wait(t, m, "done")
	if s := summary(j.Results); s != "car:eins:replaced car:zwei:new" || has(root, "content/cars/drei") || has(root, "content/cars/eins/alt.kn5") {
		t.Fatal(s)
	}
	if len(m.View().Jobs) != 1 || !has(dir, "paket.zip") {
		t.Fatalf("%+v", m.View().Jobs)
	}

	// Einzelne neue Mods laufen ohne Rückfrage durch, mit „immer“ nicht.
	one := zipOf(t, "vier.zip", prefixed("vier/", car))
	m.AddFile(one, "vier", false)
	for range 100 {
		if has(root, "content/cars/vier/auto.kn5") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !has(root, "content/cars/vier/auto.kn5") {
		t.Fatal("nicht installiert")
	}
	ask.Store("immer")
	m.AddFile(zipOf(t, "fuenf.zip", prefixed("fuenf/", car)), "fuenf", false)
	wait(t, m, "choose")
}
