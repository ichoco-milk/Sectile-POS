package replication

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"pos/internal/conflicts"
	"pos/internal/devices"
	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/receipts"
	"pos/internal/sales"
	"pos/internal/variables"
)

// go test ./internal/replication -run Random -histories 1000
var histories = flag.Int("histories", 12, "how many random histories to try")

// Whatever several PCs do, however they get to see each other, in the end they have the same. The
// histories have cuts, old copies that are restored, folders that are copied to another PC and wrong clocks.
func TestRandomHistories(t *testing.T) {
	first := rand.Uint64()
	for i := range uint64(*histories) {
		t.Run(fmt.Sprint(first+i), func(t *testing.T) {
			t.Parallel()
			newHistory(t, rand.New(rand.NewPCG(first+i, 0))).run(120)
		})
	}
}

type history struct {
	*rand.Rand
	t   *testing.T
	pcs []*pc
	// copies are those that each PC made.
	copies map[*pc][]string
	// forms are those that each PC left open.
	forms map[*pc][]form
	// counts tells whether the units are counted again. If not, it is known how many there must be.
	counts bool
}

// form is a product as it was when somebody opened its form.
type form struct{ product, revision string }

func newHistory(t *testing.T, random *rand.Rand) *history {
	h := &history{Rand: random, t: t, copies: make(map[*pc][]string), forms: make(map[*pc][]form), counts: random.IntN(2) == 0}
	for i := range 2 + random.IntN(3) {
		h.pcs = append(h.pcs, newPC(t, fmt.Sprintf("pc%d", i)))
	}
	return h
}

func (h *history) run(steps int) {
	for range steps {
		h.step(h.pcs[h.IntN(len(h.pcs))])
	}
	sync(h.pcs...)
	checkSame(h.t, h.pcs...)
	h.checkWithOtherClocks()
	h.checkStock()
	h.checkEverythingCanBeDecided(h.pcs[h.IntN(len(h.pcs))])
	sync(h.pcs...)
	checkSame(h.t, h.pcs...)
	h.checkStock()
	for _, problem := range h.pcs[0].rows("SELECT * FROM unapplied_events") {
		h.t.Errorf("not applied: %s", problem)
	}
}

// checkEverythingCanBeDecided leaves nothing for somebody to decide.
func (h *history) checkEverythingCanBeDecided(p *pc) {
	h.t.Helper()
	const many = 500
	for range many {
		if !h.decide(p) {
			return
		}
	}
	h.t.Errorf("there is still something to decide after deciding %d times", many)
}

