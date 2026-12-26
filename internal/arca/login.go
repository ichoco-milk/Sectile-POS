package arca

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	keyBits = 2048
	// service is the name of WSFEv1 for WSAA.
	service = "wsfe"
	// clockMargin is how far the clock of this PC can be from that of ARCA.
	clockMargin = 5 * time.Minute
	// ticketLife is what this app asks for, which is what ARCA gives.
	ticketLife = 12 * time.Hour
)

var oidSerialNumber = asn1.ObjectIdentifier{2, 5, 4, 5}

// ErrNotCertificate means that a file is not a certificate of ARCA.
var ErrNotCertificate = errors.New("it is not a certificate")

// Credentials are what proves to ARCA who asks.
type Credentials struct {
	Key         *rsa.PrivateKey
	Certificate *x509.Certificate
}

// Ticket is a permission of ARCA for some hours. Whoever has it can invoice.
type Ticket struct {
	Token     string    `json:"token"`
	Sign      string    `json:"sign"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// IsValid leaves time for a request to arrive.
func (t Ticket) IsValid(now time.Time) bool {
	return t.Token != "" && now.Add(clockMargin).Before(t.ExpiresAt)
}

// NewKey returns one for a certificate.
func NewKey() (*rsa.PrivateKey, error) { return rsa.GenerateKey(rand.Reader, keyBits) }

// NewCertificateRequest returns the file that ARCA asks for to make a certificate, which has nothing secret.
func NewCertificateRequest(key *rsa.PrivateKey, cuit, company, alias string) ([]byte, error) {
	// ARCA reads the CUIT from the serial number, with exactly one space.
	subject := pkix.Name{ExtraNames: []pkix.AttributeTypeAndValue{
		{Type: asn1.ObjectIdentifier{2, 5, 4, 6}, Value: "AR"},
		{Type: asn1.ObjectIdentifier{2, 5, 4, 10}, Value: company},
		{Type: asn1.ObjectIdentifier{2, 5, 4, 3}, Value: alias},
		{Type: oidSerialNumber, Value: "CUIT " + cuit},
	}}
	request, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: subject, SignatureAlgorithm: x509.SHA256WithRSA,
	}, key)
	if err != nil {
		return nil, fmt.Errorf("make the request of a certificate: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: request}), nil
}

// ParseCertificate reads the file that ARCA gives. It returns ErrNotCertificate if it is something else.
func ParseCertificate(file []byte) (*x509.Certificate, error) {
	content := file
	if block, _ := pem.Decode(file); block != nil {
		content = block.Bytes
	}
	certificate, err := x509.ParseCertificate(content)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotCertificate, err)
	}
	return certificate, nil
}

// IsFor tells whether a certificate is that of a key.
func IsFor(certificate *x509.Certificate, key *rsa.PrivateKey) bool {
	return key.PublicKey.Equal(certificate.PublicKey)
}

var cuitInSubject = regexp.MustCompile(`^CUIT (\d{11})$`)

// CUITOf returns the one that a certificate was made for, or nothing if it does not say.
func CUITOf(certificate *x509.Certificate) string {
	if match := cuitInSubject.FindStringSubmatch(certificate.Subject.SerialNumber); match != nil {
		return match[1]
	}
	return ""
}

type loginRequest struct {
	XMLName    xml.Name `xml:"loginTicketRequest"`
	Version    string   `xml:"version,attr"`
	UniqueID   int64    `xml:"header>uniqueId"`
	Generated  string   `xml:"header>generationTime"`
	Expiration string   `xml:"header>expirationTime"`
	Service    string   `xml:"service"`
}

type loginCMS struct {
	XMLName xml.Name `xml:"http://wsaa.view.sua.dvadac.desein.afip.gov loginCms"`
	CMS     string   `xml:"in0"`
}

type loginCMSResponse struct {
	// Return is another document, as a text.
	Return string `xml:"loginCmsReturn"`
}

type loginResponse struct {
	Expiration string `xml:"header>expirationTime"`
	Token      string `xml:"credentials>token"`
	Sign       string `xml:"credentials>sign"`
}

// Login asks for a ticket. It has to be kept: until it expires, ARCA does not give another one to the same certificate.
func (c *Client) Login(ctx context.Context, credentials Credentials) (Ticket, error) {
	now := time.Now().In(Zone)
	if now.After(credentials.Certificate.NotAfter) {
		return Ticket{}, &Error{Reason: ReasonCertificate, Code: "cms.cert.expired"}
	}
	content, err := xml.Marshal(loginRequest{
		Version:    "1.0",
		UniqueID:   now.Unix() & 0xffffffff,
		Generated:  now.Add(-clockMargin).Format(time.RFC3339),
		Expiration: now.Add(ticketLife).Format(time.RFC3339),
		Service:    service,
	})
	if err != nil {
		return Ticket{}, fmt.Errorf("encode the login: %w", err)
	}
	message, err := sign(append([]byte(xml.Header), content...), credentials.Key, credentials.Certificate, now)
	if err != nil {
		return Ticket{}, err
	}
	var answer loginCMSResponse
	if err := c.call(ctx, c.loginURL, "", loginCMS{CMS: base64.StdEncoding.EncodeToString(message)}, &answer); err != nil {
		return Ticket{}, fmt.Errorf("log in: %w", err)
	}
	var read loginResponse
	if err := xml.Unmarshal([]byte(strings.TrimSpace(answer.Return)), &read); err != nil {
		return Ticket{}, fmt.Errorf("log in: %w", &Error{Reason: ReasonUnavailable, Code: "ticket", cause: err})
	}
	expiresAt, err := time.Parse(time.RFC3339, read.Expiration)
	if err != nil || read.Token == "" || read.Sign == "" {
		return Ticket{}, fmt.Errorf("log in: %w", &Error{Reason: ReasonUnavailable, Code: "ticket", cause: err})
	}
	return Ticket{Token: read.Token, Sign: read.Sign, ExpiresAt: expiresAt}, nil
}
