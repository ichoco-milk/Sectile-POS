package replication

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"pos/internal/conflicts"
	"pos/internal/formula"
	"pos/internal/products"
	"pos/internal/variables"
)

// conflicts returns all that there are about products.
func (p *pc) conflicts() []products.Conflict {
	p.t.Helper()
	list, hasMore, err := products.ListConflicts(p.t.Context(), p.DB, 100)
	p.check(err)
	if hasMore {
		p.t.Fatalf("%s: there are more than %d conflicts", p.name, len(list))
	}
	return list
}

func (p *pc) onlyConflict() products.Conflict {
	p.t.Helper()
	list := p.conflicts()
	if len(list) != 1 {
		p.t.Fatalf("%s: got %d conflicts, want 1: %+v", p.name, len(list), list)
	}
	return list[0]
}

func (p *pc) checkNoConflicts() {
	p.t.Helper()
	if list := p.conflicts(); len(list) > 0 {
		p.t.Errorf("%s: got %d conflicts, want none: %+v", p.name, len(list), list)
	}
}

// describe writes what the user chooses from, with the default marked, in an order that does not depend on the clock.
func describe(conflict products.Conflict, names map[string]string) string {
	var sides []string
	for _, side := range conflict.Sides {
		said := []string{names[side.DeviceID]}
		add := func(field string, value any, isDefault bool) {
			text := fmt.Sprintf("%s=%v", field, value)
			if isDefault {
				text += "*"
			}
			said = append(said, text)
		}
		if name := side.Said.Name; name != nil {
			add("name", name.Value, name.IsDefault)
		}
		if barcode := side.Said.Barcode; barcode != nil {
			add("barcode", barcode.Value, barcode.IsDefault)
		}
		if price := side.Said.Price; price != nil {
			add("price", fmt.Sprintf("%s=%d", price.Value.Formula, *cmp.Or(price.Value.PriceCents, new(int64(-1)))), price.IsDefault)
		}
		if quantity := side.Said.Quantity; quantity != nil {
			add("quantity", quantity.Value, quantity.IsDefault)
		}
		if isDeleted := side.Said.IsDeleted; isDeleted != nil {
			add("deleted", isDeleted.Value, isDeleted.IsDefault)
		}
		sides = append(sides, strings.Join(said, " "))
	}
	slices.Sort(sides)
	return strings.Join(sides, ", ")
}

func namesOf(pcs ...*pc) map[string]string {
	names := make(map[string]string)
	for _, p := range pcs {
		names[p.ID] = p.name
	}
	return names
}

// later makes what comes next happen after what was done, also by the clock.
func later() { time.Sleep(2 * time.Millisecond) }

// repeat adds the same product to both PCs while they do not see each other. That of b is the last one.
func repeat(a, b *pc) (inA, inB string) {
	a.t.Helper()
	inA = a.createProduct("Goma", 10)
	a.updateProduct(inA, products.Details{Barcode: new("A-1")})
	later()
	inB = b.createProduct("Goma blanca", 8)
	b.updateProduct(inB, products.Details{Barcode: new("A-1"), Price: &products.Price{Formula: "2"}})
	return inA, inB
}

