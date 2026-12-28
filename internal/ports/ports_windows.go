package ports

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi = windows.NewLazySystemDLL("iphlpapi.dll")
	tcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	udpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

// table holt eine Liste vom System. Vorn steht die Anzahl, dann die Zeilen.
func table(proc *windows.LazyProc, family, class uintptr) ([]byte, error) {
	size := uint32(32 * 1024)
	for range 6 {
		buf := make([]byte, size)
		r, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, family, class, 0)
		switch windows.Errno(r) {
		case 0:
			return buf, nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			size += 4096 // bis zum nächsten Versuch können Einträge dazukommen
		default:
			return nil, windows.Errno(r)
		}
	}
	return nil, windows.ERROR_INSUFFICIENT_BUFFER
}

func sockets() ([]socket, error) {
	const listening, udpPID = 3, 1
	var out []socket
	for _, t := range []struct {
		proc           *windows.LazyProc
		family, class  uintptr
		row, port, pid int
		udp            bool
	}{
		{tcpTable, windows.AF_INET, listening, 24, 8, 20, false},
		{tcpTable, windows.AF_INET6, listening, 56, 20, 52, false},
		{udpTable, windows.AF_INET, udpPID, 12, 4, 8, true},
		{udpTable, windows.AF_INET6, udpPID, 28, 20, 24, true},
	} {
		buf, err := table(t.proc, t.family, t.class)
		if err != nil {
			if t.family == windows.AF_INET6 { // IPv6 kann abgeschaltet sein
				continue
			}
			return nil, err
		}
		n := int(binary.LittleEndian.Uint32(buf))
		for i := 0; i < n && 4+(i+1)*t.row <= len(buf); i++ {
			row := buf[4+i*t.row:]
			out = append(out, socket{port: int(binary.BigEndian.Uint16(row[t.port:])), pid: int(binary.LittleEndian.Uint32(row[t.pid:])), udp: t.udp})
		}
	}
	return out, nil
}

var netsh struct {
	sync.Mutex
	at  map[string]time.Time
	out map[string]string
}

// excluded fragt Windows nach den zurückgehaltenen Bereichen. Das dauert einen
// Moment, deshalb gilt die Antwort eine Minute.
func excluded(proto string) string {
	netsh.Lock()
	defer netsh.Unlock()
	if netsh.at == nil {
		netsh.at, netsh.out = map[string]time.Time{}, map[string]string{}
	}
	if time.Since(netsh.at[proto]) > time.Minute {
		netsh.at[proto], netsh.out[proto] = time.Now(), ""
		if dir, err := windows.GetSystemDirectory(); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, filepath.Join(dir, "netsh.exe"), "interface", "ipv4", "show", "excludedportrange", "protocol="+proto)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
			out, _ := cmd.Output()
			netsh.out[proto] = string(out)
		}
	}
	return netsh.out[proto]
}

func describe(pid int) Owner {
	if pid <= 4 {
		return Owner{Name: "Windows", System: true}
	}
	o := Owner{}
	if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid)); err == nil {
		buf := make([]uint16, 32768)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil {
			o.Path = windows.UTF16ToString(buf[:n])
			o.Name = filepath.Base(o.Path)
		}
		windows.CloseHandle(h)
	}
	if o.Name == "" { // Programme mit mehr Rechten nennen wenigstens ihren Namen
		o.Name = snapshotName(pid)
	}
	if o.Name == "" {
		o.Name = "Unbekanntes Programm"
	}
	dir := strings.ToLower(os.Getenv("SystemRoot"))
	o.System = dir != "" && strings.HasPrefix(strings.ToLower(o.Path), dir+`\`) || slicesHas(o.Name, "svchost.exe", "lsass.exe", "services.exe", "wininit.exe", "csrss.exe", "smss.exe", "winlogon.exe")
	return o
}

func slicesHas(name string, list ...string) bool {
	for _, x := range list {
		if strings.EqualFold(name, x) {
			return true
		}
	}
	return false
}

func snapshotName(pid int) string {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if int(e.ProcessID) == pid {
			return windows.UTF16ToString(e.ExeFile[:])
		}
	}
	return ""
}

func kill(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errors.New("Dieses Programm läuft mit mehr Rechten als der Launcher. Beende es selbst oder nimm einen anderen Port.")
		}
		return errors.New("Dieses Programm gibt es nicht mehr.")
	}
	defer windows.CloseHandle(h)
	if err := windows.TerminateProcess(h, 1); err != nil {
		return errors.New("Windows lässt das Programm nicht beenden. Nimm einen anderen Port.")
	}
	windows.WaitForSingleObject(h, 3000)
	return nil
}
