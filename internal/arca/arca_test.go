package arca_test

import (
	"encoding/pem"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"pos/internal/arca"
	"pos/internal/arca/arcatest"
)

const cuit = "20123456786"

func credentials(t *testing.T, server *arcatest.Server) arca.Credentials {
	t.Helper()
	key, err := arca.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	request, err := arca.NewCertificateRequest(key, cuit, "Kiosco Ñandú", "pos")
	if err != nil {
		t.Fatal(err)
	}
	file, err := server.Issue(request, time.Now().AddDate(2, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := arca.ParseCertificate(file)
	if err != nil {
		t.Fatal(err)
	}
	return arca.Credentials{Key: key, Certificate: certificate}
}

func access(t *testing.T, server *arcatest.Server) arca.Access {
	t.Helper()
	ticket, err := server.Client().Login(t.Context(), credentials(t, server))
	if err != nil {
		t.Fatal(err)
	}
	return arca.Access{Ticket: ticket, CUIT: cuit}
}

func newVoucher(number int64) arca.Voucher {
	return arca.Voucher{
		PointOfSale: 5, Type: arca.InvoiceB, Number: number, Day: time.Now().In(arca.Zone).Format(time.DateOnly),
		DocType: arca.DocNone, Condition: arca.ConditionFinalConsumer,
		TotalCents: 12_105, NetCents: 10_004, VAT: []arca.VAT{{BasisPoints: 2_100, NetCents: 10_004, Cents: 2_101}},
	}
}

func TestTheCertificateIsThatOfTheRequest(t *testing.T) {
	server := arcatest.New(t)
	mine, other := credentials(t, server), credentials(t, server)
	if !arca.IsFor(mine.Certificate, mine.Key) || arca.IsFor(mine.Certificate, other.Key) {
		t.Error("a certificate has to be only for the key of its request")
	}
	if got := arca.CUITOf(mine.Certificate); got != cuit {
		t.Errorf("got the CUIT %q, want %q", got, cuit)
	}
	// The site of ARCA gives it as a text, but some people convert it.
	if _, err := arca.ParseCertificate(mine.Certificate.Raw); err != nil {
		t.Error(err)
	}
	if _, err := arca.ParseCertificate([]byte("hola")); !errors.Is(err, arca.ErrNotCertificate) {
		t.Errorf("got %v, want ErrNotCertificate", err)
	}
}

func TestLoginGivesATicketThatLasts(t *testing.T) {
	server := arcatest.New(t)
	ticket, err := server.Client().Login(t.Context(), credentials(t, server))
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Token != "token-1" || ticket.Sign != "sign-1" {
		t.Errorf("got %+v", ticket)
	}
	now := time.Now()
	if !ticket.IsValid(now.Add(11*time.Hour)) || ticket.IsValid(now.Add(12*time.Hour)) || (arca.Ticket{}).IsValid(now) {
		t.Errorf("it is valid until %v", ticket.ExpiresAt)
	}
}

// OpenSSL is what the documents of ARCA sign with, so what it accepts is right.
func TestOpenSSLAcceptsTheSignature(t *testing.T) {
	program, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("there is no openssl here")
	}
	server := arcatest.New(t)
	message := arca.SignForTest(t, []byte("contenido"), credentials(t, server))
	path := filepath.Join(t.TempDir(), "message.pem")
	content := pem.EncodeToMemory(&pem.Block{Type: "CMS", Bytes: message})
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.CommandContext(t.Context(), program, "cms", "-verify", "-noverify", "-inform", "PEM", "-in", path).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "contenido") {
		t.Errorf("%v: %s", err, output)
	}
}