// decide is what the user does with something that several PCs said, if there is anything.
func (h *history) decide(p *pc) bool {
	h.t.Helper()
	ctx := h.t.Context()
	aboutVariables, err := variables.ListConflicts(ctx, p.DB)
	p.check(err)
	if len(aboutVariables) > 0 {
		h.decideVariable(p, aboutVariables[h.IntN(len(aboutVariables))])
		return true
	}
	aboutProducts, _, err := products.ListConflicts(ctx, p.DB, 1000)
	p.check(err)
	if len(aboutProducts) == 0 {
		return false
	}
	conflict := aboutProducts[h.IntN(len(aboutProducts))]
	ids := []string{conflict.Products[0].ID}
	if len(conflict.Products) == 2 {
		ids = append(ids, conflict.Products[1].ID)
		h.Shuffle(2, func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	}
	if len(ids) == 2 && h.IntN(4) == 0 {
		p.check(products.Distinguish(ctx, p.DB, ids[0], ids[1]))
		return true
	}
	var choices products.Choices
	for _, side := range conflict.Sides {
		// Not all of them have to be chosen.
		if name := side.Said.Name; name != nil && h.IntN(2) == 0 {
			choices.Name = &name.Version
		}
		if barcode := side.Said.Barcode; barcode != nil && h.IntN(2) == 0 {
			choices.Barcode = &barcode.Version
		}
		if price := side.Said.Price; price != nil && h.IntN(2) == 0 {
			choices.Price = &price.Version
		}
		if quantity := side.Said.Quantity; quantity != nil && h.counts {
			choices.Quantity = &quantity.Value
		}
		if isDeleted := side.Said.IsDeleted; isDeleted != nil {
			choices.IsDeleted = new(h.IntN(2) == 0)
		}
	}
	if len(ids) == 2 {
		p.check(products.Join(ctx, p.DB, ids[0], ids[1], conflict.Revision, choices))
	} else {
		p.check(products.Settle(ctx, p.DB, ids[0], conflict.Revision, choices))
	}
	return true
}

func (h *history) decideVariable(p *pc, conflict variables.Conflict) {
	h.t.Helper()
	ctx := h.t.Context()
	var formulaErr *formula.Error
	if len(conflict.Variables) == 1 {
		choices := variables.Choices{}
		for _, side := range conflict.Sides {
			if name := side.Said.Name; name != nil && h.IntN(2) == 0 {
				choices.Name = &name.Version
			}
			if definition := side.Said.Definition; definition != nil && h.IntN(2) == 0 {
				choices.Definition = &definition.Version
			}
			if side.Said.IsDeleted != nil {
				choices.IsDeleted = new(h.IntN(2) == 0)
			}
		}
		id := conflict.Variables[0].ID
		if err := variables.Settle(ctx, p.DB, id, conflict.Revision, choices); errors.As(err, &formulaErr) {
			// What both PCs said leads back to itself, so it needs something else.
			p.check(variables.Delete(ctx, p.DB, id))
		} else {
			p.check(err)
		}
		return
	}
	first, second := conflict.Variables[0], conflict.Variables[1]
	if h.IntN(2) == 0 {
		first, second = second, first
	}
	if err := variables.Join(ctx, p.DB, first.ID, second.ID, conflict.Revision); errors.As(err, &formulaErr) || h.IntN(4) == 0 {
		p.ignore(err, conflicts.ErrSettled, formulaErr)
		p.ignore(variables.Update(ctx, p.DB, second.ID, "", variables.Details{Name: new(second.Name + "_")}), variables.ErrNameTaken)
	} else {
		p.check(err)
	}
}

func (h *history) step(p *pc) {
	ctx := h.t.Context()
	exists, deleted := p.rows("SELECT id FROM products WHERE deleted_at IS NULL"), p.rows("SELECT id FROM products WHERE deleted_at IS NOT NULL")
	names := p.rows("SELECT id FROM variables WHERE deleted_at IS NULL")
	switch choice := h.IntN(118); {
	case choice >= 112:
		h.changePending(p)
	case choice >= 109:
		h.separate(p)
	case choice >= 106:
		h.changeDevices(p)
	case choice >= 100:
		h.decide(p)
	case choice < 12 || len(exists) == 0:
		p.createProduct(h.word(), h.Int64N(20))
	case choice < 16:
		id := h.one(exists)
		_, revision, err := products.GetToChange(ctx, p.DB, id)
		p.check(err)
		h.forms[p] = append(h.forms[p], form{id, revision})
	case choice < 27:
		changed := form{product: h.one(exists)}
		if open := h.forms[p]; len(open) > 0 && h.IntN(2) == 0 {
			changed = open[h.IntN(len(open))]
		}
		err := products.Update(ctx, p.DB, changed.product, changed.revision, h.details(p), nil)
		// What its price uses can lead back to itself, if two PCs changed it without knowing. Then it is rejected.
		var formulaErr *formula.Error
		if !errors.As(err, &formulaErr) {
			p.ignore(err, products.ErrBarcodeTaken, products.ErrNotFound)
		}
	case choice < 31:
		p.updateProduct(h.one(exists), products.Details{Quantity: &products.QuantityChange{Kind: products.QuantityMove, Amount: h.Int64N(9)}})
	case choice < 35:
		p.deleteProduct(h.one(exists))
	case choice < 38 && len(deleted) > 0:
		p.ignore(products.Restore(ctx, p.DB, h.one(deleted)), products.ErrBarcodeTaken)
	case choice < 55:
		p.sell(h.one(exists), 1+h.Int64N(3))
	case choice < 59:
		if made := p.rows("SELECT id FROM sales WHERE cancelled_at IS NULL"); made != nil {
			p.cancel(h.one(made))
		}
	case choice < 62:
		// The screen can still have a sale that this PC lost with an old copy.
		all := h.pcs[h.IntN(len(h.pcs))].rows("SELECT id || ' ' || product_id FROM sales JOIN sale_items ON sale_id = id")
		if made := p.rows("SELECT id || ' ' || product_id FROM sales JOIN sale_items ON sale_id = id"); len(all) > 0 {
			if again := h.one(all); !slices.Contains(made, again) {
				p.saveSale(again[:36], again[37:], 1+h.Int64N(3))
			}
		}
	case choice < 66:
		// It is rejected for the same reason.
		_, _ = variables.Create(ctx, p.DB, variables.Details{Name: new(h.word()), Definition: h.definition(p)})
	case choice < 72 && len(names) > 0:
		details := variables.Details{Definition: h.definition(p)}
		if h.IntN(2) == 0 {
			details = variables.Details{Name: new(h.word())}
		}
		// One can lead back to itself, which is rejected.
		_ = variables.Update(ctx, p.DB, h.one(names), "", details)
	case choice < 74 && len(names) > 0:
		p.check(variables.Delete(ctx, p.DB, h.one(names)))
	case choice < 75:
		h.saveReceipt(p)
	case choice < 76:
		p.check(payments.Save(ctx, p.DB, payments.Settings{CashStepCents: []int64{1, 1_000, 5_000}[h.IntN(3)]}))
	case choice < 92:
		other := h.pcs[h.IntN(len(h.pcs))]
		if other == p {
			return
		}
		// It can be cut after any batch, in any of the two ways.
		p.pull(other, h.IntN(4)-1)
		other.pull(p, h.IntN(4)-1)
	case choice < 94:
		p.restart()
	case choice < 97:
		h.copies[p] = append(h.copies[p], p.backUp())
	case choice < 99:
		if len(h.copies[p]) > 0 {
			p.restore(h.one(h.copies[p]))
		}
	case len(h.pcs) < 6:
		// Somebody copies the folder of this PC to a new one.
		added := newPC(h.t, fmt.Sprintf("pc%d", len(h.pcs)))
		added.restore(p.backUp())
		h.pcs = append(h.pcs, added)
	}
}

// separate makes two products of one that was joined with others, if there is any.
func (h *history) separate(p *pc) {
	joined := p.rows(`
		SELECT root_id FROM joined_records JOIN products ON products.id = root_id
		WHERE deleted_at IS NULL AND is_separated = 0 GROUP BY root_id HAVING count(*) > 1`)
	// It needs the units of each one to be counted.
	if len(joined) == 0 || !h.counts {
		return
	}
	id := h.one(joined)
	ways, revision := p.separations(id)
	for _, open := range h.forms[p] {
		if open.product == id {
			revision = open.revision
		}
	}
	_, err := products.Separate(h.t.Context(), p.DB, id, revision, products.SeparationChoice{
		RecordID: ways[h.IntN(len(ways))].RecordID, Kept: h.Int64N(20), Separated: h.Int64N(20),
	})
	p.check(err)
}

// changePending sells what is not in the inventory, or decides what to do with something that was sold so.
func (h *history) changePending(p *pc) {
	pending := p.pending()
	switch choice := h.IntN(4); {
	case choice < 2 || len(pending) == 0:
		id := uuid.NewString()
		if len(pending) > 0 && h.IntN(2) == 0 {
			id = h.one(pending)
		}
		p.sellUnlisted(id, h.word(), 1+h.Int64N(3))
	case choice == 2:
		p.check(sales.DismissPending(h.t.Context(), p.DB, h.one(pending)))
	case h.counts:
		// Several PCs may add the same one, and each of them counts its units.
		p.addPending(h.one(pending), h.word(), h.Int64N(20))
	}
}

// changeDevices lets a PC in the network of another one or takes it out, and gives a name to one of them.
func (h *history) changeDevices(p *pc) {
	other := h.pcs[h.IntN(len(h.pcs))]
	switch choice := h.IntN(6); {
	case choice == 0:
		p.check(devices.Leave(h.t.Context(), p.DB, p.ID))
	case choice < 3 && p.network() != "":
		p.ignore(devices.Remove(h.t.Context(), p.DB, p.network(), other.ID, nil), devices.ErrNotFound)
	case other != p && (other.network() == "" || other.network() == p.network()):
		p.letIn(other)
	}
	if known := p.rows("SELECT id FROM devices"); known != nil {
		p.check(devices.Rename(h.t.Context(), p.DB, h.one(known), h.word()))
	}
	if p.network() != "" {
		p.check(devices.FixLetter(h.t.Context(), p.DB, p.network(), p.ID))
	}
}

// ignore accepts the errors that are due to what the other PCs did.
func (p *pc) ignore(err error, expected ...error) {
	p.t.Helper()
	if !slices.ContainsFunc(expected, func(target error) bool { return errors.Is(err, target) }) {
		p.check(err)
	}
}

func (h *history) one(list []string) string { return list[h.IntN(len(list))] }

// word is one of a few, so that they are repeated.
func (h *history) word() string { return []string{"UNO", "DOS", "TRES", "CUATRO"}[h.IntN(4)] }

func (h *history) definition(p *pc) *variables.Definition {
	return &variables.Definition{Formula: h.formula(p), IsTax: h.IntN(4) == 0}
}

func (h *history) formula(p *pc) string {
	text := fmt.Sprintf("%d%%", h.IntN(50))
	if names := p.rows("SELECT name FROM variables WHERE deleted_at IS NULL"); names != nil && h.IntN(2) == 0 {
		text += " + " + h.one(names)
	}
	return text
}

// saveReceipt has one image, or two, that several PCs may add.
func (h *history) saveReceipt(p *pc) {
	design := newReceiptDesign(h.word())
	design.PaperWidthMM = 58 + h.Int64N(2)
	id := receiptImageID
	if h.IntN(2) == 0 {
		id = "00000000-0000-4000-8000-000000000002"
		design.Components[0].Options["image"] = json.RawMessage(`"` + id + `"`)
	}
	p.check(receipts.Save(h.t.Context(), p.DB, design, map[string][]byte{id: []byte("\x89PNG\r\n\x1a\n" + id)}))
}

func (h *history) details(p *pc) products.Details {
	switch choice := h.IntN(4); {
	case choice == 0:
		return products.Details{Name: new(h.word())}
	case choice == 1:
		return products.Details{Barcode: new([]string{"", "A-1", "A-2", "A-3"}[h.IntN(4)])}
	case choice == 2 && h.counts:
		return products.Details{Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: h.Int64N(20)}}
	default:
		// With several variables that are repeated, a price can be out of range.
		return products.Details{Price: &products.Price{CostCents: new(1_000 + h.Int64N(1_000)), Formula: h.formula(p)}}
	}
}

