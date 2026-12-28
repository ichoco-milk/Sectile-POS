package rebuild

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/invoices"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/receipts"
	"pos/internal/sales"
	"pos/internal/store"
	"pos/internal/variables"
)

// releases has a folder for each version that was released, with a database that it left and what it showed of it. They are
// never written again: somebody may have data like that.
const releases = "testdata/releases"

// shown is what a version showed, by what it is about. It has its own names instead of those of the types of the app, so that it
// can be read when those change. A later version may show more things, but these ones have to be the same.
type shown struct {
	DeviceID string                    `json:"deviceId"`
	Records  map[string]map[string]any `json:"records"`
}

func (p *pc) shown() shown {
	p.t.Helper()
	ctx, db := p.t.Context(), p.db()
	records := make(map[string]map[string]any)
	for number, count := int64(1), int64(1); number <= count; number++ {
		page, err := products.List(ctx, db, "", number)
		p.check(err)
		count = page.Count
		for _, product := range page.Products {
			records["product "+product.ID] = map[string]any{
				"name": product.Name, "barcode": product.Barcode, "cost": product.CostCents, "formula": product.Formula,
				"units": product.Quantity, "price": product.PriceCents, "profit": product.ProfitCents, "image": product.ImageHash,
			}
		}
	}
	list, err := variables.List(ctx, db)
	p.check(err)
	for _, variable := range list {
		records["variable "+variable.ID] = map[string]any{"name": variable.Name, "formula": variable.Formula, "isTax": variable.IsTax}
	}
	for _, id := range p.ids("sales") {
		sale, err := sales.Get(ctx, db, id)
		p.check(err)
		items, paid := []any{}, []any{}
		for _, item := range sale.Items {
			items = append(items, []any{item.ProductID, item.Name, item.Quantity, item.PriceCents})
		}
		for _, payment := range sale.Payments {
			paid = append(paid, []any{payment.Method, payment.AmountCents, payment.ReceivedCents, payment.TransferID})
		}
		records["sale "+id] = map[string]any{
			"ticket": sale.Ticket, "soldAt": sale.SoldAt.UnixMilli(), "isCancelled": sale.CancelledAt != nil, "items": items, "payments": paid,
		}
	}
	keyring, err := invoices.OpenKeyring(p.t.TempDir())
	p.check(err)
	office := invoices.NewOffice(p.connection, keyring, nil, slog.New(slog.DiscardHandler))
	for _, id := range p.ids("invoices") {
		invoice, err := office.Get(ctx, db, id)
		p.check(err)
		records["invoice "+id] = map[string]any{
			"sale": invoice.SaleID, "type": invoice.Type, "point": invoice.PointOfSale, "number": invoice.Number, "day": invoice.Day,
			"total": invoice.Summary.TotalCents, "status": invoice.Status, "cae": invoice.CAE, "caeDue": invoice.CAEDue, "issuer": invoice.Issuer.CUIT,
			"items": len(invoice.Items),
		}
	}
	issuer, err := invoices.GetSettings(ctx, db)
	p.check(err)
	records["settings of invoices"] = map[string]any{
		"cuit": issuer.CUIT, "name": issuer.Name, "address": issuer.Address, "identifyFrom": issuer.IdentifyFromCents, "vat": issuer.DefaultVAT,
	}
	charging, err := payments.Get(ctx, db)
	p.check(err)
	records["settings of payments"] = map[string]any{"cashStep": charging.CashStepCents, "alias": charging.TransferAlias}
	design, err := receipts.Get(ctx, db)
	p.check(err)
	records["settings of receipts"] = map[string]any{"design": design.Design, "images": design.Images}
	membership, err := devices.ReadMembership(ctx, store.New(db), p.connection.DeviceID())
	p.check(err)
	records["network"] = map[string]any{"id": membership.NetworkID}

	// As it comes back from the file.
	encoded, err := json.Marshal(shown{p.connection.DeviceID(), records})
	p.check(err)
	return decode[shown](p.t, encoded)
}

