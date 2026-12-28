package mods

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Level ist ein Detailgrad beim Installieren.
type Level struct {
	Max   int // längste Kante einer Textur
	Skins int // so viele Lackierungen pro Auto bleiben
}

// Levels: „full“ fehlt mit Absicht, dann bleibt alles, wie es im Archiv steht.
var Levels = map[string]Level{"mid": {2048, 10}, "low": {1024, 3}}

// Saving sagt, was das Verkleinern gebracht hat.
type Saving struct {
	Before, After int64
	Skins         int // weggelassene Lackierungen
}

func (s Saving) String() string {
	if s.Before-s.After < 1<<20 {
		return ""
	}
	t := fmt.Sprintf("Braucht %s statt %s.", human(s.After), human(s.Before))
	if s.Skins > 0 {
		t += fmt.Sprintf(" %d Lacke weggelassen.", s.Skins)
	}
	return t
}

// Arbeitsdateien der Ersteller. Das Spiel öffnet sie nie.
var sources = map[string]bool{".psd": true, ".xcf": true, ".pdn": true, ".blend": true, ".blend1": true, ".fbx": true, ".max": true}

// slim verkleinert frisch ausgepackte Mods. Was sich nicht verkleinern lässt,
// bleibt unverändert. Ein Fehler an einer Datei hält die Installation nie auf.
func slim(ctx context.Context, cars, all []string, lv Level, progress func(done, total int64)) (s Saving, err error) {
	measure := func() (n int64, files []string) {
		for _, d := range all {
			filepath.WalkDir(d, func(p string, e os.DirEntry, err error) error {
				if err == nil && e.Type().IsRegular() {
					if i, err := e.Info(); err == nil {
						n += i.Size()
						files = append(files, p)
					}
				}
				return nil
			})
		}
		return
	}
	s.Before, _ = measure()
	for _, d := range cars {
		s.Skins += fewerSkins(filepath.Join(d, "skins"), lv.Skins)
	}
	_, files := measure()
	var todo []string
	sizes := map[string]int64{}
	var total, done int64
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if sources[ext] {
			os.Remove(f)
			continue
		}
		if ext == ".kn5" || ext == ".dds" || ext == ".png" {
			if i, err := os.Stat(f); err == nil && i.Size() > 32<<10 {
				todo = append(todo, f)
				sizes[f] = i.Size()
				total += i.Size()
			}
		}
	}
	sort.Slice(todo, func(a, b int) bool { return sizes[todo[a]] > sizes[todo[b]] }) // Große zuerst
	// Doppelte Dateien nur einmal rechnen und danach verbinden.
	twins := duplicates(todo, sizes)
	jobs := make(chan string)
	var wg sync.WaitGroup
	for range max(1, min(4, runtime.NumCPU()-1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				if ctx.Err() == nil {
					shrinkFile(ctx, f, lv.Max)
				}
				if n := atomic.AddInt64(&done, sizes[f]); progress != nil {
					progress(n, total)
				}
			}
		}()
	}
	for _, f := range todo {
		if _, ok := twins[f]; ok {
			total -= sizes[f]
			continue
		}
		jobs <- f
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return s, ctx.Err()
	}
	for f, first := range twins {
		link(first, f)
	}
	n, files := measure()
	s.After = n - joinTwins(files)
	return s, nil
}

// joinTwins lässt gleiche Dateien denselben Platz benutzen, auch Sounds und
// alles andere. Zurück kommt, wie viel das spart.
func joinTwins(files []string) (saved int64) {
	sizes := map[string]int64{}
	var big []string
	for _, f := range files {
		if i, err := os.Stat(f); err == nil && i.Size() > 16<<10 {
			big = append(big, f)
			sizes[f] = i.Size()
		}
	}
	for f, first := range duplicates(big, sizes) {
		a, err1 := os.Stat(first)
		b, err2 := os.Stat(f)
		if err1 != nil || err2 != nil {
			continue
		}
		if !os.SameFile(a, b) {
			tmp := f + ".neu"
			if os.Link(first, tmp) != nil {
				return saved // das Laufwerk kann es nicht
			}
			if os.Rename(tmp, f) != nil {
				os.Remove(tmp)
				continue
			}
		}
		saved += sizes[f]
	}
	return saved
}