func TestTheSameProductAddedInTwoPCsBecomesOne(t *testing.T) {
	a, b, away := newPC(t, "a"), newPC(t, "b"), newPC(t, "away")
	inA, inB := repeat(a, b)
	a.sell(inA, 1)
	b.sell(inB, 2)
	sync(a, b, away)
	const want = "a name=Goma price=1=100 quantity=9, b name=Goma blanca* price=2=200* quantity=6"
	for _, p := range []*pc{a, b, away} {
		if got := describe(p.onlyConflict(), namesOf(a, b)); got != want {
			t.Errorf("%s: got  %s\nwant %s", p.name, got, want)
		}
	}

	// This PC goes on selling both, without knowing that they will be one.
	away.sell(inA, 1)
	away.sell(inB, 1)

	conflict := a.onlyConflict()
	first := conflict.Sides[slices.IndexFunc(conflict.Sides, func(side conflicts.Side[products.Said]) bool { return side.DeviceID == a.ID })]
	second := conflict.Sides[slices.IndexFunc(conflict.Sides, func(side conflicts.Side[products.Said]) bool { return side.DeviceID == b.ID })]
	a.check(products.Join(t.Context(), a.DB, conflict.Products[1].ID, conflict.Products[0].ID, conflict.Revision, products.Choices{
		Name: &first.Said.Name.Version, Price: &second.Said.Price.Version, Quantity: new(int64(15)),
	}))
	// Both IDs lead to the same product.
	for _, id := range []string{inA, inB} {
		got := a.product(id)
		if got == nil || got.ID != min(inA, inB) || got.Name != "Goma" || got.Formula != "2" || got.Barcode != "A-1" || got.Quantity != 15 {
			t.Errorf("%s: got %+v", id, got)
		}
	}
	a.checkNoConflicts()

	sync(a, b, away)
	checkSame(t, a, b, away)
	b.checkNoConflicts()
	b.checkQuantity(inB, 15-2)
	// What comes after goes to the same one, whichever ID it has.
	b.sell(inA, 1)
	b.sell(inB, 1)
	b.countProduct(inB, 5)
	a.updateProduct(inB, products.Details{Name: new("Goma negra")})
	sync(a, b, away)
	checkSame(t, a, b, away)
	away.checkQuantity(inA, 5)
	if got := away.product(inA).Name; got != "Goma negra" {
		t.Errorf("got the name %q", got)
	}
	away.checkNoConflicts()
}

func TestTheUnitsOfBothAreAddedUnlessTheUserSaysHowMany(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	sync(a, b)
	conflict := a.onlyConflict()
	// They are sold while the user decides.
	a.sell(inA, 1)
	b.sell(inB, 2)
	a.check(products.Join(t.Context(), a.DB, inA, inB, conflict.Revision, products.Choices{}))
	sync(a, b)
	checkSame(t, a, b)
	b.checkQuantity(inA, 10+8-1-2)
	if got := b.product(inA); got.Name != "Goma blanca" || got.Formula != "2" {
		t.Errorf("got %+v, want what was said the last time", got)
	}
}

func TestTwoPCsJoinTheSameProducts(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	sync(a, b)
	// In another order, and with the same units.
	a.check(products.Join(t.Context(), a.DB, inA, inB, a.onlyConflict().Revision, products.Choices{Quantity: new(int64(18))}))
	b.check(products.Join(t.Context(), b.DB, inB, inA, b.onlyConflict().Revision, products.Choices{Quantity: new(int64(18))}))
	sync(a, b)
	checkSame(t, a, b)
	a.checkNoConflicts()
	a.checkQuantity(inA, 18)

	// Who is late gets told that it is done.
	err := products.Join(t.Context(), a.DB, inA, inB, "{}", products.Choices{})
	if !errors.Is(err, conflicts.ErrSettled) {
		t.Errorf("got %v, want ErrSettled", err)
	}
	if err := products.Distinguish(t.Context(), a.DB, inA, inB); !errors.Is(err, conflicts.ErrSettled) {
		t.Errorf("got %v, want ErrSettled", err)
	}
}

