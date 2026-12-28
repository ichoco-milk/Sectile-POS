// Package arcatest is an ARCA for the tests, which follows the same rules as the real one.
package arcatest

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/pem"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"pos/internal/arca"
)

// Server answers as ARCA does. Its fields can only change between requests.
type Server struct {
	*httptest.Server
	key         *rsa.PrivateKey
	certificate *x509.Certificate

	mu       sync.Mutex
	vouchers map[string]string // The answer of each one that was authorized, by its point of sale, type and number.
	last     map[string]int64
	logins   int
	requests []string

	// failing protects fail apart from mu, because fail may use what mu protects.
	failing sync.Mutex
	fail    func(operation string) *Failure
	// Points are the points of sale that there are.
	Points []int64
}

// Failure is something that goes wrong with a request.
type Failure struct {
	// Drop closes the connection without an answer. With IsLate, that is after doing what was asked.
	Drop   bool
	IsLate bool
	// Fault is the code of a fault of SOAP.
	Fault string
	// Code and Message are those of an error of the service of invoices.
	Code    int64
	Message string
	// Page is an answer that is not of the service.
	Page string
}

// New returns one that ends with the test.
func New(t interface {
	Cleanup(func())
	Fatal(...any)
}) *Server {
	server, err := start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return server
}

// start returns one that has to be closed.
func start() (*Server, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Computadores Test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(10, 0, 0), IsCA: true, BasicConstraintsValid: true,
	}
	made, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return nil, err
	}
	certificate, err := x509.ParseCertificate(made)
	if err != nil {
		return nil, err
	}
	server := &Server{key: key, certificate: certificate, vouchers: map[string]string{}, last: map[string]int64{}, Points: []int64{5}}
	mux := http.NewServeMux()
	mux.HandleFunc("/login", server.login)
	mux.HandleFunc("/invoices", server.invoices)
	server.Server = httptest.NewServer(mux)
	return server, nil
}

// Client returns one that talks to this server.
func (s *Server) Client() *arca.Client { return arca.NewClientOf(s.URL+"/login", s.URL+"/invoices") }

// Issue gives the certificate that a request asks for, as the site of ARCA does.
func (s *Server) Issue(request []byte, until time.Time) ([]byte, error) {
	block, _ := pem.Decode(request)
	if block == nil {
		return nil, errors.New("it is not a request")
	}
	parsed, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return nil, err
	}
	if err := parsed.CheckSignature(); err != nil {
		return nil, err
	}
	// The real one keeps the alias and the CUIT.
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: parsed.Subject.CommonName, SerialNumber: parsed.Subject.SerialNumber},
		NotBefore:    time.Now().Add(-time.Hour), NotAfter: until,
	}
	made, err := x509.CreateCertificate(rand.Reader, template, s.certificate, parsed.PublicKey, s.key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: made}), nil
}

// Logins returns how many tickets it gave.
func (s *Server) Logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

// Requests returns the body of those of an operation.
func (s *Server) Requests(operation string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []string
	for _, request := range s.requests {
		if strings.Contains(request, "<"+operation+" ") {
			list = append(list, request)
		}
	}
	return list
}

// Count returns how many vouchers it authorized.
func (s *Server) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.vouchers)
}

func (s *Server) failure(operation string) *Failure {
	s.failing.Lock()
	fail := s.fail
	s.failing.Unlock()
	if fail == nil {
		return nil
	}
	return fail(operation)
}

// Fail makes the server answer what a function returns, unless that is nil. It gets the name of the operation. Without a function
// all goes well again. The client may still be ending a request, so this can be called at any time.
func (s *Server) Fail(with func(operation string) *Failure) {
	s.failing.Lock()
	defer s.failing.Unlock()
	s.fail = with
}

// answer writes the content, or what goes wrong.
func answer(w http.ResponseWriter, failure *Failure, content func() string) {
	if failure != nil && failure.IsLate {
		content()
	}
	switch {
	case failure == nil:
		write(w, http.StatusOK, content())
	case failure.Drop:
		panic(http.ErrAbortHandler)
	case failure.Fault != "":
		write(w, http.StatusInternalServerError, fault(failure.Fault))
	default:
		w.WriteHeader(http.StatusServiceUnavailable)
		io.WriteString(w, failure.Page)
	}
}

func fault(code string) string {
	return `<soapenv:Fault><faultcode xmlns:ns1="http://xml.apache.org/axis/">ns1:` + code +
		`</faultcode><faultstring>Mensaje de ` + code + `</faultstring></soapenv:Fault>`
}

