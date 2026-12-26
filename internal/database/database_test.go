package database

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenCreatesAndReopensDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pos.db")

	for _, step := range []string{"create", "reopen"} {
		db, err := Open(t.Context(), path, "pc")
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if err := Check(t.Context(), db); err != nil {
			t.Errorf("%s: %v", step, err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("%s: close: %v", step, err)
		}
	}
}

func TestOpenEnforcesForeignKeys(t *testing.T) {
	db, err := Open(t.Context(), filepath.Join(t.TempDir(), "pos.db"), "pc")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var enabled bool
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Error("foreign keys are not enforced")
	}
}

func TestOpenRejectsFilesItMustNotTouch(t *testing.T) {
	tests := map[string]string{
		"another program's database": "CREATE TABLE notes (id INTEGER)",
		"a newer POS version":        "PRAGMA application_id = 0x504F5331; PRAGMA user_version = 9999",
	}
	for name, setup := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "other.db")
			before := execAndReadVersion(t, path, setup)

			if db, err := Open(t.Context(), path, "pc"); err == nil {
				db.Close()
				t.Fatal("Open succeeded")
			}
			if after := execAndReadVersion(t, path, ""); after != before {
				t.Errorf("schema version changed from %d to %d", before, after)
			}
		})
	}
}

func execAndReadVersion(t *testing.T, path, script string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(script); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func listMigrations(t *testing.T) []string {
	t.Helper()
	names, err := migrationNames()
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// fileAfter leaves a file as the version with that many migrations did, with some data.
func fileAfter(t *testing.T, migrations int, data string) (path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "pos.db")
	script := fmt.Sprintf("PRAGMA user_version = %d;", migrations)
	for _, name := range listMigrations(t)[:migrations] {
		migration, err := migrationFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		script += string(migration)
	}
	execAndReadVersion(t, path, script+data)
	return path
}

func open(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := Open(t.Context(), path, "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// lastWithNumbers is the last version where products had the ID 1, 2, 3.
const lastWithNumbers = 10

// migrateWithNumbers brings a file from an older version to that one, for the tests that tell
// the products apart by their ID.
func migrateWithNumbers(t *testing.T, migrations int, data string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", fileAfter(t, migrations, data)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := migrate(t.Context(), tx, listMigrations(t)[:lastWithNumbers]); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return db
}

func queryText(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	var text string
	if err := db.QueryRow(query).Scan(&text); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return text
}

func checkQuery(t *testing.T, db *sql.DB, what, query, want string) {
	t.Helper()
	if got := queryText(t, db, query); got != want {
		t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

const (
	listVariables = `SELECT group_concat(name || '=' || formula, '; ') FROM (SELECT * FROM variables WHERE name <> 'IVA' ORDER BY id)`
	listFormulas  = `SELECT group_concat(id || ': ' || coalesce(formula, 'none'), '; ') FROM (SELECT * FROM products ORDER BY id)`
)

func TestMigrationTurnsCategoriesIntoFormulas(t *testing.T) {
	db := migrateWithNumbers(t, 3, `
		INSERT INTO categories (id, name, markup_bp) VALUES
			('c1', 'Lápices', 3000), ('c2', 'Útiles de oficina', 2050), ('c3', 'iva', 0), ('c4', 'Costo', 0),
			('c5', 'A B', 0), ('c6', 'a_b', 0), ('c7', '2x1', 0), ('c8', 'Pan & Co', 0);
		INSERT INTO products (name, category_id, cost_cents, tax_bp, markup_bp, fixed_price_cents) VALUES
			('by category', 'c1', 100000, 2100, NULL, NULL),
			('other tax',   'c1', 100000, 1050, NULL, NULL),
			('own markup',  'c1', 100000, 2100, 5000, NULL),
			('fixed',       'c1', NULL,   2100, NULL, 10056),
			('no price',    NULL, NULL,   2100, NULL, NULL),
			('deleted',     NULL, NULL,   2100, NULL, 1);
		INSERT INTO product_images (product_id, media_type, content, version) VALUES (2, 'image/png', x'01', 7);
		DELETE FROM products WHERE name = 'deleted';`)

	iva := queryText(t, db, "SELECT id FROM variables WHERE name = 'IVA'")
	checkQuery(t, db, "variables", listVariables,
		"LÁPICES=+3000bp; ÚTILES_DE_OFICINA=+2050bp; IVA_3=+0bp; COSTO_4=+0bp; A_B_5=+0bp; A_B_6=+0bp; VARIABLE_7=+0bp; VARIABLE_8=+0bp")
	checkQuery(t, db, "formulas", listFormulas,
		"1: +{c1} +{"+iva+"}; 2: +{c1} +1050bp; 3: +5000bp +{"+iva+"}; 4: +10056c; 5: none")
	checkQuery(t, db, "image", "SELECT product_id || ' ' || version || ' ' || hex(content) FROM product_images", "2 7 01")
	checkQuery(t, db, "next ID", "INSERT INTO products (name) VALUES ('new') RETURNING id", "7")
	if _, err := db.Exec("DELETE FROM products WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	checkQuery(t, db, "images after deleting the product", "SELECT count(*) FROM product_images", "0")
	checkQuery(t, db, "broken references", "SELECT count(*) FROM pragma_foreign_key_check", "0")
}

func TestMigrationTakesTheCostOutOfFormulas(t *testing.T) {
	tests := []struct{ before, after string }{
		{"+cost", "+0bp"},
		{"+cost +3000bp +100c", "+3000bp +100c"},
		{"+cost +{percent}", "+{percent}"},
		{"+cost +{mixed}", "+{mixed}"},
		{"+cost +100c", "+0bp +100c"},
		{"+cost +{amount}", "+0bp +{amount}"},
		{"+2500bp +cost -5c", "+2500bp -5c"},
		{"+{percent} +cost", "+{percent}"},
		{"+100c +cost +3000bp", "+0bp +100c +3000bp"},
		{"+{list} +5c", "+{list} +5c"},
		{"+150000c +2500bp", "+187500c"},
		{"+2500bp +{percent} +150000c +1c", "+243751c"},
		{"+{amount} +2500bp", "+2178c"},
		// Those with no equal in the new way.
		{"+cost +cost", "none"},
		{"+100c -cost", "none"},
		{"+{mixed}", "none"},
		{"+100c +{list}", "none"},
		{"+{twice}", "none"},
	}
	data := `INSERT INTO variables (id, name, formula) VALUES
		('percent', 'Lápiz_Ñandú', '+3000bp'), ('mixed', 'b', '+2100bp +1500c'), ('amount', 'c', '+200c +{mixed}'),
		('list', 'd', '+cost +{percent}'), ('twice', 'e', '+cost +cost');`
	var want []string
	for i, tt := range tests {
		data += fmt.Sprintf("INSERT INTO products (name, formula) VALUES ('x', '%s');", tt.before)
		want = append(want, fmt.Sprintf("%d: %s", i+1, tt.after))
	}
	db := migrateWithNumbers(t, 4, data)
	checkQuery(t, db, "formulas", listFormulas, strings.Join(want, "; "))
	checkQuery(t, db, "variables", listVariables,
		"C=+200c +{mixed}; D=+{percent}; B=+2100bp +1500c; LÁPIZ_ÑANDÚ=+3000bp; E=+0bp")
}

func TestMigrationKeepsPricesWhenTheOrderStopsCounting(t *testing.T) {
	tests := []struct{ before, after string }{
		// The same in any order.
		{"+3000bp +{percent} +100c -5c", "+3000bp +{percent} +100c -5c"},
		{"+{mixed}", "+{mixed}"},
		{"+150000c -100c", "+150000c -100c"},
		// A percentage came after an amount.
		{"+150000c +2100bp", "+181500c"},
		{"+2500bp +1000c +1000bp", "+138600c"},
		{"+{mixed} -{percent}", "+189700c"},
		{"+105c +1000bp +1000bp", "+127c"},
		{"+1c +5000bp", "+2c"},
		// It had no price to keep.
		{"+5000c -{mixed}", "+5000c -{mixed}"},
		{"+100c -200c +1000bp", "+100c -200c +1000bp"},
	}
	data := "INSERT INTO variables (id, name, formula) VALUES ('percent', 'A', '+3000bp'), ('mixed', 'B', '+2100bp +150000c');"
	var want []string
	for i, tt := range tests {
		data += fmt.Sprintf("INSERT INTO products (name, cost_cents, formula) VALUES ('x', 100000, '%s');", tt.before)
		want = append(want, fmt.Sprintf("%d: %s", i+1, tt.after))
	}
	data += "INSERT INTO products (name, formula) VALUES ('no cost', '+1000bp +5c +1000bp'), ('no price', NULL);"
	want = append(want, "11: +1000bp +5c +1000bp", "12: none")
	db := migrateWithNumbers(t, 5, data)
	checkQuery(t, db, "formulas", listFormulas, strings.Join(want, "; "))
}

func TestMigrationMarksTheTaxAndMakesNamesSearchable(t *testing.T) {
	db := migrateWithNumbers(t, 6, `
		INSERT INTO variables (id, name, formula) VALUES ('other', 'LAPICES', '+3000bp');
		INSERT INTO products (name) VALUES ('Ñandú ÁÉÍÓÚÜ áéíóúü 1 KG');`)
	checkQuery(t, db, "taxes", "SELECT group_concat(name) FROM variables WHERE is_tax", "IVA")
	checkQuery(t, db, "search name", "SELECT search_name FROM products", "nandu aeiouu aeiouu 1 kg")
}

func TestMigrationLeavesProductsWithoutBarcode(t *testing.T) {
	db := migrateWithNumbers(t, 7, "INSERT INTO products (name) VALUES ('Lápiz'), ('Goma');")
	checkQuery(t, db, "products without a barcode", "SELECT count(*) FROM products WHERE barcode IS NULL", "2")
}

func TestMigrationStartsQuantitiesAtZero(t *testing.T) {
	db := migrateWithNumbers(t, 8, "INSERT INTO products (name) VALUES ('Lápiz');")
	checkQuery(t, db, "quantity", "SELECT quantity FROM products", "0")
}

func TestMigrationKeepsProductsApartFromExamples(t *testing.T) {
	db := migrateWithNumbers(t, 9, "INSERT INTO products (name) VALUES ('Lápiz');")
	checkQuery(t, db, "examples", "SELECT count(*) FROM products WHERE is_example", "0")
}

const uuidPattern = "'????????-????-4???-[89ab]???-????????????'"

func TestMigrationTurnsTheDataIntoEvents(t *testing.T) {
	db := open(t, fileAfter(t, lastWithNumbers, `
		UPDATE variables SET id = 'iva';
		INSERT INTO variables (id, name, formula) VALUES ('markup', 'GANANCIA', '+3000bp');
		INSERT INTO products (id, name, search_name, barcode, cost_cents, formula, quantity, is_example) VALUES
			(4,  'Ñandú "1"', 'nandu "1"', 'A-1', 1000, '+{markup} +{iva}', 7, 0),
			(5,  'Viejo',     'viejo',     NULL,  NULL, NULL,               0, 0),
			(9,  'Ejemplo',   'ejemplo',   NULL,  500,  '+3000bp',          3, 1),
			(20, 'Nuevo',     'nuevo',     NULL,  NULL, '+100c',            0, 0);
		INSERT INTO product_images (product_id, media_type, content, version) VALUES
			(4, 'image/png', x'0102', 1), (5, 'image/webp', x'03', 4), (20, 'image/png', x'0102', 2);`))

	const (
		photo      = "a12871fee210fb8619291eaea194581cbd2531e4b23759d225f6806923f63222"
		otherPhoto = "084fed08b978af4d7d196a7446a86b58009e636b611db16211b65a9aadff29c5"
	)
	checkQuery(t, db, "products from the newest", `
		SELECT group_concat(concat_ws('|', name, search_name, barcode, cost_cents, formula, substr(image_hash, 1, 4), quantity, is_example), '; ')
		FROM (SELECT * FROM products ORDER BY created_at DESC)`,
		`Nuevo|nuevo|+100c|a128|0|0; Ejemplo|ejemplo|500|+3000bp|3|1; Viejo|viejo|084f|0|0; `+
			`Ñandú "1"|nandu "1"|A-1|1000|+{markup} +{iva}|a128|7|0`)
	checkQuery(t, db, "IDs that are not UUIDs",
		"SELECT count(*) FROM (SELECT id FROM products UNION ALL SELECT id FROM runs) WHERE id NOT GLOB "+uuidPattern, "0")
	checkQuery(t, db, "deleted", "SELECT count(deleted_at) FROM (SELECT deleted_at FROM products UNION ALL SELECT deleted_at FROM variables)", "0")
	checkQuery(t, db, "images",
		"SELECT group_concat(hash || ' ' || media_type || ' ' || hex(content), '; ') FROM (SELECT * FROM images ORDER BY content)",
		photo+" image/png 0102; "+otherPhoto+" image/webp 03")
	checkQuery(t, db, "variables",
		"SELECT group_concat(concat_ws('|', id, name, formula, is_tax), '; ') FROM (SELECT * FROM variables ORDER BY name)",
		"markup|GANANCIA|+3000bp|0; iva|IVA|+2100bp|1")

	// The text of the events is checked whole, because it can never change.
	want := []string{
		`{"id":"iva","changes":{"name":{"value":"IVA","replaces":[]},"definition":{"value":{"formula":"+2100bp","isTax":true},"replaces":[]}}}`,
		`{"id":"markup","changes":{"name":{"value":"GANANCIA","replaces":[]},"definition":{"value":{"formula":"+3000bp","isTax":false},"replaces":[]}}}`,
		`{"id":"Ñandú \"1\"","createdAt":-16,"changes":{"name":{"value":"Ñandú \"1\"","replaces":[]},"barcode":{"value":"A-1","replaces":[]},` +
			`"price":{"value":{"costCents":1000,"formula":"+{markup} +{iva}"},"replaces":[]},"image":{"value":"` + photo + `","replaces":[]},` +
			`"count":{"value":{"quantity":7,"moved":0},"replaces":[]}}}`,
		`{"id":"Viejo","createdAt":-15,"changes":{"name":{"value":"Viejo","replaces":[]},` +
			`"price":{"value":{"costCents":null,"formula":null},"replaces":[]},"image":{"value":"` + otherPhoto + `","replaces":[]}}}`,
		`{"id":"Nuevo","createdAt":0,"changes":{"name":{"value":"Nuevo","replaces":[]},` +
			`"price":{"value":{"costCents":null,"formula":"+100c"},"replaces":[]},"image":{"value":"` + photo + `","replaces":[]}}}`,
	}
	// With the name in the place of the ID, and the dates counted from that of the migration.
	checkQuery(t, db, "events", `
		SELECT group_concat(iif(products.id IS NULL, data,
			json_set(data, '$.id', products.name, '$.createdAt', products.created_at - started_at)), char(10))
		FROM (SELECT * FROM events ORDER BY number) AS events
		JOIN runs ON runs.id = run_id AND occurred_at = started_at
		LEFT JOIN products ON products.id = data ->> '$.id' AND products.created_at = data ->> '$.createdAt'`,
		strings.Join(want, "\n"))
	checkQuery(t, db, "types", "SELECT group_concat(number || ' ' || type) FROM (SELECT * FROM events ORDER BY position)",
		"1 variable_changed,2 variable_changed,3 product_changed,4 product_changed,5 product_changed")
	checkQuery(t, db, "versions", `
		SELECT group_concat(number || ' ' || field) FROM (
			SELECT * FROM field_versions JOIN events USING (run_id, number) WHERE record_id = data ->> '$.id' ORDER BY number, field)`,
		"1 definition,1 name,2 definition,2 name,3 barcode,3 count,3 image,3 name,3 price,4 image,4 name,4 price,5 image,5 name,5 price")
	checkQuery(t, db, "broken references", "SELECT count(*) FROM pragma_foreign_key_check", "0")
}

// lastAlone is the last version for a single PC.
const lastAlone = 13

func TestMigrationPreparesTheDataForOtherPCs(t *testing.T) {
	if err := registerFunctions(); err != nil {
		t.Fatal(err)
	}
	const (
		countEvents = "SELECT count(*) || ' ' || (SELECT count(*) FROM field_versions) FROM events"
		listIVA     = "SELECT concat_ws('|', name, formula, is_tax) FROM variables"
	)
	// What the app starts with is no longer something that this PC did.
	unused := open(t, fileAfter(t, lastAlone, ""))
	checkQuery(t, unused, "events of an unused file", countEvents, "0 0")
	checkQuery(t, unused, "variables of an unused file", listIVA, "IVA|+2100bp|1")

	// Two products were examples when some sales had them, and nobody added that to what moved. One of those
	// sales was cancelled when its product no longer was.
	db := open(t, fileAfter(t, lastAlone, `
		INSERT INTO products (id, created_at, name, search_name, barcode, quantity, moved, is_example) VALUES
			('sold', 1, 'Goma', 'goma', 'A-1', 7, 1, 0), ('saved', 2, 'Lápiz', 'lapiz', NULL, 5, -1, 0),
			('returned', 3, 'Tijera', 'tijera', NULL, 6, 5, 0), ('example', 4, 'Regla', 'regla', NULL, 9, 0, 1);
		INSERT INTO sales (id, ticket_letter, ticket_number, sold_at, day, cancelled_at, is_example) VALUES
			('first', 'A', 1, 0, '2026-12-25', NULL, 0), ('last', 'A', 2, 0, '2026-12-25', NULL, 0),
			('cancelled', 'A', 3, 0, '2026-12-25', 0, 0), ('of examples', 'A', 4, 0, '2026-12-25', NULL, 1);
		INSERT INTO sale_items (sale_id, position, product_id, name, quantity, price_cents) VALUES
			('first', 0, 'sold', '', 3, 0), ('first', 1, 'saved', '', 2, 0), ('first', 2, 'example', '', 1, 0),
			('last', 0, 'saved', '', 1, 0), ('cancelled', 0, 'returned', '', 5, 0), ('of examples', 0, 'example', '', 5, 0);
		INSERT INTO events (run_id, number, type, data, occurred_at)
		SELECT id, column1 + 1, 'product_changed', column2, 0 FROM runs, (VALUES
			(1, '{"id":"sold","createdAt":1,"changes":{}}'), (2, '{"id":"sold","changes":{},"moved":4}'),
			(3, '{"id":"saved","createdAt":2,"changes":{}}'), (4, '{"id":"saved","changes":{}}'),
			(5, '{"id":"returned","createdAt":3,"changes":{}}'));`))
	checkQuery(t, db, "events", countEvents, "6 2")
	checkQuery(t, db, "whose events they are", "SELECT group_concat(device_id || ' ' || is_current) FROM (SELECT * FROM runs ORDER BY rowid)", "pc 0,pc 1")
	checkQuery(t, db, "what moved", "SELECT group_concat(product_id || ' ' || units) FROM stock_moves", "example -1,returned 5,saved -1,sold 1")
	checkQuery(t, db, "what the events say that moved", `
		SELECT group_concat((data ->> 'id') || ' ' || (data ->> 'moved')) FROM (SELECT * FROM events WHERE type = 'product_changed' ORDER BY number)`,
		"sold 4,saved 2,returned 5")
	checkQuery(t, db, "quantities", "SELECT group_concat(quantity) FROM (SELECT * FROM products ORDER BY created_at)", "7,5,6,9")
	if _, err := db.Exec("UPDATE products SET barcode = 'A-1'"); err != nil {
		t.Errorf("repeat a barcode: %v", err)
	}
	for _, statement := range []string{"DELETE FROM events", "UPDATE events SET data = '{}'"} {
		if _, err := db.Exec(statement); err == nil {
			t.Errorf("%s: it worked", statement)
		}
	}
	checkQuery(t, db, "broken references", "SELECT count(*) FROM pragma_foreign_key_check", "0")
}

// lastWithoutReview is the last version that did not compare what two PCs said.
const lastWithoutReview = 14

func TestMigrationTellsWhereEachProductWasAdded(t *testing.T) {
	db := open(t, fileAfter(t, lastWithoutReview, `
		INSERT INTO runs (id, started_at, device_id) VALUES ('of another PC', 0, 'other'), ('of this one', 0, 'pc');
		INSERT INTO products (id, created_at, name, search_name, quantity, is_example) VALUES
			('goma', 1, 'Goma', 'goma', 1, 0), ('lapiz', 2, 'Lápiz', 'lapiz', 0, 0), ('regla', 3, 'Regla', 'regla', 0, 1);
		INSERT INTO events (run_id, number, type, data, occurred_at) VALUES
			('of another PC', 1, 'product_changed', '{"id":"goma","createdAt":1,"changes":{}}', 0),
			('of this one', 1, 'product_changed', '{"id":"goma","changes":{},"moved":1}', 0),
			('of this one', 2, 'product_changed', '{"id":"lapiz","createdAt":2,"changes":{}}', 0);`))
	checkQuery(t, db, "where they were added",
		"SELECT group_concat(id || ' ' || coalesce(created_in, 'nowhere')) FROM (SELECT * FROM products ORDER BY id)",
		"goma of another PC,lapiz of this one,regla nowhere")
}

func TestMigrationWorksWithoutProductsOrVariables(t *testing.T) {
	db := open(t, fileAfter(t, lastWithNumbers, "DELETE FROM variables;"))
	checkQuery(t, db, "rows", `
		SELECT (SELECT count(*) FROM products) || (SELECT count(*) FROM variables) || (SELECT count(*) FROM events)`, "000")
}

// addEvent adds one to the current run of a database that was just opened.
const addEvent = `
	INSERT INTO events (run_id, number, type, data, occurred_at)
	SELECT id, 1, 'test', '{}', 0 FROM runs WHERE is_current`

func TestEachOpeningNumbersItsEventsApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pos.db")
	const countRuns = "SELECT count(*) FROM runs WHERE device_id = 'pc'"
	db := open(t, path)
	checkQuery(t, db, "runs of a new file", countRuns, "1")
	if _, err := db.Exec(addEvent); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db = open(t, path)
	checkQuery(t, db, "runs after an event", countRuns, "2")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = open(t, path)
	checkQuery(t, db, "runs after one without events", countRuns, "2")
	if _, err := db.Exec(addEvent); err != nil {
		t.Errorf("the number was taken: %v", err)
	}
	checkQuery(t, db, "current run", "SELECT id FROM runs WHERE is_current", queryText(t, db, "SELECT run_id FROM events ORDER BY position DESC LIMIT 1"))
}

func TestEventsCannotBeTouched(t *testing.T) {
	db := open(t, filepath.Join(t.TempDir(), "pos.db"))
	if _, err := db.Exec(addEvent); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{"UPDATE events SET occurred_at = 0", "DELETE FROM events"} {
		if _, err := db.Exec(statement); err == nil {
			t.Errorf("%s: it worked", statement)
		}
	}
	checkQuery(t, db, "events", "SELECT count(*) FROM events", "1")
}
