// Package tunnel verbindet zwei Launcher direkt miteinander, ohne dass am
// Router etwas freigegeben werden muss. Die beiden tauschen über einen
// öffentlichen Nachrichtendienst (ntfy) verschlüsselt ihre Adressen aus und
// bauen dann selbst die Verbindung auf. Spieldaten laufen nie über den Dienst.
package tunnel

import (
	"bufio"
	"bytes"
	"compress/flate"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

var alphabet = base32.NewEncoding("ABCDEFGHJKLMNPQRSTUVWXYZ23456789").WithPadding(base32.NoPadding)

var codeRe = regexp.MustCompile(`(?i)\bLS-([A-HJ-NP-Z2-9]{4})-([A-HJ-NP-Z2-9]{4})-([A-HJ-NP-Z2-9]{4})-([A-HJ-NP-Z2-9]{4})\b`)

// NewCode erzeugt einen Einladungscode. Wer ihn kennt, darf verbinden.
func NewCode() string {
	b := make([]byte, 10)
	rand.Read(b)
	s := alphabet.EncodeToString(b)
	return "LS-" + s[:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:]
}

// Find sucht einen Code in beliebigem Text.
func Find(text string) (string, bool) {
	m := codeRe.FindString(text)
	return strings.ToUpper(m), m != ""
}

// Boxes sind öffentliche Nachrichtendienste mit derselben Software. Der Host
// hört auf allen, der Gast nimmt den ersten, über den eine Antwort kommt. Fällt
// einer aus oder zählt zu viele Anfragen, merkt das niemand.
var Boxes = []string{"https://ntfy.sh", "https://ntfy.adminforge.de", "https://ntfy.envs.net"}

func boxes() []string {
	if v := os.Getenv("LINKESPUR_BOX"); v != "" {
		return strings.Split(v, ",")
	}
	return Boxes
}

type secret struct {
	topic string
	aead  cipher.AEAD
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func derive(code string) secret {
	h := func(use string) []byte { s := sha256.Sum256([]byte("linkespur|" + use + "|" + code)); return s[:] }
	block, _ := aes.NewCipher(h("key"))
	aead, _ := cipher.NewGCM(block)
	return secret{"ls" + hex.EncodeToString(h("topic")[:16]), aead}
}

type message struct {
	Type string `json:"t"` // offer | answer | da
	From string `json:"f"`
	SDP  string `json:"s"`
	Game int    `json:"g,omitempty"`
	HTTP int    `json:"h,omitempty"`
	At   int64  `json:"a"`
}

func (s secret) seal(m message) string {
	m.At = time.Now().Unix()
	raw, _ := json.Marshal(m)
	var z bytes.Buffer
	w, _ := flate.NewWriter(&z, flate.BestCompression)
	w.Write(raw)
	w.Close()
	nonce := make([]byte, s.aead.NonceSize())
	rand.Read(nonce)
	return base64.RawStdEncoding.EncodeToString(s.aead.Seal(nonce, nonce, z.Bytes(), nil))
}

func (s secret) open(text string) (m message, ok bool) {
	b, err := base64.RawStdEncoding.DecodeString(text)
	if err != nil || len(b) < s.aead.NonceSize() {
		return m, false
	}
	z, err := s.aead.Open(nil, b[:s.aead.NonceSize()], b[s.aead.NonceSize():], nil)
	if err != nil {
		return m, false
	}
	raw, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(z)), 1<<16))
	return m, err == nil && json.Unmarshal(raw, &m) == nil
}

var short = &http.Client{Timeout: 10 * time.Second}

func send(ctx context.Context, box, topic, text string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, box+"/"+topic, strings.NewReader(text))
	if err != nil {
		return err
	}
	resp, err := short.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("Antwort %s", resp.Status)
	}
	return nil
}

// refused heißt: Dieser Dienst will uns nicht, gleich noch einmal zu fragen wäre
// nur lästig.
type refused struct{ status string }

func (r refused) Error() string { return "Antwort " + r.status }

// listen liest das Postfach, bis ctx endet, und verbindet sich bei Abbrüchen neu.
// since "" heißt: nur Neues.
func listen(ctx context.Context, box, topic, since string, up func(error), got func(string)) {
	pause, limit := time.Second, 30*time.Second
	for ctx.Err() == nil {
		u := box + "/" + topic + "/json"
		if since != "" {
			u += "?since=" + since
		}
		err := func() error {
			// Der Dienst schickt alle paar Sekunden ein Lebenszeichen. Bleibt es
			// aus, ist die Verbindung tot.
			c, cancel := context.WithCancel(ctx)
			defer cancel()
			watchdog := time.AfterFunc(2*time.Minute, cancel)
			defer watchdog.Stop()
			req, err := http.NewRequestWithContext(c, http.MethodGet, u, nil)
			if err != nil {
				return err
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return refused{resp.Status}
			}
			sc := bufio.NewScanner(resp.Body)
			sc.Buffer(make([]byte, 64<<10), 64<<10)
			for sc.Scan() {
				watchdog.Reset(2 * time.Minute)
				var e struct{ ID, Event, Message string }
				if json.Unmarshal(sc.Bytes(), &e) != nil {
					continue
				}
				if e.Event == "open" {
					pause, limit = time.Second, 30*time.Second
					up(nil)
				}
				if e.Event == "message" {
					since = e.ID
					got(e.Message)
				}
			}
			return io.ErrUnexpectedEOF
		}()
		if ctx.Err() != nil {
			return
		}
		if err != io.ErrUnexpectedEOF {
			up(err)
		}
		if _, no := err.(refused); no {
			pause, limit = max(pause, time.Minute), 10*time.Minute
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
		pause = min(pause*2, limit)
	}
}
