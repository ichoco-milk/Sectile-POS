package rebuild

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/arca"
	"pos/internal/arca/arcatest"
	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/invoices"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/receipts"
	"pos/internal/replication"
	"pos/internal/sales"
	"pos/internal/store"
)

// pc is one with its database in a folder.
type pc struct {
	t *testing.T
	devices.Identity
	connection *database.Connection
}

func newPC(t *testing.T) *pc {
	t.Helper()
	identity, err := devices.LoadIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return openPC(t, identity, t.TempDir())
}

func openPC(t *testing.T, identity devices.Identity, folder string) *pc {
	connection := database.NewConnection(filepath.Join(folder, "pos.db"), identity.ID)
	t.Cleanup(func() { connection.Close() })
	return &pc{t, identity, connection}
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

func (p *pc) exec(statement string, args ...any) {
	p.t.Helper()
	_, err := p.db().ExecContext(p.t.Context(), statement, args...)
	p.check(err)
}

func (p *pc) createProduct(name string, image *products.Image) string {
	p.t.Helper()
	id, err := products.Create(p.t.Context(), p.db(), "", products.Details{
		Name: &name, Price: &products.Price{Formula: "1"}, Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: 100},
	}, image)
	p.check(err)
	return id
}

// joinTwo makes one of two products that have the same name, one of which came from another PC, and returns its ID.
func (p *pc) joinTwo() string {
	p.t.Helper()
	ctx := p.t.Context()
	p.createProduct("Regla", nil)
	other := newPC(p.t)
	other.createProduct("Regla", nil)
	_, err := replication.Copy(ctx, other.db(), p.db(), 0)
	p.check(err)
	list, _, err := products.ListConflicts(ctx, p.db(), 1)
	p.check(err)
	if len(list) != 1 {
		p.t.Fatalf("got %d conflicts, want that of the two products", len(list))
	}
	id := list[0].Products[0].ID
	p.check(products.Join(ctx, p.db(), id, list[0].Products[1].ID, list[0].Revision, products.Choices{}))
	return id
}

func (p *pc) separate(id string) {
	p.t.Helper()
	list, revision, err := products.ListSeparations(p.t.Context(), p.db(), id)
	p.check(err)
	_, err = products.Separate(p.t.Context(), p.db(), id, revision, products.SeparationChoice{RecordID: list[0].RecordID, Kept: 100, Separated: 100})
	p.check(err)
}

func (p *pc) sell(productIDs ...string) string {
	p.t.Helper()
	id := uuid.NewString()
	details := sales.Details{Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 100 * int64(len(productIDs))}}}
	for _, productID := range productIDs {
		details.Items = append(details.Items, sales.Item{ProductID: productID, Name: "x", Quantity: 1, PriceCents: 100})
	}
	_, err := sales.Save(p.t.Context(), p.db(), id, details)
	p.check(err)
	return id
}

func (p *pc) count(query string, args ...any) int {
	p.t.Helper()
	var count int
	p.check(p.db().QueryRowContext(p.t.Context(), query, args...).Scan(&count))
	return count
}

func photoOf(name string) *products.Image {
	return &products.Image{MediaType: "image/png", Content: []byte("\x89PNG\r\n\x1a\n" + name)}
}

// contents returns the rows of all the tables, besides the ones that are named.
func contents(t *testing.T, db *sql.DB, without ...string) map[string][]string {
	t.Helper()
	list := func(query string) (rows []string) {
		t.Helper()
		found, err := db.QueryContext(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		defer found.Close()
		columns, err := found.Columns()
		if err != nil {
			t.Fatal(err)
		}
		values, targets := make([]sql.NullString, len(columns)), make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		for found.Next() {
			if err := found.Scan(targets...); err != nil {
				t.Fatal(err)
			}
			rows = append(rows, fmt.Sprint(values))
		}
		if err := found.Err(); err != nil {
			t.Fatal(err)
		}
		slices.Sort(rows)
		return rows
	}
	tables := make(map[string][]string)
	for _, name := range list("SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'") {
		name = strings.TrimSuffix(strings.TrimPrefix(name, "[{"), " true}]")
		if !slices.Contains(without, name) {
			tables[name] = list("SELECT * FROM " + name)
		}
	}
	return tables
}

func checkContents(t *testing.T, got, want map[string][]string) {
	t.Helper()
	for table, rows := range want {
		if !slices.Equal(got[table], rows) {
			t.Errorf("%s:\n got %s\nwant %s", table, strings.Join(got[table], "\n     "), strings.Join(rows, "\n     "))
		}
	}
}

// files returns those of the folder, with those of the backups.
func (p *pc) files() []string {
	p.t.Helper()
	var names []string
	p.check(filepath.WalkDir(p.connection.Folder(), func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			names = append(names, filepath.Base(path))
		}
		return err
	}))
	return names
}

