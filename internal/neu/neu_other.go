//go:build !windows

package neu

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
)

func warten(pid int, limit time.Duration) bool {
	for end := time.Now().Add(limit); syscall.Kill(pid, 0) == nil; time.Sleep(50 * time.Millisecond) {
		// Wen niemand abholt, der steht noch in der Liste, ist aber schon zu.
		raw, _ := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if s := string(raw); strings.HasPrefix(s[strings.LastIndex(s, ")")+1:], " Z") {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
	return true
}

func melden(string) func() { return func() {} }
func gemeldet(string) bool { return false }
func imTemp(string) bool   { return os.Getenv("LINKESPUR_ZIP") != "" } // für Tests
