package tunnel

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

var (
	ErrNoHost  = errors.New("Gerade nicht da. Ist sein Launcher offen, und stimmt der Code?")
	ErrNoBox   = errors.New("Der Vermittlungsdienst ist nicht erreichbar. Prüf deine Internetverbindung.")
	ErrNoRoute = errors.New("Keine direkte Verbindung möglich, ein Router ist zu streng. Nehmt Radmin VPN oder Tailscale.")
)

// Client ist die Verbindung zum Launcher eines Hosts.
type Client struct {
	Lobby    chan Kanal // liefert den Kanal zum Launcher des Hosts, sobald er steht
	pc       *webrtc.PeerConnection
	done     chan struct{}
	once     sync.Once
	game     int
	web      int
	mu       sync.Mutex
	addr     string // 127.0.0.x, solange der Server des Hosts hier erreichbar ist
	closers  []func() error
	finished bool
}

// Done ist zu, sobald die Verbindung weg ist.
func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) Close() {
	c.once.Do(func() {
		c.mu.Lock()
		c.finished = true
		c.mu.Unlock()
		c.Shut()
		close(c.done)
		go c.pc.Close()
	})
}

// Dial baut die Verbindung zum Host auf.
func Dial(ctx context.Context, code string) (*Client, error) {
	k := derive(code)
	pc, err := newPeer()
	if err != nil {
		return nil, err
	}
	c := &Client{pc: pc, done: make(chan struct{}), Lobby: make(chan Kanal, 1)}
	ok := false
	defer func() {
		if !ok {
			c.Close()
		}
	}()
	connected := make(chan struct{})
	var once sync.Once
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		switch s {
		case webrtc.PeerConnectionStateConnected:
			once.Do(func() { close(connected) })
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			go c.Close()
		}
	})
	// Ältere Launcher machen diesen Kanal gleich wieder zu.
	l, err := pc.CreateDataChannel("l", nil)
	if err != nil {
		return nil, err
	}
	l.OnOpen(func() {
		if ch, err := l.Detach(); err == nil {
			c.Lobby <- ch
		}
	})
	o, err := pc.CreateOffer(nil)
	if err != nil {
		return nil, err
	}
	sdp, err := describe(ctx, pc, o)
	if err != nil {
		return nil, err
	}
	id := newID()
	m, err := ask(ctx, k, id, sdp)
	if err != nil {
		return nil, err
	}
	if m.Game < 1 || m.Game > 65535 || m.HTTP < 1 || m.HTTP > 65535 {
		return nil, ErrNoHost
	}
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: m.SDP}); err != nil {
		return nil, err
	}
	select {
	case <-connected:
	case <-c.done:
		return nil, ErrNoRoute
	case <-time.After(30 * time.Second):
		return nil, ErrNoRoute
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	c.game, c.web = m.Game, m.HTTP
	ok = true
	return c, nil
}

// next ist die Zeit, nach der zusätzlich der nächste Dienst gefragt wird.
var next = 4 * time.Second

// ask schickt das Angebot an den Host und wartet auf seine Antwort. Bleibt sie
// aus, geht dasselbe Angebot auch an die anderen Dienste.
func ask(ctx context.Context, k secret, id, sdp string) (m message, err error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	list := boxes()
	answers, sent := make(chan message, 1), make(chan error, len(list))
	started, failed := 0, 0
	start := func() {
		if started == len(list) {
			return
		}
		box := list[started]
		started++
		go listen(ctx, box, k.topic+"-"+id, "all", func(error) {}, func(text string) {
			if m, ok := k.open(text); ok && m.Type == "answer" && m.From == id {
				select {
				case answers <- m:
				default:
				}
			}
		})
		go func() { sent <- send(ctx, box, k.topic+"-h", k.seal(message{Type: "offer", From: id, SDP: sdp})) }()
	}
	start()
	more := time.NewTicker(next)
	defer more.Stop()
	end := time.After(4*next + time.Duration(len(list))*next)
	for {
		select {
		case m = <-answers:
			return m, nil
		case err := <-sent:
			if err != nil {
				failed++
				start()
			}
			if failed == len(list) {
				return m, ErrNoBox
			}
		case <-more.C:
			start()
		case <-end:
			if failed == started {
				return m, ErrNoBox
			}
			return m, ErrNoHost
		case <-ctx.Done():
			return m, ctx.Err()
		}
	}
}

// Shut gibt die Ports auf diesem PC wieder frei. Die Verbindung bleibt.
func (c *Client) Shut() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.closers {
		f()
	}
	c.addr, c.closers = "", nil
}