// invoice gets the invoice of a sale authorized.
func (p *pc) invoice(saleID string) {
	p.t.Helper()
	ctx, server := p.t.Context(), arcatest.New(p.t)
	issuer := invoices.Issuer{
		Condition: invoices.IssuerMonotributo, CUIT: "20123456786", Name: "Kiosco", Address: "Mitre 1", GrossIncome: "1", StartedOn: "2020-03-01",
	}
	p.check(invoices.SaveSettings(ctx, p.db(), invoices.Settings{Issuer: issuer, IdentifyFromCents: 500_000, DefaultVAT: 1_050}))
	keyring, err := invoices.OpenKeyring(p.t.TempDir())
	p.check(err)
	request, err := keyring.NewRequest(true, issuer)
	p.check(err)
	certificate, err := server.Issue(request, time.Now().AddDate(1, 0, 0))
	p.check(err)
	p.check(keyring.SetCertificate(true, certificate, issuer.CUIT))
	office := invoices.NewOffice(p.connection, keyring, func(bool) *arca.Client { return server.Client() }, slog.New(slog.DiscardHandler))
	p.check(office.SetPointOfSale(ctx, p.db(), true, 5))
	id, err := office.Request(ctx, p.db(), saleID, invoices.Receiver{DocType: arca.DocNone, Condition: arca.ConditionFinalConsumer})
	p.check(err)
	defer office.Start()()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		invoice, err := office.Get(ctx, p.db(), id)
		p.check(err)
		if invoice.Status == invoices.StatusAuthorized {
			return
		}
	}
	p.t.Fatal("the invoice was not authorized")
}

const receiptImageID = "00000000-0000-4000-8000-000000000001"

var receiptDesign = receipts.Design{PaperWidthMM: 58, TextSize: receipts.SizeSmall, Components: []receipts.Component{
	{ID: "a", Type: "image", Options: map[string]json.RawMessage{"image": json.RawMessage(`"` + receiptImageID + `"`)}},
	{ID: "b", Type: "items"}, {ID: "c", Type: "total"}, {ID: "d", Type: "notice"},
}}

// fill leaves something in every table.
func (p *pc) fill() (productID string) {
	p.t.Helper()
	ctx := p.t.Context()
	productID = p.createProduct("Goma", photoOf("goma"))
	other := p.createProduct("Lápiz", nil)
	p.check(products.Distinguish(ctx, p.db(), productID, other))
	p.separate(p.joinTwo())
	_, err := devices.Admit(ctx, p.db(), p.Identity, p.ID, "Caja 1")
	p.check(err)
	p.check(sales.Cancel(ctx, p.db(), p.sell(productID, other)))
	p.invoice(p.sell(productID))
	p.check(receipts.Save(ctx, p.db(), receiptDesign, map[string][]byte{receiptImageID: photoOf("logo").Content}))
	p.check(products.CreateExamples(ctx, p.db(), 2))
	var example string
	p.check(p.db().QueryRowContext(ctx, "SELECT id FROM products WHERE is_example = 1").Scan(&example))
	p.sell(example)
	p.sell(example, productID)
	unlisted := uuid.NewString()
	_, err = sales.Save(ctx, p.db(), uuid.NewString(), sales.Details{
		Items:    []sales.Item{{ProductID: unlisted, Name: "Pan", Quantity: 1, PriceCents: 100, IsUnlisted: true, Barcode: "A-9"}},
		Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 100}},
	})
	p.check(err)
	p.check(sales.DismissPending(ctx, p.db(), unlisted))
	// Another PC changes a barcode that is still to come.
	run := uuid.NewString()
	_, err = replication.Receive(ctx, p.db(), replication.Batch{Runs: []replication.Run{{ID: run, DeviceID: "other"}}, Events: []events.Event{{
		Version: events.Version{RunID: run, Number: 1}, Type: products.ChangeType, OccurredAt: 1,
		Data: `{"id":"` + other + `","changes":{"barcode":{"value":"A-1","replaces":["` + uuid.NewString() + `:1"]}}}`,
	}}})
	p.check(err)
	p.exec("INSERT INTO peers (device_id, address, last_seen_at, info, synced_position) VALUES ('other', '10.0.0.2:1', 5, '{}', 3)")
	p.exec("INSERT INTO backup_folder (id, path, last_name, last_at, last_position) VALUES (1, 'E:', 'pos-x.db', 7, 4)")
	return productID
}