// fewerSkins lässt nur die ersten Lackierungen stehen. Die allererste nimmt das
// Spiel, wenn jemand nichts auswählt.
func fewerSkins(dir string, keep int) int {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		if n++; n > keep {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
	return max(0, n-keep)
}

// duplicates ordnet jeder mehrfach vorhandenen Datei die erste gleiche zu.
func duplicates(files []string, sizes map[string]int64) map[string]string {
	by := map[int64][]string{}
	for _, f := range files {
		by[sizes[f]] = append(by[sizes[f]], f)
	}
	out := map[string]string{}
	for _, same := range by {
		if len(same) < 2 {
			continue
		}
		first := map[[32]byte]string{}
		for _, f := range same {
			h, err := hashOf(f)
			if err != nil {
				continue
			}
			if one, ok := first[h]; ok {
				out[f] = one
			} else {
				first[h] = f
			}
		}
	}
	return out
}

func hashOf(file string) (h [32]byte, err error) {
	f, err := os.Open(file)
	if err != nil {
		return h, err
	}
	defer f.Close()
	s := sha256.New()
	if _, err = io.Copy(s, f); err == nil {
		s.Sum(h[:0])
	}
	return h, err
}

// link lässt zwei gleiche Dateien denselben Platz benutzen (Hardlink). Kann das
// Laufwerk das nicht, wird kopiert.
func link(from, to string) {
	tmp := to + ".neu"
	if os.Link(from, tmp) != nil {
		in, err := os.Open(from)
		if err != nil {
			return
		}
		err = write(tmp, in)
		in.Close()
		if err != nil {
			os.Remove(tmp)
			return
		}
	}
	if os.Rename(tmp, to) != nil {
		os.Remove(tmp)
	}
}

func shrinkFile(ctx context.Context, file string, most int) {
	if strings.EqualFold(filepath.Ext(file), ".kn5") {
		tmp := file + ".neu"
		if shrinkKN5(ctx, file, tmp, most) != nil || os.Rename(tmp, file) != nil {
			os.Remove(tmp)
		}
		return
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	if small := shrinkTexture(b, filepath.Base(file), most); small != nil {
		if os.WriteFile(file+".neu", small, 0o644) != nil || os.Rename(file+".neu", file) != nil {
			os.Remove(file + ".neu")
		}
	}
}

var errKN5 = errors.New("kein lesbares Modell")

// shrinkKN5 schreibt ein Modell neu und fasst dabei nur die Texturen an, die
// ganz vorn in der Datei stehen. Geometrie und Materialien werden kopiert.
func shrinkKN5(ctx context.Context, from, to string, most int) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	r := bufio.NewReaderSize(in, 1<<20)
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()
	w := bufio.NewWriterSize(out, 1<<20)
	left := st.Size()
	take := func(n int64) ([]byte, error) {
		if n < 0 || n > left || n > 1<<30 {
			return nil, errKN5
		}
		b := make([]byte, n)
		_, err := io.ReadFull(r, b)
		left -= n
		return b, err
	}
	num := func() (int64, []byte, error) {
		b, err := take(4)
		if err != nil {
			return 0, nil, err
		}
		return int64(int32(le.Uint32(b))), b, nil
	}
	head, err := take(6)
	if err != nil || string(head) != "sc6969" {
		return errKN5
	}
	version, raw, err := num()
	if err != nil || version < 1 || version > 20 {
		return errKN5
	}
	head = append(head, raw...)
	if version > 5 {
		if _, raw, err = num(); err != nil {
			return err
		}
		head = append(head, raw...)
	}
	count, raw, err := num()
	if err != nil || count < 0 || count > 20000 {
		return errKN5
	}
	w.Write(append(head, raw...))
	changed := false
	for range count {
		if err := ctx.Err(); err != nil {
			return err
		}
		active, a, err := num()
		if err != nil || active != 0 && active != 1 {
			return errKN5
		}
		w.Write(a)
		if active == 0 {
			continue
		}
		n, l, err := num()
		if err != nil || n > 1024 {
			return errKN5
		}
		name, err := take(n)
		if err != nil {
			return err
		}
		size, _, err := num()
		if err != nil {
			return err
		}
		data, err := take(size)
		if err != nil {
			return err
		}
		if small := shrinkTexture(data, string(name), most); small != nil {
			data, changed = small, true
		}
		w.Write(l)
		w.Write(name)
		w.Write(le.AppendUint32(nil, uint32(len(data))))
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if !changed {
		return errKN5
	}
	if _, err := io.Copy(w, r); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return out.Close()
}