// checkWithOtherClocks makes the tables again with the events in the order in which each PC got them, as if
// the clock of each run had been wrong. The result has to be the same with all the orders.
func (h *history) checkWithOtherClocks() {
	h.t.Helper()
	runs := h.pcs[0].rows("SELECT id FROM runs ORDER BY id")
	wrong := make(map[string]int64)
	for _, run := range runs {
		wrong[run] = h.Int64N(200_000_000) - 100_000_000
	}
	var remade []*pc
	for _, p := range h.pcs {
		other := newPC(h.t, "remade as "+p.name)
		position := int64(0)
		for {
			batch, next, err := Next(h.t.Context(), p.DB, Progress{}, position)
			p.check(err)
			if len(batch.Events) == 0 {
				break
			}
			for i := range batch.Events {
				batch.Events[i].OccurredAt += wrong[batch.Events[i].RunID]
			}
			other.check(other.receive(batch))
			position = next
		}
		remade = append(remade, other)
	}
	checkSame(h.t, remade...)
}

// checkStock compares the units with those that come out of all the events at once.
func (h *history) checkStock() {
	h.t.Helper()
	if h.counts {
		return
	}
	p := h.pcs[0]
	want := h.countUnits(p)
	got := make(map[string]int64)
	for _, row := range p.rows("SELECT id || quantity FROM products") {
		quantity, err := strconv.ParseInt(row[36:], 10, 64)
		p.check(err)
		got[row[:36]] = quantity
	}
	if !maps.Equal(got, want) {
		h.t.Errorf("got the units %v, want %v", got, want)
	}
}