func TestNothingIsMadeAgainWithoutNeed(t *testing.T) {
	p := newPC(t)
	p.fill()
	before := p.db()
	if wasNeeded, err := IfNeeded(t.Context(), p.connection); wasNeeded || err != nil {
		t.Errorf("got %v, %v, want nothing to do", wasNeeded, err)
	}
	if p.db() != before {
		t.Error("the database is another one")
	}
}

// askForAll makes the tables need to be made again.
func (p *pc) askForAll() {
	p.t.Helper()
	p.exec("INSERT INTO unapplied_events (run_id, number, problem, schema_version, is_waiting) SELECT run_id, number, 'a test', 0, 0 FROM events LIMIT 1")
}

// If there is a new table, fill has to write in it. If no event says what it has, it goes in database.CopyOwn.
func TestTheTablesAreMadeAgainAsTheyWere(t *testing.T) {
	p := newPC(t)
	p.fill()
	p.askForAll()
	want := contents(t, p.db(), "runs")
	for table, rows := range want {
		if len(rows) == 0 {
			t.Errorf("there is nothing in %s", table)
		}
	}
	delete(want, "unapplied_events")
	if wasNeeded, err := IfNeeded(t.Context(), p.connection); !wasNeeded || err != nil {
		t.Fatalf("got %v, %v, want it to be needed", wasNeeded, err)
	}
	checkContents(t, contents(t, p.db()), want)
}

func TestTheAppWorksWhileTheTablesAreMadeAgain(t *testing.T) {
	p := newPC(t)
	id := p.createProduct("Goma", nil)
	for range 500 {
		p.sell(id)
	}
	p.askForAll()
	ended := make(chan error)
	go func() {
		_, err := IfNeeded(t.Context(), p.connection)
		ended <- err
	}()
	sold := 500
	for isMaking := true; isMaking; {
		select {
		case err := <-ended:
			p.check(err)
			isMaking = false
		default:
		}
		// As the API does it.
		var err error
		p.check(p.connection.Use(t.Context(), func(db *sql.DB) {
			_, err = sales.Save(t.Context(), db, uuid.NewString(), sales.Details{
				Items:    []sales.Item{{ProductID: id, Name: "x", Quantity: 1, PriceCents: 1}},
				Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 1}},
			})
		}))
		p.check(err)
		sold++
	}
	product, err := products.Get(t.Context(), p.db(), id)
	p.check(err)
	if count := p.count("SELECT count(*) FROM sales"); count != sold || product.Quantity != int64(100-sold) {
		t.Errorf("got %d sales and %d units left, want %d and %d", count, product.Quantity, sold, 100-sold)
	}
	if sold < 510 {
		t.Errorf("only %d sales were made meanwhile", sold-500)
	}
}

// Whoever calls it waits longer after a failure, so it cannot look as if there had been nothing to do.
func TestAFailureAtTheEndIsNotHidden(t *testing.T) {
	p := newPC(t)
	id := p.createProduct("Goma", nil)
	p.askForAll()
	p.exec("DROP TABLE backup_folder")
	for range 2 {
		if _, err := IfNeeded(t.Context(), p.connection); err == nil {
			t.Fatal("got no error")
		}
		if product, err := products.Get(t.Context(), p.db(), id); err != nil || product.Quantity != 100 {
			t.Errorf("got %+v, %v, want the database as it was", product, err)
		}
	}
}