func TestTwoPCsJoinTheSameProductsInAnotherWay(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	sync(a, b)
	join := func(p *pc, side int, quantity int64) {
		t.Helper()
		conflict := p.onlyConflict()
		p.check(products.Join(t.Context(), p.DB, inA, inB, conflict.Revision, products.Choices{
			Name: &conflict.Sides[side].Said.Name.Version, Quantity: &quantity,
		}))
	}
	join(a, 0, 18)
	join(b, 1, 10)
	a.sell(inA, 1)
	sync(a, b)
	checkSame(t, a, b)
	conflict := a.onlyConflict()
	got := describe(conflict, namesOf(a, b))
	names := []string{a.product(inA).Name, "Goma", "Goma blanca"}
	if len(conflict.Products) != 1 || len(conflict.Sides) != 2 || !strings.Contains(got, "a name=") ||
		!strings.Contains(got, "quantity=17") || !strings.Contains(got, "quantity=9") || !slices.Contains(names[1:], names[0]) {
		t.Errorf("got %s", got)
	}
	// Now somebody sees both.
	side := conflict.Sides[slices.IndexFunc(conflict.Sides, func(side conflicts.Side[products.Said]) bool { return side.DeviceID == b.ID })]
	b.check(products.Settle(t.Context(), b.DB, inA, conflict.Revision, products.Choices{Name: &side.Said.Name.Version, Quantity: &side.Said.Quantity.Value}))
	sync(a, b)
	checkSame(t, a, b)
	a.checkNoConflicts()
	a.checkQuantity(inB, 9)
}

func TestThreeRepeatedProductsAreJoinedTwoByTwo(t *testing.T) {
	a, b, c := newPC(t, "a"), newPC(t, "b"), newPC(t, "c")
	var ids []string
	for i, p := range []*pc{a, b, c} {
		id := p.createProduct("Goma", int64(10*(i+1)))
		p.updateProduct(id, products.Details{Barcode: new("A-1")})
		p.sell(id, 1)
		ids = append(ids, id)
	}
	// The first one and the last one see that of the middle, but not each other.
	for i, p := range map[int]*pc{0: a, 2: c} {
		p.pull(b, -1)
		p.check(products.Join(t.Context(), p.DB, ids[i], ids[1], p.onlyConflict().Revision, products.Choices{}))
	}
	b.sell(ids[1], 5)
	sync(a, b, c)
	checkSame(t, a, b, c)
	for _, id := range ids {
		if got := c.product(id); got == nil || got.ID != slices.Min(ids) {
			t.Errorf("%s is %+v, want the product %s", id, got, slices.Min(ids))
		}
	}
	a.checkNoConflicts()
	a.checkQuantity(ids[2], 10+20+30-3-5)

	// Somebody counts the three, while another PC says that two of them have the same units.
	d := newPC(t, "d")
	fourth := d.createProduct("Goma", 4)
	d.updateProduct(fourth, products.Details{Barcode: new("A-1")})
	sync(a, b, d)
	b.check(products.Join(t.Context(), b.DB, fourth, ids[0], b.onlyConflict().Revision, products.Choices{Quantity: new(int64(52))}))
	c.countProduct(ids[0], 50)
	c.sell(ids[1], 1)
	sync(a, b, c, d)
	checkSame(t, a, b, c, d)
	if got := describe(d.onlyConflict(), namesOf(a, b, c)); got != "b quantity=51*, c quantity=49" {
		t.Errorf("got %s", got)
	}
}

func TestOneOfTheProductsIsCountedWhileTheyAreJoined(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	sync(a, b)
	a.check(products.Join(t.Context(), a.DB, inA, inB, a.onlyConflict().Revision, products.Choices{}))
	a.sell(inA, 1)
	b.sell(inB, 1)
	b.countProduct(inB, 5)
	b.sell(inB, 1)
	sync(a, b)
	checkSame(t, a, b)
	a.checkNoConflicts()
	a.checkQuantity(inA, 10-1+5-1)
}