// countUnits calculates those that there are of each product in another way: from all the events that a PC has, when
// nobody counts again.
func (h *history) countUnits(p *pc) map[string]int64 {
	h.t.Helper()
	roots := make(map[string]string)
	for _, row := range p.rows("SELECT record_id || root_id FROM joined_records") {
		roots[row[:36]] = row[36:]
	}
	units, isCreated := make(map[string]int64), make(map[string]bool)
	add := func(id string, quantity int64) { units[cmp.Or(roots[id], id)] += quantity }

	made, cancelled := make(map[string]map[string]int64), make(map[string]bool)
	batch, position := Batch{}, int64(0)
	var all []events.Event
	for {
		var err error
		batch, position, err = Next(h.t.Context(), p.DB, Progress{}, position)
		p.check(err)
		if len(batch.Events) == 0 {
			break
		}
		all = append(all, batch.Events...)
	}
	slices.SortFunc(all, func(a, b events.Event) int {
		return cmp.Or(cmp.Compare(a.OccurredAt, b.OccurredAt), cmp.Compare(a.RunID, b.RunID), cmp.Compare(a.Number, b.Number))
	})
	for _, event := range all {
		var data struct {
			ID        string
			CreatedAt int64
			Moved     int64
			Changes   struct {
				Count struct{ Value struct{ Quantity int64 } }
			}
			Items []struct {
				ProductID string
				Quantity  int64
			}
		}
		if err := json.Unmarshal([]byte(event.Data), &data); err != nil {
			h.t.Fatal(err)
		}
		switch event.Type {
		case products.ChangeType:
			// The only count is the first one.
			add(data.ID, data.Changes.Count.Value.Quantity+data.Moved)
			if data.CreatedAt > 0 {
				isCreated[cmp.Or(roots[data.ID], data.ID)] = true
			}
		case sales.MadeType:
			// Asking again for a sale that was lost leaves it as it was the last time.
			items := make(map[string]int64)
			for _, item := range data.Items {
				items[item.ProductID] += item.Quantity
			}
			made[data.ID] = items
		case sales.CancelledType:
			cancelled[data.ID] = true
		}
	}
	for id, items := range made {
		for product, quantity := range items {
			if !cancelled[id] {
				add(product, -quantity)
			}
		}
	}
	// A sale can have a product that no PC has any more, because the only one that had it went back to an old copy.
	maps.DeleteFunc(units, func(id string, _ int64) bool { return !isCreated[id] })
	return units
}
