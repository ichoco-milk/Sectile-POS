// Package arca asks ARCA, the tax agency of Argentina, to authorize invoices. It uses nothing but the standard library: who
// writes this code sees the key that invoices for the shop.
//
// ARCA has two services. The first one, WSAA, gives a ticket for some hours to whoever signs a request with the key of a
// certificate. The second one, WSFEv1, authorizes each invoice with that ticket, and answers with its CAE.
package arca

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// timeout is long because ARCA is slow at the end of each month.
	timeout = 40 * time.Second
	// maxAnswerBytes is far more than what any answer needs.
	maxAnswerBytes = 4 << 20
)

// Those of ARCA. They are variables so that a developer can build the app against another server.
var (
	testLoginURL          = "https://wsaahomo.afip.gov.ar/ws/services/LoginCms"
	testInvoicesURL       = "https://wswhomo.afip.gov.ar/wsfev1/service.asmx"
	productionLoginURL    = "https://wsaa.afip.gov.ar/ws/services/LoginCms"
	productionInvoicesURL = "https://servicios1.afip.gov.ar/wsfev1/service.asmx"
)

// Zone is the time of Argentina, which has no summer time. The PC may have another one.
var Zone = time.FixedZone("ART", -3*60*60)

// Reason is why ARCA did not do something.
type Reason string

const (
	// ReasonOffline means that there was no answer. ARCA may have done it anyway.
	ReasonOffline Reason = "offline"
	// ReasonUnavailable means that ARCA answered that it cannot now.
	ReasonUnavailable Reason = "unavailable"
	// ReasonClock means that the time of this PC is wrong.
	ReasonClock Reason = "clock"
	// ReasonCertificate means that ARCA does not accept the certificate: it expired, or is for the other environment.
	ReasonCertificate Reason = "certificate"
	// ReasonNotLinked means that nobody gave the certificate permission to invoice for the CUIT.
	ReasonNotLinked Reason = "not_linked"
	// ReasonLoggedIn means that ARCA already gave a ticket that is still valid, and does not give another one.
	ReasonLoggedIn Reason = "logged_in"
	// ReasonTicket means that ARCA does not accept the ticket.
	ReasonTicket Reason = "ticket"
	// ReasonRefused is any other one. The message says which.
	ReasonRefused Reason = "refused"
)

// Error is why ARCA did not do something.
type Error struct {
	Reason Reason
	// Code and Message are those of ARCA, whose messages are in Spanish.
	Code    string
	Message string
	cause   error
}

func (e *Error) Error() string {
	text := "ARCA: " + string(e.Reason)
	if e.Code != "" {
		text += " (" + e.Code + ")"
	}
	if e.Message != "" {
		text += ": " + e.Message
	}
	if e.cause != nil {
		text += ": " + e.cause.Error()
	}
	return text
}

func (e *Error) Unwrap() error { return e.cause }

// ReasonOf returns that of an error, or an empty one if it does not come from ARCA.
func ReasonOf(err error) Reason {
	if problem, ok := errors.AsType[*Error](err); ok {
		return problem.Reason
	}
	return ""
}

// Client talks to one of the two environments of ARCA. What is invoiced in the one for tests is worth nothing.
type Client struct {
	http        *http.Client
	loginURL    string
	invoicesURL string
}

// NewClient returns that of an environment.
func NewClient(isTest bool) *Client {
	if isTest {
		return NewClientOf(testLoginURL, testInvoicesURL)
	}
	return NewClientOf(productionLoginURL, productionInvoicesURL)
}

// NewClientOf returns one for the services that are at those addresses.
func NewClientOf(loginURL, invoicesURL string) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, CipherSuites: cipherSuites()}
	return &Client{http: &http.Client{Transport: transport, Timeout: timeout}, loginURL: loginURL, invoicesURL: invoicesURL}
}

// cipherSuites are those that Go uses, and two more that it no longer offers by itself. The servers of ARCA are old, and
// without a common one there is no connection at all. Go still prefers the others.
func cipherSuites() []uint16 {
	var list []uint16
	for _, suite := range tls.CipherSuites() {
		list = append(list, suite.ID)
	}
	return append(list, tls.TLS_RSA_WITH_AES_128_GCM_SHA256, tls.TLS_RSA_WITH_AES_256_GCM_SHA384)
}

// envelope is a message of SOAP. Its names have no namespace when it is read, because ARCA writes that of its services in
// more than one way.
type envelope struct {
	Body struct {
		Content []byte `xml:",innerxml"`
		Fault   *struct {
			Code    string `xml:"faultcode"`
			Message string `xml:"faultstring"`
		} `xml:"Fault"`
	} `xml:"Body"`
}

// call sends a message and reads the answer into target.
func (c *Client) call(ctx context.Context, url, action string, message, target any) error {
	content, err := xml.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode the message for ARCA: %w", err)
	}
	var body bytes.Buffer
	body.WriteString(xml.Header + `<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/"><soapenv:Body>`)
	body.Write(content)
	body.WriteString(`</soapenv:Body></soapenv:Envelope>`)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return fmt.Errorf("prepare the message for ARCA: %w", err)
	}
	request.Header.Set("Content-Type", "text/xml; charset=utf-8")
	request.Header.Set("SOAPAction", `"`+action+`"`)
	response, err := c.http.Do(request)
	if err != nil {
		return &Error{Reason: ReasonOffline, cause: err}
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	if err != nil {
		return &Error{Reason: ReasonOffline, cause: err}
	}

	var read envelope
	if err := xml.Unmarshal(answer, &read); err != nil {
		// A page of HTML, for example, when the service is down.
		return &Error{Reason: ReasonUnavailable, Code: response.Status, cause: err}
	}
	if fault := read.Body.Fault; fault != nil {
		_, code, hasPrefix := strings.Cut(fault.Code, ":")
		if !hasPrefix {
			code = fault.Code
		}
		return &Error{Reason: reasonOfFault(code), Code: code, Message: strings.TrimSpace(fault.Message)}
	}
	if response.StatusCode != http.StatusOK {
		return &Error{Reason: ReasonUnavailable, Code: response.Status}
	}
	if err := xml.Unmarshal(read.Body.Content, target); err != nil {
		return &Error{Reason: ReasonUnavailable, Code: "answer", cause: err}
	}
	return nil
}

// reasonOfFault is for the faults, which are almost always of the login.
func reasonOfFault(code string) Reason {
	switch {
	case code == "coe.alreadyAuthenticated":
		return ReasonLoggedIn
	case code == "coe.notAuthorized":
		return ReasonNotLinked
	case strings.HasPrefix(code, "cms.cert."), strings.HasPrefix(code, "cms.sign."):
		return ReasonCertificate
	case strings.HasPrefix(code, "xml.generationTime."), strings.HasPrefix(code, "xml.expirationTime."):
		return ReasonClock
	case strings.HasPrefix(code, "xml."), strings.HasPrefix(code, "cms."), strings.HasPrefix(code, "coe."), strings.HasPrefix(code, "wsn.notFound"):
		return ReasonRefused
	default:
		return ReasonUnavailable
	}
}
