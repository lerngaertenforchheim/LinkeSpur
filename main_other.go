//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/signal"

	"linkespur/internal/app"
)

func alreadyRunning() bool { return false }

func fail(msg string) { fmt.Fprintln(os.Stderr, msg) }

func window(url, _ string, _ *app.App) {
	fmt.Println("Im Browser öffnen:", url)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	<-ch
}

func site(link, _ string) { fmt.Println(link) }
