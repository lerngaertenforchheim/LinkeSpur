// Package mods erkennt, installiert und verpackt Assetto-Corsa-Mods.
package mods

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
)

type item struct {
	Name string // immer mit /
	Size int64
	Dir  bool
}

var (
	ErrPassword = errors.New("das Archiv hat ein Passwort, bitte von Hand entpacken")
	ErrVolumes  = errors.New("das Archiv hat mehrere Teile, und es fehlt noch einer")
)

func IsArchive(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".rar", ".7z":
		return true
	}
	return false
}

func slash(s string) string { return strings.TrimPrefix(strings.ReplaceAll(s, `\`, "/"), "./") }

// Alte ZIPs speichern Namen in der DOS-Codepage statt in UTF-8.
var cp437 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒáíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■ ")

func decodeName(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] < 0x80 {
			b.WriteByte(s[i])
		} else {
			b.WriteRune(cp437[s[i]-0x80])
		}
	}
	return b.String()
}

// format erkennt das Archiv am Inhalt. Manche Mods heißen .rar und sind ein ZIP.
func format(path string) string {
	ext := strings.ToLower(filepath.Ext(path))
	f, err := os.Open(path)
	if err != nil {
		return ext
	}
	defer f.Close()
	if i, err := f.Stat(); err == nil && i.IsDir() {
		return "dir"
	}
	head := make([]byte, 6)
	io.ReadFull(f, head)
	switch {
	case bytes.HasPrefix(head, []byte("PK")):
		return ".zip"
	case bytes.HasPrefix(head, []byte("Rar!")):
		return ".rar"
	case bytes.Equal(head, []byte("7z\xbc\xaf\x27\x1c")):
		return ".7z"
	}
	return ext
}

// walk geht einmal durch das Archiv. open darf nur innerhalb von fn benutzt
// werden, weil gepackte Blöcke sich nur der Reihe nach lesen lassen.
// Mit onlyList werden keine Inhalte gelesen.
func walk(path string, onlyList bool, fn func(it item, open func() (io.ReadCloser, error)) error) error {
	switch format(path) {
	case "dir":
		return walkDir(path, fn)
	case ".zip":
		z, err := zip.OpenReader(path)
		if err != nil {
			return fmt.Errorf("das ZIP ist beschädigt: %w", err)
		}
		defer z.Close()
		for _, f := range z.File {
			if f.Flags&1 != 0 {
				return ErrPassword
			}
			it := item{Name: slash(decodeName(f.Name)), Size: int64(f.UncompressedSize64), Dir: f.FileInfo().IsDir()}
			if err := fn(it, f.Open); err != nil {
				return err
			}
		}
		return nil
	case ".7z":
		z, err := sevenzip.OpenReader(path)
		if err != nil {
			return sevenErr(err)
		}
		defer z.Close()
		for _, f := range z.File {
			it := item{Name: slash(f.Name), Size: int64(f.UncompressedSize), Dir: f.FileInfo().IsDir()}
			if err := fn(it, func() (io.ReadCloser, error) {
				r, err := f.Open()
				return r, sevenErr(err)
			}); err != nil {
				return err
			}
		}
		return nil
	case ".rar":
		if onlyList {
			files, err := rardecode.List(path)
			if err != nil {
				return rarErr(err)
			}
			for _, f := range files {
				if f.Encrypted {
					return ErrPassword
				}
				if err := fn(item{Name: slash(f.Name), Size: f.UnPackedSize, Dir: f.IsDir}, nil); err != nil {
					return err
				}
			}
			return nil
		}
		r, err := rardecode.OpenReader(path)
		if err != nil {
			return rarErr(err)
		}
		defer r.Close()
		for {
			h, err := r.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return rarErr(err)
			}
			it := item{Name: slash(h.Name), Size: h.UnPackedSize, Dir: h.IsDir}
			if err := fn(it, func() (io.ReadCloser, error) { return io.NopCloser(r), nil }); err != nil {
				return rarErr(err)
			}
		}
	}
	return errors.New("unbekanntes Archivformat")
}

func sevenErr(err error) error {
	if err == nil {
		return nil
	}
	var re *sevenzip.ReadError
	if errors.As(err, &re) && re.Encrypted {
		return ErrPassword
	}
	return err
}

func rarErr(err error) error {
	switch {
	case errors.Is(err, rardecode.ErrArchiveEncrypted), errors.Is(err, rardecode.ErrArchivedFileEncrypted), errors.Is(err, rardecode.ErrBadPassword):
		return ErrPassword
	case strings.Contains(err.Error(), "no such file"), strings.Contains(err.Error(), "cannot find the file"), errors.Is(err, rardecode.ErrVerMismatch):
		return ErrVolumes
	}
	return err
}

// Programme und Verknüpfungen haben in einem Auto oder einer Map nichts verloren.
var blocked = map[string]bool{}

func init() {
	for _, e := range strings.Fields(".exe .dll .asi .bat .cmd .com .scr .msi .msix .ps1 .psm1 .vbs .vbe .js .jse .wsf .wsh .hta .lnk .url .reg .jar .cpl .sys .pif .inf .scf .appref-ms") {
		blocked[e] = true
	}
}

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com\d|lpt\d)(\..*)?$`)

// safeRel prüft einen Pfad aus einem Archiv. Leer heißt: nicht anfassen.
func safeRel(rel string) string {
	var out []string
	for _, p := range strings.Split(slash(rel), "/") {
		if p == "" || p == "." {
			continue
		}
		if p == ".." || strings.ContainsAny(p, `<>:"|?*`) || strings.ContainsFunc(p, func(r rune) bool { return r < 0x20 }) ||
			strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") || reserved.MatchString(p) {
			return ""
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "/")
}

func blockedFile(name string) bool { return blocked[strings.ToLower(filepath.Ext(name))] }