// Open macht den Server des Hosts auf diesem PC erreichbar und sagt, unter
// welcher Adresse. Gelauscht wird mit denselben Portnummern wie beim Host, weil
// das Spiel sie vom Server genannt bekommt. own heißt: 127.0.0.1 gehört gerade
// dem eigenen Server.
func (c *Client) Open(own bool) (addr string, web int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.finished {
		return "", 0, ErrNoRoute
	}
	if c.addr != "" {
		return c.addr, c.web, nil
	}
	var last error
	list := []string{"127.0.0.1", "127.0.0.2", "127.0.0.3"}
	if own {
		list = list[1:]
	}
	for _, ip := range list {
		at := func(p int) string { return net.JoinHostPort(ip, strconv.Itoa(p)) }
		tg, err := net.Listen("tcp", at(c.game))
		if err != nil {
			last = err
			continue
		}
		th, err := net.Listen("tcp", at(c.web))
		if err != nil {
			tg.Close()
			last = err
			continue
		}
		ua, _ := net.ResolveUDPAddr("udp", at(c.game))
		u, err := net.ListenUDP("udp", ua)
		if err != nil {
			tg.Close()
			th.Close()
			last = err
			continue
		}
		c.addr, c.closers = ip, []func() error{tg.Close, th.Close, u.Close}
		go c.accept(tg, "g")
		go c.accept(th, "h")
		go c.packets(u)
		return ip, c.web, nil
	}
	if own {
		return "", 0, errors.New("Dein eigener Server läuft. Stopp ihn, dann kommst du hier rein.")
	}
	return "", 0, errors.New("Die Ports auf diesem PC sind belegt. (" + last.Error() + ")")
}

// Wake meldet, wenn der Launcher zu einem der Codes gerade aufgegangen ist.
func Wake(ctx context.Context, codes []string, woke func(code string)) {
	keys := map[string]secret{}
	var mu sync.Mutex
	seen := map[string]bool{} // die Meldung kommt über mehrere Dienste
	var topics []string
	for _, c := range codes {
		k := derive(c)
		keys[c] = k
		topics = append(topics, k.topic+"-w")
	}
	if len(topics) == 0 {
		return
	}
	for _, box := range boxes() {
		go listen(ctx, box, strings.Join(topics, ","), "", func(error) {}, func(text string) {
			for c, k := range keys {
				m, ok := k.open(text)
				if !ok || m.Type != "da" || time.Since(time.Unix(m.At, 0)).Abs() > 10*time.Minute {
					continue
				}
				mu.Lock()
				old := seen[m.From]
				seen[m.From] = true
				mu.Unlock()
				if !old {
					woke(c)
				}
			}
		})
	}
}

func (c *Client) accept(l net.Listener, label string) {
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		dc, err := c.pc.CreateDataChannel(label, nil)
		if err != nil {
			conn.Close()
			continue
		}
		guard := time.AfterFunc(15*time.Second, func() { conn.Close(); dc.Close() })
		dc.OnOpen(func() {
			guard.Stop()
			ch, err := dc.Detach()
			if err != nil {
				conn.Close()
				return
			}
			go stream(dc, ch, conn)
		})
	}
}

type flow struct {
	dc   *webrtc.DataChannel
	ch   Kanal
	used time.Time
}

// packets gibt jedem Absender auf diesem PC einen eigenen Kanal, damit der
// Server sie wie beim direkten Verbinden auseinanderhalten kann.
func (c *Client) packets(u *net.UDPConn) {
	var mu sync.Mutex
	flows := map[string]*flow{}
	b := make([]byte, 64<<10)
	for {
		n, from, err := u.ReadFromUDP(b)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue // Windows meldet hier abgewiesene Pakete
		}
		key := from.String()
		mu.Lock()
		f := flows[key]
		if f == nil {
			for k, old := range flows { // Liegengebliebene wegräumen
				if time.Since(old.used) > 2*time.Minute {
					old.dc.Close()
					delete(flows, k)
				}
			}
			no, ordered := uint16(0), false
			dc, err := c.pc.CreateDataChannel("u", &webrtc.DataChannelInit{Ordered: &ordered, MaxRetransmits: &no})
			if err != nil {
				mu.Unlock()
				continue
			}
			f = &flow{dc: dc}
			flows[key] = f
			first := append([]byte(nil), b[:n]...)
			dc.OnOpen(func() {
				ch, err := dc.Detach()
				if err != nil {
					return
				}
				mu.Lock()
				f.ch = ch
				mu.Unlock()
				datagram(dc, ch, first)
				go func() {
					r := make([]byte, 64<<10)
					for {
						n, err := ch.Read(r)
						if err != nil {
							mu.Lock()
							if flows[key] == f {
								delete(flows, key)
							}
							mu.Unlock()
							return
						}
						u.WriteToUDP(r[:n], from)
					}
				}()
			})
		}
		f.used = time.Now()
		ch := f.ch
		mu.Unlock()
		if ch != nil {
			datagram(f.dc, ch, b[:n])
		}
	}
}
