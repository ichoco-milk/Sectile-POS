package replication

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"pos/internal/conflicts"
	"pos/internal/products"
	"pos/internal/variables"
)

// separations returns the ways to separate a product, and its revision.
func (p *pc) separations(id string) ([]products.Separation, string) {
	p.t.Helper()
	list, revision, err := products.ListSeparations(p.t.Context(), p.DB, id)
	p.check(err)
	canSeparate, err := products.CanSeparate(p.t.Context(), p.DB, id)
	p.check(err)
	if canSeparate != (len(list) > 0) {
		p.t.Errorf("%s: it can be separated: %t, but there are %d ways", p.name, canSeparate, len(list))
	}
	return list, revision
}

// describeSeparation writes how both products are left, without their units.
func describeSeparation(separation products.Separation) string {
	write := func(product products.Product) string {
		price, photo := "none", "without photo"
		if product.PriceCents != nil {
			price = fmt.Sprint(*product.PriceCents)
		}
		if product.ImageHash != "" {
			photo = "with photo"
		}
		return fmt.Sprintf("%s %q %s=%s %s", product.Name, product.Barcode, product.Formula, price, photo)
	}
	return write(separation.Kept) + ", " + write(separation.Separated)
}

func (p *pc) checkSeparations(id string, want ...string) {
	p.t.Helper()
	list, _ := p.separations(id)
	var got []string
	for _, separation := range list {
		got = append(got, describeSeparation(separation))
	}
	if !slices.Equal(got, want) {
		p.t.Errorf("%s: got\n%q\nwant\n%q", p.name, got, want)
	}
}

func TestTwoProductsJoinedByMistakeAreTwoAgain(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	a.check(products.Update(t.Context(), a.DB, inA, "", products.Details{}, photoOf("of a")))
	later()
	b.check(products.Update(t.Context(), b.DB, inB, "", products.Details{}, photoOf("of b")))
	sync(a, b)
	a.receivePhoto("of b")
	b.receivePhoto("of a")
	conflict := a.onlyConflict()
	first := conflict.Sides[slices.IndexFunc(conflict.Sides, func(side conflicts.Side[products.Said]) bool { return side.DeviceID == a.ID })]
	// The name and the photo are those of b.
	a.check(products.Join(t.Context(), a.DB, conflict.Products[0].ID, conflict.Products[1].ID, conflict.Revision, products.Choices{
		Price: &first.Said.Price.Version,
	}))
	sync(a, b)
	const (
		goma   = `Goma "A-1" 1=100 with photo`
		blanca = `Goma blanca "A-1" 2=200 with photo`
	)
	for _, p := range []*pc{a, b} {
		p.checkSeparations(inA, blanca+", "+goma, goma+", "+blanca)
	}

	options, revision := b.separations(inB)
	// They are sold until the user confirms, and the units that they counted were from before.
	a.sell(inA, 1)
	sync(a, b)
	b.sell(inA, 2)
	newID, err := products.Separate(t.Context(), b.DB, inB, revision, products.SeparationChoice{RecordID: options[0].RecordID, Kept: 7, Separated: 9})
	b.check(err)
	sync(a, b)
	checkSame(t, a, b)
	for _, p := range []*pc{a, b} {
		p.checkNoConflicts()
		p.checkQuantity(inA, 7-1-2)
		p.checkQuantity(newID, 9)
		p.checkPhotos("of a", "of b")
		kept, separated := p.product(inB), p.product(newID)
		if got := describeSeparation(products.Separation{Kept: *kept, Separated: *separated}); got != blanca+", "+goma {
			t.Errorf("%s: got %s", p.name, got)
		}
		p.checkSeparations(inA)
		p.checkSeparations(newID)
	}

	// Each one goes its own way.
	a.updateProduct(newID, products.Details{Name: new("Goma de borrar")})
	a.sell(newID, 1)
	sync(a, b)
	b.checkQuantity(newID, 8)
	if got := b.product(inA).Name; got != "Goma blanca" {
		t.Errorf("got the name %q", got)
	}

	// Who is late gets told that it is done.
	_, err = products.Separate(t.Context(), a.DB, inA, revision, products.SeparationChoice{RecordID: options[0].RecordID})
	if !errors.Is(err, conflicts.ErrSettled) {
		t.Errorf("got %v, want ErrSettled", err)
	}
}

