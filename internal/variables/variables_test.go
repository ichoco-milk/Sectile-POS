package variables

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pos/internal/database"
	"pos/internal/events"
	"pos/internal/formula"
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

func create(t *testing.T, db *sql.DB, name, text string) string {
	t.Helper()
	id, err := Create(t.Context(), db, Details{Name: new(name), Definition: &Definition{Formula: text}})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// checkList compares the variables, except for IVA, which every database starts with.
func checkList(t *testing.T, db *sql.DB, want ...string) {
	t.Helper()
	list, err := List(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, variable := range list {
		if variable.Name != "IVA" {
			got = append(got, fmt.Sprintf("%s = %s (%d)", variable.Name, variable.Formula, variable.ProductCount))
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestCreateAndUpdateRejectWrongDetails(t *testing.T) {
	db := openDatabase(t)
	id := create(t, db, "Lápices", "30%")
	tests := []struct {
		details Details
		want    error
	}{
		{Details{Name: new(""), Definition: &Definition{Formula: "1"}}, ErrInvalidName},
		{Details{Name: new("DOS PALABRAS"), Definition: &Definition{Formula: "1"}}, ErrInvalidName},
		{Details{Name: new("iva"), Definition: &Definition{Formula: "1"}}, ErrNameTaken},
	}
	for _, tt := range tests {
		if _, err := Create(t.Context(), db, tt.details); !errors.Is(err, tt.want) {
			t.Errorf("create %+v: err = %v, want %v", tt.details, err, tt.want)
		}
		if err := Update(t.Context(), db, id, "", tt.details); !errors.Is(err, tt.want) {
			t.Errorf("update %+v: err = %v, want %v", tt.details, err, tt.want)
		}
	}
	// Outside of ASCII too, where the database does not notice.
	if _, err := Create(t.Context(), db, Details{Name: new("láPICES"), Definition: &Definition{Formula: "1"}}); !errors.Is(err, ErrNameTaken) {
		t.Errorf("err = %v, want ErrNameTaken", err)
	}
	if err := Update(t.Context(), db, "missing", "", Details{Name: new("X"), Definition: &Definition{Formula: "1"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	checkList(t, db, "LÁPICES = 30% (0)")
}

func TestAVariableCannotLeadBackToItself(t *testing.T) {
	db := openDatabase(t)
	a := create(t, db, "A", "1")
	create(t, db, "B", "A + 1")
	create(t, db, "C", "B + 1")

	for _, text := range []string{"A", "B + 5", "10 - C"} {
		err := Update(t.Context(), db, a, "", Details{Name: new("A"), Definition: &Definition{Formula: text}})
		var failure *formula.Error
		if !errors.As(err, &failure) || failure.Code != formula.ErrorCycle {
			t.Errorf("A = %s: err = %v, want a cycle", text, err)
		}
	}
	checkList(t, db, "A = 1 (0)", "B = A + 1 (0)", "C = B + 1 (0)")
}

// createProduct adds one with a stored formula, since this package knows nothing of products.
func createProduct(t *testing.T, db *sql.DB, encoded string) {
	t.Helper()
	_, err := db.Exec(`
		INSERT INTO products (id, created_at, name, search_name, formula, quantity, is_example)
		VALUES (hex(randomblob(8)), 0, 'x', 'x', ?, 0, 0)`, encoded)
	if err != nil {
		t.Fatal(err)
	}
}

func TestRenamingAndDeletingKeepEveryFormulaRight(t *testing.T) {
	db := openDatabase(t)
	base := create(t, db, "BASE", "10% + 5")
	create(t, db, "MEDIO", "base - 1")
	create(t, db, "RESTA", "100 - BASE")
	otra := create(t, db, "OTRA", "MEDIO")
	usesBase := "+0bp +{" + base + "}"
	for _, encoded := range []string{usesBase, usesBase, "+100c", "+{" + otra + "} +{" + base + "}"} {
		createProduct(t, db, encoded)
	}

	if err := Update(t.Context(), db, base, "", Details{Name: new("RAIZ"), Definition: &Definition{Formula: "10% + 5"}}); err != nil {
		t.Fatal(err)
	}
	checkList(t, db, "MEDIO = RAIZ - 1 (1)", "OTRA = MEDIO (1)", "RAIZ = 10% + 5 (3)", "RESTA = 100 - RAIZ (0)")

	for range 2 { // The second time there is nothing left to do.
		if err := Delete(t.Context(), db, base); err != nil {
			t.Fatal(err)
		}
	}
	checkList(t, db, "MEDIO = 10% + 5 - 1 (1)", "OTRA = MEDIO (1)", "RESTA = 100 - 10% - 5 (0)")
	if err := Update(t.Context(), db, base, "", Details{Name: new("RAIZ"), Definition: &Definition{Formula: "1"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update: err = %v, want ErrNotFound", err)
	}

	// What used it goes on with what it stands for, and its name is free for another one.
	create(t, db, "RAIZ", "50%")
	set, err := Load(t.Context(), store.New(db))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := formula.Decode(usesBase)
	if err != nil {
		t.Fatal(err)
	}
	price, err := set.Price(stored, new(int64(10_000)))
	if err != nil || price.PriceCents != 11_500 {
		t.Errorf("price = %d, %v; want 11500", price.PriceCents, err)
	}
	if text := set.Text(stored); text != "0% + 10% + 5" {
		t.Errorf("text = %q", text)
	}
	// Saving that text again does not change the formula, but writing another one does.
	for text, want := range map[string]string{"0% + 10% + 5": usesBase, "10% + 5": "+1000bp +500c"} {
		if parsed, err := set.ParsePrice(text, new(int64(1)), &usesBase); err != nil || parsed.Encode() != want {
			t.Errorf("%s: got %q, %v; want %q", text, parsed.Encode(), err, want)
		}
	}
}

// The price of a product must not depend on what the deleted variable was for.
func TestADeletedTaxGoesOnAsProfit(t *testing.T) {
	db := openDatabase(t)
	list, err := List(t.Context(), db)
	if err != nil || len(list) != 1 || !list[0].IsTax {
		t.Fatalf("got %+v, %v; want only the tax", list, err)
	}
	if err := Delete(t.Context(), db, list[0].ID); err != nil {
		t.Fatal(err)
	}
	set, err := Load(t.Context(), store.New(db))
	if err != nil {
		t.Fatal(err)
	}
	stored, err := formula.Decode("+{" + list[0].ID + "}")
	if err != nil {
		t.Fatal(err)
	}
	price, err := set.Price(stored, new(int64(10_000)))
	if err != nil || price.PriceCents != 12_100 || price.TaxCents != nil {
		t.Errorf("got %+v, %v; want 12100 without taxes", price, err)
	}
}

func TestOnlyWhatChangesIsRecorded(t *testing.T) {
	db := openDatabase(t)
	id := create(t, db, "Lápices", "30%")
	for _, details := range []Details{
		{Name: new("lápices "), Definition: &Definition{Formula: "30,00%"}},
		{Name: new("Papel"), Definition: &Definition{Formula: "30%"}},
		{Name: new("Papel"), Definition: &Definition{Formula: "30%", IsTax: true}},
	} {
		if err := Update(t.Context(), db, id, "", details); err != nil {
			t.Fatal(err)
		}
	}
	if err := Delete(t.Context(), db, id); err != nil {
		t.Fatal(err)
	}

	rows, err := db.Query(`
		SELECT replace(replace(data, record_id, 'ID'), run_id, 'RUN')
		FROM events JOIN (SELECT ? AS record_id) ON data ->> '$.id' = record_id ORDER BY position`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			t.Fatal(err)
		}
		got = append(got, text)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	// The text is checked whole, because other PCs will read it and it can never change.
	want := []string{
		`{"id":"ID","changes":{"name":{"value":"LÁPICES","replaces":[]},"definition":{"value":{"formula":"+3000bp","isTax":false},"replaces":[]}}}`,
		`{"id":"ID","changes":{"name":{"value":"PAPEL","replaces":["RUN:1"]}}}`,
		`{"id":"ID","changes":{"definition":{"value":{"formula":"+3000bp","isTax":true},"replaces":["RUN:1"]}}}`,
		`{"id":"ID","changes":{"deleted":{"value":true,"replaces":[],"saw":["RUN:2","RUN:3"]}}}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestJoiningKeepsItsFormat(t *testing.T) {
	db := openDatabase(t)
	// As if two PCs had created them.
	err := events.InTransaction(t.Context(), db, func(queries *store.Queries) error {
		for id, encoded := range map[string]string{"a": "+1000bp", "b": "+2000bp"} {
			created := change{ID: id, Changes: changes{
				Name: events.NewChange("GOMAS", nil), Definition: events.NewChange(storedDefinition{Formula: encoded}, nil),
			}}
			if err := record(t.Context(), queries, created); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := ListConflicts(t.Context(), db)
	if err != nil || len(list) != 1 {
		t.Fatalf("got %+v, %v; want one conflict", list, err)
	}
	if err := Join(t.Context(), db, "b", "a", list[0].Revision); err != nil {
		t.Fatal(err)
	}
	var got string
	err = db.QueryRow("SELECT replace(replace(data, run_id || ':1', 'ONE'), run_id || ':2', 'ONE') FROM events WHERE type = 'variables_joined'").Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"b","otherId":"a","changes":{"name":{"value":"GOMAS","replaces":["ONE","ONE"]},` +
		`"definition":{"value":{"formula":"+2000bp","isTax":false},"replaces":["ONE","ONE"]}}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestCreateStopsAtTheLimit(t *testing.T) {
	db := openDatabase(t)
	_, err := db.Exec(`
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO variables (id, name, formula) SELECT i, 'V' || i, '+1c' FROM n`, MaxCount-1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(t.Context(), db, Details{Name: new("UNA_MAS"), Definition: &Definition{Formula: "1"}}); !errors.Is(err, ErrTooMany) {
		t.Errorf("err = %v, want ErrTooMany", err)
	}
}

func TestAnalysisShowsWhatEachVariableStandsFor(t *testing.T) {
	db := openDatabase(t)
	create(t, db, "LAPICES", "30%")
	lista := create(t, db, "LISTA", "LAPICES + IVA + 1500")
	set, err := Load(t.Context(), store.New(db))
	if err != nil {
		t.Fatal(err)
	}

	cost := int64(100_000)
	price := set.AnalyzePrice("lista", &cost)
	if price.Err != nil || price.Calculation == nil || price.Calculation.PriceCents != 307_300 {
		t.Fatalf("price = %+v, %v", price.Calculation, price.Err)
	}
	if names := price.Calculation.Names; !slices.Equal(names, []string{"LISTA", "LISTA", "LISTA"}) {
		t.Errorf("names of the steps = %q", names)
	}
	if last := price.Tokens[len(price.Tokens)-1]; last.Value != "30% + 21% + 1500" {
		t.Errorf("value of %s = %q", last.Text, last.Value)
	}
	if cycle := set.AnalyzeVariable(lista, "LISTA + 1"); cycle.Err == nil || cycle.Err.Code != formula.ErrorCycle {
		t.Errorf("err = %v, want a cycle", cycle.Err)
	}
	// A variable needs no cost, but a price that starts from it does.
	if ok := set.AnalyzeVariable("", "LAPICES"); ok.Err != nil || ok.Expanded != "30%" {
		t.Errorf("got %q, %v", ok.Expanded, ok.Err)
	}
	if wrong := set.AnalyzePrice("LAPICES", nil); wrong.Err == nil || wrong.Err.Code != formula.ErrorNeedsCost {
		t.Errorf("err = %v, want one for the missing cost", wrong.Err)
	}
}
