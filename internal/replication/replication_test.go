package replication

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/receipts"
	"pos/internal/sales"
	"pos/internal/store"
	"pos/internal/variables"
)

func TestAnotherPCMakesTheSameFromTheEvents(t *testing.T) {
	a := newPC(t, "a")
	ctx := t.Context()
	image := &products.Image{MediaType: "image/png", Content: []byte("\x89PNG\r\n\x1a\n")}

	markup := a.createVariable("LAPICES", "30%")
	a.createVariable("LISTA", "LAPICES + 5")
	a.check(variables.Update(ctx, a.DB, markup, "", variables.Details{Name: new("GRAFITO")}))
	pencil, err := products.Create(ctx, a.DB, "", products.Details{
		Name: new("Lápiz"), Barcode: new("7790040147720"), Price: &products.Price{CostCents: new(int64(100)), Formula: "LISTA + IVA"},
	}, image)
	a.check(err)
	eraser := a.createProduct("Goma", 10)
	a.check(products.Update(ctx, a.DB, eraser, "", products.Details{Quantity: &products.QuantityChange{Kind: products.QuantityMove, Amount: -4}}, image))
	a.check(products.Update(ctx, a.DB, pencil, "", products.Details{Barcode: new("")}, &products.Image{MediaType: "image/png", Content: []byte("other")}))
	a.deleteProduct(a.createProduct("Regla", 1))
	a.deleteProduct(pencil)
	a.check(products.Restore(ctx, a.DB, pencil))
	a.check(variables.Delete(ctx, a.DB, markup))
	a.check(payments.Save(ctx, a.DB, payments.Settings{CashStepCents: 5_000}))
	a.check(receipts.Save(ctx, a.DB, newReceiptDesign("Kiosco"), map[string][]byte{receiptImageID: image.Content}))
	a.cancel(a.sell(eraser, 2))
	a.sell(eraser, 3)
	// An example never leaves its PC. But a sale can have one, and then it can become a product.
	a.check(products.CreateExamples(ctx, a.DB, 2))
	page, err := products.List(ctx, a.DB, "", 1)
	a.check(err)
	example := page.Products[0].ID
	a.sell(example, 4)
	a.sell(example, 1)
	a.updateProduct(example, products.Details{Name: new("Ñandú")})
	a.sell(example, 1)

	b := newPC(t, "b")
	b.pull(a, -1)
	checkSame(t, a, b)
	for _, id := range []string{pencil, eraser, example} {
		inA, inB := a.product(id), b.product(id)
		if inB == nil || inA.Formula != inB.Formula || inA.Quantity != inB.Quantity {
			t.Errorf("a has %+v, and b %+v", inA, inB)
		}
	}
	if left := b.rows("SELECT * FROM unapplied_events"); left != nil {
		t.Errorf("not applied: %q", left)
	}
}

func TestPCsLetInByOthersThatDoNotSeeEachOther(t *testing.T) {
	a, b, c, d := newPC(t, "a"), newPC(t, "b"), newPC(t, "c"), newPC(t, "d")
	a.letIn(b)
	sync(a, b)
	// Both give the next letter, and both let d in.
	a.letIn(c)
	b.letIn(d)
	a.letIn(d)
	sync(a, b, c, d)
	for _, p := range []*pc{a, b, c, d} {
		p.check(devices.FixLetter(t.Context(), p.DB, p.network(), p.ID))
	}
	sync(a, b, c, d)
	checkSame(t, a, b, c, d)
	list, err := devices.List(t.Context(), store.New(d.DB), d.network())
	d.check(err)
	letters := make(map[string]string)
	for _, device := range list {
		letters[device.Letter] = device.ID
	}
	if len(list) != 4 || len(letters) != 4 || letters["A"] != a.ID || letters["B"] != b.ID {
		t.Errorf("got %+v, want 4 PCs with their own letters", list)
	}

	// What each one sells has its letter.
	id := a.createProduct("Goma", 10)
	sync(a, b)
	a.sell(id, 1)
	b.sell(id, 1)
	b.sell(id, 1)
	sync(a, b)
	if got := a.rows("SELECT ticket_letter || ticket_number FROM sales ORDER BY 1"); !slices.Equal(got, []string{"A1", "B1", "B2"}) {
		t.Errorf("got the tickets %q", got)
	}
}

