package invoices_test

import (
	"database/sql"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/arca"
	"pos/internal/arca/arcatest"
	"pos/internal/database"
	"pos/internal/invoices"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/replication"
	"pos/internal/sales"
)

// pc is one of the shop, which can invoice.
type pc struct {
	*invoices.Office
	t          *testing.T
	connection *database.Connection
}

func newPC(t *testing.T, server *arcatest.Server, name string) *pc {
	t.Helper()
	dir := t.TempDir()
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), name)
	t.Cleanup(func() { connection.Close() })
	keyring, err := invoices.OpenKeyring(dir)
	p := &pc{t: t, connection: connection}
	p.check(err)
	p.Office = invoices.NewOffice(connection, keyring, func(bool) *arca.Client { return server.Client() }, slog.New(slog.DiscardHandler))
	return p
}

func (p *pc) check(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

func (p *pc) db() *sql.DB {
	p.t.Helper()
	db, err := p.connection.Get(p.t.Context())
	p.check(err)
	return db
}

func (p *pc) prepare(server *arcatest.Server) {
	p.t.Helper()
	settings, err := invoices.GetSettings(p.t.Context(), p.db())
	p.check(err)
	request, err := p.Keyring().NewRequest(true, settings.Issuer)
	p.check(err)
	certificate, err := server.Issue(request, time.Now().AddDate(2, 0, 0))
	p.check(err)
	p.check(p.Keyring().SetCertificate(true, certificate, settings.CUIT))
}

func (p *pc) sellAndRequest() string {
	p.t.Helper()
	product, err := products.Create(p.t.Context(), p.db(), "", products.Details{
		Name: new("Yerba " + uuid.NewString()), Price: &products.Price{Formula: "121"},
	}, nil)
	p.check(err)
	sale := uuid.NewString()
	_, err = sales.Save(p.t.Context(), p.db(), sale, sales.Details{
		Items:    []sales.Item{{ProductID: product, Name: "Yerba", Quantity: 1, PriceCents: 12_100}},
		Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 12_100}},
	})
	p.check(err)
	id, err := p.Request(p.t.Context(), p.db(), sale, invoices.Receiver{DocType: arca.DocNone, Condition: arca.ConditionFinalConsumer})
	p.check(err)
	return id
}

func (p *pc) sendUntilNothingIsPending(want int64) {
	p.t.Helper()
	defer p.Start()()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		overview, err := p.GetOverview(p.t.Context(), p.db())
		p.check(err)
		if overview.PendingCount == want {
			return
		}
	}
	p.t.Error("there are still invoices pending")
}

func (p *pc) pull(from *pc) {
	p.t.Helper()
	progress, err := replication.ReadProgress(p.t.Context(), p.db())
	p.check(err)
	batch, _, err := replication.Next(p.t.Context(), from.db(), progress, 0)
	p.check(err)
	_, err = replication.Receive(p.t.Context(), p.db(), batch)
	p.check(err)
}

func (p *pc) rows() []string {
	p.t.Helper()
	rows, err := p.db().Query("SELECT concat_ws('|', id, status, attempt, number, day, cae, notes, total_cents) FROM invoices ORDER BY id")
	p.check(err)
	defer rows.Close()
	var list []string
	for rows.Next() {
		var text string
		p.check(rows.Scan(&text))
		list = append(list, text)
	}
	p.check(rows.Err())
	return list
}

func TestEachPCSendsItsOwnInvoices(t *testing.T) {
	server := arcatest.New(t)
	a, b := newPC(t, server, "a"), newPC(t, server, "b")
	a.check(invoices.SaveSettings(t.Context(), a.db(), invoices.Settings{
		Issuer: invoices.Issuer{
			Condition: invoices.IssuerMonotributo, CUIT: "20123456786", Name: "Kiosco", Address: "San Martín 123", GrossIncome: "1", StartedOn: "2020-03-01",
		},
		IdentifyFromCents: 1_000_000_000,
	}))
	a.prepare(server)
	a.check(a.SetPointOfSale(t.Context(), a.db(), true, 5))
	a.sellAndRequest()
	b.pull(a)

	// The other PC knows who invoices, and what is pending, but does not send it.
	b.prepare(server)
	if err := b.SetPointOfSale(t.Context(), b.db(), true, 5); err == nil {
		t.Error("the other PC could use the same point of sale")
	}
	b.check(b.SetPointOfSale(t.Context(), b.db(), true, 6))
	b.sellAndRequest()
	b.sendUntilNothingIsPending(1)
	if server.Count() != 1 {
		t.Errorf("the PC sent %d invoices, want only its own", server.Count())
	}

	a.sendUntilNothingIsPending(0)
	a.pull(b)
	b.pull(a)
	if inA, inB := a.rows(), b.rows(); len(inA) != 2 || !reflect.DeepEqual(inA, inB) {
		t.Errorf("a has %v\nb has %v", inA, inB)
	}
}