func TestProductsThatOnlyLookTheSame(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	// These have no barcode, and the same name with other capitals. The PC that repeats a name on purpose is not asked.
	a.createProduct("Caramelo", 1)
	a.createProduct("caramelo", 1)
	later()
	candy := b.createProduct("CARAMELO", 1)
	// The barcodes say that these are not the same one.
	for i, p := range []*pc{a, b} {
		p.updateProduct(p.createProduct("Lápiz", 1), products.Details{Barcode: new(fmt.Sprint("L-", i))})
	}
	sync(a, b)
	if list, hasMore, err := products.ListConflicts(t.Context(), b.DB, 1); err != nil || len(list) != 1 || !hasMore {
		t.Errorf("got %d of them, whether there are more %t, %v", len(list), hasMore, err)
	}
	list := b.conflicts()
	if len(list) != 2 || list[0].Products[1].ID != candy || list[1].Products[0].ID != inA && list[1].Products[0].ID != inB {
		t.Fatalf("got %+v, want one for the name and one for the barcode", list)
	}
	for _, conflict := range list {
		a.check(products.Distinguish(t.Context(), a.DB, conflict.Products[1].ID, conflict.Products[0].ID))
	}
	sync(a, b)
	checkSame(t, a, b)
	// There was another one with the same name.
	conflict := b.onlyConflict()
	if len(conflict.Products) != 2 || conflict.Products[1].ID != candy {
		t.Errorf("got %+v, want the other one that has the name", conflict)
	}
	b.check(products.Distinguish(t.Context(), b.DB, conflict.Products[0].ID, candy))
	b.checkNoConflicts()
}

func TestWhatWasSaidOfAProductInTwoPCs(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 10)
	same := a.createProduct("Lápiz", 1)
	sync(a, b)
	a.updateProduct(id, products.Details{Name: new("Goma blanca"), Barcode: new("A-1")})
	a.countProduct(id, 7)
	later()
	b.updateProduct(id, products.Details{Name: new("Goma negra"), Price: &products.Price{Formula: "2"}})
	b.sell(id, 1)
	b.countProduct(id, 9)
	// These are the same in all that matters.
	a.updateProduct(same, products.Details{Name: new("Lápiz negro")})
	b.updateProduct(same, products.Details{Name: new("LAPIZ  NEGRO")})
	sync(a, b)
	checkSame(t, a, b)

	conflict := b.onlyConflict()
	const want = "a name=Goma blanca quantity=6, b name=Goma negra* quantity=9*"
	if got := describe(conflict, namesOf(a, b)); got != want || conflict.Products[0].ID != id {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if conflict.Sides[0].DeviceID != b.ID {
		t.Errorf("the first side is not the last one that said something: %+v", conflict.Sides)
	}
	b.check(products.Settle(t.Context(), b.DB, id, conflict.Revision, products.Choices{Name: &conflict.Sides[1].Said.Name.Version, Quantity: new(int64(8))}))
	// The same decision comes late from another PC.
	err := products.Settle(t.Context(), b.DB, id, conflict.Revision, products.Choices{Name: &conflict.Sides[0].Said.Name.Version})
	if !errors.Is(err, conflicts.ErrSettled) {
		t.Errorf("got %v, want ErrSettled", err)
	}
	sync(a, b)
	checkSame(t, a, b)
	a.checkNoConflicts()
	a.checkQuantity(id, 8)
	if got := a.product(id); got.Name != "Goma blanca" || got.Barcode != "A-1" || got.Formula != "2" {
		t.Errorf("got %+v", got)
	}
}

func TestAProductThatIsDeletedInOnePCAndChangedInAnother(t *testing.T) {
	for _, isDeleted := range []bool{true, false} {
		t.Run(fmt.Sprintf("deleted %t", isDeleted), func(t *testing.T) {
			a, b := newPC(t, "a"), newPC(t, "b")
			id := a.createProduct("Goma", 10)
			sync(a, b)
			a.deleteProduct(id)
			b.updateProduct(id, products.Details{Name: new("Goma blanca")})
			sync(a, b)
			conflict := a.onlyConflict()
			if got := describe(conflict, namesOf(a, b)); got != "a deleted=true, b deleted=false*" {
				t.Errorf("got %s", got)
			}
			a.check(products.Settle(t.Context(), a.DB, id, conflict.Revision, products.Choices{IsDeleted: &isDeleted}))
			sync(a, b)
			checkSame(t, a, b)
			b.checkNoConflicts()
			if got := b.product(id); (got == nil) != isDeleted {
				t.Errorf("got %+v", got)
			}
		})
	}
}

// photoOf returns one that is not the same as any other.
func photoOf(name string) *products.Image {
	return &products.Image{MediaType: "image/png", Content: []byte("\x89PNG\r\n\x1a\n" + name)}
}