// trusts tells whether a PC takes another one for one of its network, once that one shows who let it in.
func (p *pc) trusts(other *pc) bool {
	p.t.Helper()
	read := func(p *pc) *devices.Membership {
		membership, err := devices.ReadMembership(p.t.Context(), store.New(p.DB), p.ID)
		p.check(err)
		return membership
	}
	own, shown := read(p), read(other)
	if own == nil || shown == nil || own.NetworkID != shown.NetworkID {
		return false
	}
	isTrusted, err := own.Trusts(p.t.Context(), store.New(p.DB), other.ID, shown.Admissions)
	p.check(err)
	return isTrusted
}

// pullOneByOne gets the events of another PC as if the connection broke after each one.
func (p *pc) pullOneByOne(from *pc, check func()) {
	p.t.Helper()
	progress, err := ReadProgress(p.t.Context(), p.DB)
	p.check(err)
	batch, _, err := Next(p.t.Context(), from.DB, progress, 0)
	p.check(err)
	for i := range batch.Events {
		p.check(p.receive(Batch{Runs: batch.Runs, Events: batch.Events[i : i+1]}))
		check()
	}
}

func (p *pc) remove(other *pc) {
	p.t.Helper()
	p.check(devices.Remove(p.t.Context(), p.DB, p.network(), other.ID, nil))
}

func TestAPCIsTakenOutAndComesBack(t *testing.T) {
	a, b, c := newPC(t, "a"), newPC(t, "b"), newPC(t, "c")
	a.letIn(b)
	a.letIn(c)
	sync(a, b, c)
	network := a.network()
	a.remove(b)
	c.pull(a, -1)
	if a.trusts(b) || c.trusts(b) || !c.trusts(a) {
		t.Error("the PC that was taken out is still in the network, or another one is not")
	}
	// It has not heard yet, so it lets another one in.
	d := newPC(t, "d")
	b.letIn(d)
	d.pull(b, -1)
	if !b.trusts(d) || a.trusts(d) || c.trusts(d) {
		t.Error("the PC that was taken out let another one in")
	}
	// The event can come to it through one that was still talking to it.
	b.pull(c, -1)
	if b.network() != "" {
		t.Error("it knows that it is out, and stays in the network")
	}

	// It comes back through a PC, while the other one only knows that it is out.
	a.letIn(b)
	b.createProduct("Goma", 1)
	check := func() {
		t.Helper()
		if b.network() != network || !b.trusts(a) || !a.trusts(b) || !c.trusts(b) {
			t.Fatal("the PC that came back is out of the network again")
		}
	}
	check()
	b.pullOneByOne(a, check)
	c.pullOneByOne(b, check)
	// Another PC takes it out without knowing that it has come back once more.
	a.remove(b)
	a.letIn(b)
	c.remove(b)
	sync(a, b, c, d)
	checkSame(t, a, b, c, d)
	check()

	// Two of them take each other out, and a third one hears both. They only come back if both let the other one in.
	b.remove(c)
	c.remove(b)
	sync(a, b, c, d)
	checkSame(t, a, b, c, d)
	if b.network() != "" || c.network() != "" || a.trusts(b) || a.trusts(c) {
		t.Errorf("got the networks %q of b and %q of c, want none", b.network(), c.network())
	}
	a.letIn(b)
	a.letIn(c)
	sync(a, b, c, d)
	check()
	if !b.trusts(c) || !c.trusts(b) {
		t.Error("two PCs that are back do not know each other")
	}
}

