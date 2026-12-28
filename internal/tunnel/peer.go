package tunnel

import (
	"context"
	"io"
	"net"
	"os"
	"time"

	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

// STUN-Server sagen einem Rechner nur, unter welcher Adresse er im Internet
// zu sehen ist.
var STUN = []string{"stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"}

func newPeer() (*webrtc.PeerConnection, error) {
	var s webrtc.SettingEngine
	s.DetachDataChannels()
	s.SetICEMulticastDNSMode(ice.MulticastDNSModeDisabled)
	s.SetSCTPMaxReceiveBufferSize(8 << 20)
	cfg := webrtc.Configuration{}
	if len(STUN) > 0 {
		cfg.ICEServers = []webrtc.ICEServer{{URLs: STUN}}
	}
	if os.Getenv("LINKESPUR_LOOP") != "" { // Tests ohne Netz
		s.SetIncludeLoopbackCandidate(true)
		cfg.ICEServers = nil
	}
	return webrtc.NewAPI(webrtc.WithSettingEngine(s)).NewPeerConnection(cfg)
}

// describe wartet, bis alle eigenen Adressen gesammelt sind.
func describe(ctx context.Context, pc *webrtc.PeerConnection, d webrtc.SessionDescription) (string, error) {
	done := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(d); err != nil {
		return "", err
	}
	select {
	case <-done:
	case <-time.After(6 * time.Second):
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return pc.LocalDescription().SDP, nil
}

// Kanal überträgt ganze Nachrichten: Was auf einer Seite in einem Stück
// geschrieben wird, kommt auf der anderen in einem Stück an.
type Kanal = io.ReadWriteCloser

// stream reicht eine TCP-Verbindung durch einen Datenkanal.
func stream(dc *webrtc.DataChannel, ch Kanal, conn net.Conn) {
	go func() {
		io.CopyBuffer(struct{ io.Writer }{conn}, struct{ io.Reader }{ch}, make([]byte, 64<<10))
		conn.Close()
	}()
	low := make(chan struct{}, 1)
	dc.SetBufferedAmountLowThreshold(512 << 10)
	dc.OnBufferedAmountLow(func() {
		select {
		case low <- struct{}{}:
		default:
		}
	})
	buf := make([]byte, 16<<10)
	open := func() bool { return dc.ReadyState() == webrtc.DataChannelStateOpen }
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			for dc.BufferedAmount() > 1<<20 && open() { // nicht schneller lesen als senden
				select {
				case <-low:
				case <-time.After(50 * time.Millisecond):
				}
			}
			if _, werr := ch.Write(buf[:n]); werr != nil {
				break
			}
		}
		if err != nil {
			break
		}
	}
	for dc.BufferedAmount() > 0 && open() { // erst alles loswerden, dann zu
		time.Sleep(10 * time.Millisecond)
	}
	ch.Close()
	conn.Close()
}

// datagram schickt ein UDP-Paket, verwirft es aber, wenn sich schon zu viel staut.
func datagram(dc *webrtc.DataChannel, ch Kanal, b []byte) error {
	if dc.BufferedAmount() > 256<<10 {
		return nil
	}
	_, err := ch.Write(b)
	return err
}
