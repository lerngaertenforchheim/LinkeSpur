package game

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pack(folder string, files map[string]string) []byte {
	var b []byte
	put := func(n int) { b = binary.LittleEndian.AppendUint32(b, uint32(n)) }
	put(-1111)
	put(0)
	key := acdKey(folder)
	for name, text := range files {
		put(len(name))
		b = append(b, name...)
		put(len(text))
		for i := range text {
			b = append(b, text[i]+key[i%len(key)], 0, 0, 0)
		}
	}
	return b
}

func TestCarTech(t *testing.T) {
	root := t.TempDir()
	write := func(path string, raw []byte) {
		p := filepath.Join(root, "content", "cars", filepath.FromSlash(path))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("neu/data.acd", pack("neu", map[string]string{
		"car.ini":        "[HEADER]\r\nVERSION=extended-2\r\n[_EXTENSION]\r\nREQUIRED_VERSION=9999 ; Build\r\n[FUEL]\r\nFUEL=30\r\n",
		"drivetrain.ini": "[GEARS]\nCOUNT=6\n[GEARBOX]\nSUPPORTS_SHIFTER=1\n[AUTOCLUTCH]\nUSE_ON_CHANGES=0\n",
	}))
	write("alt/data/car.ini", []byte("[HEADER]\nVERSION=1\n[FUEL]\nFUEL=30\n"))
	write("alt/data/drivetrain.ini", []byte("[AUTO_SHIFTER]\nUP=6000\n[AUTOCLUTCH]\nUSE_ON_CHANGES=1\n"))
	write("kaputt/data.acd", []byte("das ist kein Archiv"))
	n := CarTech(root, "neu")
	if !n.Read || !n.Ext || n.Build != 9999 || !n.HShifter || n.SelfClutch || n.AutoGears || n.Gears != 6 || n.Fuel != 30 {
		t.Fatalf("%+v", n)
	}
	if c := n.Check(2700, false, false); len(c) != 4 || !c[0].Bad || !c[1].Bad || !c[2].Bad || c[3].Bad {
		t.Fatalf("%+v", c)
	}
	if c := n.Check(9999, true, true); len(c) != 1 || c[0].Bad {
		t.Fatalf("%+v", c)
	}
	if a := CarTech(root, "alt"); !a.Read || a.Ext || !a.AutoGears || len(a.Check(2700, false, false)) != 0 {
		t.Fatalf("%+v", a)
	}
	if k := CarTech(root, "kaputt"); k.Read || len(k.Check(2700, true, true)) != 0 {
		t.Fatalf("%+v", k)
	}
	if CarTech(root, "../neu").Read || CarTech(root, "fehlt").Read {
		t.Fatal("falscher Ordner")
	}
}

// Mit echten Mods: LINKESPUR_MODS zeigt auf einen Ordner content/cars.
func TestRealCars(t *testing.T) {
	dir := os.Getenv("LINKESPUR_MODS")
	if dir == "" {
		t.Skip("ohne LINKESPUR_MODS")
	}
	list, _ := os.ReadDir(dir)
	for _, e := range list {
		x := CarTech(strings.TrimSuffix(filepath.ToSlash(dir), "/content/cars"), e.Name())
		t.Logf("%-36s %+v", e.Name(), x)
		if !x.Read {
			t.Errorf("%s nicht lesbar", e.Name())
		}
	}
}
