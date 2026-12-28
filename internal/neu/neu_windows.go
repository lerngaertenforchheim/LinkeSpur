package neu

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// warten wartet, bis ein Programm zu ist.
func warten(pid int, limit time.Duration) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return true // gibt es nicht mehr
	}
	defer windows.CloseHandle(h)
	r, err := windows.WaitForSingleObject(h, uint32(limit.Milliseconds()))
	return err == nil && r == windows.WAIT_OBJECT_0
}

// Solange der Helfer tauscht, hält er einen Namen bei Windows fest. Der ist auch
// dann wieder frei, wenn der Helfer abgeschossen wird.
func melden(dir string) (frei func()) {
	h, _ := windows.CreateMutex(nil, false, name(dir))
	return func() { windows.CloseHandle(h) }
}

func gemeldet(dir string) bool {
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name(dir))
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

func name(dir string) *uint16 {
	sum := sha256.Sum256([]byte(long(filepath.Clean(dir))))
	p, _ := windows.UTF16PtrFromString("LinkeSpurWechsel-" + hex.EncodeToString(sum[:8]))
	return p
}

func imTemp(exe string) bool {
	return strings.HasPrefix(long(exe), strings.TrimRight(long(os.TempDir()), `\`)+`\`)
}

// long macht aus kurzen Namen wie BENUTZ~1 die langen.
func long(path string) string {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return strings.ToLower(path)
	}
	buf := make([]uint16, 32768)
	if n, err := windows.GetLongPathName(p, &buf[0], uint32(len(buf))); err == nil && n > 0 && int(n) < len(buf) {
		path = windows.UTF16ToString(buf[:n])
	}
	return strings.ToLower(path)
}
