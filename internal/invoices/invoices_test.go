package invoices

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/arca"
	"pos/internal/arca/arcatest"
	"pos/internal/database"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/sales"
	"pos/internal/store"
)

var (
	issuer = Issuer{
		Condition: IssuerRegistered, CUIT: "20123456786", Name: "Kiosco Ñandú", Address: "San Martín 123",
		GrossIncome: "901-123456-7", StartedOn: "2020-03-01",
	}
	settings = Settings{Issuer: issuer, IdentifyFromCents: 1_000_000_000, DefaultVAT: 2_100}
	anybody  = Receiver{DocType: arca.DocNone, Condition: arca.ConditionFinalConsumer}
	company  = Receiver{
		DocType: arca.DocCUIT, DocNumber: 30_500_010_912, Condition: arca.ConditionRegistered, Name: "Una SA", Address: "Mitre 1",
	}
)

// shop is a PC that is ready to invoice in the environment for tests.
type shop struct {
	*Office
	t      *testing.T
	dir    string
	server *arcatest.Server
}

func newShop(t *testing.T) *shop {
	t.Helper()
	s := &shop{t: t, dir: t.TempDir(), server: arcatest.New(t)}
	s.open()
	s.check(SaveSettings(t.Context(), s.db(), settings))
	request, err := s.keyring.NewRequest(true, issuer)
	s.check(err)
	certificate, err := s.server.Issue(request, time.Now().AddDate(2, 0, 0))
	s.check(err)
	s.check(s.keyring.SetCertificate(true, certificate, issuer.CUIT))
	s.check(s.SetPointOfSale(t.Context(), s.db(), true, 5))
	return s
}

// open is also another opening of the app.
func (s *shop) open() {
	s.t.Helper()
	if s.Office != nil {
		s.check(s.connection.Close())
	}
	connection := database.NewConnection(filepath.Join(s.dir, "pos.db"), "pc")
	s.t.Cleanup(func() { connection.Close() })
	keyring, err := OpenKeyring(s.dir)
	s.check(err)
	s.Office = NewOffice(connection, keyring, func(bool) *arca.Client { return s.server.Client() }, slog.New(slog.DiscardHandler))
}

func (s *shop) check(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *shop) db() *sql.DB {
	s.t.Helper()
	db, err := s.connection.Get(s.t.Context())
	s.check(err)
	return db
}

// sell returns the ID of a sale of something that costs $ 100 and has a 21 % of IVA.
func (s *shop) sell() string {
	s.t.Helper()
	id, err := products.Create(s.t.Context(), s.db(), products.Details{
		Name: new("Yerba " + uuid.NewString()), Price: &products.Price{CostCents: new(int64(10_000)), Formula: "IVA"},
	}, nil)
	s.check(err)
	sale := uuid.NewString()
	_, err = sales.Save(s.t.Context(), s.db(), sale, sales.Details{
		Items:    []sales.Item{{ProductID: id, Name: "Yerba", Quantity: 1, PriceCents: 12_100}},
		Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 12_100}},
	})
	s.check(err)
	return sale
}

func (s *shop) request(saleID string, receiver Receiver) string {
	s.t.Helper()
	id, err := s.Request(s.t.Context(), s.db(), saleID, receiver)
	s.check(err)
	return id
}

func (s *shop) get(id string) Invoice {
	s.t.Helper()
	invoice, err := s.Get(s.t.Context(), s.db(), id)
	s.check(err)
	return invoice
}

func (s *shop) checkStatus(id string, status Status, number int64) {
	s.t.Helper()
	if got := s.get(id); got.Status != status || got.Number != number || (got.CAE != "") != (status == StatusAuthorized) {
		s.t.Errorf("got %s with the number %d and the CAE %q, want %s with %d", got.Status, got.Number, got.CAE, status, number)
	}
}

func (s *shop) checkAuthorizedCount(want int) {
	s.t.Helper()
	if got := s.server.Count(); got != want {
		s.t.Errorf("ARCA authorized %d, want %d", got, want)
	}
}