func TestAVoucherIsAuthorizedAndFound(t *testing.T) {
	server := arcatest.New(t)
	client, access := server.Client(), access(t, server)
	if err := client.CheckStatus(t.Context()); err != nil {
		t.Error(err)
	}
	if points, err := client.PointsOfSale(t.Context(), access); err != nil || !slices.Equal(points, []int64{5}) {
		t.Errorf("got the points of sale %v, %v", points, err)
	}
	if _, err := client.Find(t.Context(), access, 5, arca.InvoiceB, 1); !errors.Is(err, arca.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
	voucher := newVoucher(1)
	authorization, err := client.Authorize(t.Context(), access, voucher)
	if err != nil {
		t.Fatal(err)
	}
	if len(authorization.CAE) != 14 || authorization.DueDay <= voucher.Day {
		t.Errorf("got %+v", authorization)
	}
	if number, err := client.LastNumber(t.Context(), access, 5, arca.InvoiceB); err != nil || number != 1 {
		t.Errorf("got the last number %d, %v", number, err)
	}
	found, err := client.Find(t.Context(), access, 5, arca.InvoiceB, 1)
	want := arca.Found{DocType: arca.DocNone, Day: voucher.Day, TotalCents: 12_105, Authorization: authorization}
	if err != nil || !reflect.DeepEqual(found, want) {
		t.Errorf("got %+v, %v; want %+v", found, err, want)
	}

	credit := newVoucher(1)
	credit.Type = arca.InvoiceB.Credit()
	credit.Credited = &arca.Credited{PointOfSale: 5, Type: arca.InvoiceB, Number: 1, CUIT: cuit, Day: voucher.Day}
	if _, err := client.Authorize(t.Context(), access, credit); err != nil {
		t.Error(err)
	}
}

// The order of the elements matters to ARCA.
func TestAVoucherIsWrittenAsTheManualSays(t *testing.T) {
	server := arcatest.New(t)
	voucher := newVoucher(1)
	voucher.Day = "2026-12-25"
	voucher.Type, voucher.DocType, voucher.DocNumber, voucher.Condition = arca.CreditA, arca.DocCUIT, 30_123_456_789, arca.ConditionRegistered
	voucher.ExemptCents, voucher.TotalCents = 5, 12_110
	voucher.Credited = &arca.Credited{PointOfSale: 5, Type: arca.InvoiceA, Number: 7, CUIT: cuit, Day: "2026-12-24"}
	if _, err := server.Client().Authorize(t.Context(), access(t, server), voucher); err != nil {
		t.Fatal(err)
	}
	const want = `<FECAESolicitar xmlns="http://ar.gov.afip.dif.FEV1/"><Auth><Token>token-1</Token><Sign>sign-1</Sign><Cuit>20123456786</Cuit></Auth>` +
		`<FeCAEReq><FeCabReq><CantReg>1</CantReg><PtoVta>5</PtoVta><CbteTipo>3</CbteTipo></FeCabReq><FeDetReq><FECAEDetRequest>` +
		`<Concepto>1</Concepto><DocTipo>80</DocTipo><DocNro>30123456789</DocNro><CbteDesde>1</CbteDesde><CbteHasta>1</CbteHasta>` +
		`<CbteFch>20261225</CbteFch><ImpTotal>121.10</ImpTotal><ImpTotConc>0.00</ImpTotConc><ImpNeto>100.04</ImpNeto><ImpOpEx>0.05</ImpOpEx>` +
		`<ImpTrib>0.00</ImpTrib><ImpIVA>21.01</ImpIVA><MonId>PES</MonId><MonCotiz>1</MonCotiz><CondicionIVAReceptorId>1</CondicionIVAReceptorId>` +
		`<CbtesAsoc><CbteAsoc><Tipo>1</Tipo><PtoVta>5</PtoVta><Nro>7</Nro><Cuit>20123456786</Cuit><CbteFch>20261224</CbteFch></CbteAsoc></CbtesAsoc>` +
		`<Iva><AlicIva><Id>5</Id><BaseImp>100.04</BaseImp><Importe>21.01</Importe></AlicIva></Iva></FECAEDetRequest></FeDetReq></FeCAEReq></FECAESolicitar>`
	if got := server.Requests("FECAESolicitar")[0]; !strings.Contains(got, want) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestARejectionSaysWhy(t *testing.T) {
	server := arcatest.New(t)
	client, access := server.Client(), access(t, server)
	_, err := client.Authorize(t.Context(), access, newVoucher(3))
	rejection, ok := errors.AsType[*arca.Rejection](err)
	if !ok || !rejection.IsNumberTaken() {
		t.Errorf("got %v, want that the number is not the next one", err)
	}
	wrong := newVoucher(1)
	wrong.VAT[0].Cents, wrong.TotalCents = 1_000, 11_004
	_, err = client.Authorize(t.Context(), access, wrong)
	if rejection, ok := errors.AsType[*arca.Rejection](err); !ok || rejection.IsNumberTaken() || rejection.Notes[0].Code != 10_051 {
		t.Errorf("got %v, want 10051", err)
	}
}

func TestEachProblemHasItsReason(t *testing.T) {
	server := arcatest.New(t)
	login, access := credentials(t, server), access(t, server)
	for _, test := range []struct {
		failure arcatest.Failure
		want    arca.Reason
	}{
		{arcatest.Failure{Drop: true}, arca.ReasonOffline},
		{arcatest.Failure{Page: "<html><p>Servicio en mantenimiento<br></html>"}, arca.ReasonUnavailable},
		{arcatest.Failure{Page: ""}, arca.ReasonUnavailable},
		{arcatest.Failure{Fault: "coe.alreadyAuthenticated"}, arca.ReasonLoggedIn},
		{arcatest.Failure{Fault: "coe.notAuthorized"}, arca.ReasonNotLinked},
		{arcatest.Failure{Fault: "cms.cert.untrusted"}, arca.ReasonCertificate},
		{arcatest.Failure{Fault: "xml.generationTime.invalid"}, arca.ReasonClock},
		{arcatest.Failure{Fault: "wsn.unavailable"}, arca.ReasonUnavailable},
		{arcatest.Failure{Fault: "cms.bad"}, arca.ReasonRefused},
	} {
		server.Fail = func(string) *arcatest.Failure { return &test.failure }
		if _, err := server.Client().Login(t.Context(), login); arca.ReasonOf(err) != test.want {
			t.Errorf("%+v: got %v, want %s", test.failure, err, test.want)
		}
	}
	server.Fail = func(string) *arcatest.Failure {
		return &arcatest.Failure{Code: 600, Message: "ValidacionDeToken: No aparecio CUIT en lista de relaciones: 20123456786"}
	}
	if _, err := server.Client().LastNumber(t.Context(), access, 5, arca.InvoiceB); arca.ReasonOf(err) != arca.ReasonNotLinked {
		t.Errorf("got %v, want that nobody linked it", err)
	}
	for code, want := range map[int64]arca.Reason{
		500: arca.ReasonUnavailable, 600: arca.ReasonTicket, 601: arca.ReasonNotLinked, 11_002: arca.ReasonRefused,
	} {
		server.Fail = func(string) *arcatest.Failure { return &arcatest.Failure{Code: code, Message: "Algo"} }
		if _, err := server.Client().LastNumber(t.Context(), access, 5, arca.InvoiceB); arca.ReasonOf(err) != want {
			t.Errorf("%d: got %v, want %s", code, err, want)
		}
	}
}

func TestAnExpiredCertificateIsNotSent(t *testing.T) {
	server := arcatest.New(t)
	login := credentials(t, server)
	expired := *login.Certificate
	expired.NotAfter = time.Now().Add(-time.Minute)
	login.Certificate = &expired
	if _, err := server.Client().Login(t.Context(), login); arca.ReasonOf(err) != arca.ReasonCertificate || server.Logins() != 0 {
		t.Errorf("got %v and %d logins", err, server.Logins())
	}
}

func TestAmountsAreReadWithAnyDecimals(t *testing.T) {
	for text, want := range map[string]int64{"121": 12_100, "121.5": 12_150, "121.05": 12_105, "121.0500": 12_105, "0": 0} {
		if got, err := arca.ReadAmountForTest(text); err != nil || got != want {
			t.Errorf("%s: got %d, %v; want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"", "1.234", "-1", "1,5", "x"} {
		if got, err := arca.ReadAmountForTest(text); err == nil {
			t.Errorf("%s was read as %d", text, got)
		}
	}
}
