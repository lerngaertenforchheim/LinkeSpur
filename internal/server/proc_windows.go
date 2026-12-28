package server

import (
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	createNoWindow      = 0x08000000
	aboveNormalPriority = 0x00008000 // sonst verhungert der Server, wenn auf demselben PC gespielt wird
)

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | aboveNormalPriority}
}

var (
	jobOnce sync.Once
	job     windows.Handle

	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	attachConsole = kernel32.NewProc("AttachConsole")
	freeConsole   = kernel32.NewProc("FreeConsole")
	ignoreCtrl    = kernel32.NewProc("SetConsoleCtrlHandler")
	sendCtrl      = kernel32.NewProc("GenerateConsoleCtrlEvent")
	oemCodePage   = kernel32.NewProc("GetOEMCP")
	stayAwake     = kernel32.NewProc("SetThreadExecutionState")
)

// tie hängt den Server an den Launcher: Stirbt der Launcher, stirbt auch der
// Server, und es bleibt kein unsichtbarer Prozess zurück.
func tie(cmd *exec.Cmd) {
	jobOnce.Do(func() {
		h, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			return
		}
		info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		if _, err := windows.SetInformationJobObject(h, windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
			windows.CloseHandle(h)
			return
		}
		job = h
	})
	if job == 0 {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	windows.AssignProcessToJobObject(job, h)
}

// interrupt drückt im unsichtbaren Fenster des Servers Strg+C. Dann meldet er
// alle Fahrer ab und schreibt seine Dateien zu Ende. Geht das nicht, wird er
// gleich beendet.
func interrupt(cmd *exec.Cmd) {
	freeConsole.Call()
	if ok, _, _ := attachConsole.Call(uintptr(cmd.Process.Pid)); ok == 0 {
		cmd.Process.Kill()
		return
	}
	ignoreCtrl.Call(0, 1)
	ok, _, _ := sendCtrl.Call(0, 0)
	time.Sleep(50 * time.Millisecond) // erst wirken lassen, dann loslassen
	freeConsole.Call()
	if ok == 0 {
		cmd.Process.Kill()
	}
}

// settled nimmt zurück, dass der Launcher Strg+C überhört. Sonst erbt das der
// nächste Server und lässt sich nicht mehr sauber beenden.
func settled() {
	time.Sleep(200 * time.Millisecond)
	hoeren()
}

// hoeren sorgt dafür, dass der nächste Server Strg+C hört. Ob er es überhört,
// erbt er vom Launcher, und der vielleicht von dem, der ihn gestartet hat.
func hoeren() { ignoreCtrl.Call(0, 0) }

func cpuTime(pid int) time.Duration {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0
	}
	ticks := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(ticks(k)+ticks(u)) * 100
}

// fromConsole übersetzt aus der Zeichentabelle der Eingabeaufforderung.
func fromConsole(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	cp, _, _ := oemCodePage.Call()
	n, err := windows.MultiByteToWideChar(uint32(cp), 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return strings.ToValidUTF8(string(b), "?")
	}
	w := make([]uint16, n)
	if n, err = windows.MultiByteToWideChar(uint32(cp), 0, &b[0], int32(len(b)), &w[0], n); err != nil {
		return strings.ToValidUTF8(string(b), "?")
	}
	return windows.UTF16ToString(w[:n])
}

// Awake hält den Rechner wach, solange ein Server läuft. Der Aufruf stellt die
// Uhr bis zum Schlafen nur zurück und muss deshalb wiederholt werden.
func Awake() { stayAwake.Call(1) }
