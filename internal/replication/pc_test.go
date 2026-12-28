package replication

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/receipts"
	"pos/internal/sales"
	"pos/internal/store"
	"pos/internal/variables"
)

// pc is one of the PCs of a shop, with its own database.
type pc struct {
	*sql.DB
	devices.Identity
	t    *testing.T
	name string
	path string
}

func newPC(t *testing.T, name string) *pc {
	t.Helper()
	dir := t.TempDir()
	identity, err := devices.LoadIdentity(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := &pc{Identity: identity, t: t, name: name, path: filepath.Join(dir, "pos.db")}
	p.open()
	t.Cleanup(func() { p.Close() })
	return p
}

// open is what happens when the app starts.
func (p *pc) open() {
	p.t.Helper()
	db, err := database.Open(p.t.Context(), p.path, p.ID)
	if err != nil {
		p.t.Fatal(err)
	}
	p.DB = db
}

func (p *pc) restart() {
	p.t.Helper()
	p.check(p.Close())
	p.open()
}

// backUp returns the path of a copy of what there is now.
func (p *pc) backUp() string {
	p.t.Helper()
	copied := filepath.Join(p.t.TempDir(), "copy.db")
	p.check(database.Copy(p.t.Context(), p.DB, copied))
	return copied
}

// restore goes back to a copy, and loses what came after it.
func (p *pc) restore(copied string) {
	p.t.Helper()
	p.check(p.Close())
	content, err := os.ReadFile(copied)
	p.check(err)
	p.check(os.WriteFile(p.path, content, 0o600))
	p.open()
}

func (p *pc) check(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatalf("%s: %v", p.name, err)
	}
}

func (p *pc) receive(batch Batch) error {
	_, err := Receive(p.t.Context(), p.DB, batch)
	return err
}

// pull gets from another PC up to that many batches, or everything if it is below 0.
func (p *pc) pull(from *pc, batches int) {
	p.t.Helper()
	ctx := p.t.Context()
	progress, err := ReadProgress(ctx, p.DB)
	p.check(err)
	position, err := Shared(ctx, from.DB, progress)
	p.check(err)
	for ; batches != 0; batches-- {
		var batch Batch
		batch, position, err = Next(ctx, from.DB, progress, position)
		p.check(err)
		if len(batch.Events) == 0 {
			return
		}
		p.check(p.receive(batch))
		progress.Add(batch)
	}
}

// letIn links another PC to the network of this one.
func (p *pc) letIn(other *pc) {
	p.t.Helper()
	welcome, err := devices.Admit(p.t.Context(), p.DB, p.Identity, other.ID, other.name)
	p.check(err)
	other.check(devices.Join(other.t.Context(), other.DB, other.ID, welcome))
}

// network returns nothing if the PC is in none.
func (p *pc) network() string {
	p.t.Helper()
	membership, err := devices.ReadMembership(p.t.Context(), store.New(p.DB), p.ID)
	p.check(err)
	if membership == nil {
		return ""
	}
	return membership.NetworkID
}

func sync(pcs ...*pc) {
	// The last one gets everything in the first round, and gives it to the others in the second one.
	for range 2 {
		for i := range pcs {
			next := pcs[(i+1)%len(pcs)]
			next.t.Helper()
			next.pull(pcs[i], -1)
		}
	}
}

// tables has everything that comes from the events, in an order that does not depend on when it
// arrived. What each PC keeps for itself is not there.
var tables = map[string]string{
	"events":             "SELECT run_id, number, type, data, occurred_at FROM events ORDER BY run_id, number",
	"field_versions":     "SELECT * FROM field_versions ORDER BY record_id, field, run_id, number",
	"unapplied_events":   "SELECT * FROM unapplied_events ORDER BY run_id, number",
	"replaced_versions":  "SELECT * FROM replaced_versions ORDER BY run_id, number, field",
	"joined_records":     "SELECT * FROM joined_records ORDER BY record_id",
	"products":           "SELECT * FROM products WHERE is_example = 0 ORDER BY id",
	"dismissed_products": "SELECT * FROM dismissed_products ORDER BY product_id",
	"distinct_products":  "SELECT * FROM distinct_products ORDER BY product_id, other_id",
	"stock_moves":        "SELECT * FROM stock_moves WHERE units <> 0 ORDER BY product_id",
	"variables":          "SELECT * FROM variables ORDER BY id",
	"payment_settings":   "SELECT * FROM payment_settings",
	"receipt_design":     "SELECT * FROM receipt_design",
	"receipt_images":     "SELECT * FROM receipt_images ORDER BY id",
	"invoice_settings":   "SELECT * FROM invoice_settings",
	"invoices":           "SELECT * FROM invoices ORDER BY id",
	"devices":            "SELECT * FROM devices ORDER BY id",
	"members":            "SELECT * FROM members ORDER BY network_id, device_id, run_id, number",
	"sales":              "SELECT * FROM sales WHERE is_example = 0 ORDER BY id",
	"sale_items":         "SELECT sale_items.* FROM sale_items JOIN sales ON sales.id = sale_id WHERE is_example = 0 ORDER BY sale_id, position",
	"payments":           "SELECT payments.* FROM payments JOIN sales ON sales.id = sale_id WHERE is_example = 0 ORDER BY sale_id, position",
}

