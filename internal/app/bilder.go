package app

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Vorschaubilder werden einmal verkleinert und dann aus dem Zwischenspeicher
// geliefert. So bleibt die Oberfläche auch mit hunderten Autos leicht.
var shrinkSlots = make(chan struct{}, 2)

var widths = []int{160, 360, 520, 960, 1600}

func width(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("w"))
	for _, w := range widths {
		if n <= w {
			return w
		}
	}
	return widths[len(widths)-1]
}

// Bilder kommen entweder unverändert oder im Studio des Launchers.
const (
	plain  = ""
	studio = "studio"
)

func shrink(raw []byte, w int, look string) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 9000 || cfg.Height > 9000 {
		return nil, errors.New("Bildgröße")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	scale := func(from image.Image, w int) *image.RGBA {
		r := from.Bounds()
		m := image.NewRGBA(image.Rect(0, 0, w, max(1, r.Dy()*w/r.Dx())))
		draw.Draw(m, m.Rect, image.Black, image.Point{}, draw.Src)
		draw.CatmullRom.Scale(m, m.Rect, from, r, draw.Over, nil)
		return m
	}
	var dst *image.RGBA
	if look == studio {
		base := 640
		if w > base {
			base = 960
		}
		// Der Umriss wird immer in guter Größe gesucht und erst dann verkleinert.
		if dst = scale(src, max(w, min(base, cfg.Width))); black(dst) {
			stage(dst, w >= 960)
		}
		if dst.Rect.Dx() != w {
			dst = scale(dst, w)
		}
	} else {
		dst = scale(src, min(w, cfg.Width))
	}
	var b bytes.Buffer
	err = jpeg.Encode(&b, dst, &jpeg.Options{Quality: 84})
	return b.Bytes(), err
}

// thumb liefert ein verkleinertes Bild. load wird nur gerufen, wenn es noch
// nicht im Zwischenspeicher liegt.
func (a *App) thumb(w http.ResponseWriter, r *http.Request, key, look string, load func(context.Context) ([]byte, error)) {
	size := width(r)
	sum := sha1.Sum([]byte(fmt.Sprintf("%s|%d|%s", key, size, look)))
	file := filepath.Join(a.data, "bilder", hex.EncodeToString(sum[:])+".jpg")
	if _, err := os.Stat(file); err != nil {
		raw, err := load(r.Context())
		if err != nil {
			http.NotFound(w, r)
			return
		}
		select {
		case shrinkSlots <- struct{}{}:
		case <-r.Context().Done():
			return
		}
		small, err := shrink(raw, size, look)
		<-shrinkSlots
		if err != nil {
			http.NotFound(w, r)
			return
		}
		os.MkdirAll(filepath.Dir(file), 0o755)
		tmp, err := os.CreateTemp(filepath.Dir(file), "neu")
		if err == nil {
			_, err = tmp.Write(small)
			tmp.Close()
			if err == nil {
				err = os.Rename(tmp.Name(), file)
			}
			if err != nil {
				os.Remove(tmp.Name())
			}
		}
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(small)
		return
	}
	w.Header().Set("Cache-Control", "max-age=86400")
	http.ServeFile(w, r, file)
}

// tidyPictures leert den Bilderspeicher, wenn er zu groß geworden ist.
func (a *App) tidyPictures() {
	dir := filepath.Join(a.data, "bilder")
	ents, _ := os.ReadDir(dir)
	var sum int64
	for _, e := range ents {
		if i, err := e.Info(); err == nil {
			sum += i.Size()
		}
	}
	if sum > 300<<20 {
		os.RemoveAll(dir)
	}
}

// fileKey ändert sich, sobald die Datei ausgetauscht wird.
func fileKey(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return path
	}
	return fmt.Sprintf("%s|%d|%s", path, st.Size(), st.ModTime().Format(time.RFC3339Nano))
}