func TestTellsWhichSalesAreNotInvoiced(t *testing.T) {
	s := newShop(t)
	sold, invoiced, refused, cancelled := s.sell(), s.sell(), s.sell(), s.sell()
	s.request(invoiced, anybody)
	id := s.request(refused, anybody)
	s.check(s.record(t.Context(), RejectedType, id, rejected{ID: id, Notes: []note{}}))
	s.checkStatus(id, StatusRejected, 0)
	s.check(sales.Cancel(t.Context(), s.db(), cancelled))
	asked := []string{sold, invoiced, refused, cancelled, "other"}
	check := func(want []string) {
		t.Helper()
		if got, err := s.ListNotInvoiced(t.Context(), s.db(), asked); err != nil || !slices.Equal(got, want) {
			t.Errorf("got %q, %v; want %q", got, err, want)
		}
	}
	// One that is waiting for ARCA counts as invoiced.
	check([]string{sold, refused})
	s.check(s.keyring.SetTest(false))
	check(nil)
}

func TestASaleIsInvoiced(t *testing.T) {
	s := newShop(t)
	sale := s.sell()
	id := s.request(sale, anybody)
	s.checkStatus(id, StatusPending, 0)
	if again := s.request(sale, company); again != id {
		t.Errorf("a second request made another invoice")
	}
	s.check(s.sendAll(t.Context()))

	got := s.get(id)
	want := Invoice{
		Summary: Summary{
			ID: id, SaleID: sale, Ticket: "A-0001", IsTest: true, Type: arca.InvoiceB, PointOfSale: 5, Number: 1,
			Day: time.Now().In(arca.Zone).Format(time.DateOnly), RequestedAt: got.RequestedAt, TotalCents: 12_100,
			Status: StatusAuthorized, Notes: []arca.Note{}, IsHere: true,
		},
		Issuer: issuer, Customer: anybody, Items: []Item{{"Yerba", 1, 12_100, 2_100}},
		Amounts: Amounts{TotalCents: 12_100, NetCents: 10_000, VAT: []VAT{{2_100, 10_000, 2_100}}},
		CAE:     "70000000000001", CAEDue: got.CAEDue,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	s.checkAuthorizedCount(1)

	second := s.request(s.sell(), company)
	s.check(s.sendAll(t.Context()))
	if got := s.get(second); got.Type != arca.InvoiceA || got.Number != 1 || got.Receiver != "Una SA" {
		t.Errorf("got %+v, want the first invoice A", got.Summary)
	}
	if s.server.Logins() != 1 {
		t.Errorf("it asked for %d tickets, want 1", s.server.Logins())
	}
	// Neither does another opening of the app, because the ticket is kept.
	s.open()
	s.request(s.sell(), anybody)
	s.check(s.sendAll(t.Context()))
	if s.checkAuthorizedCount(3); s.server.Logins() != 1 {
		t.Errorf("it asked for %d tickets, want 1", s.server.Logins())
	}
}

func TestTheQRCodeSaysWhatARCAWants(t *testing.T) {
	invoice := Invoice{
		Summary: Summary{Type: arca.InvoiceA, PointOfSale: 5, Number: 94, Day: "2026-12-25"},
		Issuer:  issuer, Customer: company, Amounts: Amounts{TotalCents: 1_210_005}, CAE: "70417054367476",
	}
	url, err := invoice.VerifyURL()
	if err != nil {
		t.Fatal(err)
	}
	encoded, hasPrefix := strings.CutPrefix(url, "https://www.arca.gob.ar/fe/qr/?p=")
	content, err := base64.StdEncoding.DecodeString(encoded)
	const want = `{"ver":1,"fecha":"2026-12-25","cuit":20123456786,"ptoVta":5,"tipoCmp":1,"nroCmp":94,"importe":12100.05,"moneda":"PES",` +
		`"ctz":1,"tipoDocRec":80,"nroDocRec":30500010912,"tipoCodAut":"E","codAut":70417054367476}`
	if err != nil || !hasPrefix || string(content) != want {
		t.Errorf("got  %s, %v\nwant %s", content, err, want)
	}
}

// ARCA may have authorized an invoice whose answer never came.
func TestALostAnswerDoesNotInvoiceTwice(t *testing.T) {
	for name, failure := range map[string]arcatest.Failure{
		"it was done":     {Drop: true, IsLate: true},
		"it was not done": {Drop: true},
		"it is not known": {Page: "<html>Bad gateway"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newShop(t)
			first, second := s.request(s.sell(), anybody), s.request(s.sell(), anybody)
			s.server.Fail = func(operation string) *arcatest.Failure {
				if operation == "FECAESolicitar" {
					return &failure
				}
				return nil
			}
			if err := s.sendAll(t.Context()); err == nil {
				t.Fatal("it did not say that the answer was lost")
			}
			s.checkStatus(first, StatusPending, 1)
			s.checkStatus(second, StatusPending, 0)
			if err := s.Discard(t.Context(), s.db(), first); !errors.Is(err, ErrAlreadySent) {
				t.Errorf("got %v, want ErrAlreadySent", err)
			}
			if overview, err := s.GetOverview(t.Context(), s.db()); err != nil || overview.PendingCount != 2 || overview.Problem == nil {
				t.Errorf("got %+v, %v; want 2 pending and why", overview, err)
			}
			// It also remembers after closing the app.
			s.open()
			s.server.Fail = nil
			s.check(s.sendAll(t.Context()))
			s.checkStatus(first, StatusAuthorized, 1)
			s.checkStatus(second, StatusAuthorized, 2)
			s.checkAuthorizedCount(2)
		})
	}
}