func TestAPCGoesToAnotherNetwork(t *testing.T) {
	a, b, other := newPC(t, "a"), newPC(t, "b"), newPC(t, "other")
	a.letIn(b)
	sync(a, b)
	b.check(devices.Leave(t.Context(), b.DB, b.ID))
	for range 5 {
		other.createProduct("Goma", 1)
	}
	other.letIn(b)
	check := func() {
		t.Helper()
		if !other.trusts(b) || !b.trusts(other) {
			t.Fatal("the PC is not in its new network")
		}
	}
	check()
	// What the first network said of it says nothing of this one, whatever the clocks say.
	b.pullOneByOne(other, check)
	other.pullOneByOne(b, check)
	if a.trusts(b) || b.network() == a.network() {
		t.Error("the PC is still in the network that it left")
	}
	list, err := devices.List(t.Context(), store.New(other.DB), other.network())
	other.check(err)
	if len(list) != 2 || list[0].Letter == list[1].Letter {
		t.Errorf("got the PCs %+v, want two with their own letters", list)
	}
}

func TestSalesOfTwoPCsAreAddedToTheStock(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 10)
	sync(a, b)
	a.sell(id, 1)
	b.sell(id, 2)
	cancelled := b.sell(id, 4)
	sync(a, b)
	a.checkQuantity(id, 3)

	// Two PCs can cancel the same sale without seeing each other, and it comes back once.
	a.cancel(cancelled)
	b.cancel(cancelled)
	sync(a, b)
	a.checkQuantity(id, 7)
	checkSame(t, a, b)

	// The last unit can also be sold twice.
	a.sell(id, 7)
	b.sell(id, 7)
	sync(a, b)
	b.checkQuantity(id, -7)
	checkSame(t, a, b)
}

func TestACountDoesNotLoseWhatMovedMeanwhile(t *testing.T) {
	for _, countsFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("counts first %t", countsFirst), func(t *testing.T) {
			a, b := newPC(t, "a"), newPC(t, "b")
			id := a.createProduct("Goma", 10)
			sync(a, b)
			if countsFirst {
				a.countProduct(id, 8)
				b.sell(id, 3)
			} else {
				b.sell(id, 3)
				a.countProduct(id, 8)
			}
			a.sell(id, 1)
			sync(a, b)
			a.checkQuantity(id, 8-3-1)
			checkSame(t, a, b)
			// Knowing about all of it, the count is the last word.
			b.countProduct(id, 9)
			sync(a, b)
			a.checkQuantity(id, 9)
		})
	}
}

func TestChangesOfDifferentFieldsAreAllKept(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 1)
	markup := a.createVariable("LAPICES", "30%")
	sync(a, b)
	a.updateProduct(id, products.Details{Name: new("Goma blanca")})
	b.updateProduct(id, products.Details{Barcode: new("A-1"), Price: &products.Price{CostCents: new(int64(100)), Formula: "LAPICES"}})
	a.check(variables.Update(t.Context(), a.DB, markup, "", variables.Details{Name: new("GRAFITO")}))
	b.check(variables.Update(t.Context(), b.DB, markup, "", variables.Details{Definition: &variables.Definition{Formula: "50%"}}))
	sync(a, b)
	checkSame(t, a, b)
	if got := a.product(id); got.Name != "Goma blanca" || got.Barcode != "A-1" || got.Formula != "GRAFITO" || *got.PriceCents != 150 {
		t.Errorf("got %+v", got)
	}
}

// Nobody can know which one is right, but all have to show the same, and keep both to ask.
func TestTwoChangesOfAFieldAreShownTheSameEverywhere(t *testing.T) {
	a, b, c := newPC(t, "a"), newPC(t, "b"), newPC(t, "c")
	id := a.createProduct("Goma", 1)
	sync(a, b, c)
	a.updateProduct(id, products.Details{Name: new("Goma blanca")})
	b.updateProduct(id, products.Details{Name: new("Goma negra")})
	// To c, they arrive in the other order.
	c.pull(b, -1)
	sync(a, b, c)
	checkSame(t, a, b, c)
	const names = "SELECT count(*) FROM field_versions WHERE field = 'name'"
	if got := c.rows(names); got[0] != "2" {
		t.Errorf("%s versions of the name, want both", got[0])
	}
	// Whoever changes it now has seen both.
	c.updateProduct(id, products.Details{Name: new("Goma gris")})
	sync(a, b, c)
	checkSame(t, a, b, c)
	if got := a.rows(names); got[0] != "1" || a.product(id).Name != "Goma gris" {
		t.Errorf("%s versions of the name, and it is %q", got[0], a.product(id).Name)
	}
}

