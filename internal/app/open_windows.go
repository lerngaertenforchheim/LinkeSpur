package app

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// shielded sagt, ob der überwachte Ordnerzugriff von Windows an ist.
func shielded() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows Defender\Windows Defender Exploit Guard\Controlled Folder Access`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	n, _, err := k.GetIntegerValue("EnableControlledFolderAccess")
	return err == nil && n == 1
}

func full(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}

func openExternal(u string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(u)
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		if strings.HasPrefix(u, "acmanager:") {
			return errors.New("Content Manager fehlt oder ist nicht eingerichtet. Unter „Einstellungen“, „Check“ steht, wie du ihn bekommst.")
		}
		return errors.New("Windows konnte das nicht öffnen.")
	}
	return nil
}

var (
	shell32       = windows.NewLazySystemDLL("shell32.dll")
	ole32         = windows.NewLazySystemDLL("ole32.dll")
	browse        = shell32.NewProc("SHBrowseForFolderW")
	pathFromID    = shell32.NewProc("SHGetPathFromIDListW")
	taskMemFree   = ole32.NewProc("CoTaskMemFree")
	user32        = windows.NewLazySystemDLL("user32.dll")
	foregroundWnd = user32.NewProc("GetForegroundWindow")
)

type browseInfo struct {
	owner   uintptr
	root    uintptr
	display *uint16
	title   *uint16
	flags   uint32
	fn      uintptr
	param   uintptr
	image   int32
}

// pickFolder zeigt die Ordnerauswahl von Windows.
func pickFolder(title string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	name := make([]uint16, 32768)
	t, _ := windows.UTF16PtrFromString(title)
	bi := browseInfo{display: &name[0], title: t, flags: 0x1 | 0x40 | 0x200} // nur Ordner, neuer Dialog, ohne „Neuer Ordner“
	bi.owner, _, _ = foregroundWnd.Call()
	id, _, _ := browse.Call(uintptr(unsafe.Pointer(&bi)))
	if id == 0 {
		return ""
	}
	defer taskMemFree.Call(id)
	if ok, _, _ := pathFromID.Call(id, uintptr(unsafe.Pointer(&name[0]))); ok == 0 {
		return ""
	}
	return windows.UTF16ToString(name)
}

type openFileName struct {
	size          uint32
	owner, inst   uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustom     uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	template      *uint16
	reserved      uintptr
	reservedInt   uint32
	flagsEx       uint32
}

var openFile = windows.NewLazySystemDLL("comdlg32.dll").NewProc("GetOpenFileNameW")

// pickFiles zeigt die Dateiauswahl von Windows. filter hat die Form
// „Name|*.zip;*.rar|Name|*.*“.
func pickFiles(title, filter string, many bool) []string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED) == nil {
		defer windows.CoUninitialize()
	}
	buf := make([]uint16, 1<<16)
	t, _ := windows.UTF16PtrFromString(title)
	f := append(utf16.Encode([]rune(strings.ReplaceAll(filter, "|", "\x00"))), 0, 0)
	o := openFileName{filter: &f[0], file: &buf[0], maxFile: uint32(len(buf)), title: t}
	o.size = uint32(unsafe.Sizeof(o))
	o.flags = 0x80000 | 0x1000 | 0x800 | 0x4 | 0x8 // Explorer, Datei und Pfad müssen da sein, Arbeitsordner bleibt
	if many {
		o.flags |= 0x200
	}
	if dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0); err == nil {
		o.initialDir, _ = windows.UTF16PtrFromString(dir)
	}
	o.owner, _, _ = foregroundWnd.Call()
	if ok, _, _ := openFile.Call(uintptr(unsafe.Pointer(&o))); ok == 0 {
		return nil
	}
	// Eine Datei: ganzer Pfad. Mehrere: erst der Ordner, dann die Namen.
	var parts []string
	for i := 0; i < len(buf) && buf[i] != 0; {
		p := windows.UTF16ToString(buf[i:])
		parts = append(parts, p)
		i += len(utf16.Encode([]rune(p))) + 1
	}
	if len(parts) < 2 {
		return parts
	}
	for i := range parts[1:] {
		parts[i+1] = filepath.Join(parts[0], parts[i+1])
	}
	return parts[1:]
}
