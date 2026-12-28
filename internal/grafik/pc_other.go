//go:build !windows

package grafik

import (
	"encoding/json"
	"os"
)

func hardware() (p PC) {
	json.Unmarshal([]byte(os.Getenv("LINKESPUR_PC")), &p)
	return p
}
