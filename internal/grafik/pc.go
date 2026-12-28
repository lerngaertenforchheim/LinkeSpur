package grafik

import (
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// PC beschreibt den Rechner, soweit es für die Grafik zählt.
type PC struct {
	GPU   string `json:"gpu"`
	VRAM  int    `json:"vram"` // MB
	CPU   string `json:"cpu"`
	Cores int    `json:"cores"` // Threads
	RAM   int    `json:"ram"`   // GB
}

var rechner = sync.OnceValue(func() PC {
	p := hardware()
	p.GPU, p.CPU = kurz(p.GPU), kurz(p.CPU)
	if p.Cores == 0 {
		p.Cores = runtime.NumCPU()
	}
	return p
})

// Rechner schaut einmal nach und merkt es sich.
func Rechner() PC { return rechner() }

var ballast = regexp.MustCompile(`(?i)\((?:R|TM|C)\)|\bCPU\b|@.*$|\b(?:\d+-Core|Processor|with Radeon.*)\b|^NVIDIA `)

func kurz(s string) string {
	return strings.Join(strings.Fields(ballast.ReplaceAllString(s, " ")), " ")
}

var bordkarte = regexp.MustCompile(`(?i)\b(?:UHD|HD) Graphics\b|\bIris\b|^(?:AMD )?Radeon Graphics$|\bVega \d+ Graphics\b|^AMD Radeon Vega|Basic (?:Display|Render)`)

// Passt schlägt die Stufe vor, mit der dieser Rechner im Verkehr gut läuft.
func (p PC) Passt() string {
	switch {
	case p.GPU == "":
		return "schnell"
	case bordkarte.MatchString(p.GPU) || p.VRAM > 0 && p.VRAM < 3000 || p.Cores < 5:
		return "sparsam"
	case p.VRAM >= 7600 && p.Cores >= 12 && p.RAM >= 15:
		return "schoen"
	}
	return "schnell"
}
