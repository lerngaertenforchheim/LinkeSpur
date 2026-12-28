package netz

import (
	"path/filepath"
	"strings"
)

// Wall sagt, was die Windows-Firewall mit einem Programm macht.
type Wall string

const (
	WallUnknown Wall = ""      // nicht herauszufinden, oder kein Windows
	WallOpen    Wall = "offen" // Freunde kommen durch
	WallShut    Wall = "zu"    // eine Regel sperrt das Programm, oft nach „Abbrechen“ im Fenster von Windows
	WallPart    Wall = "teils" // nur in manchen Netzen frei, etwa im Heimnetz, aber nicht im VPN
	WallAsks    Wall = "fragt" // es gibt noch keine Regel, Windows fragt beim ersten Start
)

// judge wertet die Regeln aus, wie sie in der Registry stehen:
// „v2.30|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Private|App=C:\…|“.
func judge(rules []string, exe string) Wall {
	free := map[string]bool{} // Protokoll und Netz
	any := false
	for _, r := range rules {
		v := map[string][]string{}
		for _, f := range strings.Split(r, "|") {
			if k, x, ok := strings.Cut(f, "="); ok {
				v[k] = append(v[k], x)
			}
		}
		is := func(k, want string) bool { return len(v[k]) == 1 && strings.EqualFold(v[k][0], want) }
		if len(v["App"]) != 1 || !strings.EqualFold(filepath.Clean(v["App"][0]), filepath.Clean(exe)) || !is("Dir", "In") || !is("Active", "TRUE") {
			continue
		}
		if is("Action", "Block") {
			return WallShut // Sperren gehen vor
		}
		if !is("Action", "Allow") || len(v["LPort"]) > 0 || len(v["RA4"]) > 0 {
			continue // gilt nur für einen Teil
		}
		any = true
		protos, nets := v["Protocol"], v["Profile"]
		if len(protos) == 0 {
			protos = []string{"6", "17"}
		}
		if len(nets) == 0 {
			nets = []string{"Private", "Public"}
		}
		for _, p := range protos {
			for _, n := range nets {
				free[p+n] = true
			}
		}
	}
	switch {
	case !any:
		return WallAsks
	case free["6Private"] && free["17Private"] && free["6Public"] && free["17Public"]:
		return WallOpen
	}
	return WallPart
}
