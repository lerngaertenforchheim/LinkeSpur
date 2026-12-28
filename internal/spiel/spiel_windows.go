package spiel

import (
	"errors"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32    = windows.NewLazySystemDLL("kernel32.dll")
	user32      = windows.NewLazySystemDLL("user32.dll")
	openMapping = kernel32.NewProc("OpenFileMappingW")
	enumWindows = user32.NewProc("EnumWindows")
	windowPID   = user32.NewProc("GetWindowThreadProcessId")
	visible     = user32.NewProc("IsWindowVisible")
	postMessage = user32.NewProc("PostMessageW")
	exes        = []string{"acs.exe", "acs_x86.exe"}
)

func area(name string, size int) []byte {
	n, _ := windows.UTF16PtrFromString(`Local\acpmf_` + name)
	h, _, _ := openMapping.Call(windows.FILE_MAP_READ, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return nil
	}
	defer windows.CloseHandle(windows.Handle(h))
	p, err := windows.MapViewOfFile(windows.Handle(h), windows.FILE_MAP_READ, 0, 0, uintptr(size))
	if err != nil {
		return nil
	}
	defer windows.UnmapViewOfFile(p)
	out := make([]byte, size)
	var n2 uintptr
	// Über das System kopieren statt selbst zu lesen: Beendet sich das Spiel
	// mittendrin, gibt es einen Fehler statt eines Absturzes.
	if windows.ReadProcessMemory(windows.CurrentProcess(), p, &out[0], uintptr(size), &n2) != nil || int(n2) != size {
		return nil
	}
	return out
}

func pids() []uint32 {
	var out []uint32
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		name := windows.UTF16ToString(e.ExeFile[:])
		for _, x := range exes {
			if strings.EqualFold(name, x) {
				out = append(out, e.ProcessID)
			}
		}
	}
	return out
}

// Running sagt, ob das Spiel gerade offen ist.
func Running() bool { return len(pids()) > 0 }

func look() Stand {
	if len(pids()) == 0 {
		return Stand{State: "aus"}
	}
	return decode(area("physics", physicsSize), area("graphics", graphicsSize), area("static", staticSize))
}

// Quit schließt das Spiel wie über das Kreuz am Fenster. Hängt es, wird es
// nach ein paar Sekunden beendet.
func Quit() error {
	list := pids()
	if len(list) == 0 {
		return errors.New("Assetto Corsa läuft gerade nicht.")
	}
	mine := func(pid uint32) bool {
		for _, p := range list {
			if p == pid {
				return true
			}
		}
		return false
	}
	enumWindows.Call(windows.NewCallback(func(h, _ uintptr) uintptr {
		var pid uint32
		windowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
		if v, _, _ := visible.Call(h); v != 0 && mine(pid) {
			postMessage.Call(h, 0x10, 0, 0) // WM_CLOSE
		}
		return 1
	}), 0)
	for range 40 {
		if len(pids()) == 0 {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	for _, pid := range list {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid); err == nil {
			windows.TerminateProcess(h, 0)
			windows.CloseHandle(h)
		}
	}
	return nil
}