func TestDeletingDoesNotHideAChangeThatItDidNotSee(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 5)
	markup := a.createVariable("LAPICES", "30%")
	sync(a, b)
	a.deleteProduct(id)
	a.check(variables.Delete(t.Context(), a.DB, markup))
	b.updateProduct(id, products.Details{Name: new("Goma blanca")})
	b.check(variables.Update(t.Context(), b.DB, markup, "", variables.Details{Name: new("GRAFITO")}))
	sync(a, b)
	checkSame(t, a, b)
	if got := a.product(id); got == nil || got.Name != "Goma blanca" {
		t.Errorf("got %+v, want the product with its new name", got)
	}
	if got := a.rows("SELECT name FROM variables WHERE deleted_at IS NULL AND name <> 'IVA'"); !slices.Equal(got, []string{"GRAFITO"}) {
		t.Errorf("got the variables %q, want GRAFITO", got)
	}

	// A sale is not a change of the product.
	a.sell(id, 1)
	b.deleteProduct(id)
	sync(a, b)
	checkSame(t, a, b)
	if got := a.product(id); got != nil {
		t.Errorf("got %+v, want it deleted", got)
	}
	a.check(products.Restore(t.Context(), a.DB, id))
	a.checkQuantity(id, 4)
}

func TestWhatTwoPCsRepeatIsKept(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	for _, p := range []*pc{a, b} {
		id := p.createProduct("Goma de "+p.name, 1)
		p.updateProduct(id, products.Details{Barcode: new("A-1")})
		p.createVariable("LAPICES", "30%")
		p.createVariable("LISTA", "LAPICES + 5")
	}
	sync(a, b)
	checkSame(t, a, b)
	list, err := products.ListByBarcode(t.Context(), a.DB, "A-1")
	if err != nil || len(list) != 2 {
		t.Errorf("got %+v, %v; want both products", list, err)
	}
	all, err := variables.List(t.Context(), b.DB)
	b.check(err)
	var names []string
	for _, variable := range all {
		names = append(names, variable.Name+"="+variable.Formula)
	}
	slices.Sort(names)
	// Each list goes on with the markup of its PC, whichever has the number.
	straight := []string{"IVA=21%", "LAPICES=30%", "LAPICES_2=30%", "LISTA=LAPICES + 5", "LISTA_2=LAPICES_2 + 5"}
	crossed := []string{"IVA=21%", "LAPICES=30%", "LAPICES_2=30%", "LISTA=LAPICES_2 + 5", "LISTA_2=LAPICES + 5"}
	if !slices.Equal(names, straight) && !slices.Equal(names, crossed) {
		t.Errorf("got %q", names)
	}
}

func TestVariablesThatLeadToEachOther(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	one, two := a.createVariable("UNO", "1"), a.createVariable("DOS", "2")
	id := a.createProduct("Goma", 1)
	a.updateProduct(id, products.Details{Price: &products.Price{Formula: "UNO + 1"}})
	sync(a, b)
	a.check(variables.Update(t.Context(), a.DB, one, "", variables.Details{Definition: &variables.Definition{Formula: "DOS + 5"}}))
	b.check(variables.Update(t.Context(), b.DB, two, "", variables.Details{Definition: &variables.Definition{Formula: "UNO + 7"}}))
	sync(a, b)
	checkSame(t, a, b)
	if got := a.product(id); got.PriceCents != nil || got.Formula != "UNO + 1" {
		t.Errorf("got %+v, want no price", got)
	}
	a.check(variables.Delete(t.Context(), a.DB, one))
	a.check(variables.Delete(t.Context(), a.DB, two))
	if got := a.product(id); got.PriceCents != nil {
		t.Errorf("got %+v, want no price", got)
	}
	a.updateProduct(id, products.Details{Price: &products.Price{Formula: "3"}})
	if got := a.product(id); got.PriceCents == nil || *got.PriceCents != 300 {
		t.Errorf("got %+v, want 300 cents", got)
	}
}

