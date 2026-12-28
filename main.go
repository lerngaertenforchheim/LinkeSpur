// Linke Spur: Launcher für eigene Assetto-Corsa-Server mit Verkehr.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"

	"linkespur/internal/app"
	"linkespur/internal/netz"
	"linkespur/internal/neu"
)

func main() {
	headless := flag.Bool("headless", false, "ohne Fenster starten und nur die Adresse ausgeben")
	port := flag.Int("port", 0, "Port der Oberfläche (0 = zufällig)")
	data := flag.String("data", "", "anderer Datenordner")
	root := flag.String("ac", "", "Ordner von Assetto Corsa")
	page := flag.String("seite", "", "Mod-Seite in einem eigenen Fenster öffnen")
	wall := flag.String("firewall", "", "Serverprogramm in der Firewall freigeben (als Administrator)")
	probe := flag.String("probe", "", "nur sagen, ob das diese Fassung ist (vor einem Update)")
	swap := flag.String("wechsel", "", "Helfer beim Update: Ordner mit dem Plan")
	flag.Parse()
	if *probe != "" { // muss in jeder Fassung so bleiben, die alte fragt damit die neue
		if *probe != app.Version {
			os.Exit(3)
		}
		return
	}
	if *swap != "" {
		neu.Wechseln(*swap)
		return
	}
	if *wall != "" {
		if netz.Unblock(*wall) != nil {
			os.Exit(1)
		}
		return
	}
	dir := *data
	if dir == "" {
		base, err := os.UserCacheDir() // unter Windows: %LocalAppData%
		if err != nil {
			base = os.TempDir()
		}
		dir = filepath.Join(base, "LinkeSpur")
	}
	if strings.HasPrefix(*page, "https://") {
		site(*page, dir)
		return
	}
	if neu.Unterwegs(neu.Ordner(dir)) || !*headless && alreadyRunning() {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail("Der Datenordner lässt sich nicht anlegen: " + err.Error())
		return
	}
	a := app.New(dir, *root)
	url, err := a.Serve(*port)
	if err != nil {
		fail("Die Oberfläche lässt sich nicht starten: " + err.Error())
		return
	}
	if f := os.Getenv("LINKESPUR_ADRESSE"); f != "" { // für Tests: Nach einem Update steht sie nur hier
		os.WriteFile(f, []byte(url), 0o600)
	}
	zu := make(chan struct{})
	a.Quit = sync.OnceFunc(func() { close(zu) })
	if *headless {
		fmt.Println(url)
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt)
		select {
		case <-ch:
		case <-zu:
		}
	} else {
		window(url, dir, a)
	}
	a.Shutdown()
}
