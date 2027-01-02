package server

import (
	"archive/zip"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Feste Version mit Prüfsumme: Diese ist mit dem Launcher getestet, und es
// kann nichts anderes heruntergeladen werden als genau diese Datei.
const Version = "v0.0.55-pre50"

var release = map[string]struct{ file, sha string }{
	"windows": {"assetto-server-win-x64.zip", "201ff5787e3cb93326281a2820df3d708e243477f0d0298d992a8c32de1899eb"},
	"linux":   {"assetto-server-linux-x64.tar.gz", "c0900d0414f8facb0508ea67404500b2ce1fb984ae068a3c9fe26a2c9cffe492"},
}

func HashFile(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%s|%d|%d", path, st.Size(), st.ModTime().UnixNano())
	if v, ok := hashes.Load(key); ok {
		return v.(string)
	}
	v := hashFile(path)
	if v != "" {
		hashes.Store(key, v)
	}
	return v
}

// hashes erspart es, dieselben Dateien bei jeder Abfrage neu zu lesen.
var hashes sync.Map

func hashFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func Exe(dir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(dir, "AssettoServer.exe")
	}
	return filepath.Join(dir, "AssettoServer")
}

func Installed(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "version.txt"))
	if err != nil || strings.TrimSpace(string(raw)) != Version {
		return false
	}
	_, err = os.Stat(Exe(dir))
	return err == nil
}

// Whole sagt, ob von der Server-Software noch alles da ist. Virenscanner nehmen
// gern einzelne Dateien heraus, dann startet der Server nicht mehr.
func Whole(dir string) bool {
	if !Installed(dir) {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(dir, "dateien.json"))
	if err != nil {
		return true // vor 1.7 geladen, damals gab es die Liste noch nicht
	}
	var list map[string]int64
	if json.Unmarshal(raw, &list) != nil {
		return false
	}
	for name, size := range list {
		if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil || st.Size() != size {
			return false
		}
	}
	return true
}

// fixed: Einstellungen und Listen ändert der Server selbst, Programme nicht.
func fixed(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".exe", ".dll", ".so", "":
		return !strings.HasPrefix(name, "cfg/")
	}
	return false
}

// Swept räumt halb geschriebene Zwischendateien der Traffic-Linien weg. Wird
// der Server beendet, während er eine schreibt, stürzt er sonst bei jedem
// weiteren Start ab. Behalten wird nur, was sich schon bewährt hat.
func Swept(dir string) {
	good := map[string]int64{}
	raw, _ := os.ReadFile(filepath.Join(dir, "cache", "bewaehrt.json"))
	json.Unmarshal(raw, &good)
	list, _ := filepath.Glob(filepath.Join(dir, "cache", "*.aic"))
	for _, f := range list {
		if st, err := os.Stat(f); err != nil || good[filepath.Base(f)] != st.Size() {
			os.Remove(f)
		}
	}
}

// Proven merkt sich die Zwischendateien, mit denen der Server gerade gut läuft.
func Proven(dir string) {
	good := map[string]int64{}
	list, _ := filepath.Glob(filepath.Join(dir, "cache", "*.aic"))
	for _, f := range list {
		if st, err := os.Stat(f); err == nil {
			good[filepath.Base(f)] = st.Size()
		}
	}
	if raw, err := json.Marshal(good); err == nil && len(good) > 0 {
		os.WriteFile(filepath.Join(dir, "cache", "bewaehrt.json"), raw, 0o644)
	}
}

// Forget wirft alle Zwischendateien weg. Der Server rechnet sie neu aus.
func Forget(dir string) { os.RemoveAll(filepath.Join(dir, "cache")) }