// After restoring an old copy, a PC does not have its last sales. The others give them back, and the new
// ones do not take their numbers.
func TestAnOldCopyIsBroughtUpToDate(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 10)
	copied := a.backUp()
	a.sell(id, 1)
	lost := a.sell(id, 2)
	sync(a, b)
	a.restore(copied)
	a.checkQuantity(id, 10)
	a.sell(id, 4)
	// The screen can still have a sale that was saved, and ask for it again. The last time counts.
	a.saveSale(lost, id, 1)
	sync(a, b)
	checkSame(t, a, b)
	a.checkQuantity(id, 10-1-4-1)

	b.cancel(lost)
	sync(a, b)
	a.checkQuantity(id, 10-1-4)
}

// The screen may also have a product that was created after the copy.
func TestASaleCanKnowAProductThatIsNotHere(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	copied := a.backUp()
	id := a.createProduct("Goma", 10)
	sync(a, b)
	a.restore(copied)
	a.sell(id, 3)
	sync(a, b)
	checkSame(t, a, b)
	a.checkQuantity(id, 7)
}

// After repairing a damaged database, a PC may not know which events it lost. Then it gets them after those that need them.
func TestAnEventWaitsForThoseThatItNeeds(t *testing.T) {
	a, b, c := newPC(t, "a"), newPC(t, "b"), newPC(t, "c")
	var id, repeated, sale, variable string
	// Each event is of another run, so they can arrive in any order.
	for _, step := range []func(){
		func() { id = a.createProduct("Goma", 10) },
		func() { a.updateProduct(id, products.Details{Barcode: new("7790001")}) },
		func() { a.updateProduct(id, products.Details{Barcode: new("7790002")}) },
		func() { a.countProduct(id, 9) },
		func() {
			repeated = b.createProduct("Goma", 5)
			a.pull(b, -1)
		},
		func() {
			conflict := a.onlyConflict()
			a.check(products.Join(t.Context(), a.DB, id, repeated, conflict.Revision, products.Choices{}))
		},
		func() { sale = a.sell(repeated, 2) },
		func() { a.cancel(sale) },
		func() {
			_, revision := a.separations(id)
			_, err := products.Separate(t.Context(), a.DB, id, revision, products.SeparationChoice{RecordID: repeated, Kept: 3, Separated: 4})
			a.check(err)
		},
		func() { variable = a.createVariable("Ganancia", "+30%") },
		func() { a.check(variables.Delete(t.Context(), a.DB, variable)) },
		func() { a.letIn(b) },
		func() { a.check(devices.Rename(t.Context(), a.DB, b.ID, "Depósito")) },
	} {
		step()
		a.restart()
	}
	batch, _, err := Next(t.Context(), a.DB, Progress{}, 0)
	a.check(err)
	for _, event := range slices.Backward(batch.Events) {
		if event.Number == 1 {
			c.check(c.receive(Batch{Runs: batch.Runs, Events: []events.Event{event}}))
		}
	}
	c.pull(a, -1)
	checkSame(t, a, c)
	if waiting := c.rows("SELECT * FROM unapplied_events"); len(waiting) > 0 {
		t.Errorf("still waiting: %q", waiting)
	}
}

