package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"linkespur/internal/app"
)

const title = "Linke Spur"

func init() {
	runtime.LockOSThread() // Fenster gehören unter Windows zu einem festen Thread
	app.Blink = blink
}

var (
	user32     = windows.NewLazySystemDLL("user32.dll")
	dwmapi     = windows.NewLazySystemDLL("dwmapi.dll")
	findWindow = user32.NewProc("FindWindowW")
	showWindow = user32.NewProc("ShowWindow")
	foreground = user32.NewProc("SetForegroundWindow")
	allowFront = user32.NewProc("AllowSetForegroundWindow")
	getDPI     = user32.NewProc("GetDpiForSystem")
	metrics    = user32.NewProc("GetSystemMetrics")
	flash      = user32.NewProc("FlashWindowEx")
	setAttr    = dwmapi.NewProc("DwmSetWindowAttribute")
)

func utf16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

// alreadyRunning holt ein schon offenes Fenster nach vorn.
func alreadyRunning() bool {
	_, err := windows.CreateMutex(nil, false, utf16("LinkeSpurLauncher"))
	if err != windows.ERROR_ALREADY_EXISTS {
		return false
	}
	if h, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(utf16(title)))); h != 0 {
		showWindow.Call(h, 9)
		foreground.Call(h)
	}
	return true
}

func box(text string, flags uint32) int32 {
	r, _ := windows.MessageBox(0, utf16(text), utf16(title), flags)
	return r
}

func fail(msg string) { box(msg, windows.MB_ICONERROR) }

// Vor einem Neustart mit einer neuen Fassung geht das Fenster von selbst zu.
var (
	leaving atomic.Bool
	shut    atomic.Pointer[func()] // schließt, was gerade offen ist
)

func leave() {
	leaving.Store(true)
	allowFront.Call(uintptr(^uint32(0)))                 // die neue Fassung darf sich nach vorn stellen
	time.AfterFunc(8*time.Second, func() { os.Exit(0) }) // falls das Fenster hängt
	if f := shut.Load(); f != nil {
		(*f)()
	}
}

func onLeave(f func()) { shut.Store(&f) }

// window zeigt die Oberfläche, bis der Nutzer sie schließt.
func window(url, dir string, a *app.App) {
	a.OnDrive, a.Quit = minimize, leave
	a.Browse = func(link string) error {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return exec.Command(exe, "-data", dir, "-seite", link).Start()
	}
	for {
		start := time.Now()
		if !webview(url, title, filepath.Join(dir, "fenster")) && !edge(url, dir) && !leaving.Load() {
			windows.ShellExecute(0, utf16("open"), utf16(url), nil, nil, windows.SW_SHOWNORMAL)
			box("Die Oberfläche läuft jetzt im Browser.\n\nLass dieses Fenster offen. Mit OK beendest du Launcher und Server.", windows.MB_OK)
			return
		}
		running, n, guest := a.Busy()
		sharing := a.Sharing() // Server aus, aber Freunde laden noch
		if !running && !guest && !sharing || time.Since(start) < time.Second {
			return
		}
		const yes = 6
		if !running {
			text := "Du fährst gerade über eine direkte Verbindung bei jemandem mit. Ohne den Launcher fliegst du dort raus."
			if !guest {
				text = "Freunde laden gerade noch Mods von dir. Beendest du jetzt, bricht das ab."
			}
			if box(text+"\n\nTrotzdem beenden?", windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) == yes {
				return
			}
			continue
		}
		who := "Gerade ist niemand drauf."
		if n == 1 {
			who = "Gerade fährt noch jemand."
		} else if n > 1 {
			who = fmt.Sprintf("Gerade fahren %d Leute.", n)
		}
		if box("Dein Server läuft noch. "+who+"\n\nServer stoppen und beenden?", windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) == yes {
			return
		}
	}
}

// minimize legt das Fenster in die Taskleiste, ohne dem Spiel den Fokus zu nehmen.
func minimize() {
	if h, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(utf16(title)))); h != 0 {
		showWindow.Call(h, 7)
	}
}

// blink lässt den Launcher in der Taskleiste blinken, bis man hinschaut.
func blink() {
	if h, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(utf16(title)))); h != 0 {
		f := struct {
			size               uint32
			window             uintptr
			flags, count, wait uint32
		}{window: h, flags: 2 | 12, count: 5}
		f.size = uint32(unsafe.Sizeof(f))
		flash.Call(uintptr(unsafe.Pointer(&f)))
	}
}

// site zeigt eine Mod-Seite in einem Fenster des Launchers. Es läuft als eigener
// Prozess mit eigenen Cookies und kann die Oberfläche nicht erreichen. Downloads
// landen im Downloads-Ordner, den der Launcher beobachtet.
func site(link, dir string) {
	if !webview(link, title+": Mod laden, danach dieses Fenster schließen", filepath.Join(dir, "seiten")) {
		windows.ShellExecute(0, utf16("open"), utf16(link), nil, nil, windows.SW_SHOWNORMAL)
	}
}

func webview(url, title, dir string) bool {
	// Größe an die Skalierung von Windows anpassen, sonst ist das Fenster auf
	// 4K-Bildschirmen winzig.
	scale := 1.0
	if getDPI.Find() == nil {
		if d, _, _ := getDPI.Call(); d > 0 {
			scale = float64(d) / 96
		}
	}
	screenW, _, _ := metrics.Call(0)
	screenH, _, _ := metrics.Call(1)
	fit := func(v float64, screen uintptr) uint { return uint(min(v*scale, float64(screen)*0.94)) }
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath: dir, AutoFocus: true,
		WindowOptions: webview2.WindowOptions{Title: title, Width: fit(1380, screenW), Height: fit(900, screenH), IconId: 1, Center: true},
	})
	if w == nil {
		// Das leere Fenster der Bibliothek wegnehmen
		if h, _, _ := findWindow.Call(uintptr(unsafe.Pointer(utf16("webview"))), uintptr(unsafe.Pointer(utf16(title)))); h != 0 {
			showWindow.Call(h, 0)
		}
		return false
	}
	h := uintptr(w.Window())
	dark := int32(1)
	setAttr.Call(h, 20, uintptr(unsafe.Pointer(&dark)), 4)
	color := uint32(0x001a1714) // Titelleiste in der Farbe der Oberfläche (BGR)
	setAttr.Call(h, 35, uintptr(unsafe.Pointer(&color)), 4)
	w.SetSize(int(fit(1024, screenW)), int(fit(680, screenH)), webview2.HintMin)
	w.Navigate(url)
	foreground.Call(h)
	onLeave(w.Destroy)
	w.Run()
	return true
}

// edge ist der Ersatz, falls die WebView2-Laufzeit fehlt.
func edge(url, dir string) bool {
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		exe := filepath.Join(os.Getenv(env), "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(exe); err == nil {
			cmd := exec.Command(exe, "--app="+url, "--user-data-dir="+filepath.Join(dir, "edge"), "--window-size=1360,860", "--no-first-run")
			if cmd.Start() != nil {
				return false
			}
			onLeave(func() { cmd.Process.Kill() })
			return cmd.Wait() == nil || leaving.Load()
		}
	}
	return false
}
