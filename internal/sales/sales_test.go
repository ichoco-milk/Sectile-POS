package sales

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/database"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/store"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "pos.db"), "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// createProduct adds one with 10 units and returns its ID.
func createProduct(t *testing.T, db *sql.DB, name, formula string) string {
	t.Helper()
	id, err := products.Create(t.Context(), db, "", products.Details{Name: new(name), Price: &products.Price{CostCents: new(int64(10_000)), Formula: formula}, Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: 10}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// createExample returns one, with 10 units.
func createExample(t *testing.T, db *sql.DB) products.Product {
	t.Helper()
	if err := products.CreateExamples(t.Context(), db, 1); err != nil {
		t.Fatal(err)
	}
	page, err := products.List(t.Context(), db, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	example := page.Products[0]
	if _, err := db.Exec("UPDATE products SET quantity = 10 WHERE id = ?", example.ID); err != nil {
		t.Fatal(err)
	}
	return example
}

// inCash is a sale that is paid with the exact cash.
func inCash(items ...Item) Details {
	var total int64
	for _, item := range items {
		total += item.Quantity * item.PriceCents
	}
	return Details{Items: items, Payments: []Payment{{Method: payments.MethodCash, AmountCents: total}}}
}

func save(t *testing.T, db *sql.DB, details Details) Sale {
	t.Helper()
	sale, err := Save(t.Context(), db, uuid.NewString(), details)
	if err != nil {
		t.Fatal(err)
	}
	return sale
}

func checkQuantity(t *testing.T, db *sql.DB, productID string, want int64) {
	t.Helper()
	var got int64
	if err := db.QueryRow("SELECT quantity FROM products WHERE id = ?", productID).Scan(&got); err != nil || got != want {
		t.Errorf("quantity = %d, %v; want %d", got, err, want)
	}
}

// recorded returns the data of the events of sales.
func recorded(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT data FROM events WHERE type IN (?, ?) ORDER BY position", MadeType, CancelledType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			t.Fatal(err)
		}
		list = append(list, data)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return list
}

func TestASaleKeepsWhatItWas(t *testing.T) {
	db := openDatabase(t)
	yerba, bread := createProduct(t, db, "Yerba", "30% + IVA"), createProduct(t, db, "Pan", "500")
	details := Details{
		Items:    []Item{{yerba, "Yerba", 2, 15_730, false, ""}, {bread, "Pan", 12, 50_000, false, ""}},
		Payments: []Payment{{payments.MethodCash, 631_000, new(int64(700_000)), nil}},
	}
	before := time.Now().Truncate(time.Millisecond)
	sale := save(t, db, details)
	if sale.Ticket != "A-0001" || sale.CancelledAt != nil || !reflect.DeepEqual(sale.Details, details) {
		t.Errorf("got %+v", sale)
	}
	if sale.SoldAt.Before(before) || sale.SoldAt.After(time.Now()) {
		t.Errorf("sold at %v, want now", sale.SoldAt)
	}
	checkQuantity(t, db, yerba, 8)
	// The clerk has them in the hand, whatever the stock says.
	checkQuantity(t, db, bread, -2)

	if err := products.Update(t.Context(), db, yerba, "", products.Details{Name: new("Yerba con palo"), Price: &products.Price{Formula: "9"}}, nil); err != nil {
		t.Fatal(err)
	}
	if again, err := Get(t.Context(), db, sale.ID); err != nil || !reflect.DeepEqual(again, sale) {
		t.Errorf("got %+v, %v; want %+v", again, err, sale)
	}
	if next := save(t, db, inCash(Item{bread, "Pan", 1, 50_000, false, ""})); next.Ticket != "A-0002" {
		t.Errorf("ticket = %s, want A-0002", next.Ticket)
	}
	if _, err := Get(t.Context(), db, uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

// The answer may be lost on the way, and then the screen asks again.
func TestTheSameSaleIsSavedOnce(t *testing.T) {
	db := openDatabase(t)
	yerba := createProduct(t, db, "Yerba", "500")
	details := Details{
		Items:    []Item{{yerba, "Yerba", 3, 50_000, false, ""}},
		Payments: []Payment{{payments.MethodCash, 150_000, new(int64(200_000)), nil}},
	}
	id := uuid.NewString()
	first, err := Save(t.Context(), db, id, details)
	if err != nil {
		t.Fatal(err)
	}
	details.Payments = []Payment{{payments.MethodCash, 150_000, new(int64(200_000)), nil}}
	if again, err := Save(t.Context(), db, id, details); err != nil || !reflect.DeepEqual(again, first) {
		t.Errorf("got %+v, %v; want %+v", again, err, first)
	}
	details.Payments = []Payment{{payments.MethodTransfer, 150_000, nil, nil}}
	if _, err := Save(t.Context(), db, id, details); !errors.Is(err, ErrIDTaken) {
		t.Errorf("got %v, want ErrIDTaken", err)
	}
	checkQuantity(t, db, yerba, 7)
	if events := recorded(t, db); len(events) != 1 {
		t.Errorf("%d events, want 1", len(events))
	}
}

func TestCancelPutsTheUnitsBackOnce(t *testing.T) {
	db := openDatabase(t)
	yerba := createProduct(t, db, "Yerba", "500")
	sale := save(t, db, inCash(Item{yerba, "Yerba", 3, 50_000, false, ""}, Item{yerba, "Yerba", 1, 40_000, false, ""}))
	checkQuantity(t, db, yerba, 6)
	for range 2 {
		if err := Cancel(t.Context(), db, sale.ID); err != nil {
			t.Fatal(err)
		}
		checkQuantity(t, db, yerba, 10)
	}
	cancelled, err := Get(t.Context(), db, sale.ID)
	if err != nil || cancelled.CancelledAt == nil || cancelled.CancelledAt.Before(sale.SoldAt) {
		t.Errorf("cancelled at %v, %v; want after %v", cancelled.CancelledAt, err, sale.SoldAt)
	}
	if events := recorded(t, db); len(events) != 2 {
		t.Errorf("%d events, want the sale and its cancellation", len(events))
	}
	if err := Cancel(t.Context(), db, uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

// Whatever happened to the product, the customer has it in the hand.
func TestAProductThatIsGoneCanBeSold(t *testing.T) {
	db := openDatabase(t)
	deleted := createProduct(t, db, "Yerba", "500")
	if err := products.Delete(t.Context(), db, deleted); err != nil {
		t.Fatal(err)
	}
	sale := save(t, db, inCash(Item{deleted, "Yerba", 1, 50_000, false, ""}, Item{uuid.NewString(), "Pan", 1, 100, false, ""}))
	checkQuantity(t, db, deleted, 9)
	if err := Cancel(t.Context(), db, sale.ID); err != nil {
		t.Fatal(err)
	}
	checkQuantity(t, db, deleted, 10)
}

// Whoever tries the app should be able to delete all that they did.
func TestSalesOfExamplesAreDeletedWithThem(t *testing.T) {
	db := openDatabase(t)
	yerba, example := createProduct(t, db, "Yerba", "500"), createExample(t, db)
	sold := Item{example.ID, example.Name, 4, *example.PriceCents, false, ""}
	onlyExample := save(t, db, inCash(sold))
	if events := recorded(t, db); events != nil {
		t.Errorf("got the events %s, want none", events)
	}
	mixed := save(t, db, inCash(sold, Item{yerba, "Yerba", 1, 50_000, false, ""}))
	checkQuantity(t, db, example.ID, 2)

	// Once it is saved, the example is a product like any other, and what moves needs an event.
	details := products.Details{Name: new("Mi yerba"), Price: &products.Price{Formula: "1"}}
	if err := products.Update(t.Context(), db, example.ID, "", details, nil); err != nil {
		t.Fatal(err)
	}
	for _, sale := range []Sale{onlyExample, mixed} {
		if err := Cancel(t.Context(), db, sale.ID); err != nil {
			t.Fatal(err)
		}
	}
	checkQuantity(t, db, example.ID, 10)
	var moved int64
	err := db.QueryRow("SELECT sum(data ->> '$.moved') FROM events WHERE type = 'product_changed' AND data ->> '$.id' = ?", example.ID).Scan(&moved)
	if err != nil || moved != 4 {
		t.Errorf("the events of the product move %d, %v; want the 4 that its sale of examples gave back", moved, err)
	}

	if err := DeleteExamples(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(t.Context(), db, onlyExample.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
	if _, err := Get(t.Context(), db, mixed.ID); err != nil {
		t.Errorf("the sale with other products is gone: %v", err)
	}
}

// Other PCs write and read this very text.
func TestEventsKeepTheirFormat(t *testing.T) {
	local := time.Local
	t.Cleanup(func() { time.Local = local })
	time.Local = time.FixedZone("", -3*60*60)

	db := openDatabase(t)
	yerba := createProduct(t, db, "Yerba", "30% + IVA")
	unknown := uuid.NewString()
	sale := save(t, db, Details{
		Items: []Item{{yerba, "Yerba", 2, 15_730, false, ""}, {unknown, "Ñoquis", 1, 100, false, ""}},
		Payments: []Payment{
			{payments.MethodTransfer, 20_000, nil, nil},
			{payments.MethodCash, 11_000, new(int64(20_000)), nil},
		},
	})
	if err := Cancel(t.Context(), db, sale.ID); err != nil {
		t.Fatal(err)
	}
	names := strings.NewReplacer(sale.ID, "SALE", yerba, "YERBA", unknown, "UNKNOWN")
	got := names.Replace(strings.Join(recorded(t, db), "\n"))
	want := `{"id":"SALE","ticket":{"letter":"A","number":1},"utcOffset":-180,"items":[` +
		`{"productId":"YERBA","name":"Yerba","quantity":2,"priceCents":15730,"costCents":10000,"taxes":[{"name":"IVA","basisPoints":2100}]},` +
		`{"productId":"UNKNOWN","name":"Ñoquis","quantity":1,"priceCents":100,"costCents":null,"taxes":[]}],` +
		`"payments":[{"method":"transfer","amountCents":20000,"receivedCents":null},{"method":"cash","amountCents":11000,"receivedCents":20000}]}
{"id":"SALE"}`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// sellAt adds a sale that was made some other day.
func sellAt(t *testing.T, db *sql.DB, at time.Time, method payments.Method, cents int64) string {
	t.Helper()
	number, err := store.New(db).GetLastTicketNumber(t.Context(), "A")
	if err != nil {
		t.Fatal(err)
	}
	_, offset := at.Zone()
	sale := made{
		ID: uuid.NewString(), Ticket: ticket{"A", number + 1}, UTCOffset: int64(offset / 60),
		Items:    []madeItem{{ProductID: "pan", Name: "Pan", Quantity: 1, PriceCents: cents}, {ProductID: "sal", Name: "Sal", Quantity: 1}},
		Payments: []madePayment{{Method: method, AmountCents: cents}},
	}
	if err := add(t.Context(), store.New(db), at.UnixMilli(), sale, false); err != nil {
		t.Fatal(err)
	}
	return sale.ID
}

func TestDaysAreThoseOfTheShop(t *testing.T) {
	db := openDatabase(t)
	here := time.FixedZone("", -3*60*60)
	today := time.Now().Format(time.DateOnly)
	getDay := func(date string) Day {
		t.Helper()
		day, err := GetDay(t.Context(), db, date, 1)
		if err != nil {
			t.Fatal(err)
		}
		return day
	}
	if day := getDay(""); !reflect.DeepEqual(day, Day{Date: today, Page: 1, PageCount: 1}) {
		t.Errorf("got %+v, want an empty day", day)
	}

	// At 22:30 in the shop it is already the next day in UTC.
	first := sellAt(t, db, time.Date(2026, 3, 5, 9, 0, 0, 0, here), payments.MethodCash, 1_000)
	last := sellAt(t, db, time.Date(2026, 3, 5, 22, 30, 0, 0, here), payments.MethodTransfer, 250)
	wrong := sellAt(t, db, time.Date(2026, 3, 5, 12, 0, 0, 0, here), payments.MethodCash, 7_000)
	sellAt(t, db, time.Date(2026, 3, 5, 13, 0, 0, 0, here), payments.MethodCash, 500)
	sellAt(t, db, time.Date(2026, 3, 9, 8, 0, 0, 0, here), payments.MethodCash, 1)
	if err := Cancel(t.Context(), db, wrong); err != nil {
		t.Fatal(err)
	}

	day := getDay("2026-03-05")
	if day.Previous != "" || day.Next != "2026-03-09" || day.SaleCount != 3 || len(day.Sales) != 4 ||
		!slices.Equal(day.Totals, []Total{{payments.MethodCash, 1_500}, {payments.MethodTransfer, 250}}) {
		t.Errorf("got %+v", day)
	}
	want := Summary{ID: last, Ticket: "A-0002", SoldAt: day.Sales[0].SoldAt, FirstItem: "Pan", ItemCount: 2, PaidCents: 250,
		Methods: []payments.Method{payments.MethodTransfer}}
	if !reflect.DeepEqual(day.Sales[0], want) {
		t.Errorf("got  %+v\nwant %+v", day.Sales[0], want)
	}
	if day.Sales[3].ID != first || !day.Sales[2].IsCancelled || day.Sales[1].IsCancelled {
		t.Errorf("got %+v", day.Sales)
	}

	// One can go back to today even if nothing was sold, but not beyond the days with sales.
	for date, want := range map[string][2]string{
		"2026-03-01": {"", "2026-03-05"},
		"2026-03-06": {"2026-03-05", "2026-03-09"},
		"2026-03-09": {"2026-03-05", today},
		today:        {"2026-03-09", ""},
		"2999-01-01": {today, ""},
	} {
		if day := getDay(date); [2]string{day.Previous, day.Next} != want {
			t.Errorf("around %s: got %q and %q, want %q", date, day.Previous, day.Next, want)
		}
	}
	for _, date := range []string{"ayer", "2026-3-5", "2026-02-30"} {
		if _, err := GetDay(t.Context(), db, date, 1); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v, want ErrInvalid", date, err)
		}
	}
}

func TestDaysHavePages(t *testing.T) {
	db := openDatabase(t)
	noon := time.Date(2026, 3, 5, 12, 0, 0, 0, time.Local)
	for i := range PageSize + 1 {
		sellAt(t, db, noon.Add(time.Duration(i)*time.Second), payments.MethodCash, 100)
	}
	for requested, want := range map[int64]struct {
		page  int64
		count int
		first string
	}{
		1:  {1, PageSize, fmt.Sprintf("A-%04d", PageSize+1)},
		2:  {2, 1, "A-0001"},
		99: {2, 1, "A-0001"},
		-3: {1, PageSize, fmt.Sprintf("A-%04d", PageSize+1)},
	} {
		day, err := GetDay(t.Context(), db, "2026-03-05", requested)
		if err != nil {
			t.Fatal(err)
		}
		if day.Page != want.page || day.PageCount != 2 || len(day.Sales) != want.count || day.Sales[0].Ticket != want.first {
			t.Errorf("page %d: got page %d of %d with %d sales from %s, want %+v",
				requested, day.Page, day.PageCount, len(day.Sales), day.Sales[0].Ticket, want)
		}
		if day.SaleCount != PageSize+1 || day.Totals[0].AmountCents != (PageSize+1)*100 {
			t.Errorf("page %d: got %d sales and %+v, want those of the whole day", requested, day.SaleCount, day.Totals)
		}
	}
}

func TestSaveRejectsWhatIsNotASale(t *testing.T) {
	db := openDatabase(t)
	yerba := createProduct(t, db, "Yerba", "500")
	good := func() Details { return inCash(Item{yerba, "Yerba", 1, 50_000, false, ""}) }
	pay := func(list ...Payment) func(*Details) { return func(d *Details) { d.Payments = list } }
	for name, spoil := range map[string]func(*Details){
		"nothing sold":         func(d *Details) { d.Items = nil },
		"too many items":       func(d *Details) { d.Items = slices.Repeat(d.Items, maxItems+1) },
		"no product":           func(d *Details) { d.Items[0].ProductID = "" },
		"no name":              func(d *Details) { d.Items[0].Name = "" },
		"long name":            func(d *Details) { d.Items[0].Name = strings.Repeat("ñ", maxNameChars+1) },
		"no units":             func(d *Details) { d.Items[0].Quantity = 0 },
		"too many units":       func(d *Details) { d.Items[0].Quantity = maxQuantity + 1 },
		"negative price":       func(d *Details) { d.Items[0].PriceCents = -1 },
		"price out of range":   func(d *Details) { d.Items[0].PriceCents = 100_000_000_000 },
		"total out of range":   func(d *Details) { d.Items[0] = Item{yerba, "Yerba", maxQuantity, 1_000_001, false, ""} },
		"not paid":             pay(),
		"unknown method":       pay(Payment{"seashells", 50_000, nil, nil}),
		"paid twice":           pay(Payment{payments.MethodCash, 50_000, nil, nil}, Payment{payments.MethodCash, 50_000, nil, nil}),
		"negative payment":     pay(Payment{payments.MethodCash, -1, nil, nil}),
		"rounded too much":     pay(Payment{payments.MethodCash, 40_000, nil, nil}),
		"rounded without cash": pay(Payment{payments.MethodTransfer, 49_999, nil, nil}),
		"received too little":  pay(Payment{payments.MethodCash, 50_000, new(int64(49_999)), nil}),
		"transfer in cash":     pay(Payment{payments.MethodCash, 50_000, nil, new("1")}),
		"empty transfer":       pay(Payment{payments.MethodTransfer, 50_000, nil, new("")}),
		"same transfer twice": pay(
			Payment{payments.MethodTransfer, 20_000, nil, new("1")}, Payment{payments.MethodTransfer, 30_000, nil, new("1")},
		),
		"change of a transfer": pay(Payment{payments.MethodTransfer, 50_000, new(int64(50_000)), nil}),
	} {
		t.Run(name, func(t *testing.T) {
			details := good()
			spoil(&details)
			if _, err := Save(t.Context(), db, uuid.NewString(), details); !errors.Is(err, ErrInvalid) {
				t.Errorf("got %v, want ErrInvalid", err)
			}
		})
	}
	if _, err := Save(t.Context(), db, "1", good()); !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v, want an ID to be a UUID", err)
	}
	checkQuantity(t, db, yerba, 10)

	// It is rounded by up to the largest step, and what costs nothing can be given.
	for _, details := range []Details{
		{Items: good().Items, Payments: []Payment{{payments.MethodCash, 50_000 - payments.MaxRoundingCents, nil, nil}}},
		inCash(Item{yerba, "Yerba", 1, 0, false, ""}),
	} {
		save(t, db, details)
	}
}

func TestASaleKeepsTheTransferThatPaidIt(t *testing.T) {
	db := openDatabase(t)
	sale := save(t, db, Details{
		Items:    []Item{{createProduct(t, db, "Yerba", "500"), "Yerba", 1, 50_000, false, ""}},
		Payments: []Payment{{payments.MethodTransfer, 50_000, nil, new("987")}},
	})
	if got := sale.Payments[0].TransferID; got == nil || *got != "987" {
		t.Errorf("got %v", got)
	}
	// The text can never change, because other PCs will read it.
	const want = `"payments":[{"method":"transfer","amountCents":50000,"receivedCents":null,"transferId":"987"}]`
	if got := recorded(t, db); len(got) != 1 || !strings.Contains(got[0], want) {
		t.Errorf("got %s, want %s", got, want)
	}
}