func (p *pc) rows(query string, args ...any) []string {
	p.t.Helper()
	rows, err := p.QueryContext(p.t.Context(), query, args...)
	p.check(err)
	defer rows.Close()
	columns, err := rows.Columns()
	p.check(err)
	var list []string
	for rows.Next() {
		values := make([]sql.NullString, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		p.check(rows.Scan(targets...))
		texts := make([]string, len(columns))
		for i, value := range values {
			texts[i] = "NULL"
			if value.Valid {
				texts[i] = value.String
			}
		}
		list = append(list, strings.Join(texts, "|"))
	}
	p.check(rows.Err())
	return list
}

// difference returns the first thing in which two PCs are not the same, or nothing.
func difference(a, b *pc) string {
	a.t.Helper()
	for table, query := range tables {
		inA, inB := a.rows(query), b.rows(query)
		for i := range max(len(inA), len(inB)) {
			rowA, rowB := "nothing", "nothing"
			if i < len(inA) {
				rowA = inA[i]
			}
			if i < len(inB) {
				rowB = inB[i]
			}
			if rowA != rowB {
				return fmt.Sprintf("%s:\n%s has %s\n%s has %s", table, a.name, rowA, b.name, rowB)
			}
		}
	}
	if inA, inB := a.digest(), b.digest(); !reflect.DeepEqual(inA, inB) {
		return fmt.Sprintf("the digest:\n%s has %x\n%s has %x", a.name, inA, b.name, inB)
	}
	return ""
}

func (p *pc) digest() Digest {
	p.t.Helper()
	digest, err := ReadDigest(p.t.Context(), p.DB)
	p.check(err)
	return digest
}

func checkSame(t *testing.T, pcs ...*pc) {
	t.Helper()
	for _, other := range pcs[1:] {
		if text := difference(pcs[0], other); text != "" {
			t.Errorf("the PCs are not the same in %s", text)
		}
	}
}

// What the user does. A price of 1 is enough for what is tested here.

func (p *pc) createProduct(name string, quantity int64) string {
	p.t.Helper()
	id, err := products.Create(p.t.Context(), p.DB, "", products.Details{
		Name: &name, Price: &products.Price{Formula: "1"}, Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: quantity},
	}, nil)
	p.check(err)
	return id
}

func (p *pc) updateProduct(id string, details products.Details) {
	p.t.Helper()
	p.check(products.Update(p.t.Context(), p.DB, id, "", details, nil))
}

func (p *pc) countProduct(id string, quantity int64) {
	p.t.Helper()
	p.updateProduct(id, products.Details{Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: quantity}})
}

func (p *pc) deleteProduct(id string) {
	p.t.Helper()
	p.check(products.Delete(p.t.Context(), p.DB, id))
}

func (p *pc) createVariable(name, formula string) string {
	p.t.Helper()
	id, err := variables.Create(p.t.Context(), p.DB, variables.Details{Name: &name, Definition: &variables.Definition{Formula: formula}})
	p.check(err)
	return id
}

func (p *pc) sell(product string, units int64) string {
	p.t.Helper()
	id := uuid.NewString()
	p.saveSale(id, product, units)
	return id
}

func (p *pc) saveSale(id, product string, units int64) {
	p.t.Helper()
	_, err := sales.Save(p.t.Context(), p.DB, id, sales.Details{
		Items:    []sales.Item{{ProductID: product, Name: "x", Quantity: units, PriceCents: 100}},
		Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 100 * units}},
	})
	p.check(err)
}

// sellUnlisted sells something that is not in the inventory.
func (p *pc) sellUnlisted(product, name string, units int64) {
	p.t.Helper()
	_, err := sales.Save(p.t.Context(), p.DB, uuid.NewString(), sales.Details{
		Items:    []sales.Item{{ProductID: product, Name: name, Quantity: units, PriceCents: 100, IsUnlisted: true}},
		Payments: []sales.Payment{{Method: payments.MethodTransfer, AmountCents: 100 * units}},
	})
	p.check(err)
}

// pending returns the IDs of what was sold and is still to be added.
func (p *pc) pending() []string {
	p.t.Helper()
	list, err := sales.ListPending(p.t.Context(), p.DB)
	p.check(err)
	var ids []string
	for _, product := range list {
		ids = append(ids, product.ID)
	}
	return ids
}

func (p *pc) addPending(product, name string, quantity int64) {
	p.t.Helper()
	p.check(sales.AddPending(p.t.Context(), p.DB, product, products.Details{
		Name: &name, Price: &products.Price{Formula: "1"}, Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: quantity},
	}, nil))
}

func (p *pc) cancel(sale string) {
	p.t.Helper()
	p.check(sales.Cancel(p.t.Context(), p.DB, sale))
}

// product returns nil if it is deleted, or if it is not in this PC.
func (p *pc) product(id string) *products.Product {
	p.t.Helper()
	product, err := products.Get(p.t.Context(), p.DB, id)
	if errors.Is(err, products.ErrNotFound) {
		return nil
	}
	p.check(err)
	return &product
}

func (p *pc) checkQuantity(id string, want int64) {
	p.t.Helper()
	if product := p.product(id); product == nil || product.Quantity != want {
		p.t.Errorf("%s: got %+v, want a quantity of %d", p.name, product, want)
	}
}

const receiptImageID = "00000000-0000-4000-8000-000000000001"

// newReceiptDesign has an image, and a type of component that this version does not know.
func newReceiptDesign(word string) receipts.Design {
	return receipts.Design{PaperWidthMM: 80, TextSize: receipts.SizeMedium, Components: []receipts.Component{
		{ID: "a", Type: "image", Options: map[string]json.RawMessage{"image": json.RawMessage(`"` + receiptImageID + `"`)}},
		{ID: "b", Type: "of_tomorrow", Options: map[string]json.RawMessage{"word": json.RawMessage(strconv.Quote(word))}},
		{ID: "c", Type: "items"}, {ID: "d", Type: "total"}, {ID: "e", Type: "notice"},
	}}
}
