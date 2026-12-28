package server

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func untar(file, dir string) (map[string]int64, error) {
	sizes := map[string]int64{}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	t := tar.NewReader(gz)
	for {
		h, err := t.Next()
		if err == io.EOF {
			return sizes, nil
		}
		if err != nil {
			return nil, err
		}
		if !filepath.IsLocal(h.Name) {
			return nil, fmt.Errorf("unerlaubter Pfad im Archiv: %s", h.Name)
		}
		if h.Typeflag == tar.TypeReg {
			if err := writeTo(filepath.Join(dir, h.Name), t, os.FileMode(h.Mode)&0o755|0o600); err != nil {
				return nil, err
			}
			sizes[filepath.ToSlash(filepath.Clean(h.Name))] = h.Size
		}
	}
}
