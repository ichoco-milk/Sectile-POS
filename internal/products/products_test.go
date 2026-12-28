package products

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"pos/internal/database"
	"pos/internal/formula"
	"pos/internal/store"
	"pos/internal/variables"
)

var png = []byte("\x89PNG\r\n\x1a\n")

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "pos.db"), "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func create(t *testing.T, db *sql.DB, details Details, image *Image) string {
	t.Helper()
	id, err := Create(t.Context(), db, "", details, image)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestListPages(t *testing.T) {
	db := openDatabase(t)
	var ids []string
	for range PageSize + 1 {
		ids = append(ids, create(t, db, Details{Name: new("Goma"), Price: &Price{Formula: "1"}}, nil))
	}
	oldest, newest := ids[0], ids[PageSize]

	tests := []struct {
		name         string
		requested    int64
		wantNumber   int64
		wantProducts int
		wantFirstID  string
	}{
		{"first page is the newest", 1, 1, PageSize, newest},
		{"last page holds the rest", 2, 2, 1, oldest},
		{"beyond the end gives the last page", 99, 2, 1, oldest},
		{"below one gives the first page", -3, 1, PageSize, newest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := List(t.Context(), db, "", tt.requested)
			if err != nil {
				t.Fatal(err)
			}
			if page.Number != tt.wantNumber || page.Count != 2 {
				t.Errorf("page %d of %d, want %d of 2", page.Number, page.Count, tt.wantNumber)
			}
			if len(page.Products) != tt.wantProducts || page.Products[0].ID != tt.wantFirstID {
				t.Errorf("%d products from %s, want %d from %s",
					len(page.Products), page.Products[0].ID, tt.wantProducts, tt.wantFirstID)
			}
		})
	}
}

func TestListEmptyInventory(t *testing.T) {
	page, err := List(t.Context(), openDatabase(t), "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Products) != 0 || page.Number != 1 || page.Count != 1 {
		t.Errorf("got %+v, want one empty page", page)
	}
}

