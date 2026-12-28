//go:build !windows

package game

import (
	"os"
	"path/filepath"
)

func steamRoots() []string {
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, ".steam", "steam"), filepath.Join(home, ".local", "share", "Steam")}
}

func hasContentManager() bool { return os.Getenv("LINKESPUR_CM") != "" }

func documents() string { return os.Getenv("LINKESPUR_DOKUMENTE") }

func SteamID() string { return os.Getenv("LINKESPUR_STEAM") }
