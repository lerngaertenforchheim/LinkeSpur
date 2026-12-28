package grafik

import (
	"encoding/binary"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func hardware() (p PC) {
	// Alle Grafikkarten stehen unter derselben Klasse. Es zählt die mit dem
	// meisten Speicher, das ist die, auf der das Spiel läuft.
	const class = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`
	for i := range 12 {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, fmt.Sprintf(`%s\%04d`, class, i), registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, _ := k.GetStringValue("DriverDesc")
		size, _, err := k.GetIntegerValue("HardwareInformation.qwMemorySize")
		if err != nil || size == 0 {
			if raw, _, err := k.GetBinaryValue("HardwareInformation.MemorySize"); err == nil && len(raw) >= 4 {
				size = uint64(binary.LittleEndian.Uint32(raw))
			} else if n, _, err := k.GetIntegerValue("HardwareInformation.MemorySize"); err == nil {
				size = n
			}
		}
		k.Close()
		if mb := int(size >> 20); name != "" && (p.GPU == "" || mb > p.VRAM) {
			p.GPU, p.VRAM = name, mb
		}
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		p.CPU, _, _ = k.GetStringValue("ProcessorNameString")
		k.Close()
	}
	var m struct {
		length, load                                                                         uint32
		total, avail, totalPage, availPage, totalVirtual, availVirtual, availExtendedVirtual uint64
	}
	m.length = uint32(unsafe.Sizeof(m))
	if r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		p.RAM = int((m.total + 1<<29) >> 30)
	}
	return p
}