func checkProduct(t *testing.T, db *sql.DB, id, wantFormula string, wantPrice *int64) {
	t.Helper()
	product, err := Get(t.Context(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	if product.Formula != wantFormula {
		t.Errorf("formula of %s = %q, want %q", product.Name, product.Formula, wantFormula)
	}
	if (product.PriceCents == nil) != (wantPrice == nil) || wantPrice != nil && *product.PriceCents != *wantPrice {
		t.Errorf("price of %s = %v, want %v", product.Name, product.PriceCents, wantPrice)
	}
}

func TestPriceFollowsItsVariables(t *testing.T) {
	db := openDatabase(t)
	markup, err := variables.Create(t.Context(), db, variables.Details{Name: new("LAPICES"), Definition: &variables.Definition{Formula: "30%"}})
	if err != nil {
		t.Fatal(err)
	}
	cost := new(int64(100_000))
	follows := create(t, db, Details{Name: new("Lápiz"), Price: &Price{CostCents: cost, Formula: "lapices + iva"}}, nil)
	fixed := create(t, db, Details{Name: new("Goma"), Price: &Price{Formula: "100,56"}}, nil)
	checkProduct(t, db, follows, "LAPICES + IVA", new(int64(157_300)))
	checkProduct(t, db, fixed, "100,56", new(int64(10_056)))

	update := func(details variables.Details) {
		t.Helper()
		if err := variables.Update(t.Context(), db, markup, "", details); err != nil {
			t.Fatal(err)
		}
	}
	update(variables.Details{Name: new("GRAFITO"), Definition: &variables.Definition{Formula: "35%"}})
	checkProduct(t, db, follows, "GRAFITO + IVA", new(int64(163_350)))

	update(variables.Details{Name: new("GRAFITO"), Definition: &variables.Definition{Formula: "30% - 900000"}})
	checkProduct(t, db, follows, "GRAFITO + IVA", nil)
	update(variables.Details{Name: new("GRAFITO"), Definition: &variables.Definition{Formula: "35%"}})

	if err := variables.Delete(t.Context(), db, markup); err != nil {
		t.Fatal(err)
	}
	checkProduct(t, db, follows, "35% + IVA", new(int64(163_350)))
	checkProduct(t, db, fixed, "100,56", new(int64(10_056)))
}

func TestCreateRejectsInvalidDetails(t *testing.T) {
	db := openDatabase(t)
	price := &Price{Formula: "1"}
	for name, details := range map[string]Details{
		"no name":           {Price: price},
		"blank name":        {Name: new(" "), Price: price},
		"negative quantity": {Name: new("Lápiz"), Price: price, Quantity: &QuantityChange{QuantityMove, -1}},
		"huge quantity":     {Name: new("Lápiz"), Price: price, Quantity: &QuantityChange{QuantityCount, MaxQuantity + 1}},
		"unknown change":    {Name: new("Lápiz"), Price: price, Quantity: &QuantityChange{"double", 2}},
		"negative cost":     {Name: new("Lápiz"), Price: &Price{CostCents: new(int64(-1)), Formula: "1"}},
		"huge cost":         {Name: new("Lápiz"), Price: &Price{CostCents: new(int64(formula.MaxCents + 1)), Formula: "1"}},
	} {
		if _, err := Create(t.Context(), db, "", details, nil); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	for text, want := range map[string]formula.ErrorCode{
		"":             formula.ErrorEmpty,
		"30%":          formula.ErrorNeedsCost,
		"10 + LAPISES": formula.ErrorUnknownVariable,
	} {
		_, err := Create(t.Context(), db, "", Details{Name: new("Lápiz"), Price: &Price{Formula: text}}, nil)
		var failure *formula.Error
		if !errors.As(err, &failure) || failure.Code != want {
			t.Errorf("%q: err = %v, want %s", text, err, want)
		}
	}
}

func TestImages(t *testing.T) {
	db := openDatabase(t)
	first := &Image{MediaType: "image/png", Content: png}
	second := &Image{MediaType: "image/png", Content: append(png, 1)}
	details := Details{Name: new("Goma"), Price: &Price{Formula: "1"}}
	id := create(t, db, details, first)
	other := create(t, db, details, first)

	imageOf := func(id string) string {
		t.Helper()
		product, err := Get(t.Context(), db, id)
		if err != nil {
			t.Fatal(err)
		}
		return product.ImageHash
	}
	update := func(id string, image *Image) {
		t.Helper()
		if err := Update(t.Context(), db, id, "", details, image); err != nil {
			t.Fatal(err)
		}
	}
	checkStored := func(image *Image, want bool) {
		t.Helper()
		stored, err := GetImage(t.Context(), db, image.hash())
		if want && (err != nil || !bytes.Equal(stored.Content, image.Content)) || !want && !errors.Is(err, ErrNoImage) {
			t.Errorf("image %x: %v, want it stored = %t", image.Content, err, want)
		}
	}

	update(id, nil)
	if got := imageOf(id); got != first.hash() {
		t.Errorf("without a new one, the image is %s, want %s", got, first.hash())
	}
	// The same image is kept once, for as long as a product has it.
	update(id, second)
	if got := imageOf(id); got != second.hash() {
		t.Errorf("the new image is %s, want %s", got, second.hash())
	}
	checkStored(first, true)
	checkStored(second, true)
	update(other, second)
	checkStored(first, false)
}

// The photos come from the other PCs after everything else.
func TestImageThatIsStillToCome(t *testing.T) {
	db := openDatabase(t)
	image := &Image{MediaType: "image/png", Content: png}
	details := Details{Name: new("Goma"), Barcode: new("7790040147720"), Price: &Price{Formula: "1"}}
	id := create(t, db, details, image)
	if _, err := db.ExecContext(t.Context(), "DELETE FROM images"); err != nil {
		t.Fatal(err)
	}
	checkHash := func(want string) {
		t.Helper()
		product, err := Get(t.Context(), db, id)
		if err != nil || product.ImageHash != want {
			t.Errorf("get: got the image %q, %v, want %q", product.ImageHash, err, want)
		}
		page, err := List(t.Context(), db, "", 1)
		if err != nil || page.Products[0].ImageHash != want {
			t.Errorf("list: got %+v, %v, want the image %q", page.Products, err, want)
		}
	}
	checkHash("")
	if missing, err := ListMissingImages(t.Context(), db); err != nil || !slices.Equal(missing, []string{image.hash()}) {
		t.Errorf("got the missing images %v, %v, want %s", missing, err, image.hash())
	}

	unused := &Image{Content: append(png, 1)}
	if err := SaveMissingImage(t.Context(), db, image.hash(), unused.Content); !errors.Is(err, ErrInvalid) {
		t.Errorf("one that came damaged: err = %v, want ErrInvalid", err)
	}
	for _, arrived := range []*Image{image, unused} {
		if err := SaveMissingImage(t.Context(), db, arrived.hash(), arrived.Content); err != nil {
			t.Fatal(err)
		}
	}
	checkHash(image.hash())
	if _, err := GetImage(t.Context(), db, unused.hash()); !errors.Is(err, ErrNoImage) {
		t.Errorf("an image that no product has: err = %v, want ErrNoImage", err)
	}
}

func TestWhatDoesNotExist(t *testing.T) {
	db := openDatabase(t)
	if _, err := Get(t.Context(), db, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("get: err = %v, want ErrNotFound", err)
	}
	if err := Update(t.Context(), db, "missing", "", Details{Name: new("Goma"), Price: &Price{Formula: "1"}}, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("update: err = %v, want ErrNotFound", err)
	}
	if err := Restore(t.Context(), db, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("restore: err = %v, want ErrNotFound", err)
	}
	if err := Delete(t.Context(), db, "missing"); err != nil {
		t.Errorf("delete: %v", err)
	}
}

func TestDeletedProductsCanBeRestored(t *testing.T) {
	db := openDatabase(t)
	details := Details{Name: new("Goma"), Barcode: new("7790040147720"), Price: &Price{Formula: "1"}, Quantity: &QuantityChange{QuantityCount, 7}}
	id := create(t, db, details, &Image{MediaType: "image/png", Content: png})
	other := create(t, db, Details{Name: new("Regla"), Price: &Price{Formula: "1"}}, nil)
	before, err := Get(t.Context(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	checkLists := func(wantInventory, wantDeleted []string) {
		t.Helper()
		for _, tt := range []struct {
			name string
			list func(context.Context, *sql.DB, string, int64) (Page, error)
			want []string
		}{{"inventory", List, wantInventory}, {"deleted", ListDeleted, wantDeleted}} {
			page, err := tt.list(t.Context(), db, "", 1)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, product := range page.Products {
				got = append(got, product.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
			}
		}
	}

	for range 2 { // The second time there is nothing left to do.
		if err := Delete(t.Context(), db, id); err != nil {
			t.Fatal(err)
		}
	}
	checkLists([]string{other}, []string{id})
	if _, err := Get(t.Context(), db, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("get: err = %v, want ErrNotFound", err)
	}
	if err := Update(t.Context(), db, id, "", details, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("update: err = %v, want ErrNotFound", err)
	}

	// Its barcode is free for another one, which it finds when it comes back.
	details.Quantity = nil
	again := create(t, db, details, nil)
	if err := Restore(t.Context(), db, id); !errors.Is(err, ErrBarcodeTaken) {
		t.Errorf("restore: err = %v, want ErrBarcodeTaken", err)
	}
	if err := Delete(t.Context(), db, again); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Restore(t.Context(), db, id); err != nil {
			t.Fatal(err)
		}
	}
	checkLists([]string{other, id}, []string{again})
	after, err := Get(t.Context(), db, id)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Errorf("restored %+v, %v; want %+v", after, err, before)
	}
}

func TestTheNewestIsFirstEvenIfTheClockWentBack(t *testing.T) {
	db := openDatabase(t)
	create(t, db, Details{Name: new("Goma"), Price: &Price{Formula: "1"}}, nil)
	if _, err := db.Exec("UPDATE products SET created_at = created_at + 1000000000"); err != nil {
		t.Fatal(err)
	}
	newest := create(t, db, Details{Name: new("Regla"), Price: &Price{Formula: "1"}}, nil)
	if page, err := List(t.Context(), db, "", 1); err != nil || page.Products[0].ID != newest {
		t.Errorf("first %+v, %v; want %s", page.Products[0], err, newest)
	}
}

// Products from before there were prices keep working, and show that they need one.
func TestProductWithoutPrice(t *testing.T) {
	db := openDatabase(t)
	id := create(t, db, Details{Name: new("Café"), Price: &Price{Formula: "1"}}, nil)
	if _, err := db.Exec("UPDATE products SET formula = NULL"); err != nil {
		t.Fatal(err)
	}
	checkProduct(t, db, id, "", nil)
}

func TestSearch(t *testing.T) {
	db := openDatabase(t)
	pencil := create(t, db, Details{Name: new("Lápiz grafito HB"), Price: &Price{Formula: "1"}}, nil)
	for _, name := range []string{"LAPICERA azul", "Goma 100%", "Ñoquis"} {
		create(t, db, Details{Name: new(name), Price: &Price{Formula: "1"}}, nil)
	}
	tests := []struct {
		search string
		want   int
	}{
		{"", 4},
		{"  ", 4},
		{"lapi", 2},
		{"LÁPI", 2},
		{"hb lapiz", 1}, // The words in any order.
		{"lapiz azul", 0},
		{"%", 1},
		{"_", 0},
		{"ñoq", 1},
		{"noq", 1},
		{`"`, 0},
	}
	for _, tt := range tests {
		page, err := List(t.Context(), db, tt.search, 1)
		if err != nil || len(page.Products) != tt.want {
			t.Errorf("%q gives %d products, %v; want %d", tt.search, len(page.Products), err, tt.want)
		}
	}
	if _, err := List(t.Context(), db, strings.Repeat("a", MaxNameChars+1), 1); !errors.Is(err, ErrInvalid) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}

	// Renaming changes what it is found by.
	if err := Update(t.Context(), db, pencil, "", Details{Name: new("Regla"), Price: &Price{Formula: "1"}}, nil); err != nil {
		t.Fatal(err)
	}
	for search, want := range map[string]int{"grafito": 0, "regla": 1} {
		if page, err := List(t.Context(), db, search, 1); err != nil || len(page.Products) != want {
			t.Errorf("%q gives %d products, %v; want %d", search, len(page.Products), err, want)
		}
	}
}

func TestSearchCountsItsOwnPages(t *testing.T) {
	db := openDatabase(t)
	for i := range 3 * PageSize {
		create(t, db, Details{Name: new([]string{"Goma", "Regla", "Lápiz"}[i%3]), Price: &Price{Formula: "1"}}, nil)
	}
	if page, err := List(t.Context(), db, "goma", 9); err != nil || page.Count != 1 || len(page.Products) != PageSize {
		t.Errorf("%d products, page %d of %d, %v", len(page.Products), page.Number, page.Count, err)
	}
}

func TestBarcodes(t *testing.T) {
	db := openDatabase(t)
	details := Details{Name: new("Lápiz"), Barcode: new(" 7 790040 147720"), Price: &Price{Formula: "1"}}
	pencil := create(t, db, details, nil)
	// Any number of products can go without one.
	eraser := create(t, db, Details{Name: new("Goma 7790040147720"), Price: &Price{Formula: "1"}}, nil)
	create(t, db, Details{Name: new("Regla"), Barcode: new("  "), Price: &Price{Formula: "1"}}, nil)

	products, err := ListByBarcode(t.Context(), db, "7790040147720 ")
	if err != nil || len(products) != 1 || products[0].ID != pencil || products[0].Barcode != "7790040147720" {
		t.Errorf("got %+v, %v; want only the pencil", products, err)
	}
	for _, unknown := range []string{"", "779004014772"} {
		if products, err := ListByBarcode(t.Context(), db, unknown); err != nil || len(products) > 0 {
			t.Errorf("%q: got %+v, %v; want none", unknown, products, err)
		}
	}

	if _, err := Create(t.Context(), db, "", details, nil); !errors.Is(err, ErrBarcodeTaken) {
		t.Errorf("create with a taken barcode: err = %v", err)
	}
	if err := Update(t.Context(), db, eraser, "", details, nil); !errors.Is(err, ErrBarcodeTaken) {
		t.Errorf("update to a taken barcode: err = %v", err)
	}
	if err := Update(t.Context(), db, pencil, "", details, nil); err != nil {
		t.Errorf("update that keeps its barcode: %v", err)
	}

	// A search finds the product with that barcode, besides those that name it.
	for search, want := range map[string]int{"7790040147720": 2, "7 790040 147720": 2, "779004014772": 1, "": 3} {
		page, err := List(t.Context(), db, search, 1)
		if err != nil || len(page.Products) != want {
			t.Errorf("%q gives %d products, %v; want %d", search, len(page.Products), err, want)
		}
	}

	details.Barcode = new(strings.Repeat("1", MaxBarcodeChars+1))
	if _, err := Create(t.Context(), db, "", details, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("long barcode: err = %v, want ErrInvalid", err)
	}
}

func TestProfitIsWithoutTaxes(t *testing.T) {
	db := openDatabase(t)
	tests := []struct {
		name, formula string
		cost, want    *int64
	}{
		{"gain", "50% + IVA", new(int64(500_000)), new(int64(250_000))},
		{"nothing", "IVA", new(int64(70_000)), new(int64(0))},
		{"loss", "0% - 10", new(int64(10_000)), new(int64(-1_000))},
		{"fixed price", "150", new(int64(20_000)), new(int64(-5_000))},
		{"unknown cost", "150", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := create(t, db, Details{Name: new("Resma"), Price: &Price{CostCents: tt.cost, Formula: tt.formula}}, nil)
			product, err := Get(t.Context(), db, id)
			if err != nil {
				t.Fatal(err)
			}
			got := product.ProfitCents
			if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
				t.Errorf("profit = %v, want %v", got, tt.want)
			}
		})
	}
}

// Selling more than what was counted leaves it below 0, and from there it can only go up.
func TestQuantityBelowZero(t *testing.T) {
	db := openDatabase(t)
	details := Details{Name: new("Goma"), Price: &Price{Formula: "1"}}
	id := create(t, db, details, nil)
	if err := Move(t.Context(), store.New(db), id, -5); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		change QuantityChange
		want   int64
		fails  bool
	}{
		{QuantityChange{QuantityMove, -1}, -5, true},
		{QuantityChange{QuantityCount, -5}, -5, true},
		{QuantityChange{QuantityMove, 2}, -3, false},
		{QuantityChange{QuantityMove, 4}, 1, false},
		{QuantityChange{QuantityMove, -2}, 1, true},
		{QuantityChange{QuantityCount, 0}, 0, false},
	} {
		details.Quantity = &step.change
		if err := Update(t.Context(), db, id, "", details, nil); errors.Is(err, ErrInvalid) != step.fails {
			t.Errorf("%+v: got %v", step.change, err)
		}
		if product, err := Get(t.Context(), db, id); err != nil || product.Quantity != step.want {
			t.Errorf("after %+v: quantity = %d, %v; want %d", step.change, product.Quantity, err, step.want)
		}
	}
	// The form sends it when only something else changed.
	if err := Move(t.Context(), store.New(db), id, -5); err != nil {
		t.Fatal(err)
	}
	if err := Update(t.Context(), db, id, "", Details{Name: new("Goma blanca"), Price: &Price{Formula: "1"}}, nil); err != nil {
		t.Error(err)
	}
}