// The number that this PC sent can be of another one, if somebody uses the same point of sale in another program.
func TestANumberThatSomebodyElseUsedIsLeftToThem(t *testing.T) {
	s := newShop(t)
	id := s.request(s.sell(), anybody)
	isFirst := true
	s.server.Fail = func(operation string) *arcatest.Failure {
		if operation == "FECAESolicitar" && isFirst {
			isFirst = false
			return &arcatest.Failure{Drop: true}
		}
		return nil
	}
	if s.sendAll(t.Context()) == nil {
		t.Fatal("it did not fail")
	}
	access, err := s.logIn(t.Context(), s.server.Client(), true, issuer.CUIT)
	s.check(err)
	_, err = s.server.Client().Authorize(t.Context(), access, arca.Voucher{
		PointOfSale: 5, Type: arca.InvoiceB, Number: 1, Day: time.Now().In(arca.Zone).Format(time.DateOnly),
		DocType: arca.DocNone, Condition: arca.ConditionFinalConsumer, TotalCents: 500, ExemptCents: 500,
	})
	s.check(err)
	s.check(s.sendAll(t.Context()))
	s.checkStatus(id, StatusAuthorized, 2)
	s.checkAuthorizedCount(2)
}

func TestAnInvoiceThatWasForgottenIsNotSentAgain(t *testing.T) {
	s := newShop(t)
	before, id := s.request(s.sell(), anybody), s.request(s.sell(), anybody)
	copied := filepath.Join(t.TempDir(), "copy.db")
	s.check(database.Copy(t.Context(), s.db(), copied))
	s.check(s.sendAll(t.Context()))
	s.checkStatus(id, StatusAuthorized, 2)

	// Somebody restores the copy from before.
	s.check(s.connection.Close())
	content, err := os.ReadFile(copied)
	s.check(err)
	s.check(os.WriteFile(filepath.Join(s.dir, "pos.db"), content, 0o600))
	for _, suffix := range []string{"-wal", "-shm"} {
		os.Remove(filepath.Join(s.dir, "pos.db"+suffix))
	}
	s.open()
	s.checkStatus(id, StatusPending, 0)
	s.check(s.sendAll(t.Context()))
	s.checkAuthorizedCount(2)
	numbers := map[int64]bool{s.get(before).Number: true, s.get(id).Number: true}
	if !numbers[1] || !numbers[2] {
		t.Errorf("got the numbers %v, want 1 and 2", numbers)
	}
}

func TestARejectedInvoiceCanBeAskedForAgain(t *testing.T) {
	s := newShop(t)
	sale := s.sell()
	id := s.request(sale, anybody)
	s.server.Fail = func(operation string) *arcatest.Failure {
		if operation == "FECAESolicitar" {
			return &arcatest.Failure{Code: 10_063, Message: "El CUIT informado no está activo"}
		}
		return nil
	}
	s.check(s.sendAll(t.Context()))
	s.checkStatus(id, StatusRejected, 1)
	toCheck, err := s.ListToCheck(t.Context(), s.db())
	s.check(err)
	want := []arca.Note{{Code: 10_063, Message: "El CUIT informado no está activo"}}
	if len(toCheck) != 1 || toCheck[0].Needs != NeedRetry || !reflect.DeepEqual(toCheck[0].Notes, want) {
		t.Errorf("got %+v, want one to ask for again because of %v", toCheck, want)
	}

	s.server.Fail = nil
	again := s.request(sale, anybody)
	s.check(s.sendAll(t.Context()))
	s.checkStatus(id, StatusRejected, 1)
	s.checkStatus(again, StatusAuthorized, 1)
	if toCheck, err := s.ListToCheck(t.Context(), s.db()); err != nil || len(toCheck) != 0 {
		t.Errorf("got %+v, %v; want nothing to check", toCheck, err)
	}
}