// This version applies what it knows of an event that waited, and keeps that there is more, as if it had come in order.
func TestAnEventThatWaitedMayHaveSomethingNewer(t *testing.T) {
	inOrder, late := newPC(t, "in order"), newPC(t, "late")
	created := Batch{Runs: []Run{{ID: "first", DeviceID: "c", StartedAt: 1}}, Events: []events.Event{{
		Version: events.Version{RunID: "first", Number: 1}, Type: products.ChangeType, OccurredAt: 1,
		Data: `{"id":"x","createdAt":1,"changes":{"name":{"value":"Goma","replaces":[]}}}`,
	}}}
	changed := Batch{Runs: []Run{{ID: "second", DeviceID: "c", StartedAt: 2}}, Events: []events.Event{{
		Version: events.Version{RunID: "second", Number: 1}, Type: products.ChangeType, OccurredAt: 2,
		Data: `{"id":"x","changes":{"barcode":{"value":"A-1","replaces":[]}},"weight":3}`,
	}}}
	for _, batch := range []Batch{created, changed} {
		inOrder.check(inOrder.receive(batch))
	}
	for _, batch := range []Batch{changed, created} {
		late.check(late.receive(batch))
	}
	checkSame(t, inOrder, late)
	if got := late.rows("SELECT run_id, is_waiting FROM unapplied_events"); !slices.Equal(got, []string{"second|0"}) {
		t.Errorf("got %q, want the one that this version does not know whole", got)
	}
	if got := late.product("x").Barcode; got != "A-1" {
		t.Errorf("got the barcode %q", got)
	}
}

func TestEventsThatMakeNoSenseArePassedOn(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 1)
	run := Run{ID: "newer", DeviceID: "c", StartedAt: 1}
	sent := Batch{Runs: []Run{run}}
	for i, event := range []events.Event{
		{Type: "invoice_sent", Data: `{"id":"x","changes":{"name":{"value":1,"replaces":[]}}}`},
		{Type: products.ChangeType, Data: `[]`},
		{Type: products.ChangeType, Data: `{"id":"` + id + `","changes":{"price":{"value":{"costCents":1,"formula":"max(1)"},"replaces":[]}}}`},
		{Type: products.ChangeType, Data: `{"id":"` + id + `","changes":{"name":{"value":"","replaces":[]}}}`},
		{Type: products.ChangeType, Data: `{"id":"nobody created it","changes":{"barcode":{"value":"1","replaces":[]}}}`},
		{Type: variables.ChangeType, Data: `{"id":"v","changes":{"name":{"value":"X","replaces":[]}}}`},
		{Type: "sale_cancelled", Data: `{"id":"unknown"}`},
		{Type: "sale_made", Data: `{"id":"s","ticket":{"letter":"C","number":1},"items":[{"productId":"` + id + `","name":"x","quantity":1,"priceCents":-1}]}`},
		{Type: products.ChangeType, Data: `{"id":"` + id + `","changes":{"name":{"value":"Goma nueva","replaces":[]},"color":{"value":"red","replaces":[]}},"weight":3}`},
		{Type: "sale_made", Data: `{"id":"s","ticket":{"letter":"C","number":1},"items":[{"productId":"` + id + `","name":"x","quantity":1,"priceCents":1}],"paid":[]}`},
		{Type: products.ChangeType, Data: `{"id":"` + id + `","changes":{"image":{"hash":"x","replaces":[]}}}`},
		{Type: products.SeparateType, Data: `{"id":"` + id + `","recordId":"` + id + `","newId":"nobody joined it"}`},
	} {
		event.Version = events.Version{RunID: run.ID, Number: int64(i + 1)}
		event.OccurredAt = time.Now().Add(time.Hour).UnixMilli()
		sent.Events = append(sent.Events, event)
	}
	a.check(a.receive(sent))
	b.pull(a, -1)
	checkSame(t, a, b)
	// Of 9 and 11, this version only knows a part.
	if got := b.rows("SELECT count(*), group_concat(number) FROM unapplied_events"); got[0] != "12|1,2,3,4,5,6,7,8,9,10,11,12" {
		t.Errorf("not applied: %s", got[0])
	}
	if got := b.product(id); got.Name != "Goma nueva" || got.Quantity != 1 || *got.PriceCents != 100 || got.ImageHash != "" {
		t.Errorf("got %+v, want only its name changed", got)
	}
	if missing, err := products.ListMissingImages(t.Context(), b.DB); err != nil || len(missing) > 0 {
		t.Errorf("got the missing images %q, %v, want none", missing, err)
	}
}