// Install lädt AssettoServer von GitHub und packt ihn aus.
func Install(ctx context.Context, dir string, progress func(done, total int64)) error {
	r, ok := release[runtime.GOOS]
	if !ok {
		return fmt.Errorf("für %s gibt es keinen Server", runtime.GOOS)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	url := "https://github.com/compujuckel/AssettoServer/releases/download/" + Version + "/" + r.file
	tmp := filepath.Join(dir, "download.tmp")
	defer os.Remove(tmp)
	if err := Download(ctx, url, tmp, progress); err != nil {
		return fmt.Errorf("Server-Software ließ sich nicht laden: %w", err)
	}
	f, err := os.Open(tmp)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	f.Close()
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != r.sha {
		return fmt.Errorf("die geladene Server-Datei ist beschädigt oder verändert (Prüfsumme passt nicht)")
	}
	var sizes map[string]int64
	if strings.HasSuffix(r.file, ".zip") {
		sizes, err = unzip(tmp, dir)
	} else {
		sizes, err = untar(tmp, dir)
	}
	if err != nil {
		return fmt.Errorf("Server-Software ließ sich nicht auspacken: %w", err)
	}
	for n := range sizes {
		if !fixed(n) {
			delete(sizes, n)
		}
	}
	raw, _ := json.Marshal(sizes)
	if err := os.WriteFile(filepath.Join(dir, "dateien.json"), raw, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "version.txt"), []byte(Version), 0o644); err != nil {
		return err
	}
	if !Whole(dir) {
		return errors.New("Dein Virenscanner hat Teile der Server-Software gelöscht. Trag diesen Ordner als Ausnahme ein: " + dir)
	}
	return nil
}

// Download lädt eine Datei und meldet den Fortschritt.
func Download(ctx context.Context, url, to string, progress func(done, total int64)) error {
	return download(ctx, url, to, http.ProxyFromEnvironment, false, progress)
}

// DownloadDirect lädt ohne Proxy, also direkt vom Rechner eines Freundes. Der
// darf dabei seinen Server stoppen oder neu starten: Es wird weiter versucht,
// bis drei Minuten lang nichts mehr kommt.
func DownloadDirect(ctx context.Context, url, to string, progress func(done, total int64)) error {
	return download(ctx, url, to, nil, true, progress)
}

// final ist eine Absage, bei der ein zweiter Versuch nichts bringt.
type final struct{ error }

// stand merkt sich, was von der Datei bekannt ist, damit nie zwei verschiedene
// Dateien zusammengesetzt werden.
type stand struct {
	friend bool
	tag    string // ETag oder Änderungsdatum
	name   string // bei Freunden der Dateiname, in ihm steckt eine Prüfsumme
	total  int64
	mod    string // Name ohne Prüfsumme, etwa „car-bmw_m3“
}

