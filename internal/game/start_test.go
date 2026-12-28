package game

import (
	"strings"
	"testing"
)

func TestRaceINI(t *testing.T) {
	base := "\xef\xbb\xbf[RACE]\r\nMODEL=alt\r\nAI_LEVEL=92\r\n__CM_CUSTOM_MODE=x\r\nPENALTIES=1\r\n[CAR_0]\r\nSKIN=alt\r\n[CAR_1]\r\nMODEL=gegner\r\n[SESSION_0]\r\nTYPE=3\r\n[SESSION_1]\r\nTYPE=2\r\n" +
		"[LIGHTING]\r\nSUN_ANGLE=16\r\n__CM_DATE=1\r\n[REMOTE]\r\nACTIVE=0\r\nPASSWORD=altes\r\n__FEATURES=X\r\n[REPLAY]\r\nACTIVE=1\r\n[WIND]\r\nSPEED_KMH_MIN=3\r\n"
	got := string(RaceINI([]byte(base), Ride{Car: "auto", Skin: "Rot", Track: "map", Layout: "lang", IP: "127.0.0.2", Port: 9600, HTTPPort: 8081,
		Server: "Runde", Steam: "76561198000000001", Features: []string{"CLIENT_MESSAGES", "SLOT_INDEX"}}))
	want := parseIni([]byte(got))
	for k, v := range map[string]string{
		"RACE.MODEL": "auto", "RACE.SKIN": "Rot", "RACE.TRACK": "map", "RACE.CONFIG_TRACK": "lang", "RACE.AI_LEVEL": "92", "RACE.PENALTIES": "1", "RACE.__CM_CUSTOM_MODE": "",
		"CAR_0.MODEL": "-", "CAR_0.SKIN": "Rot", "CAR_1.MODEL": "", "SESSION_0.TYPE": "1", "SESSION_1.TYPE": "", "REPLAY.ACTIVE": "0", "WIND.SPEED_KMH_MIN": "3",
		"LIGHTING.SUN_ANGLE": "16", "LIGHTING.__CM_DATE": "", "REMOTE.ACTIVE": "1", "REMOTE.SERVER_IP": "127.0.0.2", "REMOTE.SERVER_PORT": "9600", "REMOTE.SERVER_HTTP_PORT": "8081",
		"REMOTE.REQUESTED_CAR": "auto", "REMOTE.GUID": "76561198000000001", "REMOTE.PASSWORD": "", "REMOTE.__FEATURES": "CLIENT_MESSAGES,SLOT_INDEX", "REMOTE.__CM_EXTENDED": "1",
	} {
		sec, key, _ := strings.Cut(k, ".")
		if want[sec][key] != v {
			t.Errorf("%s = %q, soll %q", k, want[sec][key], v)
		}
	}
	if strings.Count(got, "[REMOTE]") != 1 || strings.Contains(got, "altes") {
		t.Fatal(got)
	}
	if fresh := string(RaceINI(nil, Ride{Car: "a"})); !strings.Contains(fresh, "VERSION=2") || !strings.Contains(fresh, "AI_LEVEL=100") {
		t.Fatal(fresh)
	}
}

func TestLastUser(t *testing.T) {
	vdf := "\"users\"\n{\n\t\"76561198000000001\"\n\t{\n\t\t\"PersonaName\"\t\t\"a\"\n\t\t\"MostRecent\"\t\t\"0\"\n\t}\n\t\"76561198000000002\"\n\t{\n\t\t\"mostrecent\"\t\t\"1\"\n\t}\n}\n"
	if id := lastUser(vdf); id != "76561198000000002" {
		t.Fatal(id)
	}
	named := strings.Replace(vdf, `"a"`, `"Der \"Schnelle\" \\o/"`, 1)
	if n := userName(named, "76561198000000001"); n != `Der "Schnelle" \o/` {
		t.Fatal(n)
	}
	if n := userName(vdf, "76561198000000002"); n != "" {
		t.Fatal(n)
	}
}