func TestReceiveIgnoresWhatItHasAndRejectsAGap(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 10)
	a.sell(id, 1)
	a.sell(id, 1)
	batch, _, err := Next(t.Context(), a.DB, Progress{}, 0)
	a.check(err)
	send := func(from, to int) error {
		return b.receive(Batch{Runs: batch.Runs, Events: batch.Events[from:to]})
	}
	if err := send(1, 3); !errors.Is(err, ErrGap) {
		t.Errorf("got %v, want ErrGap", err)
	}
	b.check(send(0, 2))
	// What arrives with a gap is not saved at all.
	if err := b.receive(Batch{Runs: batch.Runs, Events: []events.Event{batch.Events[2], {
		Version: events.Version{RunID: batch.Runs[0].ID, Number: 5}, Type: "x", Data: "{}",
	}}}); !errors.Is(err, ErrGap) {
		t.Errorf("got %v, want ErrGap", err)
	}
	b.checkQuantity(id, 9)
	b.check(send(0, 3))
	saved, err := Receive(t.Context(), b.DB, Batch{Runs: batch.Runs, Events: batch.Events[:1]})
	if run := batch.Runs[0].ID; err != nil || saved[run] != 3 {
		t.Errorf("got %v, %v; want the last number that it has, 3", saved, err)
	}
	b.checkQuantity(id, 8)
	checkSame(t, a, b)
}

func TestBatchesAreBounded(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 1000)
	for range maxEvents {
		a.sell(id, 1)
	}
	first, position, err := Next(t.Context(), a.DB, Progress{}, 0)
	a.check(err)
	second, _, err := Next(t.Context(), a.DB, Progress{}, position)
	a.check(err)
	if len(first.Events) != maxEvents || len(second.Events) != 1 {
		t.Errorf("got %d and %d events, want %d and 1", len(first.Events), len(second.Events), maxEvents)
	}

	large := Batch{Runs: []Run{{ID: "large", DeviceID: "c"}}}
	for number := range 4 {
		large.Events = append(large.Events, events.Event{
			Version: events.Version{RunID: "large", Number: int64(number + 1)}, Type: "large", Data: `"` + strings.Repeat("x", maxDataBytes/3) + `"`,
		})
	}
	b.check(b.receive(large))
	got, position, err := Next(t.Context(), b.DB, Progress{}, 0)
	b.check(err)
	rest, _, err := Next(t.Context(), b.DB, Progress{}, position)
	b.check(err)
	if len(got.Events) != 2 || len(rest.Events) != 2 {
		t.Errorf("got %d and %d events, want 2 and 2", len(got.Events), len(rest.Events))
	}
	sync(a, b)
	checkSame(t, a, b)
}

// checkSame tells that two PCs with the same events have the same one.
func TestTheDigestTellsWhatChanged(t *testing.T) {
	a := newPC(t, "a")
	pen := a.createProduct("Lapicera", 10)
	a.sell(pen, 1)
	last := a.digest()

	a.sell(pen, 1)
	if now := a.digest(); bytes.Equal(now.Source, last.Source) || bytes.Equal(now.Tables, last.Tables) {
		t.Errorf("after a sale: got %x, and it was %x before", now, last)
	}
	last = a.digest()
	a.restart()
	a.check(products.CreateExamples(t.Context(), a.DB, 2))
	if now := a.digest(); !reflect.DeepEqual(now, last) {
		t.Errorf("after what is only in this PC: got %x, and it was %x before", now, last)
	}
	// None of these comes from an event.
	for _, statement := range []string{
		"UPDATE products SET quantity = quantity + 1",
		"UPDATE variables SET name = 'OTRA'",
		"UPDATE payment_settings SET cash_step_cents = 12300",
		"UPDATE receipt_design SET design = '{}'",
		"UPDATE sales SET cancelled_at = 1",
		"DELETE FROM sales",
	} {
		_, err := a.ExecContext(t.Context(), statement)
		a.check(err)
		now := a.digest()
		if !bytes.Equal(now.Source, last.Source) || bytes.Equal(now.Tables, last.Tables) {
			t.Errorf("after %s: got %x, and it was %x before", statement, now, last)
		}
		last = now
	}
}

