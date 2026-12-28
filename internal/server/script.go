package server

import _ "embed"

//go:embed punkte.lua
var punkte []byte

//go:embed helfer.lua
var helfer []byte

//go:embed spiele.lua
var spiele []byte

// Zusatz für den Server, Quelltext daneben in Verkehr.cs.
//
//go:embed verkehr/LinkeSpurVerkehr.dll
var verkehr []byte
