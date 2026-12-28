package mods

import (
	"archive/zip"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Pack legt einen installierten Mod als ZIP ab, das Freunde laden können.
// Unveränderte Mods werden nur einmal gepackt.
func Pack(ctx context.Context, root, kind, id, outDir string, progress func(done, total int64)) (string, int64, error) {
	src := filepath.Join(root, "content", kind+"s", id)
	type file struct {
		path, rel string
		info      os.FileInfo
	}
	var files []file
	var total int64
	h := sha256.New()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || blockedFile(p) {
			return ctx.Err()
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		rel = filepath.ToSlash(rel)
		files = append(files, file{p, rel, info})
		total += info.Size()
		fmt.Fprintf(h, "%s|%d|%d\n", rel, info.Size(), info.ModTime().Unix())
		return ctx.Err()
	})
	if err != nil {
		return "", 0, err
	}
	if len(files) == 0 {
		return "", 0, fmt.Errorf("„%s“ ist leer", id)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", 0, err
	}
	prefix := kind + "-" + id + "-"
	out := filepath.Join(outDir, prefix+hex.EncodeToString(h.Sum(nil))[:12]+".zip")
	if st, err := os.Stat(out); err == nil {
		return out, st.Size(), nil
	}
	if free, ok := freeSpace(outDir); ok && uint64(total)+1<<30 > free {
		return "", 0, fmt.Errorf("zu wenig Platz, um „%s“ für Freunde zu packen (%s)", id, human(total))
	}
	tmp := out + ".tmp"
	defer os.Remove(tmp)
	f, err := os.Create(tmp)
	if err != nil {
		return "", 0, err
	}
	z := zip.NewWriter(f)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	var done int64
	last := time.Time{}
	for _, fi := range files {
		if err = ctx.Err(); err != nil {
			break
		}
		var w io.Writer
		if w, err = z.CreateHeader(&zip.FileHeader{Name: "content/" + kind + "s/" + id + "/" + fi.rel, Method: zip.Deflate, Modified: fi.info.ModTime()}); err != nil {
			break
		}
		var in *os.File
		if in, err = os.Open(fi.path); err != nil {
			break
		}
		_, err = io.Copy(w, &limited{r: in, left: 1 << 62, tick: func(n int) {
			done += int64(n)
			if progress != nil && time.Since(last) > 200*time.Millisecond {
				last = time.Now()
				progress(done, total)
			}
		}})
		in.Close()
		if err != nil {
			break
		}
	}
	if cerr := z.Close(); err == nil {
		err = cerr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", 0, err
	}
	// Ältere Pakete desselben Mods wegräumen.
	if olds, _ := os.ReadDir(outDir); olds != nil {
		for _, e := range olds {
			if n := e.Name(); strings.HasPrefix(n, prefix) && len(n) == len(prefix)+16 && filepath.Join(outDir, n) != out {
				os.Remove(filepath.Join(outDir, n))
			}
		}
	}
	if err := os.Rename(tmp, out); err != nil {
		return "", 0, err
	}
	st, err := os.Stat(out)
	if err != nil {
		return "", 0, err
	}
	return out, st.Size(), nil
}