func TestWhatIsPendingIsTheSameInAllThePCs(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	bread, candle, bag := uuid.NewString(), uuid.NewString(), uuid.NewString()
	a.sellUnlisted(bread, "Pan", 2)
	a.sellUnlisted(candle, "Vela", 1)
	a.sellUnlisted(bag, "Bolsa", 1)
	sync(a, b)
	if got := b.pending(); len(got) != 3 {
		t.Fatalf("got %v, want the three", got)
	}

	// While they do not see each other, one sells more of what the other one adds.
	b.addPending(bread, "Pan", 10)
	b.check(sales.DismissPending(t.Context(), b.DB, candle))
	a.sellUnlisted(bread, "Pan", 3)
	// What one adds wins over the other one, that did not want it.
	b.check(sales.DismissPending(t.Context(), b.DB, bag))
	a.addPending(bag, "Bolsa", 5)
	sync(a, b)
	checkSame(t, a, b)
	for _, p := range []*pc{a, b} {
		if got := p.pending(); len(got) != 0 {
			t.Errorf("%s still has %v", p.name, got)
		}
		if got := p.product(bread); got == nil || got.Quantity != 10-3 {
			t.Errorf("%s has %+v, want 7 units", p.name, got)
		}
		if p.product(bag) == nil || p.product(candle) != nil {
			t.Errorf("%s does not have only what was added", p.name)
		}
	}
}

func TestTwoPCsCanAddTheSamePendingProduct(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	bread := uuid.NewString()
	a.sellUnlisted(bread, "Pan", 2)
	sync(a, b)
	a.addPending(bread, "Pan", 10)
	time.Sleep(2 * time.Millisecond)
	b.addPending(bread, "Pan casero", 10)
	sync(a, b)
	checkSame(t, a, b)
	// It is one product, and the user chooses the name.
	if got := a.rows("SELECT quantity FROM products"); !slices.Equal(got, []string{"10"}) {
		t.Errorf("got the quantities %v, want one product with 10", got)
	}
	if list, _, err := products.ListConflicts(t.Context(), a.DB, 9); err != nil || len(list) != 1 {
		t.Errorf("got %d conflicts, %v; want that of the name", len(list), err)
	}
}

// An event stays in the database, so if the app closed because of it, it would close each time that it is opened.
func TestAMistakeWithAnEventIsKeptApart(t *testing.T) {
	const eventType = "mistake"
	known := appliers
	t.Cleanup(func() { appliers = known })
	appliers = append(slices.Clone(known), events.Applier{
		Type:  eventType,
		Check: func(events.Event) error { return nil },
		Apply: func(ctx context.Context, queries *store.Queries, _ events.Event) error {
			if err := queries.SaveImage(ctx, store.SaveImageParams{Hash: "half", MediaType: "image/png", Content: []byte{1}}); err != nil {
				return err
			}
			panic("a mistake")
		},
	})
	p := newPC(t, "a")
	p.check(p.receive(Batch{Runs: []Run{{ID: "other", DeviceID: "c", StartedAt: 1}}, Events: []events.Event{
		{Version: events.Version{RunID: "other", Number: 1}, Type: eventType, OccurredAt: 1, Data: `{}`},
		{
			Version: events.Version{RunID: "other", Number: 2}, Type: products.ChangeType, OccurredAt: 1,
			Data: `{"id":"x","createdAt":1,"changes":{"name":{"value":"Goma","replaces":[]}}}`,
		},
	}}))
	if got := p.rows("SELECT number FROM unapplied_events"); !slices.Equal(got, []string{"1"}) {
		t.Errorf("got %q in unapplied_events", got)
	}
	if got := p.rows("SELECT count(*) FROM images"); got[0] != "0" {
		t.Errorf("a half of it stayed: %s images", got[0])
	}
	if got := p.product("x").Name; got != "Goma" {
		t.Errorf("the next one was not applied: got %q", got)
	}
}
