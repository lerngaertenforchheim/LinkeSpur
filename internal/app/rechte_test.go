package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSperren(t *testing.T) {
	root, docs, data := t.TempDir(), t.TempDir(), t.TempDir()
	if l := sperren(root, docs, data, false); len(l) != 0 {
		t.Errorf("Leere Ordner sind kein Fehler: %+v", l)
	}
	cars := filepath.Join(root, "content", "cars")
	os.MkdirAll(cars, 0o755)
	if l := sperren(root, "", data, true); len(l) != 0 {
		t.Errorf("Hier geht alles: %+v", l)
	}
	if e, _ := os.ReadDir(cars); len(e) != 0 {
		t.Errorf("Die Probe bleibt liegen: %v", e)
	}
	// Der Test läuft hier mit allen Rechten, darum ein Ordner, in den nie etwas passt
	if _, err := os.Stat("/proc/self/fd"); err == nil {
		if l := sperren("", "", "/proc/self/fd", false); len(l) != 1 || l[0].Name != "Einstellungen merken" || l[0].Text == "" || strings.Contains(l[0].Text, "/proc") {
			t.Errorf("%+v", l)
		}
	}
	for _, x := range []struct {
		err    error
		shield bool
		want   string
	}{
		{&fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}, false, "Vollzugriff"},
		{&fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}, true, "Ransomware"},
		{&fs.PathError{Op: "open", Path: "x", Err: fs.ErrNotExist}, true, "Ransomware"},
		{errors.New("open C:\\x: The device is not ready."), false, "ablegen: The device is not ready."},
	} {
		if s := grund(x.err, x.shield); !strings.Contains(s, x.want) {
			t.Errorf("%v: %s", x.err, s)
		}
	}
}