func write(w http.ResponseWriter, status int, content string) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.WriteHeader(status)
	io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?><soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/"><soapenv:Body>`+
		content+`</soapenv:Body></soapenv:Envelope>`)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	answer(w, s.failure("Login"), func() string {
		message, err := base64.StdEncoding.DecodeString(tag(string(body), "in0"))
		if err != nil {
			return fault("cms.bad.base64")
		}
		content, err := s.verify(message)
		if err != nil {
			return fault("cms.sign.invalid")
		}
		if tag(content, "service") != "wsfe" {
			return fault("wsn.notFound")
		}
		generated, err := time.Parse(time.RFC3339, tag(content, "generationTime"))
		if err != nil || generated.After(time.Now()) || time.Since(generated) > 24*time.Hour {
			return fault("xml.generationTime.invalid")
		}
		s.logins++
		ticket := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><loginTicketResponse version="1.0"><header>`+
			`<expirationTime>%s</expirationTime></header><credentials><token>token-%d</token><sign>sign-%d</sign></credentials></loginTicketResponse>`,
			time.Now().In(arca.Zone).Add(12*time.Hour).Format("2006-01-02T15:04:05.000-07:00"), s.logins, s.logins)
		return `<loginCmsResponse xmlns="http://wsaa.view.sua.dvadac.desein.afip.gov"><loginCmsReturn>` + html.EscapeString(ticket) +
			`</loginCmsReturn></loginCmsResponse>`
	})
}

// verify returns the content of a CMS message if its signature is right.
func (s *Server) verify(message []byte) (string, error) {
	var outer struct {
		Type    asn1.ObjectIdentifier
		Content struct {
			Version int
			Digests asn1.RawValue
			Content struct {
				Type    asn1.ObjectIdentifier
				Content []byte `asn1:"explicit,tag:0"`
			}
			Certificates asn1.RawValue `asn1:"tag:0"`
			Signers      []struct {
				Version     int
				Certificate asn1.RawValue
				Digest      asn1.RawValue
				Attributes  asn1.RawValue `asn1:"tag:0"`
				Algorithm   asn1.RawValue
				Signature   []byte
			} `asn1:"set"`
		} `asn1:"explicit,tag:0"`
	}
	if _, err := asn1.Unmarshal(message, &outer); err != nil {
		return "", err
	}
	certificate, err := x509.ParseCertificate(outer.Content.Certificates.Bytes)
	if err != nil {
		return "", err
	}
	if err := certificate.CheckSignatureFrom(s.certificate); err != nil {
		return "", err
	}
	content := outer.Content.Content.Content
	digest := sha256.Sum256(content)
	signer := outer.Content.Signers[0]
	if !bytes.Contains(signer.Attributes.Bytes, digest[:]) {
		return "", errors.New("the digest is not that of the content")
	}
	signed := sha256.Sum256(append([]byte{0x31}, signer.Attributes.FullBytes[1:]...))
	return string(content), rsa.VerifyPKCS1v15(certificate.PublicKey.(*rsa.PublicKey), crypto.SHA256, signed[:], signer.Signature)
}

func (s *Server) invoices(w http.ResponseWriter, r *http.Request) {
	content, _ := io.ReadAll(r.Body)
	body := string(content)
	operation := strings.TrimPrefix(strings.Trim(r.Header.Get("SOAPAction"), `"`), "http://ar.gov.afip.dif.FEV1/")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, body)
	failure := s.failure(operation)
	if failure != nil && failure.Code != 0 {
		write(w, http.StatusOK, result(operation, errorOf(failure.Code, failure.Message)))
		return
	}
	answer(w, failure, func() string { return result(operation, s.do(operation, body)) })
}

func result(operation, content string) string {
	return fmt.Sprintf(`<%[1]sResponse xmlns="http://ar.gov.afip.dif.FEV1/"><%[1]sResult>%[2]s</%[1]sResult></%[1]sResponse>`, operation, content)
}

func errorOf(code int64, message string) string {
	return fmt.Sprintf(`<Errors><Err><Code>%d</Code><Msg>%s</Msg></Err></Errors>`, code, html.EscapeString(message))
}

func (s *Server) do(operation, body string) string {
	if operation == "FEDummy" {
		return `<AppServer>OK</AppServer><DbServer>OK</DbServer><AuthServer>OK</AuthServer>`
	}
	if !strings.HasPrefix(tag(body, "Token"), "token-") {
		return errorOf(600, "ValidacionDeToken: Error al verificar hash")
	}
	series := tag(body, "PtoVta") + "/" + tag(body, "CbteTipo")
	switch operation {
	case "FECompUltimoAutorizado":
		return fmt.Sprintf(`<PtoVta>%s</PtoVta><CbteTipo>%s</CbteTipo><CbteNro>%d</CbteNro>`, tag(body, "PtoVta"), tag(body, "CbteTipo"), s.last[series])
	case "FECompConsultar":
		voucher, isThere := s.vouchers[series+"/"+tag(body, "CbteNro")]
		if !isThere {
			return errorOf(602, "No existen datos en nuestros registros para los parametros ingresados.")
		}
		return "<ResultGet>" + voucher + "</ResultGet>"
	case "FEParamGetPtosVenta":
		var points strings.Builder
		for _, point := range s.Points {
			fmt.Fprintf(&points, `<PtoVenta><Nro>%d</Nro><EmisionTipo>CAE</EmisionTipo><Bloqueado>N</Bloqueado><FchBaja>NULL</FchBaja></PtoVenta>`, point)
		}
		return "<ResultGet>" + points.String() + "</ResultGet>"
	case "FECAESolicitar":
		return s.authorize(series, body)
	}
	return errorOf(500, "Error interno de aplicación")
}

// authorize checks what the manual says.
func (s *Server) authorize(series, body string) string {
	number, _ := strconv.ParseInt(tag(body, "CbteDesde"), 10, 64)
	if problem := s.check(series, number, body); problem != "" {
		code, message, _ := strings.Cut(problem, " ")
		return fmt.Sprintf(`<FeDetResp><FECAEDetResponse><Resultado>R</Resultado><Observaciones><Obs><Code>%s</Code><Msg>%s</Msg></Obs></Observaciones>`+
			`<CAE></CAE><CAEFchVto></CAEFchVto></FECAEDetResponse></FeDetResp>`, code, message)
	}
	s.last[series] = number
	cae := fmt.Sprintf("7%013d", len(s.vouchers)+1)
	due := time.Now().In(arca.Zone).AddDate(0, 0, 10).Format("20060102")
	copied := ""
	for _, name := range []string{"DocTipo", "DocNro", "CbteFch", "ImpTotal"} {
		copied += "<" + name + ">" + tag(body, name) + "</" + name + ">"
	}
	s.vouchers[fmt.Sprintf("%s/%d", series, number)] = copied + "<Resultado>A</Resultado><CodAutorizacion>" + cae +
		"</CodAutorizacion><EmisionTipo>CAE</EmisionTipo><FchVto>" + due + "</FchVto>"
	return `<FeCabResp><Resultado>A</Resultado></FeCabResp><FeDetResp><FECAEDetResponse><Resultado>A</Resultado><CAE>` + cae +
		`</CAE><CAEFchVto>` + due + `</CAEFchVto></FECAEDetResponse></FeDetResp>`
}

func (s *Server) check(series string, number int64, body string) string {
	cents := func(name string) int64 { return toCents(tag(body, name)) }
	kind := tag(body, "CbteTipo")
	isC := kind == "11" || kind == "13"
	var base, tax int64
	for _, rate := range regexp.MustCompile(`<AlicIva>.*?</AlicIva>`).FindAllString(body, -1) {
		net, amount := toCents(tag(rate, "BaseImp")), toCents(tag(rate, "Importe"))
		percent := map[string]int64{"3": 0, "9": 250, "8": 500, "4": 1050, "5": 2100, "6": 2700}[tag(rate, "Id")]
		if difference := amount - net*percent/10_000; difference < -1 || difference > 1 {
			return "10051 Los importes informados en AlicIVA no se corresponden con los porcentajes."
		}
		base, tax = base+net, tax+amount
	}
	switch {
	case number != s.last[series]+1:
		return "10016 El numero o fecha del comprobante no se corresponde con el proximo a autorizar."
	case cents("ImpTotal") != cents("ImpNeto")+cents("ImpOpEx")+cents("ImpIVA"):
		return "10048 El campo ImpTotal no se corresponde con la suma."
	case isC && strings.Contains(body, "<Iva>"):
		return "10071 Para comprobantes tipo C el objeto IVA no debe informarse."
	case !isC && (base != cents("ImpNeto") || tax != cents("ImpIVA")):
		return "10061 La suma de los campos BaseImp en AlicIva debe ser igual a ImpNeto."
	case (kind == "1" || kind == "3") && tag(body, "DocTipo") != "80":
		return "10013 Para comprobantes clase A el campo DocTipo debe ser igual a 80 (CUIT)."
	case tag(body, "DocTipo") == "99" && tag(body, "DocNro") != "0":
		return "10015 Si DocTipo es 99, DocNro debe ser 0."
	case tag(body, "CondicionIVAReceptorId") == "":
		return "10242 El campo CondicionIVAReceptorId es obligatorio."
	case (kind == "3" || kind == "8" || kind == "13") && !strings.Contains(body, "<CbtesAsoc>"):
		return "10197 Si el comprobante es una nota de credito, debe informar CbtesAsoc."
	}
	return ""
}

func toCents(text string) int64 {
	cents, _ := strconv.ParseInt(strings.ReplaceAll(text, ".", ""), 10, 64)
	return cents
}

// tag returns the text of the first element with that name.
func tag(content, name string) string {
	decoder := xml.NewDecoder(strings.NewReader(content))
	for {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == name {
			var text string
			decoder.DecodeElement(&text, &start)
			return text
		}
	}
}