// download versucht es bei Abbrüchen mehrmals und macht dort weiter, wo es
// stehen geblieben ist, wenn die Gegenseite das kann.
func download(ctx context.Context, url, to string, proxy func(*http.Request) (*neturl.URL, error), friend bool, progress func(done, total int64)) error {
	client := &http.Client{Transport: &http.Transport{
		Proxy: proxy, ResponseHeaderTimeout: 30 * time.Second, TLSHandshakeTimeout: 15 * time.Second, DisableKeepAlives: true,
	}}
	st := stand{friend: friend}
	os.Remove(to)
	wait, alive := pause, time.Now()
	for try := 1; ; try++ {
		got, err := fetch(ctx, client, url, to, &st, progress)
		var f final
		if err == nil || ctx.Err() != nil || errors.As(err, &f) {
			return err
		}
		if friend && got > 0 {
			wait, alive = pause, time.Now()
		}
		if friend && time.Since(alive) > patience || !friend && try == 5 {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		wait = min(2*wait, 8*pause)
	}
}

// pause ist die Wartezeit nach dem ersten Abbruch, danach jedes Mal das Doppelte.
// patience ist, wie lange bei einem Freund gar nichts kommen darf.
var (
	pause    = time.Second
	patience = 3 * time.Minute
)

// mod ist der Dateiname ohne die Prüfsumme am Ende.
func mod(name string) string {
	if i := strings.LastIndexByte(name, '-'); i > 0 {
		return name[:i]
	}
	return name
}

// fetch ist ein Versuch. got sagt, wie viel dabei angekommen ist.
func fetch(ctx context.Context, client *http.Client, url, to string, s *stand, progress func(done, total int64)) (got int64, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, final{err}
	}
	req.Header.Set("User-Agent", "LinkeSpur")
	var have int64
	if st, err := os.Stat(to); err == nil && (s.tag != "" || s.name != "") {
		have = st.Size()
	}
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
		if s.tag != "" {
			req.Header.Set("If-Range", s.tag)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var name string
	if _, p, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && s.friend {
		name = p["filename"]
	}
	mode := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return 0, final{errors.New("das Passwort stimmt nicht")}
	case resp.StatusCode == http.StatusPartialContent && have > 0 && strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)):
		if s.name != "" && (name != s.name || !strings.HasSuffix(resp.Header.Get("Content-Range"), fmt.Sprintf("/%d", s.total))) {
			s.tag, s.name = "", "" // von vorn
			return 0, errors.New("beim Host liegt eine andere Datei")
		}
		mode = os.O_WRONLY | os.O_APPEND
	case resp.StatusCode == http.StatusOK:
		have = 0
		if name != "" {
			if s.mod != "" && s.mod != mod(name) { // etwa nach einem Map-Wechsel
				return 0, final{errors.New("der Host hat inzwischen etwas anderes ausgewählt")}
			}
			s.mod = mod(name)
		}
		if s.name, s.total = name, resp.ContentLength; s.total <= 0 {
			s.name = ""
		}
		if s.tag = resp.Header.Get("ETag"); s.tag == "" || strings.HasPrefix(s.tag, "W/") {
			s.tag = resp.Header.Get("Last-Modified")
		}
	case resp.StatusCode/100 == 4 && resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode != http.StatusRequestTimeout && have == 0:
		return 0, final{fmt.Errorf("Antwort %s", resp.Status)}
	default:
		s.tag, s.name = "", "" // von vorn
		return 0, fmt.Errorf("Antwort %s", resp.Status)
	}
	out, err := os.OpenFile(to, mode, 0o644)
	if err != nil {
		return 0, final{err}
	}
	total := resp.ContentLength
	if total >= 0 {
		total += have
	}
	idle := time.AfterFunc(time.Minute, cancel) // kommt eine Minute lang nichts, ist die Leitung tot
	defer idle.Stop()
	pw := &progressWriter{w: out, done: have, total: total, f: func(done, total int64) {
		if progress != nil {
			progress(done, total)
		}
	}, alive: func() { idle.Reset(time.Minute) }}
	_, err = io.Copy(pw, resp.Body)
	got = pw.done - have
	if cerr := out.Close(); err == nil && cerr != nil {
		return got, final{cerr}
	}
	if pw.failed != nil { // Platte voll oder Datei gesperrt
		return got, final{pw.failed}
	}
	if err == nil && total > 0 && pw.done != total {
		err = io.ErrUnexpectedEOF
	}
	return got, err
}

type progressWriter struct {
	w           io.Writer
	done, total int64
	f           func(done, total int64)
	alive       func()
	failed      error
	last        time.Time
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.done += int64(n)
	p.failed = err
	p.alive()
	if time.Since(p.last) > 200*time.Millisecond {
		p.last = time.Now()
		p.f(p.done, p.total)
	}
	return n, err
}

func unzip(file, dir string) (map[string]int64, error) {
	sizes := map[string]int64{}
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	for _, e := range z.File {
		if !filepath.IsLocal(filepath.FromSlash(e.Name)) {
			return nil, fmt.Errorf("unerlaubter Pfad im Archiv: %s", e.Name)
		}
		to := filepath.Join(dir, filepath.FromSlash(e.Name))
		if e.FileInfo().IsDir() {
			if err := os.MkdirAll(to, 0o755); err != nil {
				return nil, err
			}
			continue
		}
		r, err := e.Open()
		if err != nil {
			return nil, err
		}
		err = writeTo(to, r, 0o755)
		r.Close()
		if err != nil {
			return nil, err
		}
		sizes[filepath.ToSlash(filepath.Clean(filepath.FromSlash(e.Name)))] = int64(e.UncompressedSize64)
	}
	return sizes, nil
}

func writeTo(to string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
