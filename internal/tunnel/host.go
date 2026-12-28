package tunnel

import (
	"context"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
)

const maxPeers = 24

// Host nimmt Verbindungen an und reicht sie an den Server auf diesem Rechner
// weiter, und nur an dessen beide Ports.
type Host struct {
	game, http int
	lobby      func(Kanal) // spricht mit dem Launcher eines Gasts
	door       atomic.Bool // nur offen, solange der eigene Server läuft
	peers      atomic.Int32
	mu         sync.Mutex
	boxes      []string
	state      map[string]error // je Dienst: nil heißt, dort wird zugehört
	seen       map[string]bool
}

// Status sagt, ob Freunde anklopfen können und wie viele verbunden sind. Ein
// Dienst reicht. Erst wenn alle ausfallen, gibt es ein Problem.
func (h *Host) Status() (ready bool, peers int, problem string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, b := range h.boxes {
		if err, ok := h.state[b]; ok && err == nil {
			return true, int(h.peers.Load()), ""
		} else if ok && problem == "" {
			problem = err.Error()
		}
	}
	if len(h.state) < len(h.boxes) {
		problem = "" // einer versucht es noch
	}
	return false, int(h.peers.Load()), problem
}

// fresh sagt, ob dieses Angebot neu ist. Es kommt oft über mehrere Dienste.
func (h *Host) fresh(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen[id] {
		return false
	}
	h.seen[id] = true
	return true
}

// Door lässt Gäste zum eigenen Server durch oder nicht. Sonst käme man über den
// Code an jedes Programm, das später zufällig denselben Port nimmt.
func (h *Host) Door(open bool) { h.door.Store(open) }

// Serve läuft im Hintergrund, bis ctx endet.
func Serve(ctx context.Context, code string, gamePort, httpPort int, lobby func(Kanal)) *Host {
	h := &Host{game: gamePort, http: httpPort, lobby: lobby, boxes: boxes(), state: map[string]error{}, seen: map[string]bool{}}
	k := derive(code)
	var open atomic.Int32
	id := newID()
	since := strconv.FormatInt(time.Now().Unix(), 10) // nach Abbrüchen nichts verpassen
	for _, box := range h.boxes {
		hello := false
		go listen(ctx, box, k.topic+"-h", since, func(err error) {
			h.mu.Lock()
			h.state[box] = err
			h.mu.Unlock()
			if err == nil && !hello { // wer den Code hat, kann sich jetzt verbinden
				hello = true
				go send(ctx, box, k.topic+"-w", k.seal(message{Type: "da", From: id}))
			}
		}, func(text string) {
			m, ok := k.open(text)
			age := time.Since(time.Unix(m.At, 0))
			if !ok || m.Type != "offer" || len(m.From) != 16 || age > 10*time.Minute || age < -10*time.Minute || open.Load() >= maxPeers || !h.fresh(m.From) {
				return
			}
			open.Add(1)
			go func() {
				defer open.Add(-1)
				h.answer(ctx, box, k, m)
			}()
		})
	}
	return h
}

func (h *Host) answer(ctx context.Context, box string, k secret, m message) {
	pc, err := newPeer()
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer func() { cancel(); pc.Close() }()
	connected := make(chan struct{})
	var once sync.Once
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		switch s {
		case webrtc.PeerConnectionStateConnected:
			once.Do(func() { close(connected) })
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			cancel()
		}
	})
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnOpen(func() {
			ch, err := dc.Detach()
			if err != nil {
				return
			}
			h.forward(ctx, dc, ch)
		})
	})
	if pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: m.SDP}) != nil {
		return
	}
	a, err := pc.CreateAnswer(nil)
	if err != nil {
		return
	}
	sdp, err := describe(ctx, pc, a)
	if err != nil || !h.reply(ctx, box, k.topic+"-"+m.From, k.seal(message{Type: "answer", From: m.From, SDP: sdp, Game: h.game, HTTP: h.http})) {
		return
	}
	select {
	case <-connected:
	case <-ctx.Done():
		return
	case <-time.After(40 * time.Second):
		return
	}
	h.peers.Add(1)
	defer h.peers.Add(-1)
	<-ctx.Done()
}

// reply antwortet dort, wo die Anfrage herkam, und sonst über einen anderen
// Dienst. Der Gast hört nach ein paar Sekunden auf allen.
func (h *Host) reply(ctx context.Context, first, topic, text string) bool {
	if send(ctx, first, topic, text) == nil {
		return true
	}
	for _, b := range h.boxes {
		if b != first && send(ctx, b, topic, text) == nil {
			return true
		}
	}
	return false
}

func (h *Host) forward(ctx context.Context, dc *webrtc.DataChannel, ch Kanal) {
	local := func(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }
	if dc.Label() == "l" && h.lobby != nil {
		h.lobby(ch)
		return
	}
	if !h.door.Load() {
		ch.Close()
		return
	}
	switch dc.Label() {
	case "g", "h":
		port := h.game
		if dc.Label() == "h" {
			port = h.http
		}
		conn, err := net.DialTimeout("tcp", local(port), 5*time.Second)
		if err != nil {
			ch.Close()
			return
		}
		go stream(dc, ch, conn)
	case "u":
		conn, err := net.Dial("udp", local(h.game))
		if err != nil {
			ch.Close()
			return
		}
		go func() {
			b := make([]byte, 64<<10)
			for {
				n, err := ch.Read(b)
				if err != nil || !h.door.Load() {
					conn.Close()
					ch.Close()
					return
				}
				conn.Write(b[:n])
			}
		}()
		go func() {
			defer ch.Close()
			b := make([]byte, 64<<10)
			for ctx.Err() == nil {
				conn.SetReadDeadline(time.Now().Add(2 * time.Minute))
				n, err := conn.Read(b)
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					break
				}
				if err != nil {
					if dc.ReadyState() != webrtc.DataChannelStateOpen || !h.door.Load() {
						break
					}
					time.Sleep(50 * time.Millisecond) // Server noch nicht da
					continue
				}
				if datagram(dc, ch, b[:n]) != nil {
					break
				}
			}
			conn.Close()
		}()
	default:
		ch.Close()
	}
}