func TestTheInvoiceOfACancelledSaleIsUndone(t *testing.T) {
	s := newShop(t)
	invoiced, unsent := s.sell(), s.sell()
	id := s.request(invoiced, company)
	s.check(s.sendAll(t.Context()))
	if _, err := s.RequestCredit(t.Context(), s.db(), id); !errors.Is(err, ErrSaleNotCancelled) {
		t.Errorf("got %v, want ErrSaleNotCancelled", err)
	}
	other := s.request(unsent, anybody)
	s.check(sales.Cancel(t.Context(), s.db(), invoiced))
	s.check(sales.Cancel(t.Context(), s.db(), unsent))
	if toCheck, err := s.ListToCheck(t.Context(), s.db()); err != nil || len(toCheck) != 1 || toCheck[0].Needs != NeedCredit {
		t.Errorf("got %+v, %v; want one without its credit note", toCheck, err)
	}

	credit, err := s.RequestCredit(t.Context(), s.db(), id)
	s.check(err)
	if again, err := s.RequestCredit(t.Context(), s.db(), id); err != nil || again != credit {
		t.Errorf("a second request made another credit note: %v", err)
	}
	s.check(s.sendAll(t.Context()))
	s.checkStatus(credit, StatusAuthorized, 1)
	// That one never got to ARCA.
	s.checkStatus(other, StatusDiscarded, 0)
	if got := s.get(credit); got.Type != arca.CreditA || !reflect.DeepEqual(got.Credited, &Reference{arca.InvoiceA, 5, 1}) || got.Customer != company {
		t.Errorf("got %+v", got)
	}
	if toCheck, err := s.ListToCheck(t.Context(), s.db()); err != nil || len(toCheck) != 0 {
		t.Errorf("got %+v, %v; want nothing to check", toCheck, err)
	}
	s.checkAuthorizedCount(2)
	if _, err := s.Request(t.Context(), s.db(), unsent, anybody); !errors.Is(err, ErrSaleCancelled) {
		t.Errorf("got %v, want ErrSaleCancelled", err)
	}
}

func TestATicketThatARCANoLongerAcceptsIsChanged(t *testing.T) {
	s := newShop(t)
	id := s.request(s.sell(), anybody)
	s.check(s.keyring.setTicket(true, arca.Ticket{Token: "old", Sign: "old", ExpiresAt: time.Now().Add(time.Hour)}))
	if err := s.sendAll(t.Context()); arca.ReasonOf(err) != arca.ReasonTicket {
		t.Fatalf("got %v, want that the ticket is not valid", err)
	}
	s.check(s.sendAll(t.Context()))
	s.checkStatus(id, StatusAuthorized, 1)
}

func TestWhatCannotBeInvoiced(t *testing.T) {
	s := newShop(t)
	sale := s.sell()
	for _, test := range []struct {
		receiver Receiver
		want     error
	}{
		{Receiver{DocType: arca.DocNone, Condition: arca.ConditionRegistered}, ErrInvalid},
		{Receiver{DocType: arca.DocDNI, DocNumber: 30_123_456, Condition: arca.ConditionRegistered, Name: "Ana"}, ErrInvalid},
		{Receiver{DocType: arca.DocDNI, DocNumber: 30_123_456, Condition: arca.ConditionFinalConsumer}, ErrInvalid},
		{Receiver{DocType: arca.DocDNI, DocNumber: 1, Condition: arca.ConditionFinalConsumer, Name: "Ana"}, ErrInvalid},
		{Receiver{DocType: arca.DocCUIT, DocNumber: 30_500_010_911, Condition: arca.ConditionRegistered, Name: "Una SA"}, ErrInvalid},
		{Receiver{DocType: arca.DocCUIT, DocNumber: 20_123_456_786, Condition: arca.ConditionRegistered, Name: "Yo"}, ErrInvalid},
		{Receiver{DocType: arca.DocNone, Condition: 9}, ErrInvalid},
	} {
		if _, err := s.Request(t.Context(), s.db(), sale, test.receiver); !errors.Is(err, test.want) {
			t.Errorf("%+v: got %v, want %v", test.receiver, err, test.want)
		}
	}
	if _, err := s.Request(t.Context(), s.db(), uuid.NewString(), anybody); !errors.Is(err, sales.ErrNotFound) {
		t.Errorf("got %v, want that there is no sale", err)
	}

	changed := settings
	changed.IdentifyFromCents = 12_100
	s.check(SaveSettings(t.Context(), s.db(), changed))
	if _, err := s.Request(t.Context(), s.db(), sale, anybody); !errors.Is(err, ErrMustIdentify) {
		t.Errorf("got %v, want ErrMustIdentify", err)
	}
	// The other environment has no certificate.
	s.check(s.keyring.SetTest(false))
	if _, err := s.Request(t.Context(), s.db(), sale, anybody); !errors.Is(err, ErrNotReady) {
		t.Errorf("got %v, want ErrNotReady", err)
	}
	if row, err := store.New(s.db()).CountInvoices(t.Context()); err != nil || row != 0 {
		t.Errorf("there are %d invoices, %v", row, err)
	}
}

