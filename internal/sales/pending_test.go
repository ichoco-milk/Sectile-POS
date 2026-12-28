package sales

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"pos/internal/products"
)

func checkPending(t *testing.T, db *sql.DB, want ...Pending) {
	t.Helper()
	if got, err := ListPending(t.Context(), db); err != nil || len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
		t.Errorf("got the pending products %+v, %v; want %+v", got, err, want)
	}
}

// newDetails are those of a form where the user counted what is left.
func newDetails(name string, quantity int64) products.Details {
	return products.Details{
		Name: &name, Price: &products.Price{Formula: "900"}, Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: quantity},
	}
}

func TestWhatIsNotInTheInventoryIsAddedLater(t *testing.T) {
	db := openDatabase(t)
	bread, candle := uuid.NewString(), uuid.NewString()
	first := save(t, db, inCash(Item{bread, "Pan", 2, 80_000, true, "77900001"}, Item{candle, "Vela", 1, 50_000, true, ""}))
	if again, err := Get(t.Context(), db, first.ID); err != nil || !reflect.DeepEqual(again, first) || !again.Items[0].IsUnlisted {
		t.Errorf("got %+v, %v; want %+v", again, err, first)
	}
	// The next day it costs more, and nobody scans it.
	if _, err := db.Exec("UPDATE sales SET sold_at = sold_at - 1000"); err != nil {
		t.Fatal(err)
	}
	save(t, db, inCash(Item{bread, "Pan casero", 3, 90_000, true, ""}))
	checkPending(t, db, Pending{candle, "Vela", 50_000, "", 1}, Pending{bread, "Pan casero", 90_000, "77900001", 5})

	if err := AddPending(t.Context(), db, bread, newDetails("Pan casero", 7), nil); err != nil {
		t.Fatal(err)
	}
	checkPending(t, db, Pending{candle, "Vela", 50_000, "", 1})
	// Those that were sold before are not taken out of what the user counted, and those of a sale that is cancelled come back.
	checkQuantity(t, db, bread, 7)
	if err := Cancel(t.Context(), db, first.ID); err != nil {
		t.Fatal(err)
	}
	checkQuantity(t, db, bread, 9)
	// Nothing is left of the candle, because that sale was cancelled.
	checkPending(t, db)

	if err := AddPending(t.Context(), db, bread, newDetails("Pan", 1), nil); !errors.Is(err, ErrNotPending) {
		t.Errorf("got %v, want ErrNotPending", err)
	}
	// It is not pending again for deleting it.
	if err := products.Delete(t.Context(), db, bread); err != nil {
		t.Fatal(err)
	}
	checkPending(t, db)
}

func TestAPendingProductWithoutAQuantityHasNone(t *testing.T) {
	db := openDatabase(t)
	id := uuid.NewString()
	save(t, db, inCash(Item{id, "Pan", 2, 80_000, true, ""}))
	details := newDetails("Pan", 0)
	details.Quantity = nil
	if err := AddPending(t.Context(), db, id, details, nil); err != nil {
		t.Fatal(err)
	}
	checkQuantity(t, db, id, 0)
}

func TestAPendingProductStaysIfItCannotBeAdded(t *testing.T) {
	db := openDatabase(t)
	id := uuid.NewString()
	save(t, db, inCash(Item{id, "Pan", 2, 80_000, true, ""}))
	other := createProduct(t, db, "Yerba", "500")
	if err := products.Update(t.Context(), db, other, "", products.Details{Barcode: new("77900001")}, nil); err != nil {
		t.Fatal(err)
	}
	details := newDetails("Pan", 1)
	details.Barcode = new("77900001")
	if err := AddPending(t.Context(), db, id, details, nil); !errors.Is(err, products.ErrBarcodeTaken) {
		t.Errorf("got %v, want ErrBarcodeTaken", err)
	}
	checkPending(t, db, Pending{id, "Pan", 80_000, "", 2})
}

func TestAPendingProductCanBeDismissed(t *testing.T) {
	db := openDatabase(t)
	id := uuid.NewString()
	sale := save(t, db, inCash(Item{id, "Pan", 2, 80_000, true, ""}))
	for range 2 {
		if err := DismissPending(t.Context(), db, id); err != nil {
			t.Fatal(err)
		}
	}
	checkPending(t, db)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM events WHERE type = ?", DismissedType).Scan(&count); err != nil || count != 1 {
		t.Errorf("got %d events, %v; want 1", count, err)
	}
	if again, err := Get(t.Context(), db, sale.ID); err != nil || !reflect.DeepEqual(again, sale) {
		t.Errorf("got %+v, %v; want the sale as it was", again, err)
	}
}

func TestRejectsAnUnlistedItemThatCannotBeAdded(t *testing.T) {
	db := openDatabase(t)
	for name, item := range map[string]Item{
		"an ID that is not a UUID":           {"pan", "Pan", 1, 100, true, ""},
		"the barcode of a product":           {uuid.NewString(), "Pan", 1, 100, false, "77900001"},
		"a barcode that no product can have": {uuid.NewString(), "Pan", 1, 100, true, string(make([]byte, products.MaxBarcodeChars+1))},
	} {
		if _, err := Save(t.Context(), db, uuid.NewString(), inCash(item)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", name, err)
		}
	}
}
