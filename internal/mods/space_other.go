//go:build !windows

package mods

import (
	"os"
	"path/filepath"
	"syscall"
)

func freeSpace(dir string) (uint64, bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return 0, false
	}
	return st.Bavail * uint64(st.Bsize), true
}

func DownloadsDir() string {
	if d := os.Getenv("LINKESPUR_DOWNLOADS"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads")
}
