package grafik

// NVIDIAs Dateien sind signiert. Hier wird nachgesehen, wer unterschrieben
// hat. Ob die Unterschrift noch zur Datei passt, prüft Windows (unversehrt).

import (
	"bytes"
	"crypto/x509"
	"debug/pe"
	"encoding/asn1"
	"encoding/binary"
	"math/big"
	"os"
	"slices"
)

// Tests setzen hier ihre eigene Prüfung ein: Eine nachgemachte Unterschrift
// nimmt Windows nie an.
var unversehrt = signaturPasst

// Original sagt, ob die Datei unverändert von NVIDIA kommt.
func Original(p string) bool {
	return slices.Contains(unterzeichner(p), "NVIDIA Corporation") && unversehrt(p)
}

// unterzeichner nennt die Firma, die eine Windows-Datei signiert hat, leer
// wenn niemand.
func unterzeichner(p string) []string {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	x, err := pe.NewFile(f)
	if err != nil {
		return nil
	}
	var dir pe.DataDirectory // die vierte nennt die Unterschrift
	switch h := x.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		dir = h.DataDirectory[4]
	case *pe.OptionalHeader32:
		dir = h.DataDirectory[4]
	}
	if dir.Size < 8 || dir.Size > 1<<20 {
		return nil
	}
	raw := make([]byte, dir.Size)
	if _, err := f.ReadAt(raw, int64(dir.VirtualAddress)); err != nil { // hier ist es eine Stelle in der Datei
		return nil
	}
	n := binary.LittleEndian.Uint32(raw)
	if n < 8 || int64(n) > int64(len(raw)) || binary.LittleEndian.Uint16(raw[6:]) != 2 { // 2: PKCS #7
		return nil
	}
	var outer struct {
		Type    asn1.ObjectIdentifier
		Content asn1.RawValue `asn1:"explicit,tag:0"`
	}
	if _, err := asn1.Unmarshal(raw[8:n], &outer); err != nil {
		return nil
	}
	var signed struct {
		Version      int
		Digests      asn1.RawValue
		Content      asn1.RawValue
		Certificates struct{ Raw asn1.RawContent } `asn1:"optional,tag:0"`
		CRLs         struct{ Raw asn1.RawContent } `asn1:"optional,tag:1"`
		Signers      []struct {
			Version int
			ID      struct {
				Issuer asn1.RawValue
				Serial *big.Int
			}
		} `asn1:"set"`
	}
	var bag asn1.RawValue
	if _, err := asn1.Unmarshal(outer.Content.Bytes, &signed); err != nil || len(signed.Signers) == 0 {
		return nil
	}
	if _, err := asn1.Unmarshal(signed.Certificates.Raw, &bag); err != nil {
		return nil
	}
	// Im Beutel liegt die ganze Kette. Es zählt nur das Zertifikat, mit dem
	// wirklich unterschrieben wurde.
	id := signed.Signers[0].ID
	for rest := bag.Bytes; len(rest) > 0; {
		var one asn1.RawValue
		if rest, err = asn1.Unmarshal(rest, &one); err != nil {
			return nil
		}
		c, err := x509.ParseCertificate(one.FullBytes)
		if err == nil && id.Serial != nil && c.SerialNumber.Cmp(id.Serial) == 0 && bytes.Equal(c.RawIssuer, id.Issuer.FullBytes) {
			return c.Subject.Organization
		}
	}
	return nil
}
