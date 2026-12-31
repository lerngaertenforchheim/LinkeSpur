// Package grafiktest baut für Tests Windows-Dateien mit einer Unterschrift.
package grafiktest

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/binary"
	"math/big"
	"os"
	"time"
)

type certID struct {
	Issuer asn1.RawValue
	Serial *big.Int
}

// DLL legt eine leere Windows-Datei an, die von der Firma signer unterschrieben
// aussieht. Weitere Firmen liegen nur im Beutel mit den Zertifikaten.
func DLL(path, signer string, bag ...string) error {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	var certs []byte
	var id certID
	for n, org := range append([]string{signer}, bag...) {
		c := &x509.Certificate{SerialNumber: big.NewInt(int64(n + 1)), Subject: pkix.Name{Organization: []string{org}, CommonName: org},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, c, c, &key.PublicKey, key)
		if err != nil {
			return err
		}
		if n == 0 {
			own, err := x509.ParseCertificate(der)
			if err != nil {
				return err
			}
			id = certID{asn1.RawValue{FullBytes: own.RawIssuer}, own.SerialNumber}
		}
		certs = append(certs, der...)
	}
	type signerInfo struct {
		Version int
		ID      certID
	}
	signed, err := asn1.Marshal(struct {
		Version      int
		Digests      []int `asn1:"set"`
		Content      []int
		Certificates asn1.RawValue
		Signers      []signerInfo `asn1:"set"`
	}{1, []int{}, []int{}, asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: certs}, []signerInfo{{1, id}}})
	if signer == "" { // gar keine Unterschrift
		signed = nil
	}
	if err != nil {
		return err
	}
	pkcs, err := asn1.Marshal(struct {
		Type    asn1.ObjectIdentifier
		Content asn1.RawValue
	}{asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}, asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: signed}})
	if err != nil {
		return err
	}
	// Das Mindeste, was Windows-Dateien ausmacht: MZ, PE, ein Kopf mit 16 Verzeichnissen.
	const at = 0x40 + 4 + 20 + 240
	var b bytes.Buffer
	le := func(v ...any) {
		for _, x := range v {
			binary.Write(&b, binary.LittleEndian, x)
		}
	}
	b.WriteString("MZ")
	b.Write(make([]byte, 0x3c-2))
	le(uint32(0x40))
	b.WriteString("PE\x00\x00")
	le(uint16(0x8664), uint16(0), uint32(0), uint32(0), uint32(0), uint16(240), uint16(0x2022))
	opt := make([]byte, 240)
	binary.LittleEndian.PutUint16(opt, 0x20b)
	binary.LittleEndian.PutUint32(opt[108:], 16)
	if signed != nil {
		binary.LittleEndian.PutUint32(opt[112+4*8:], at)
		binary.LittleEndian.PutUint32(opt[112+4*8+4:], uint32(8+len(pkcs)))
	}
	b.Write(opt)
	if signed != nil {
		le(uint32(8+len(pkcs)), uint16(0x200), uint16(2))
		b.Write(pkcs)
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}