func decode[T any](t *testing.T, encoded []byte) (value T) {
	t.Helper()
	if err := json.Unmarshal(encoded, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (p *pc) ids(table string) (ids []string) {
	p.t.Helper()
	rows, err := p.db().QueryContext(p.t.Context(), "SELECT id FROM "+table)
	p.check(err)
	defer rows.Close()
	for rows.Next() {
		var id string
		p.check(rows.Scan(&id))
		ids = append(ids, id)
	}
	p.check(rows.Err())
	return ids
}

// checkShows fails if something is not as it was.
func (p *pc) checkShows(when string, before shown) {
	p.t.Helper()
	now := p.shown()
	for name, record := range before.Records {
		for field, want := range record {
			if got := now.Records[name][field]; !reflect.DeepEqual(got, want) {
				p.t.Errorf("%s, the %s of the %s is %v, want %v", when, field, name, got, want)
			}
		}
	}
}

func TestTheDataOfEachReleaseStaysTheSame(t *testing.T) {
	entries, err := os.ReadDir(releases)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		t.Run(entry.Name(), func(t *testing.T) {
			t.Parallel()
			encoded, err := os.ReadFile(filepath.Join(releases, entry.Name(), "shown.json"))
			if err != nil {
				t.Fatal(err)
			}
			before := decode[shown](t, encoded)
			folder := t.TempDir()
			unpack(t, filepath.Join(releases, entry.Name(), "pos.db.gz"), filepath.Join(folder, "pos.db"))
			p := openPC(t, devices.Identity{ID: before.DeviceID}, folder)

			p.checkShows("just opened", before)
			_, err = IfNeeded(t.Context(), p.connection)
			p.check(err)
			if count := p.count("SELECT count(*) FROM unapplied_events"); count != 0 {
				t.Errorf("this version does not know %d of its events", count)
			}
			_, err = again(t.Context(), p.connection)
			p.check(err)
			p.checkShows("made again from the events", before)
		})
	}
}

func unpack(t *testing.T, from, to string) {
	t.Helper()
	packed, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

// fillForRelease leaves something of all that the app keeps.
func (p *pc) fillForRelease() {
	p.t.Helper()
	ctx, db := p.t.Context(), p.db()
	productID := p.fill()
	tax, err := variables.Create(ctx, db, variables.Details{Name: new("IMPUESTO"), Definition: &variables.Definition{Formula: "21%", IsTax: true}})
	p.check(err)
	_, err = variables.Create(ctx, db, variables.Details{Name: new("CUADERNOS"), Definition: &variables.Definition{Formula: "40% + IMPUESTO"}})
	p.check(err)
	notebook, err := products.Create(ctx, db, "", products.Details{
		Name: new("Cuaderno"), Barcode: new("7790001000019"), Quantity: &products.QuantityChange{Kind: products.QuantityMove, Amount: 12},
		Price: &products.Price{CostCents: new(int64(123_450)), Formula: "CUADERNOS"},
	}, photoOf("cuaderno"))
	p.check(err)
	p.check(products.Update(ctx, db, notebook, "", products.Details{Quantity: &products.QuantityChange{Kind: products.QuantityMove, Amount: -2}}, nil))
	p.check(variables.Update(ctx, db, tax, "", variables.Details{Definition: &variables.Definition{Formula: "10,5%", IsTax: true}}))
	deleted := p.createProduct("Tijera", nil)
	p.check(products.Delete(ctx, db, deleted))
	p.check(payments.Save(ctx, db, payments.Settings{CashStepCents: 5_000, TransferAlias: "kiosco.mitre.mp"}))
	_, err = sales.Save(ctx, db, uuid.NewString(), sales.Details{
		Items: []sales.Item{{ProductID: notebook, Name: "Cuaderno", Quantity: 3, PriceCents: 190_000}, {ProductID: productID, Name: "Goma", Quantity: 1, PriceCents: 100}},
		Payments: []sales.Payment{
			{Method: payments.MethodTransfer, AmountCents: 70_100, TransferID: new("1234567890")},
			{Method: payments.MethodCash, AmountCents: 500_000, ReceivedCents: new(int64(600_000))},
		},
	})
	p.check(err)
}

// TestWriteRelease writes the files of a version that is about to be released. Only the release runs it: see Taskfile.yml.
func TestWriteRelease(t *testing.T) {
	version := os.Getenv("POS_RELEASE")
	if version == "" {
		t.Skip("POS_RELEASE has no version")
	}
	p := newPC(t)
	p.fillForRelease()
	if count := p.count("SELECT count(*) FROM unapplied_events"); count != 0 {
		t.Fatalf("%d events were not applied", count)
	}
	encoded, err := json.MarshalIndent(p.shown(), "", " ")
	p.check(err)
	copied := filepath.Join(t.TempDir(), "copy.db")
	p.check(database.Copy(t.Context(), p.db(), copied))
	content, err := os.ReadFile(copied)
	p.check(err)
	var packed bytes.Buffer
	writer, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	p.check(err)
	_, err = writer.Write(content)
	p.check(err)
	p.check(writer.Close())
	dir := filepath.Join(releases, version)
	p.check(os.MkdirAll(dir, 0o755))
	p.check(os.WriteFile(filepath.Join(dir, "pos.db.gz"), packed.Bytes(), 0o644))
	p.check(os.WriteFile(filepath.Join(dir, "shown.json"), append(encoded, '\n'), 0o644))
}
