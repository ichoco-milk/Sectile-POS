package arca

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"fmt"
	"time"
)

var (
	oidData          = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 1}
	oidSignedData    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidContentType   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 3}
	oidMessageDigest = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 4}
	oidSigningTime   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 5}
	oidRSA           = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1}
	oidSHA256        = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
)

// These are the structures of RFC 5652, with only what ARCA needs.
type contentInfo struct {
	Type    asn1.ObjectIdentifier
	Content any `asn1:"explicit,tag:0"`
}

type signedData struct {
	Version          int
	DigestAlgorithms []pkix.AlgorithmIdentifier `asn1:"set"`
	Content          contentInfo
	Certificates     asn1.RawValue
	Signers          []signerInfo `asn1:"set"`
}

type signerInfo struct {
	Version            int
	Certificate        issuerAndSerial
	DigestAlgorithm    pkix.AlgorithmIdentifier
	Attributes         asn1.RawValue
	SignatureAlgorithm pkix.AlgorithmIdentifier
	Signature          []byte
}

type issuerAndSerial struct {
	Issuer asn1.RawValue
	Serial asn1.RawValue
}

type attribute struct {
	Type   asn1.ObjectIdentifier
	Values []any `asn1:"set"`
}

// sign returns a CMS message with the content, its signature and the certificate, as "openssl cms -sign -nodetach" does.
func sign(content []byte, key *rsa.PrivateKey, certificate *x509.Certificate, now time.Time) ([]byte, error) {
	digest := sha256.Sum256(content)
	attributes, err := asn1.MarshalWithParams([]attribute{
		{oidContentType, []any{oidData}},
		{oidMessageDigest, []any{digest[:]}},
		{oidSigningTime, []any{now.UTC()}},
	}, "set")
	if err != nil {
		return nil, fmt.Errorf("encode what is signed: %w", err)
	}
	signed := sha256.Sum256(attributes)
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, signed[:])
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	// They are signed as a set, and go with the tag 0 of the message.
	var tagged asn1.RawValue
	if _, err := asn1.Unmarshal(attributes, &tagged); err != nil {
		return nil, fmt.Errorf("encode what is signed: %w", err)
	}
	tagged = asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: tagged.Bytes}
	serial, err := asn1.Marshal(certificate.SerialNumber)
	if err != nil {
		return nil, fmt.Errorf("encode the serial number of the certificate: %w", err)
	}

	withSHA256 := pkix.AlgorithmIdentifier{Algorithm: oidSHA256, Parameters: asn1.NullRawValue}
	message, err := asn1.Marshal(contentInfo{oidSignedData, signedData{
		Version:          1,
		DigestAlgorithms: []pkix.AlgorithmIdentifier{withSHA256},
		Content:          contentInfo{oidData, content},
		Certificates:     asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: certificate.Raw},
		Signers: []signerInfo{{
			Version:            1,
			Certificate:        issuerAndSerial{asn1.RawValue{FullBytes: certificate.RawIssuer}, asn1.RawValue{FullBytes: serial}},
			DigestAlgorithm:    withSHA256,
			Attributes:         tagged,
			SignatureAlgorithm: pkix.AlgorithmIdentifier{Algorithm: oidRSA, Parameters: asn1.NullRawValue},
			Signature:          signature,
		}},
	}})
	if err != nil {
		return nil, fmt.Errorf("encode the signed message: %w", err)
	}
	return message, nil
}