func TestSeparatingKeepsWhatIsNewer(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA := a.createProduct("Goma", 10)
	later()
	markup := b.createVariable("GOMAS", "40%")
	inB := b.createProduct("Goma", 5)
	b.updateProduct(inB, products.Details{Barcode: new("B-1"), Price: &products.Price{CostCents: new(int64(1_000)), Formula: "GOMAS"}})
	sync(a, b)
	a.check(products.Join(t.Context(), a.DB, inA, inB, a.onlyConflict().Revision, products.Choices{}))
	// Its barcode and its price came from b, whose formula goes on with what the variable was.
	a.check(variables.Delete(t.Context(), a.DB, markup))
	const (
		ofA = `Goma "" 1=100 without photo`
		ofB = `Goma "B-1" 40%=1400 without photo`
	)
	a.checkSeparations(inA, ofB+", "+ofA, ofA+", "+ofB)

	// What nobody said of any of them before stays.
	a.updateProduct(inA, products.Details{Price: &products.Price{Formula: "3"}})
	const newer = `Goma "B-1" 3=300 without photo`
	a.checkSeparations(inA, newer+", "+ofA, `Goma "" 3=300 without photo, `+ofB)
	options, revision := a.separations(inA)
	newID, err := products.Separate(t.Context(), a.DB, inA, revision, products.SeparationChoice{RecordID: options[1].RecordID, Kept: 1, Separated: 0})
	a.check(err)
	// While b was away, it changed its own product.
	b.updateProduct(inB, products.Details{Name: new("Goma de b")})
	sync(a, b)
	checkSame(t, a, b)
	b.checkQuantity(inB, 1)
	b.checkQuantity(newID, 0)
	if got := b.product(newID); got.Barcode != "B-1" || *got.PriceCents != 1_400 {
		t.Errorf("got %+v", got)
	}
}

func TestThreeProductsAreSeparatedOneByOne(t *testing.T) {
	pcs := []*pc{newPC(t, "a"), newPC(t, "b"), newPC(t, "c")}
	a, b, c := pcs[0], pcs[1], pcs[2]
	var ids []string
	for i, p := range pcs {
		id := p.createProduct(fmt.Sprint("Goma ", p.name), int64(10*(i+1)))
		p.updateProduct(id, products.Details{Barcode: new("A-1")})
		ids = append(ids, id)
		later()
	}
	sync(a, b)
	a.check(products.Join(t.Context(), a.DB, ids[0], ids[1], a.onlyConflict().Revision, products.Choices{}))
	a.updateProduct(ids[0], products.Details{Price: &products.Price{Formula: "5"}})
	sync(a, b, c)
	conflict := a.onlyConflict()
	a.check(products.Join(t.Context(), a.DB, conflict.Products[0].ID, conflict.Products[1].ID, conflict.Revision, products.Choices{}))
	sync(a, b, c)

	// That of c is the last one that was joined, and all that the product has now is of it. The other two go back to what they
	// were together, and not to what each one was.
	const withoutC = `Goma b "A-1" 5=500 without photo, Goma c "A-1" 1=100 without photo`
	list, revision := b.separations(ids[0])
	if len(list) != 3 {
		t.Fatalf("got %d ways, want one for each product", len(list))
	}
	i := slices.IndexFunc(list, func(separation products.Separation) bool { return separation.RecordID == ids[2] })
	if got := describeSeparation(list[i]); got != withoutC {
		t.Errorf("got  %s\nwant %s", got, withoutC)
	}
	third, err := products.Separate(t.Context(), b.DB, ids[2], revision, products.SeparationChoice{RecordID: ids[2], Kept: 30, Separated: 29})
	b.check(err)
	sync(a, b, c)
	checkSame(t, a, b, c)
	c.checkNoConflicts()

	list, revision = c.separations(ids[2])
	if len(list) != 2 {
		t.Fatalf("got %d ways, want one for each of the products that are left", len(list))
	}
	i = slices.IndexFunc(list, func(separation products.Separation) bool { return separation.RecordID == ids[0] })
	first, err := products.Separate(t.Context(), c.DB, ids[1], revision, products.SeparationChoice{RecordID: ids[0], Kept: 20, Separated: 10})
	c.check(err)
	sync(a, b, c)
	checkSame(t, a, b, c)
	if got := describeSeparation(list[i]); got != `Goma b "A-1" 5=500 without photo, Goma a "A-1" 1=100 without photo` {
		t.Errorf("got %s", got)
	}
	a.checkSeparations(ids[1])
	a.checkQuantity(first, 10)
	a.checkQuantity(ids[0], 20)
	a.checkQuantity(third, 29)
	// Nobody said anything of the two that went out.
	if got := a.onlyConflict(); len(got.Products) != 2 || !slices.ContainsFunc(got.Products, func(product products.Product) bool { return product.ID == first }) ||
		!slices.ContainsFunc(got.Products, func(product products.Product) bool { return product.ID == third }) {
		t.Errorf("got %+v, want the two that went out", got)
	}
}

