package netz

import (
	"math/rand"
	"net/netip"
	"strings"
	"testing"
)

func TestCode(t *testing.T) {
	for i := 0; i < 2000; i++ {
		ip := netip.AddrFrom4([4]byte{byte(rand.Intn(256)), byte(rand.Intn(256)), byte(rand.Intn(256)), byte(rand.Intn(256))}).String()
		port := 1 + rand.Intn(65535)
		c, err := Code(ip, port)
		if err != nil || len(c) != 14 {
			t.Fatal(c, err)
		}
		h, p, _, err := ParseInvite(c)
		if err != nil || h != ip || p != port {
			t.Fatal(c, h, p, err)
		}
	}
}

func TestParseInvite(t *testing.T) {
	c, _ := Code("84.12.7.200", 8081)
	for in, want := range map[string]string{
		"Komm auf die Bahn!\nCode: " + c + "\nPasswort: geheim7\n" + WebLink("1.2.3.4", 8081): "1.2.3.4 geheim7",
		"Hier der Einladungscode " + c + " Passwort: abc":                                     "84.12.7.200 abc",
		JoinURL("84.12.7.200", 8081, "ab-c"):                                                  "84.12.7.200 ab-c",
		"84.12.7.200:8081":                                                                    "84.12.7.200 ",
		"mein.server.de:8081":                                                                 "mein.server.de ",
	} {
		h, p, pw, err := ParseInvite(in)
		if err != nil || p != 8081 || h+" "+pw != want {
			t.Errorf("%q → %q %d %q %v", in, h, p, pw, err)
		}
	}
	for _, bad := range []string{"", "hallo", "ABCD-EFGH-JKLM", "999.1.1.1:8081", c[:13] + "A" + "B"} {
		if h, _, _, err := ParseInvite(bad); err == nil {
			t.Errorf("%q angenommen: %s", bad, h)
		}
	}
}

func TestJudge(t *testing.T) {
	for _, c := range [][3]string{
		{"84.1.2.3", "84.1.2.3", "open"}, {"100.70.1.1", "84.1.2.3", "shared"}, {"192.168.1.2", "84.1.2.3", "shared"},
		{"84.1.2.3", "9.9.9.9", "shared"}, {"192.0.0.2", "84.1.2.3", "shared"}, {"", "84.1.2.3", "unknown"}, {"0.0.0.0", "", "unknown"},
	} {
		if s, _ := Judge(c[0], c[1]); s != c[2] {
			t.Error(c, s)
		}
	}
}

func TestFirewallRules(t *testing.T) {
	exe := `C:\Users\Max M\AppData\Local\LinkeSpur\server\AssettoServer.exe`
	rule := func(action, active, dir, more, app string) string {
		return "v2.30|Action=" + action + "|Active=" + active + "|Dir=" + dir + "|" + more + "App=" + app + "|Name=x|Desc=y|"
	}
	low := strings.ToLower(exe)
	for name, c := range map[string]struct {
		want  Wall
		rules []string
	}{
		"nichts":           {WallAsks, nil},
		"anderes Programm": {WallAsks, []string{rule("Allow", "TRUE", "In", "", `C:\x\AssettoServer.exe`)}},
		"alles frei":       {WallOpen, []string{rule("Allow", "TRUE", "In", "", low)}},
		"einzeln frei": {WallOpen, []string{
			rule("Allow", "TRUE", "In", "Protocol=6|Profile=Private|Profile=Public|", low), rule("Allow", "TRUE", "In", "Protocol=17|Profile=Public|Profile=Private|", low)}},
		"nur zu Hause": {WallPart, []string{
			rule("Allow", "TRUE", "In", "Protocol=6|Profile=Private|", low), rule("Allow", "TRUE", "In", "Protocol=17|Profile=Private|", low)}},
		"gesperrt": {WallShut, []string{
			rule("Allow", "TRUE", "In", "", low), rule("Block", "TRUE", "In", "Protocol=6|Profile=Public|", low)}},
		"abgeschaltet": {WallAsks, []string{rule("Block", "FALSE", "In", "", low), rule("Block", "TRUE", "Out", "", low)}},
		"nur ein Port": {WallAsks, []string{rule("Allow", "TRUE", "In", "Protocol=6|LPort=80|", low)}},
	} {
		if got := judge(c.rules, exe); got != c.want {
			t.Errorf("%s: %q statt %q", name, got, c.want)
		}
	}
}