func TestAnInvoiceThatNobodyWantsIsNotSent(t *testing.T) {
	s := newShop(t)
	sale := s.sell()
	id := s.request(sale, anybody)
	s.check(s.Discard(t.Context(), s.db(), id))
	s.check(s.Discard(t.Context(), s.db(), id))
	s.check(s.sendAll(t.Context()))
	s.checkStatus(id, StatusDiscarded, 0)
	s.checkAuthorizedCount(0)
	if again := s.request(sale, anybody); again == id {
		t.Error("it cannot be asked for again")
	}
}

// While this PC talks with ARCA, the user can still give up the invoice, until it has a number.
func TestAnInvoiceThatIsGivenUpMeanwhileIsNotSent(t *testing.T) {
	for name, giveUp := range map[string]func(s *shop, saleID, id string) error{
		"discarded":      func(s *shop, _, id string) error { return s.Discard(t.Context(), s.db(), id) },
		"sale cancelled": func(s *shop, saleID, _ string) error { return sales.Cancel(t.Context(), s.db(), saleID) },
	} {
		for _, operation := range []string{"Login", "FECompUltimoAutorizado"} {
			t.Run(name+" during "+operation, func(t *testing.T) {
				s := newShop(t)
				sale := s.sell()
				id := s.request(sale, anybody)
				s.server.Fail = func(current string) *arcatest.Failure {
					if current == operation {
						s.check(giveUp(s, sale, id))
					}
					return nil
				}
				s.check(s.sendAll(t.Context()))
				s.server.Fail = nil
				s.check(s.sendAll(t.Context()))
				s.checkStatus(id, StatusDiscarded, 0)
				s.checkAuthorizedCount(0)
			})
		}
	}
}

func TestAnInvoiceThatIsAskedForAgainMeanwhileIsSentOnce(t *testing.T) {
	s := newShop(t)
	sale := s.sell()
	first := s.request(sale, anybody)
	var second string
	s.server.Fail = func(operation string) *arcatest.Failure {
		if operation == "Login" {
			s.check(s.Discard(t.Context(), s.db(), first))
			second = s.request(sale, anybody)
		}
		return nil
	}
	s.check(s.sendAll(t.Context()))
	s.check(s.sendAll(t.Context()))
	s.checkStatus(first, StatusDiscarded, 0)
	s.checkStatus(second, StatusAuthorized, 1)
	s.checkAuthorizedCount(1)
}

func TestAnInvoiceThatCannotBeReadDoesNotStopTheOthers(t *testing.T) {
	s := newShop(t)
	unreadable := s.request(s.sell(), anybody)
	_, err := s.db().ExecContext(t.Context(), "DROP TRIGGER events_do_not_change; UPDATE events SET data = json_set(data, '$.type', 'x') WHERE type = ?", RequestedType)
	s.check(err)
	// The other one is for the real environment.
	s.check(s.keyring.SetTest(false))
	request, err := s.keyring.NewRequest(false, issuer)
	s.check(err)
	certificate, err := s.server.Issue(request, time.Now().AddDate(2, 0, 0))
	s.check(err)
	s.check(s.keyring.SetCertificate(false, certificate, issuer.CUIT))
	s.check(s.SetPointOfSale(t.Context(), s.db(), false, 5))
	good := s.request(s.sell(), anybody)
	if err := s.sendAll(t.Context()); err == nil || !strings.Contains(err.Error(), unreadable) {
		t.Errorf("got %v, want that it says which one cannot be read", err)
	}
	s.checkStatus(good, StatusAuthorized, 1)
}

func TestTheOfficeSendsByItself(t *testing.T) {
	s := newShop(t)
	stop := s.Start()
	id := s.request(s.sell(), anybody)
	for deadline := time.Now().Add(20 * time.Second); s.get(id).Status == StatusPending && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	s.checkStatus(id, StatusAuthorized, 1)
}

