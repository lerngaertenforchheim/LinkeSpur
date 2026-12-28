//go:build !windows

package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func shielded() bool { return os.Getenv("LINKESPUR_SCHUTZ") != "" } // für Tests

func full(err error) bool { return errors.Is(err, syscall.ENOSPC) }

func openExternal(u string) error {
	if f := os.Getenv("LINKESPUR_OPENLOG"); f != "" { // für Tests
		h, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer h.Close()
		_, err = fmt.Fprintln(h, u)
		return err
	}
	return exec.Command("xdg-open", u).Start()
}

// Für Tests steht in LINKESPUR_PICK, was ausgewählt wurde, getrennt durch |.
func pickFolder(string) string { return strings.Split(os.Getenv("LINKESPUR_PICK"), "|")[0] }

func pickFiles(string, string, bool) []string {
	if p := os.Getenv("LINKESPUR_PICK"); p != "" {
		return strings.Split(p, "|")
	}
	return nil
}