// receivePhoto saves the one of another PC, as when it comes through the network.
func (p *pc) receivePhoto(name string) {
	p.t.Helper()
	content := photoOf(name).Content
	p.check(products.SaveMissingImage(p.t.Context(), p.DB, fmt.Sprintf("%x", sha256.Sum256(content)), content))
}

func (p *pc) checkPhotos(want ...string) {
	p.t.Helper()
	got := p.rows("SELECT CAST(substr(content, 9) AS TEXT) FROM images ORDER BY content")
	if !slices.Equal(got, want) {
		p.t.Errorf("%s: got the photos %q, want %q", p.name, got, want)
	}
}

func TestTwoPCsChangeAPhoto(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 10)
	a.check(products.Update(t.Context(), a.DB, id, "", products.Details{}, photoOf("old")))
	sync(a, b)
	a.check(products.Update(t.Context(), a.DB, id, "", products.Details{}, photoOf("of a")))
	later()
	b.check(products.Update(t.Context(), b.DB, id, "", products.Details{}, photoOf("of b")))
	sync(a, b)

	// Each one still has only its own, so there is nothing to see of the other.
	conflict := a.onlyConflict()
	last, first := conflict.Sides[0].Said.Image, conflict.Sides[1].Said.Image
	if last.Value != "" || !last.IsDefault || first.Value == "" || first.IsDefault {
		t.Errorf("got the photos %+v and %+v, want the one of a and another one that is still to come", first, last)
	}
	for _, p := range []*pc{a, b} {
		missing, err := products.ListMissingImages(t.Context(), p.DB)
		p.check(err)
		if len(missing) != 1 {
			t.Errorf("%s: got the missing photos %q, want one", p.name, missing)
		}
	}
	a.receivePhoto("of b")
	b.receivePhoto("of a")
	a.checkPhotos("of a", "of b")

	conflict = a.onlyConflict()
	first = conflict.Sides[1].Said.Image
	a.check(products.Settle(t.Context(), a.DB, id, conflict.Revision, products.Choices{Image: &first.Version}))
	sync(a, b)
	checkSame(t, a, b)
	for _, p := range []*pc{a, b} {
		p.checkNoConflicts()
		p.checkPhotos("of a")
		if got := p.product(id).ImageHash; got != first.Value {
			t.Errorf("%s: got the photo %s, want %s", p.name, got, first.Value)
		}
	}
}

// After restoring an old copy, the same PC says things that it does not know that it had said.
func TestAPCThatDoesNotAgreeWithItself(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	id := a.createProduct("Goma", 10)
	copied := a.backUp()
	a.updateProduct(id, products.Details{Name: new("Goma blanca")})
	sync(a, b)
	a.restore(copied)
	later()
	a.updateProduct(id, products.Details{Name: new("Goma negra")})
	sync(a, b)
	if got := describe(b.onlyConflict(), namesOf(a, b)); got != "a name=Goma blanca, a name=Goma negra*" {
		t.Errorf("got %s", got)
	}
}

// describeVariable is like describe.
func describeVariable(conflict variables.Conflict, names map[string]string) string {
	var sides []string
	for _, side := range conflict.Sides {
		text := names[side.DeviceID]
		mark := func(isDefault bool) string {
			if isDefault {
				return "*"
			}
			return ""
		}
		if name := side.Said.Name; name != nil {
			text += fmt.Sprintf(" name=%s%s", name.Value, mark(name.IsDefault))
		}
		if definition := side.Said.Definition; definition != nil {
			text += fmt.Sprintf(" definition=%s,%t%s", definition.Value.Formula, definition.Value.IsTax, mark(definition.IsDefault))
		}
		if isDeleted := side.Said.IsDeleted; isDeleted != nil {
			text += fmt.Sprintf(" deleted=%t%s", isDeleted.Value, mark(isDeleted.IsDefault))
		}
		sides = append(sides, text)
	}
	slices.Sort(sides)
	return strings.Join(sides, ", ")
}

