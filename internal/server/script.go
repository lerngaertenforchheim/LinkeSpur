package server

import _ "embed"

//go:embed punkte.lua
var punkte []byte

//go:embed helfer.lua
var helfer []byte

//go:embed spiele.lua
var spiele []byte

//go:embed radar.lua
var radar []byte

//go:embed kurven.lua
var kurven []byte

//go:embed rennen.lua
var rennen []byte

//go:embed regen.lua
var regen []byte

// Zusatz für den Server, Quelltext daneben in Verkehr.cs.
//
//go:embed verkehr/LinkeSpurVerkehr.dll
var verkehr []byte
