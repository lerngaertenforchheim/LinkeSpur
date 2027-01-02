package tunnel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// freePort sucht einen Port, der für TCP und UDP frei ist. Unterhalb der
// Kurzzeit-Ports: Windows sperrt darin ganze Blöcke für UDP.
func freePort(t *testing.T) int {
	t.Helper()
	for range 200 {
		port, free := 20000+mrand.IntN(20000), true
		for _, ip := range []net.IP{net.IPv4(127, 0, 0, 1), net.IPv4(127, 0, 0, 2), net.IPv4(127, 0, 0, 3)} {
			l, err := net.ListenTCP("tcp", &net.TCPAddr{IP: ip, Port: port})
			if err != nil {
				free = false
				break
			}
			l.Close()
			u, err := net.ListenUDP("udp", &net.UDPAddr{IP: ip, Port: port})
			if err != nil {
				free = false
				break
			}
			u.Close()
		}
		if free {
			return port
		}
	}
	t.Fatal("kein Port frei")
	return 0
}

// box spielt den Nachrichtendienst nach.
func box() *httptest.Server {
	var mu sync.Mutex
	msgs := map[string][]string{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			b, _ := io.ReadAll(r.Body)
			if len(b) > 4096 {
				http.Error(w, "zu groß", 413)
				return
			}
			mu.Lock()
			msgs[r.URL.Path] = append(msgs[r.URL.Path], string(b))
			mu.Unlock()
			return
		}
		topics := strings.Split(strings.Trim(strings.TrimSuffix(r.URL.Path, "/json"), "/"), ",")
		enc, f := json.NewEncoder(w), w.(http.Flusher)
		mu.Lock()
		at := map[string]int{}
		for _, t := range topics {
			if r.URL.Query().Get("since") != "all" {
				at[t] = len(msgs["/"+t])
			}
		}
		mu.Unlock()
		enc.Encode(map[string]string{"event": "open"})
		f.Flush()
		for r.Context().Err() == nil {
			mu.Lock()
			for _, t := range topics {
				for ; at[t] < len(msgs["/"+t]); at[t]++ {
					enc.Encode(map[string]string{"event": "message", "id": fmt.Sprint(at[t]), "message": msgs["/"+t][at[t]]})
				}
			}
			mu.Unlock()
			f.Flush()
			time.Sleep(20 * time.Millisecond)
		}
	}))
}

func TestThrough(t *testing.T) {
	t.Setenv("LINKESPUR_LOOP", "1")
	b := box()
	defer b.CloseClientConnections()
	Boxes = []string{b.URL}

	// Ein nachgemachter Server: HTTP mit großem Download, TCP- und UDP-Echo.
	big := make([]byte, 24<<20)
	rand.Read(big)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Connection", "close")
		w.Write(big)
	}))
	defer web.Close()
	port := freePort(t)
	tcp, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := tcp.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	go func() {
		p := make([]byte, 2048)
		for {
			n, a, err := udp.ReadFromUDP(p)
			if err != nil {
				return
			}
			udp.WriteToUDP(p[:n], a)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	code := NewCode()
	if got, ok := Find("Code: " + code + " viel Spaß"); !ok || got != code {
		t.Fatal("Code nicht erkannt", code, got)
	}
	h := Serve(ctx, code, port, web.Listener.Addr().(*net.TCPAddr).Port, nil)
	h.Door(true)
	for ready := false; !ready; ready, _, _ = h.Status() {
		time.Sleep(20 * time.Millisecond)
	}
	// Die Ports sind auf 127.0.0.1 vom Server belegt, also weicht der Client aus.
	start := time.Now()
	c, err := Dial(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	addr, webPort, err := c.Open(false)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("verbunden nach", time.Since(start), "auf", addr)

	start = time.Now()
	resp, err := (&http.Client{Transport: &http.Transport{Proxy: nil}}).Get(fmt.Sprintf("http://%s:%d/", addr, webPort))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(resp.Body)
	if err != nil || !bytes.Equal(got, big) {
		t.Fatal("Download kaputt:", len(got), err)
	}
	t.Logf("24 MB in %v", time.Since(start))

	conn, err := net.Dial("tcp", net.JoinHostPort(addr, strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	for i := range 50 {
		m := []byte(fmt.Sprintf("tcp %02d", i))
		conn.Write(m)
		r := make([]byte, len(m))
		if _, err := io.ReadFull(conn, r); err != nil || !bytes.Equal(r, m) {
			t.Fatal("TCP", i, err)
		}
	}
	conn.Close()

	for player := range 2 { // zwei Absender dürfen sich nicht vermischen
		u, _ := net.Dial("udp", net.JoinHostPort(addr, strconv.Itoa(port)))
		m := []byte(fmt.Sprintf("udp %d", player))
		r := make([]byte, 100)
		ok := false
		for range 40 {
			u.Write(m)
			u.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			if n, err := u.Read(r); err == nil && bytes.Equal(r[:n], m) {
				ok = true
				break
			}
		}
		if !ok {
			t.Fatal("UDP kommt nicht zurück")
		}
		u.Close()
	}
	if _, n, _ := h.Status(); n != 1 {
		t.Error("Peers:", n)
	}
	c.Close()
	<-c.Done()
}

// Ein Dienst ist tot, einer will uns nicht, einer nimmt nur Anfragen an: Es
// klappt trotzdem, solange einer übrig ist.
func TestOneMailboxIsEnough(t *testing.T) {
	t.Setenv("LINKESPUR_LOOP", "1")
	next = 300 * time.Millisecond
	defer func() { next = 4 * time.Second }()
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	no := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "nein", http.StatusForbidden) }))
	defer no.Close()
	good := box()
	defer good.CloseClientConnections()
	inner := box()
	defer inner.CloseClientConnections()
	half := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !strings.HasSuffix(r.URL.Path, "-h") {
			http.Error(w, "zu viel", http.StatusTooManyRequests)
			return
		}
		inner.Config.Handler.ServeHTTP(w, r)
	}))
	defer half.CloseClientConnections()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "hallo") }))
	defer web.Close()
	udp, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer udp.Close()
	port := udp.LocalAddr().(*net.UDPAddr).Port
	for name, list := range map[string][]string{"tot": {dead.URL, no.URL, good.URL}, "halb": {half.URL, good.URL}} {
		Boxes = list
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		code := NewCode()
		h := Serve(ctx, code, port, web.Listener.Addr().(*net.TCPAddr).Port, nil)
		for ready := false; !ready; ready, _, _ = h.Status() {
			time.Sleep(20 * time.Millisecond)
		}
		c, err := Dial(ctx, code)
		if err != nil {
			t.Fatal(name, err)
		}
		c.Close()
		cancel()
	}
	Boxes = []string{dead.URL, no.URL}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	h := Serve(ctx, NewCode(), port, port, nil)
	if _, err := Dial(ctx, NewCode()); err != ErrNoBox {
		t.Error(err)
	}
	if ready, _, problem := h.Status(); ready || problem == "" {
		t.Error(ready, problem)
	}
}

