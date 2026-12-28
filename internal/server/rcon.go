package server

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

// Rcon schickt einen Befehl an die Fernsteuerung des Servers.
func Rcon(port int, password, command string) (string, error) {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	if err := rconSend(c, 1, 3, password); err != nil {
		return "", err
	}
	id, _, err := rconRead(c)
	if err != nil {
		return "", err
	}
	if id != 1 {
		return "", errors.New("Fernsteuerung abgelehnt")
	}
	if err := rconSend(c, 2, 2, ascii(command)); err != nil {
		return "", err
	}
	_, body, err := rconRead(c)
	return strings.TrimSpace(body), err
}

func rconSend(w io.Writer, id, typ int32, body string) error {
	if len(body) > 1500 {
		body = body[:1500]
	}
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, int32(10+len(body)))
	binary.Write(&b, binary.LittleEndian, id)
	binary.Write(&b, binary.LittleEndian, typ)
	b.WriteString(body)
	b.Write([]byte{0, 0})
	_, err := w.Write(b.Bytes())
	return err
}

func rconRead(r io.Reader) (int32, string, error) {
	var size int32
	if err := binary.Read(r, binary.LittleEndian, &size); err != nil {
		return 0, "", err
	}
	if size < 8 || size > 1<<16 {
		return 0, "", errors.New("unerwartete Antwort")
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return 0, "", err
	}
	id := int32(binary.LittleEndian.Uint32(buf))
	return id, string(bytes.TrimRight(buf[8:], "\x00")), nil
}

var translit = strings.NewReplacer("ä", "ae", "ö", "oe", "ü", "ue", "Ä", "Ae", "Ö", "Oe", "Ü", "Ue", "ß", "ss", "–", "-", "„", "\"", "“", "\"", "’", "'")

// Die Fernsteuerung kann nur ASCII.
func ascii(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return -1
		}
		return r
	}, translit.Replace(s))
}