func (p *pc) checkVariableConflicts(names map[string]string, want ...string) []variables.Conflict {
	p.t.Helper()
	list, err := variables.ListConflicts(p.t.Context(), p.DB)
	p.check(err)
	var got []string
	for _, conflict := range list {
		got = append(got, describeVariable(conflict, names))
	}
	if !slices.Equal(got, want) {
		p.t.Fatalf("%s: got  %q\nwant %q", p.name, got, want)
	}
	return list
}

func (p *pc) checkFormula(id, want string, priceCents int64) {
	p.t.Helper()
	if got := p.product(id); got.Formula != want || got.PriceCents == nil || *got.PriceCents != priceCents {
		p.t.Errorf("%s: got %+v, want %s = %d", p.name, got, want, priceCents)
	}
}

func TestTheSameVariableAddedInTwoPCsBecomesOne(t *testing.T) {
	a, b, away := newPC(t, "a"), newPC(t, "b"), newPC(t, "away")
	pencils := make(map[*pc]string)
	ids := make(map[*pc]string)
	for i, p := range []*pc{a, b} {
		ids[p] = p.createVariable("LAPICES", fmt.Sprintf("%d%%", 30+i*10))
		p.createVariable("LISTA", "LAPICES + 5")
		pencils[p] = p.createProduct("Lápiz de "+p.name, 1)
		p.updateProduct(pencils[p], products.Details{Price: &products.Price{CostCents: new(int64(1000)), Formula: "LISTA"}})
	}
	sync(a, b, away)
	names := namesOf(a, b)
	for _, p := range []*pc{a, b, away} {
		list, err := variables.ListConflicts(t.Context(), p.DB)
		p.check(err)
		if len(list) != 2 || describeVariable(list[0], names) != "a definition=30%,false, b definition=40%,false" {
			t.Fatalf("%s: got %+v", p.name, list)
		}
	}
	// Meanwhile, another PC uses one of the two, whichever it is.
	last := away.createProduct("Goma", 1)
	away.updateProduct(last, products.Details{Price: &products.Price{CostCents: new(int64(1000)), Formula: "LAPICES"}})

	conflict, err := variables.ListConflicts(t.Context(), a.DB)
	a.check(err)
	a.check(variables.Join(t.Context(), a.DB, ids[b], ids[a], conflict[0].Revision))
	// Now the lists stand for the same, which is only a matter of saying so.
	conflict = a.checkVariableConflicts(names, "a, b")
	a.check(variables.Join(t.Context(), a.DB, conflict[0].Variables[0].ID, conflict[0].Variables[1].ID, conflict[0].Revision))
	a.checkVariableConflicts(names)
	sync(a, b, away)
	checkSame(t, a, b, away)
	for _, p := range []*pc{a, b, away} {
		p.checkFormula(pencils[a], "LISTA", 1900)
		p.checkFormula(pencils[b], "LISTA", 1900)
		p.checkFormula(last, "LAPICES", 1400)
		list, err := variables.List(t.Context(), p.DB)
		p.check(err)
		var got []string
		for _, variable := range list {
			got = append(got, fmt.Sprintf("%s=%s %d", variable.Name, variable.Formula, variable.ProductCount))
		}
		if want := []string{"IVA=21% 0", "LAPICES=40% 3", "LISTA=LAPICES + 5 2"}; !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", p.name, got, want)
		}
	}

	// Both IDs are the same variable, also to change it or to lead back to it.
	b.check(variables.Update(t.Context(), b.DB, ids[a], "", variables.Details{Definition: &variables.Definition{Formula: "50%"}}))
	var formulaErr *formula.Error
	for _, id := range ids {
		err := variables.Update(t.Context(), b.DB, id, "", variables.Details{Definition: &variables.Definition{Formula: "LISTA + 1"}})
		if !errors.As(err, &formulaErr) || formulaErr.Code != formula.ErrorCycle {
			t.Errorf("got %v, want a cycle", err)
		}
	}
	sync(a, b)
	a.checkFormula(pencils[a], "LISTA", 2000)
	a.check(variables.Delete(t.Context(), a.DB, ids[b]))
	a.checkFormula(pencils[a], "LISTA", 2000)
	a.checkFormula(last, "50%", 1500)
}

