package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestOptikBeimBeitreten(t *testing.T) {
	if runtime.GOOS == "windows" { // dort ginge der Test an die echten Einstellungen
		t.Skip("Dokumente-Ordner lässt sich nicht umlenken")
	}
	docs := t.TempDir()
	t.Setenv("LINKESPUR_DOKUMENTE", docs)
	video := filepath.Join(docs, "Assetto Corsa", "cfg", "video.ini")
	write(t, video, "[POST_PROCESS]\r\nENABLED=1\r\nFILTER=default\r\n")
	a, _ := testApp(t, "")
	write(t, filepath.Join(a.root, "system/cfg/ppfilters/default.ini"), "x")
	write(t, filepath.Join(a.root, "system/cfg/ppfilters/kino.ini"), "x")
	mux := http.NewServeMux()
	mux.HandleFunc("/static/linkespur/optik.json", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"himmel":"base","himmelName":"Standard","filter":"kino","filterName":"kino","look":"","lookName":""}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	a.store.edit(func(c *Config) { c.Friends = []Friend{{ID: "f1", Host: "127.0.0.1", Port: port}} })

	q := a.optikFrage(Ziel{ID: "f1"})
	if q == nil || len(q.Anders) != 1 || q.Anders[0] != (Unterschied{"Filter", "kino", "Standard"}) || q.Weiss != "" {
		t.Fatalf("%+v", q)
	}
	// „Meine behalten“: dieselbe Frage kommt nicht noch einmal.
	if err := a.optikWahl(Ziel{ID: "f1", Optik: "eigen"}); err != nil {
		t.Fatal(err)
	}
	if q = a.optikFrage(Ziel{ID: "f1"}); q != nil {
		t.Fatalf("noch einmal gefragt: %+v", q)
	}
	// „Wie beim Gastgeber“ stellt den Filter um.
	if err := a.optikWahl(Ziel{ID: "f1", Optik: "host"}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(video); !strings.Contains(string(raw), "FILTER=kino") {
		t.Fatalf("video.ini: %s", raw)
	}
	a.store.edit(func(c *Config) { c.Friends[0].Optik = "" })
	if q = a.optikFrage(Ziel{ID: "f1"}); q != nil {
		t.Fatalf("gleich wie beim Gastgeber: %+v", q)
	}
	// Ein Filter für Pure ohne Pure: auch beim Alleinfahren fragen, dann reparieren.
	write(t, filepath.Join(a.root, "system/cfg/ppfilters/__pure.ini"), "x")
	write(t, video, "[POST_PROCESS]\r\nENABLED=1\r\nFILTER=__pure\r\n")
	if q = a.optikFrage(Ziel{}); q == nil || !strings.Contains(q.Weiss, "braucht Pure") {
		t.Fatalf("%+v", q)
	}
	if q = a.optikFrage(Ziel{Optik: "so"}); q != nil {
		t.Fatal("„Trotzdem“ fragt nicht weiter")
	}
	if err := a.optikWahl(Ziel{Optik: "eigen"}); err != nil {
		t.Fatal(err)
	}
	if q = a.optikFrage(Ziel{}); q != nil {
		t.Fatalf("nach dem Reparieren: %+v", q)
	}
}