// Another PC with the same events shows something else.
func TestTheTablesAreMadeAgainIfInDoubt(t *testing.T) {
	p := newPC(t)
	id := p.createProduct("Goma", nil)
	p.sell(id)
	p.exec("UPDATE products SET quantity = 7")
	doubts := make(chan struct{}, 1)
	defer Start(p.connection, doubts)()
	quantity := func() (units int) {
		var err error
		p.check(p.connection.Use(t.Context(), func(db *sql.DB) {
			err = db.QueryRowContext(t.Context(), "SELECT quantity FROM products WHERE id = ?", id).Scan(&units)
		}))
		p.check(err)
		return units
	}

	doubts <- struct{}{}
	for deadline := time.Now().Add(10 * time.Second); quantity() != 99; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("got %d units, want the 99 that the events say", quantity())
		}
	}
	// If they still differ, making them again and again is of no use.
	doubts <- struct{}{}
	time.Sleep(100 * time.Millisecond)
	if len(doubts) == 0 {
		t.Error("they are being made for the second time")
	}
}

// The events that came from a newer version are applied once this one is updated.
func TestTheTablesAreMadeAgainAfterAnUpdate(t *testing.T) {
	p := newPC(t)
	id := p.fill()
	// The version before did not know what a sale was, nor that a product could change its name.
	sale := uuid.NewString()
	queries := store.New(p.db())
	p.check(queries.CreateRun(t.Context(), store.CreateRunParams{ID: "newer", DeviceID: new("other")}))
	for i, event := range []events.Event{
		{Type: sales.MadeType, Data: `{"id":"` + sale + `","ticket":{"letter":"B","number":1},"items":[{"productId":"` + id + `","name":"x","quantity":5,"priceCents":1}],` +
			`"payments":[{"method":"transfer","amountCents":5}]}`},
		{Type: products.ChangeType, Data: `{"id":"` + id + `","changes":{"name":{"value":"Goma nueva","replaces":[]},"color":{"value":"red","replaces":[]}}}`},
	} {
		p.check(queries.CreateEvent(t.Context(), store.CreateEventParams{
			RunID: "newer", Number: int64(i + 1), Type: event.Type, Data: event.Data, OccurredAt: time.Now().Add(time.Hour).UnixMilli(),
		}))
		p.check(queries.CreateUnappliedEvent(t.Context(), store.CreateUnappliedEventParams{
			RunID: "newer", Number: int64(i + 1), Problem: "it is unknown", SchemaVersion: int64(database.SchemaVersion() - 1),
		}))
	}
	want := contents(t, p.db(), "runs", "sales", "sale_items", "payments", "stock_moves", "products", "field_versions", "unapplied_events")

	if wasNeeded, err := IfNeeded(t.Context(), p.connection); !wasNeeded || err != nil {
		t.Fatalf("got %v, %v, want it to be needed", wasNeeded, err)
	}
	checkContents(t, contents(t, p.db(), "runs"), want)
	product, err := products.Get(t.Context(), p.db(), id)
	if err != nil || product.Name != "Goma nueva" || product.Quantity != 100-1-1-5 || product.ImageHash == "" {
		t.Errorf("got %+v, %v, want what the events say", product, err)
	}
	if saved, err := sales.Get(t.Context(), p.db(), sale); err != nil || saved.Ticket != "B-0001" {
		t.Errorf("got the sale %+v, %v", saved, err)
	}
	// This version does not know the color either, so there is nothing else to do until the next one.
	if count := p.count("SELECT count(*) FROM unapplied_events WHERE schema_version = ?", database.SchemaVersion()); count != 1 {
		t.Errorf("%d events are still to be applied, want 1", count)
	}
	if wasNeeded, err := IfNeeded(t.Context(), p.connection); wasNeeded || err != nil {
		t.Errorf("the second time: got %v, %v, want nothing to do", wasNeeded, err)
	}
	p.check(p.connection.Close())
	if got := p.files(); !slices.Equal(got, []string{"pos.db", "pos.db.made"}) {
		t.Errorf("got the files %q, want only the database", got)
	}
}
