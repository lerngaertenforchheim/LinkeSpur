package ports

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestCheckAndFree(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	own := l.Addr().(*net.TCPAddr).Port
	defer l.Close()
	s := Check(own)
	if s.Free || len(s.Owners) != 1 || !s.Owners[0].Self || s.Owners[0].PID != os.Getpid() {
		t.Fatalf("%+v", s)
	}
	if Free(own, os.Getpid()) == nil {
		t.Fatal("der Launcher darf sich nicht selbst beenden")
	}
	if n := Next(own, own+1); n <= own+1 || !Check(n).Free {
		t.Fatal(n)
	}

	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 fehlt")
	}
	port := Next(own + 100)
	cmd := exec.Command(py, "-c", `import socket,sys,time
a=socket.socket(); a.setsockopt(socket.SOL_SOCKET,socket.SO_REUSEADDR,1); a.bind(("0.0.0.0",int(sys.argv[1]))); a.listen()
b=socket.socket(socket.AF_INET,socket.SOCK_DGRAM); b.bind(("0.0.0.0",int(sys.argv[1]))); time.sleep(60)`, strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go cmd.Wait()
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); { // Python braucht unter Windows manchmal lange
		if s = Check(port); len(s.Owners) == 1 && s.Owners[0].Proto == "TCP und UDP" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(s.Owners) != 1 || s.Owners[0].PID != cmd.Process.Pid || s.Owners[0].Proto != "TCP und UDP" || s.Owners[0].Self {
		t.Fatalf("%+v", s)
	}
	if Free(own, cmd.Process.Pid) == nil {
		t.Fatal("fremder Port: darf nichts beenden")
	}
	if err := Free(port, cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if !Check(port).Free {
		t.Fatal("Port ist noch belegt")
	}
}

func TestHeldByWindows(t *testing.T) {
	list := "\r\nProtokoll tcp Portausschlussbereiche\r\n\r\nStartport   Endport      \r\n----------  --------      \r\n      5357        5357      \r\n      9580        9679      \r\n      9700        9709     *\r\n\r\n* - Verwaltete Portausschlüsse.\r\n\r\n"
	for port, want := range map[int]bool{5357: true, 9579: false, 9580: true, 9600: true, 9679: true, 9680: false, 9700: false, 9705: false} {
		if held(list, port) != want {
			t.Error(port, !want)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("fragt das echte Windows")
	}
	f := filepath.Join(t.TempDir(), "netsh")
	if err := os.WriteFile(f, []byte("  41900   41910\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LINKESPUR_NETSH_UDP", f)
	if s := Check(41905); s.Free || s.Held != "UDP" || len(s.Owners) != 0 {
		t.Fatalf("%+v", s)
	}
	if n := Next(41901); n <= 41910 {
		t.Fatal(n)
	}
}