func TestSnapshot(t *testing.T) {
	db := openDatabase(t)
	queries := store.New(db)
	take := func(id string) (Snapshot, error) {
		t.Helper()
		set, err := variables.Load(t.Context(), queries)
		if err != nil {
			t.Fatal(err)
		}
		return TakeSnapshot(t.Context(), queries, set, id)
	}
	id := create(t, db, Details{Name: new("Goma"), Price: &Price{CostCents: new(int64(100)), Formula: "10% + IVA"}}, nil)
	if err := Delete(t.Context(), db, id); err != nil {
		t.Fatal(err)
	}
	want := Snapshot{CostCents: new(int64(100)), Taxes: []variables.Tax{{Name: "IVA", BasisPoints: 2100}}}
	if got, err := take(id); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	// From before there were prices.
	if _, err := db.Exec("UPDATE products SET formula = NULL, cost_cents = NULL, is_example = 1"); err != nil {
		t.Fatal(err)
	}
	if got, err := take(id); err != nil || !reflect.DeepEqual(got, Snapshot{IsExample: true}) {
		t.Errorf("got %+v, %v; want nothing but that it is an example", got, err)
	}
	if _, err := take("other"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestCreatingAgainWithTheSameIDDoesNotMakeAnotherOne(t *testing.T) {
	db := openDatabase(t)
	id := uuid.NewString()
	details := Details{Name: new("Goma"), Barcode: new("A-1"), Price: &Price{Formula: "100"}, Quantity: &QuantityChange{QuantityMove, 5}}
	save := func() {
		t.Helper()
		if got, err := Create(t.Context(), db, id, details, nil); err != nil || got != id {
			t.Fatalf("got %q, %v", got, err)
		}
	}
	countEvents := func() (count int) {
		t.Helper()
		if err := db.QueryRow("SELECT count(*) FROM events").Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	save()
	before := countEvents()
	save()
	if after := countEvents(); after != before {
		t.Errorf("saving the same recorded %d events", after-before)
	}
	// The user may have corrected it before saving again.
	details.Name = new("Goma de borrar")
	save()
	page, err := List(t.Context(), db, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Products) != 1 || page.Products[0].Name != "Goma de borrar" || page.Products[0].Quantity != 5 {
		t.Errorf("got %+v", page.Products)
	}
	if _, err := Create(t.Context(), db, "x", details, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v for an ID that is not one", err)
	}
}