func TestTwoPCsSeparateTheSameProducts(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	sync(a, b)
	a.check(products.Join(t.Context(), a.DB, inA, inB, a.onlyConflict().Revision, products.Choices{}))
	sync(a, b)
	var separated []string
	for _, p := range []*pc{a, b} {
		_, revision := p.separations(inA)
		id, err := products.Separate(t.Context(), p.DB, inA, revision, products.SeparationChoice{RecordID: inB, Kept: 10, Separated: 8})
		p.check(err)
		separated = append(separated, id)
	}
	sync(a, b)
	checkSame(t, a, b)
	a.checkSeparations(inA)
	a.checkQuantity(inA, 10)
	// The one that went out is there twice, so somebody has to say that it is only one.
	conflict := b.onlyConflict()
	if len(conflict.Products) != 2 || !slices.Contains(separated, conflict.Products[0].ID) || !slices.Contains(separated, conflict.Products[1].ID) {
		t.Fatalf("got %+v, want the two that went out", conflict)
	}
	b.check(products.Join(t.Context(), b.DB, separated[0], separated[1], conflict.Revision, products.Choices{Quantity: new(int64(8))}))
	sync(a, b)
	checkSame(t, a, b)
	a.checkNoConflicts()
	a.checkQuantity(separated[0], 8)
}

func TestSeparateRejectsWhatCannotBe(t *testing.T) {
	a, b := newPC(t, "a"), newPC(t, "b")
	inA, inB := repeat(a, b)
	sync(a, b)
	a.checkSeparations(inA)
	a.check(products.Join(t.Context(), a.DB, inA, inB, a.onlyConflict().Revision, products.Choices{}))
	_, revision := a.separations(inA)
	for name, test := range map[string]struct {
		id, revision string
		choice       products.SeparationChoice
		want         error
	}{
		"another product":  {inA, revision, products.SeparationChoice{RecordID: "x"}, conflicts.ErrSettled},
		"unknown":          {"x", revision, products.SeparationChoice{RecordID: inA}, products.ErrNotFound},
		"without revision": {inA, "", products.SeparationChoice{RecordID: inA}, products.ErrInvalid},
		"less than 0":      {inA, revision, products.SeparationChoice{RecordID: inA, Kept: -1}, products.ErrInvalid},
		"less than 0 out":  {inA, revision, products.SeparationChoice{RecordID: inA, Separated: -1}, products.ErrInvalid},
	} {
		if _, err := products.Separate(t.Context(), a.DB, test.id, test.revision, test.choice); !errors.Is(err, test.want) {
			t.Errorf("%s: got %v, want %v", name, err, test.want)
		}
	}
	if got := a.rows("SELECT count(*) FROM events WHERE type = 'product_separated'")[0]; got != "0" {
		t.Errorf("%s of them were separated", got)
	}
	if _, _, err := products.ListSeparations(t.Context(), a.DB, "x"); !errors.Is(err, products.ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}
