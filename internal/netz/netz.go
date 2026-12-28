// Package netz kümmert sich um Adressen, Router-Freigabe und Einladungen.
package netz

import (
	"context"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/huin/goupnp/dcps/internetgateway1"
	"github.com/huin/goupnp/dcps/internetgateway2"
)

type Addr struct {
	IP   string `json:"ip"`
	Kind string `json:"kind"` // internet | lan | vpn
	Name string `json:"name"`
}

var (
	cgnat    = netip.MustParsePrefix("100.64.0.0/10")
	radmin   = netip.MustParsePrefix("26.0.0.0/8")
	hamachi  = netip.MustParsePrefix("25.0.0.0/8")
	virtuals = regexp.MustCompile(`(?i)docker|vethernet|wsl|virtualbox|vmware|hyper-v|loopback|bluetooth`)
)

// Local listet LAN- und VPN-Adressen dieses Rechners.
func Local() []Addr {
	out := []Addr{}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 || virtuals.MatchString(i.Name) {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil {
				continue
			}
			ip, _ := netip.AddrFromSlice(n.IP.To4())
			low := strings.ToLower(i.Name)
			switch {
			case ip.IsLinkLocalUnicast():
			case cgnat.Contains(ip):
				out = append(out, Addr{ip.String(), "vpn", "Tailscale"})
			case radmin.Contains(ip):
				out = append(out, Addr{ip.String(), "vpn", "Radmin VPN"})
			case hamachi.Contains(ip):
				out = append(out, Addr{ip.String(), "vpn", "Hamachi"})
			case strings.Contains(low, "zerotier"):
				out = append(out, Addr{ip.String(), "vpn", "ZeroTier"})
			case ip.IsPrivate():
				out = append(out, Addr{ip.String(), "lan", "Heimnetz"})
			}
		}
	}
	return out
}

// Lookups nennen einem die eigene Adresse.
var Lookups = []string{"https://api.ipify.org", "https://ipv4.icanhazip.com"}

// PublicIP fragt die IPv4-Adresse ab, unter der das Internet uns sieht.
func PublicIP(ctx context.Context) (string, error) {
	last := errors.New("keine Verbindung")
	for _, u := range Lookups {
		c, cancel := context.WithTimeout(ctx, 6*time.Second)
		req, _ := http.NewRequestWithContext(c, http.MethodGet, u, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			last = err
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 100))
		resp.Body.Close()
		cancel()
		if ip, perr := netip.ParseAddr(strings.TrimSpace(string(raw))); err == nil && perr == nil && ip.Is4() {
			return ip.String(), nil
		}
		last = errors.New("keine IPv4-Adresse erhalten")
	}
	return "", last
}

type gateway interface {
	AddPortMappingCtx(ctx context.Context, host string, ext uint16, proto string, in uint16, client string, enabled bool, desc string, lease uint32) error
	DeletePortMappingCtx(ctx context.Context, host string, ext uint16, proto string) error
	GetExternalIPAddressCtx(ctx context.Context) (string, error)
	LocalAddr() net.IP
}

type Mapping struct {
	Proto string
	Port  int
}

// Report ist das Ergebnis der Router-Freigabe.
type Report struct {
	State  string `json:"state"` // off | busy | open | blocked | shared | unknown
	Public string `json:"public"`
	Router string `json:"router"`
	Text   string `json:"text"`
}

type Forwarder struct {
	mu   sync.Mutex
	gw   gateway
	maps []Mapping
}

func find(ctx context.Context) gateway {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ch := make(chan gateway, 8)
	var wg sync.WaitGroup
	try := func(f func() []gateway) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, g := range f() {
				select {
				case ch <- g:
				default:
				}
			}
		}()
	}
	try(func() (o []gateway) {
		c, _, _ := internetgateway2.NewWANIPConnection2ClientsCtx(ctx)
		for _, x := range c {
			o = append(o, x)
		}
		return
	})
	try(func() (o []gateway) {
		c, _, _ := internetgateway2.NewWANIPConnection1ClientsCtx(ctx)
		for _, x := range c {
			o = append(o, x)
		}
		return
	})
	try(func() (o []gateway) {
		c, _, _ := internetgateway1.NewWANPPPConnection1ClientsCtx(ctx)
		for _, x := range c {
			o = append(o, x)
		}
		return
	})
	go func() { wg.Wait(); close(ch) }()
	return <-ch
}

const fritz = "Bei der FRITZ!Box: Internet → Freigaben → Gerät auswählen → „Selbstständige Portfreigaben erlauben“ anhaken."

// Open bittet den Router, die Ports freizugeben, und beurteilt das Ergebnis.
func (f *Forwarder) Open(ctx context.Context, maps []Mapping) Report {
	f.Close()
	r := Report{}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); r.Public, _ = PublicIP(ctx) }()
	gw := find(ctx)
	wg.Wait()
	if gw == nil {
		r.State = "blocked"
		r.Text = "Dein Router lässt keine automatische Freigabe zu. " + fritz + " Oder die Ports von Hand freigeben."
		return r
	}
	c, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	r.Router, _ = gw.GetExternalIPAddressCtx(c)
	for _, m := range maps {
		err := gw.AddPortMappingCtx(c, "", uint16(m.Port), m.Proto, uint16(m.Port), gw.LocalAddr().String(), true, "Linke Spur", 0)
		if err != nil { // manche Router wollen eine Laufzeit
			err = gw.AddPortMappingCtx(c, "", uint16(m.Port), m.Proto, uint16(m.Port), gw.LocalAddr().String(), true, "Linke Spur", 86400)
		}
		if err != nil {
			r.State = "blocked"
			r.Text = "Der Router hat die Freigabe abgelehnt. " + fritz
			return r
		}
	}
	f.mu.Lock()
	f.gw, f.maps = gw, maps
	f.mu.Unlock()
	r.State, r.Text = Judge(r.Router, r.Public)
	return r
}

