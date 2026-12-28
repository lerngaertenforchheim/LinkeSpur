package netz

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const policy = `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy`

// Firewall schaut nach, ob Windows fremde Verbindungen zu exe durchlässt.
func Firewall(exe string) Wall {
	off := 0
	for _, p := range []string{"StandardProfile", "PublicProfile"} {
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, policy+`\`+p, registry.QUERY_VALUE); err == nil {
			if v, _, err := k.GetIntegerValue("EnableFirewall"); err == nil && v == 0 {
				off++
			}
			k.Close()
		}
	}
	if off == 2 {
		return WallOpen // ganz abgeschaltet
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, policy+`\FirewallRules`, registry.QUERY_VALUE)
	if err != nil {
		return WallUnknown
	}
	defer k.Close()
	names, err := k.ReadValueNames(0)
	if err != nil {
		return WallUnknown
	}
	base := strings.ToLower(filepath.Base(exe))
	var rules []string
	for _, n := range names {
		if v, _, err := k.GetStringValue(n); err == nil && strings.Contains(strings.ToLower(v), base) {
			if full, err := registry.ExpandString(v); err == nil { // %SystemDrive% und Ähnliches
				v = full
			}
			rules = append(rules, v)
		}
	}
	return judge(rules, exe)
}

// OpenWall gibt exe in der Firewall frei. Das darf nur ein Administrator, also
// fragt Windows nach, und der Launcher startet sich dafür ein zweites Mal.
func OpenWall(exe string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(self)
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString("--firewall " + syscall.EscapeArg(exe))
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, file, args, nil, windows.SW_HIDE); err != nil {
		return errors.New("Ohne die Erlaubnis von Windows geht das nicht.")
	}
	for range 40 {
		if Firewall(exe) == WallOpen {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("Die Freigabe hat nicht geklappt. Vielleicht verwaltet ein anderes Schutzprogramm die Firewall.")
}

// Unblock ist der Teil, der als Administrator läuft: alte Regeln weg, eine neue
// für alle Netze hin.
func Unblock(exe string) error {
	if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Base(exe), "AssettoServer.exe") {
		return errors.New("falsches Programm")
	}
	if _, err := os.Stat(exe); err != nil {
		return err
	}
	run := func(args ...string) error {
		c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "netsh.exe"), append([]string{"advfirewall", "firewall"}, args...)...)
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
		return c.Run()
	}
	run("delete", "rule", "name=all", "dir=in", "program="+exe) // meldet einen Fehler, wenn es keine gab
	return run("add", "rule", "name=Linke Spur Server", "dir=in", "action=allow", "profile=any", "enable=yes", "program="+exe)
}
