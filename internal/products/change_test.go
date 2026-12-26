package products

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"pos/internal/events"
	"pos/internal/store"
)

// recorded returns the events about products, without the versions that they replace.
func recorded(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT data FROM events WHERE type = ? ORDER BY position", ChangeType)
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
		var event struct {
			Changes map[string]struct{ Value json.RawMessage }
			Moved   int64
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			t.Fatal(err)
		}
		var changed []string
		for field, change := range event.Changes {
			changed = append(changed, fmt.Sprintf("%s=%s", field, change.Value))
		}
		slices.Sort(changed)
		if event.Moved != 0 {
			changed = append(changed, fmt.Sprintf("moved %d", event.Moved))
		}
		list = append(list, strings.Join(changed, " "))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return list
}

func TestOnlyWhatChangesIsRecorded(t *testing.T) {
	db := openDatabase(t)
	details := Details{Name: new("Goma"), Price: &Price{CostCents: new(int64(100)), Formula: "10%"}, Quantity: &QuantityChange{QuantityMove, 5}}
	id := create(t, db, details, nil)
	update := func(change func(*Details)) {
		t.Helper()
		change(&details)
		if err := Update(t.Context(), db, id, "", details, nil); err != nil {
			t.Fatal(err)
		}
	}
	details.Quantity = nil
	update(func(d *Details) { d.Name = new(" Goma ") })
	update(func(d *Details) { d.Name = new("Goma blanca") })
	update(func(d *Details) { d.Price.CostCents = new(int64(200)) })
	update(func(d *Details) { d.Barcode = new("A1"); d.Quantity = &QuantityChange{QuantityMove, -2} })
	update(func(d *Details) { d.Barcode = new(""); d.Quantity = &QuantityChange{QuantityCount, 9} })
	if err := Delete(t.Context(), db, id); err != nil {
		t.Fatal(err)
	}

	want := []string{
		`count={"quantity":5,"moved":0} name="Goma" price={"costCents":100,"formula":"+1000bp"}`,
		`name="Goma blanca"`,
		`price={"costCents":200,"formula":"+1000bp"}`,
		`barcode="A1" moved -2`,
		`barcode="" count={"quantity":9,"moved":-2}`,
		`deleted=true`,
	}
	if got := recorded(t, db); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Other PCs and the migration that made the first events write this very text.
func TestEventsKeepTheirFormat(t *testing.T) {
	db := openDatabase(t)
	details := Details{Name: new("Ñandú"), Barcode: new("A-1"), Price: &Price{Formula: "1"}, Quantity: &QuantityChange{QuantityCount, 5}}
	image := &Image{MediaType: "image/png", Content: png}
	id := create(t, db, details, image)
	details.Price.CostCents, details.Quantity = new(int64(100)), &QuantityChange{QuantityMove, -2}
	if err := Update(t.Context(), db, id, "", details, nil); err != nil {
		t.Fatal(err)
	}
	if err := Delete(t.Context(), db, id); err != nil {
		t.Fatal(err)
	}

	var got string
	err := db.QueryRow(`
		SELECT group_concat(replace(replace(replace(data, products.id, 'ID'), created_at, 'DATE'), run_id, 'RUN'), char(10))
		FROM (SELECT * FROM events WHERE type = 'product_changed' ORDER BY position), products`).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"ID","createdAt":DATE,"changes":{"name":{"value":"Ñandú","replaces":[]},"barcode":{"value":"A-1","replaces":[]},` +
		`"price":{"value":{"costCents":null,"formula":"+100c"},"replaces":[]},"image":{"value":"` + image.hash() + `","replaces":[]},` +
		`"count":{"value":{"quantity":5,"moved":0},"replaces":[]}}}
{"id":"ID","changes":{"price":{"value":{"costCents":100,"formula":"+100c"},"replaces":["RUN:1"]}},"moved":-2}
{"id":"ID","changes":{"deleted":{"value":true,"replaces":[],"saw":["RUN:1","RUN:2"]}}}`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEventsOfTwoProductsKeepTheirFormat(t *testing.T) {
	db := openDatabase(t)
	var seen revision
	err := events.InTransaction(t.Context(), db, func(queries *store.Queries) error {
		for _, id := range []string{"a", "b"} {
			created := change{ID: id, CreatedAt: 1, Changes: changes{Name: events.NewChange("Goma "+id, nil)}}
			if err := record(t.Context(), queries, created); err != nil {
				return err
			}
		}
		var err error
		seen, err = readRevision(t.Context(), queries, "a", "b")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := Distinguish(t.Context(), db, "a", "b"); err != nil {
		t.Fatal(err)
	}
	revision, err := seen.encode()
	if err != nil {
		t.Fatal(err)
	}
	if err := Join(t.Context(), db, "a", "b", revision, Choices{Name: &seen.Versions["name"][0], Quantity: new(int64(5))}); err != nil {
		t.Fatal(err)
	}
	_, revision, err = ListSeparations(t.Context(), db, "a")
	if err != nil {
		t.Fatal(err)
	}
	newID, err := Separate(t.Context(), db, "a", revision, SeparationChoice{RecordID: "b", Kept: 3, Separated: 2})
	if err != nil {
		t.Fatal(err)
	}

	var got string
	err = db.QueryRow(`
		SELECT group_concat(type || ' ' || replace(replace(data, ?, 'NEW'), run_id, 'RUN'), char(10))
		FROM (SELECT * FROM events WHERE type <> 'product_changed' ORDER BY position)`, newID).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	want := `products_distinct {"id":"a","otherId":"b"}
products_joined {"id":"a","otherId":"b","changes":{"name":{"value":"Goma a","replaces":["RUN:1","RUN:2"]},` +
		`"count":{"value":{"quantity":5,"moved":0,"of":["a","b"]},"replaces":[]}}}
product_separated {"id":"a","recordId":"b","newId":"NEW"}`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestExamplesHaveNoEventsUntilTheyAreSaved(t *testing.T) {
	db := openDatabase(t)
	if err := CreateExamples(t.Context(), db, 2); err != nil {
		t.Fatal(err)
	}
	page, err := List(t.Context(), db, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Delete(t.Context(), db, page.Products[0].ID); err != nil {
			t.Fatal(err)
		}
		if err := Restore(t.Context(), db, page.Products[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	if got := recorded(t, db); got != nil {
		t.Fatalf("got %q, want no events", got)
	}

	// The event has everything, also what the user did not touch.
	example := page.Products[0]
	details := Details{Name: new(example.Name), Price: &Price{CostCents: example.CostCents, Formula: example.Formula}, Quantity: &QuantityChange{QuantityMove, 3}}
	if err := Update(t.Context(), db, example.ID, "", details, nil); err != nil {
		t.Fatal(err)
	}
	got := recorded(t, db)
	want := fmt.Sprintf(`count={"quantity":%d,"moved":0} name=%q price={"costCents":%d,`,
		example.Quantity+3, example.Name, *example.CostCents)
	if len(got) != 1 || !strings.HasPrefix(got[0], want) {
		t.Errorf("got %q, want %q", got, want)
	}
	saved, err := Get(t.Context(), db, example.ID)
	if err != nil || saved.Quantity != example.Quantity+3 {
		t.Errorf("quantity = %d, %v; want %d", saved.Quantity, err, example.Quantity+3)
	}
}

// While a form is open, the same product can change because of another PC. What the user did not see
// is not replaced by what they save.
func TestUpdateKnowsWhatTheUserWasSeeing(t *testing.T) {
	db := openDatabase(t)
	id := create(t, db, Details{Name: new("Goma"), Price: &Price{Formula: "1"}, Quantity: &QuantityChange{QuantityCount, 10}}, nil)
	_, seen, err := GetToChange(t.Context(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	update := func(revision string, details Details) {
		t.Helper()
		if err := Update(t.Context(), db, id, revision, details, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Meanwhile, 3 are sold.
	update("", Details{Name: new("Goma blanca"), Quantity: &QuantityChange{QuantityMove, -3}})
	update(seen, Details{Name: new("Goma negra"), Barcode: new("A-1"), Quantity: &QuantityChange{QuantityCount, 8}})

	product, last, err := GetToChange(t.Context(), db, id)
	if err != nil || product.Name != "Goma negra" || product.Quantity != 8-3 {
		t.Errorf("got %+v, %v; want the last name, and 5 units", product, err)
	}
	countNames := func() (count int) {
		t.Helper()
		if err := db.QueryRow("SELECT count(*) FROM field_versions WHERE record_id = ? AND field = 'name'", id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if count := countNames(); count != 2 {
		t.Errorf("%d names to choose from, want 2", count)
	}
	// What is saved with both in sight replaces both.
	update(last, Details{Name: new("Goma gris")})
	if count := countNames(); count != 1 {
		t.Errorf("%d names after another change, want 1", count)
	}

	if err := Update(t.Context(), db, id, "{", Details{Name: new("x")}, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("got %v, want ErrInvalid", err)
	}
}