func TestTheConnectionIsChecked(t *testing.T) {
	s := newShop(t)
	if points, err := s.Check(t.Context(), true); err != nil || !reflect.DeepEqual(points, []int64{5}) {
		t.Errorf("got %v, %v", points, err)
	}
	if _, err := s.Check(t.Context(), false); !errors.Is(err, ErrNotReady) {
		t.Errorf("got %v, want ErrNotReady", err)
	}
}

func TestTheCertificateHasToBeThatOfThisPC(t *testing.T) {
	s, other := newShop(t), newShop(t)
	request, err := other.keyring.NewRequest(true, issuer)
	s.check(err)
	certificate, err := s.server.Issue(request, time.Now().AddDate(1, 0, 0))
	s.check(err)
	if err := s.keyring.SetCertificate(true, certificate, issuer.CUIT); !errors.Is(err, ErrWrongCertificate) {
		t.Errorf("got %v, want ErrWrongCertificate", err)
	}
	if err := other.keyring.SetCertificate(true, certificate, company.Name); !errors.Is(err, ErrWrongCertificate) {
		t.Errorf("of another CUIT: got %v, want ErrWrongCertificate", err)
	}
	if err := s.keyring.SetCertificate(false, certificate, issuer.CUIT); !errors.Is(err, ErrWrongCertificate) {
		t.Errorf("without a request: got %v, want ErrWrongCertificate", err)
	}
	if err := s.keyring.SetCertificate(true, []byte("hola"), issuer.CUIT); !errors.Is(err, arca.ErrNotCertificate) {
		t.Errorf("got %v, want ErrNotCertificate", err)
	}
	if state := s.keyring.State(true); !state.HasCertificate || state.CertificateCUIT != issuer.CUIT || state.PointOfSale != 5 {
		t.Errorf("got %+v, want the one that there was", state)
	}
}

func TestAKeyThatCannotBeReadIsSetAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "arca.key")
	if err := os.WriteFile(path, []byte("de otra PC"), 0o600); err != nil {
		t.Fatal(err)
	}
	keyring, err := OpenKeyring(dir)
	if err != nil || keyring.State(true).HasCertificate || !keyring.IsTest() {
		t.Errorf("got %+v, %v", keyring, err)
	}
	if _, err := os.Stat(path + ".old"); err != nil {
		t.Error(err)
	}
}

func TestTheSettingsAreKeptAsTheyWillTravel(t *testing.T) {
	s := newShop(t)
	if got, err := GetSettings(t.Context(), s.db()); err != nil || got != settings {
		t.Errorf("got %+v, %v; want %+v", got, err, settings)
	}
	var data string
	s.check(s.db().QueryRow("SELECT data FROM events WHERE type = 'invoice_settings_changed'").Scan(&data))
	const want = `{"id":"invoice_settings","changes":{"issuer":{"value":{"condition":"registered","cuit":"20123456786","name":"Kiosco Ñandú",` +
		`"address":"San Martín 123","grossIncome":"901-123456-7","startedOn":"2020-03-01"},"replaces":[]}}}`
	if data != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
	for _, edit := range []func(*Settings){
		func(s *Settings) { s.Condition = "" },
		func(s *Settings) { s.CUIT = "20123456785" },
		func(s *Settings) { s.Name = " " },
		func(s *Settings) { s.StartedOn = "1/3/2020" },
		func(s *Settings) { s.IdentifyFromCents = 0 },
		func(s *Settings) { s.DefaultVAT = 2_200 },
	} {
		wrong := settings
		edit(&wrong)
		if err := SaveSettings(t.Context(), s.db(), wrong); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: got %v, want ErrInvalid", wrong, err)
		}
	}
}

// The key invoices for the shop, so it can only be in its file.
func TestTheKeyIsNotInTheDatabase(t *testing.T) {
	s := newShop(t)
	s.request(s.sell(), anybody)
	s.check(s.sendAll(t.Context()))
	key := s.keyring.get(true)
	s.check(s.connection.Close())
	content, err := os.ReadFile(filepath.Join(s.dir, "pos.db"))
	s.check(err)
	for name, secret := range map[string]string{"key": string(key.Key[100:140]), "ticket": key.Ticket.Token} {
		if strings.Contains(string(content), secret) {
			t.Errorf("the database has the %s", name)
		}
	}
}