func TestVariablesWithTheSameNameThatAreNotTheSame(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	a.createVariable("LAPICES", "30%")
	b.createVariable("LAPICES", "40%")
	sync(a, b)
	list, err := variables.List(t.Context(), a.DB)
	a.check(err)
	shown := list[2]
	if shown.Name != "LAPICES_2" {
		t.Fatalf("got %+v", list)
	}
	// It stays with the name that it is shown with.
	a.check(variables.Update(t.Context(), a.DB, shown.ID, shown.Revision, variables.Details{Name: &shown.Name}))
	sync(a, b)
	checkSame(t, a, b)
	b.checkVariableConflicts(nil)
}

func TestWhatWasSaidOfAVariableInTwoPCs(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	ctx := t.Context()
	id, other := a.createVariable("LAPICES", "30%"), a.createVariable("GOMAS", "10%")
	sync(a, b)
	a.check(variables.Update(ctx, a.DB, id, "", variables.Details{Name: new("GRAFITO"), Definition: &variables.Definition{Formula: "35%"}}))
	a.check(variables.Delete(ctx, a.DB, other))
	later()
	b.check(variables.Update(ctx, b.DB, id, "", variables.Details{Name: new("GRAFITO"), Definition: &variables.Definition{Formula: "GOMAS + 30%", IsTax: true}}))
	b.check(variables.Update(ctx, b.DB, other, "", variables.Details{Definition: &variables.Definition{Formula: "15%"}}))
	sync(a, b)
	names := namesOf(a, b)
	list := b.checkVariableConflicts(names,
		"a deleted=true, b deleted=false*", "a definition=35%,false, b definition=GOMAS + 30%,true*")
	if err := variables.Settle(ctx, b.DB, id, list[1].Revision, variables.Choices{}); err != nil {
		t.Errorf("keep what there is: %v", err)
	}
	isDeleted := true
	b.check(variables.Settle(ctx, b.DB, other, list[0].Revision, variables.Choices{IsDeleted: &isDeleted}))
	b.checkVariableConflicts(names)
	if err := variables.Settle(ctx, b.DB, id, "{}", variables.Choices{}); !errors.Is(err, variables.ErrNothingChosen) {
		t.Errorf("got %v, want ErrNothingChosen", err)
	}
	sync(a, b)
	checkSame(t, a, b)
	all, err := variables.List(ctx, a.DB)
	a.check(err)
	if len(all) != 2 || all[0].Name != "GRAFITO" || all[0].Formula != "15% + 30%" || !all[0].IsTax {
		t.Errorf("got %+v", all)
	}
}

func TestJoiningVariablesCannotLeadBackToThem(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA := a.createVariable("LAPICES", "30%")
	a.createVariable("GOMAS", "LAPICES + 1")
	b.createVariable("GOMAS", "10%")
	inB := b.createVariable("LAPICES", "GOMAS + 1")
	sync(a, b)
	conflict, err := variables.ListConflicts(t.Context(), a.DB)
	a.check(err)
	if len(conflict) != 2 {
		t.Fatalf("got %+v", conflict)
	}
	gomas := conflict[0].Variables
	if gomas[0].Formula == "10%" {
		slices.Reverse(gomas)
	}
	a.check(variables.Join(t.Context(), a.DB, gomas[0].ID, gomas[1].ID, conflict[0].Revision))
	var formulaErr *formula.Error
	if err := variables.Join(t.Context(), a.DB, inB, inA, conflict[1].Revision); !errors.As(err, &formulaErr) || formulaErr.Code != formula.ErrorCycle {
		t.Errorf("got %v, want a cycle", err)
	}
	a.check(variables.Join(t.Context(), a.DB, inA, inB, conflict[1].Revision))
	a.checkVariableConflicts(nil)
}