// Die Launcher sind verbunden, auch wenn kein Server läuft. Dann kommt aber
// niemand an das, was sonst auf den Ports lauscht.
func TestLobbyWithoutServer(t *testing.T) {
	t.Setenv("LINKESPUR_LOOP", "1")
	b := box()
	defer b.CloseClientConnections()
	Boxes = []string{b.URL}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "geheim") }))
	defer other.Close()
	port := other.Listener.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	code := NewCode()
	woke := make(chan string, 9)
	Wake(ctx, []string{NewCode(), code}, func(c string) { woke <- c })
	time.Sleep(200 * time.Millisecond)
	spare, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", freePort(t))) // der Client braucht ihn auch für UDP
	if err != nil {
		t.Fatal(err)
	}
	defer spare.Close()
	h := Serve(ctx, code, spare.Addr().(*net.TCPAddr).Port, port, func(ch Kanal) {
		p := make([]byte, 100)
		for {
			n, err := ch.Read(p)
			if err != nil {
				return
			}
			ch.Write(append([]byte("Host hört: "), p[:n]...))
		}
	})
	select {
	case c := <-woke:
		if c != code {
			t.Fatal("falscher Code", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("kein Weckruf")
	}
	c, err := Dial(ctx, code)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ch := <-c.Lobby
	p := make([]byte, 100)
	for _, m := range []string{"da", "bereit"} {
		ch.Write([]byte(m))
		if n, err := ch.Read(p); err != nil || string(p[:n]) != "Host hört: "+m {
			t.Fatal(err, string(p[:n]))
		}
	}
	addr, web, err := c.Open(true)
	if err != nil || addr == "127.0.0.1" {
		t.Fatal(addr, err)
	}
	get := func() string {
		r, err := (&http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 3 * time.Second}).Get(fmt.Sprintf("http://%s:%d/", addr, web))
		if err != nil {
			return ""
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}
	if s := get(); s != "" {
		t.Error("Tür ist offen:", s)
	}
	h.Door(true)
	if s := get(); s != "geheim" {
		t.Error("Tür ist zu:", s)
	}
	c.Shut()
	if l, err := net.Listen("tcp", net.JoinHostPort(addr, strconv.Itoa(web))); err != nil {
		t.Error("Port ist noch belegt:", err)
	} else {
		l.Close()
	}
	if again, _, err := c.Open(true); err != nil || again != addr {
		t.Error("geht nicht wieder auf:", again, err)
	}
}

func TestWrongCode(t *testing.T) {
	k, other := derive(NewCode()), derive(NewCode())
	s := k.seal(message{Type: "offer", From: "x", SDP: "y"})
	if _, ok := other.open(s); ok {
		t.Error("fremder Code kann lesen")
	}
	if m, ok := k.open(s); !ok || m.SDP != "y" {
		t.Error("eigener Code kann nicht lesen")
	}
}