// Judge vergleicht die Adresse des Routers mit der öffentlichen. Sind sie
// verschieden, teilt sich der Anschluss eine Adresse mit anderen Kunden.
func Judge(router, public string) (string, string) {
	shared := "Dein Anschluss hat keine eigene IPv4-Adresse (DS-Lite/CGNAT). Freunde kommen so nicht direkt rein. Nehmt alle Tailscale oder Radmin VPN, dann erscheint die Adresse hier zur Auswahl."
	ip, err := netip.ParseAddr(router)
	if err == nil && ip.Is4() && !ip.IsUnspecified() {
		if ip.IsPrivate() || cgnat.Contains(ip) || ip.IsLinkLocalUnicast() || netip.MustParsePrefix("192.0.0.0/24").Contains(ip) {
			return "shared", shared
		}
		if public != "" && public != router {
			return "shared", shared
		}
		return "open", "Router ist offen. Freunde können über das Internet rein."
	}
	if public == "" {
		return "unknown", "Ports sind freigegeben, aber die öffentliche Adresse ließ sich nicht abfragen."
	}
	return "unknown", "Ports sind freigegeben. Ob dein Anschluss eine eigene IPv4 hat, verrät der Router nicht. Lass einen Freund testen."
}

func (f *Forwarder) Close() {
	f.mu.Lock()
	gw, maps := f.gw, f.maps
	f.gw, f.maps = nil, nil
	f.mu.Unlock()
	if gw == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for _, m := range maps {
		gw.DeletePortMappingCtx(ctx, "", uint16(m.Port), m.Proto)
	}
}

// Einladungscode: 4 Byte Adresse, 2 Byte Port, 1 Byte Prüfsumme.
var enc = base32.NewEncoding("ABCDEFGHJKLMNPQRSTUVWXYZ23456789").WithPadding(base32.NoPadding)

func check(b []byte) byte {
	c := byte(0x5A)
	for _, x := range b {
		c = c<<1 | c>>7
		c ^= x
	}
	return c
}

func Code(ip string, port int) (string, error) {
	a, err := netip.ParseAddr(ip)
	if err != nil || !a.Is4() || port < 1 || port > 65535 {
		return "", errors.New("keine gültige Adresse")
	}
	q := a.As4()
	b := append(q[:], byte(port>>8), byte(port))
	b = append(b, check(b))
	s := enc.EncodeToString(b)
	return s[:4] + "-" + s[4:8] + "-" + s[8:], nil
}

var (
	codeRe = regexp.MustCompile(`(?i)\b([A-HJ-NP-Z2-9]{4})[- ]?([A-HJ-NP-Z2-9]{4})[- ]?([A-HJ-NP-Z2-9]{4})\b`)
	linkRe = regexp.MustCompile(`(?i)race/online/join\?[^\s"'<>]+`)
	addrRe = regexp.MustCompile(`\b((?:\d{1,3}\.){3}\d{1,3}):(\d{2,5})\b`)
	hostRe = regexp.MustCompile(`(?i)^([a-z0-9][a-z0-9.-]*\.[a-z]{2,}):(\d{2,5})$`)
	passRe = regexp.MustCompile(`(?i)passwort:\s*([A-Za-z0-9_-]+)`)
)

// Password liest das Passwort aus einem Einladungstext.
func Password(text string) string {
	if m := passRe.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// ParseInvite versteht Code, Einladungstext, Content-Manager-Link und ip:port.
func ParseInvite(text string) (host string, port int, password string, err error) {
	text = strings.TrimSpace(text)
	if m := passRe.FindStringSubmatch(text); m != nil {
		password = m[1]
	}
	if m := linkRe.FindString(text); m != "" {
		q, qerr := url.ParseQuery(m[strings.IndexByte(m, '?')+1:])
		if qerr == nil {
			p, _ := strconv.Atoi(q.Get("httpPort"))
			if q.Get("ip") != "" && p > 0 && p < 65536 {
				if pw := q.Get("plainPassword"); pw != "" {
					password = pw
				}
				return q.Get("ip"), p, password, nil
			}
		}
	}
	for _, m := range codeRe.FindAllStringSubmatch(text, -1) {
		b, derr := enc.DecodeString(strings.ToUpper(m[1] + m[2] + m[3]))
		if derr == nil && len(b) == 7 && check(b[:6]) == b[6] {
			return netip.AddrFrom4([4]byte(b[:4])).String(), int(b[4])<<8 | int(b[5]), password, nil
		}
	}
	if m := addrRe.FindStringSubmatch(text); m != nil {
		if p, _ := strconv.Atoi(m[2]); p > 0 && p < 65536 && net.ParseIP(m[1]) != nil {
			return m[1], p, password, nil
		}
	}
	if m := hostRe.FindStringSubmatch(text); m != nil {
		if p, _ := strconv.Atoi(m[2]); p > 0 && p < 65536 {
			return m[1], p, password, nil
		}
	}
	return "", 0, "", errors.New("Das ist kein gültiger Code. Kopier am besten die ganze Einladung.")
}

func esc(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

// JoinURL öffnet Content Manager direkt mit dem Server.
func JoinURL(host string, port int, password string) string {
	u := fmt.Sprintf("acmanager://race/online/join?ip=%s&httpPort=%d", esc(host), port)
	if password != "" {
		u += "&plainPassword=" + esc(password)
	}
	return u
}

// WebLink funktioniert auch für Leute ohne diesen Launcher.
func WebLink(host string, port int) string {
	return fmt.Sprintf("https://acstuff.club/s/q:race/online/join?ip=%s&httpPort=%d", esc(host), port)
}
