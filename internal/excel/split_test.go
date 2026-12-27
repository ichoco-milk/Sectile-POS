package excel

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pos/internal/xlsx"
)

// unzip returns the names and the contents of the files of a zip.
func (s shop) unzip(content []byte) (names []string, files [][]byte) {
	s.Helper()
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		s.Fatal(err)
	}
	for _, entry := range archive.File {
		reader, err := entry.Open()
		if err != nil {
			s.Fatal(err)
		}
		file, err := io.ReadAll(reader)
		if err != nil {
			s.Fatal(err)
		}
		names, files = append(names, entry.Name), append(files, file)
	}
	return names, files
}

func (s shop) exportSplit(split Split) (names []string, files [][]byte) {
	s.Helper()
	var file bytes.Buffer
	isZip, err := WriteProducts(s.Context(), s.db, split, &file)
	if err != nil {
		s.Fatal(err)
	}
	if !isZip {
		return []string{""}, [][]byte{file.Bytes()}
	}
	return s.unzip(file.Bytes())
}

func (s shop) exec(query string, args ...any) {
	s.Helper()
	if _, err := s.db.Exec(query, args...); err != nil {
		s.Fatal(err)
	}
}

// addMany adds products without their events, which would take long. Some have the same name, as the batches must not skip them.
func (s shop) addMany(count int) {
	s.Helper()
	s.add("Agua", "", "LAPICES")
	s.exec(`CREATE TEMP TABLE model AS SELECT * FROM products`)
	s.exec(`UPDATE model SET name = 'Producto', search_name = 'producto', barcode = NULL`)
	columns := s.columns("products")
	list := strings.Join(columns, ", ")
	values := strings.Replace(", "+list+",", ", id,", ", printf('id-%06d', value),", 1)
	values = strings.Replace(values, ", search_name,", ", printf('producto %d', value / 10),", 1)
	values = strings.Trim(values, ", ")
	s.exec(`WITH RECURSIVE numbers(value) AS (SELECT 1 UNION ALL SELECT value + 1 FROM numbers WHERE value < ?)
		INSERT INTO products (`+list+`) SELECT `+values+` FROM numbers, model`, count-1)
}

func (s shop) columns(table string) []string {
	s.Helper()
	rows, err := s.db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		s.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			s.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

func TestNoProductIsLostBetweenBatchesNorFiles(t *testing.T) {
	const count = 8192*2 + 100
	s := newShop(t)
	s.addMany(count)
	for _, tt := range []struct{ rows, files int }{{0, 1}, {count, 1}, {8192, 3}, {count - 1, 2}, {5000, 4}} {
		names, files := s.exportSplit(Split{Rows: tt.rows})
		seen := make(map[string]bool)
		total := 0
		for _, file := range files {
			rows := s.readSheet(file, productsSheet)[1:]
			if tt.rows > 0 && len(rows) > tt.rows {
				t.Errorf("a file has %d rows, want at most %d", len(rows), tt.rows)
			}
			for _, row := range rows {
				seen[row.Column(exportedAt).Text] = true
			}
			total += len(rows)
			if variables := s.readSheet(file, variablesSheet); len(variables) < 5 {
				t.Errorf("a file has the variables %v", variables)
			}
		}
		if len(files) != tt.files || total != count || len(seen) != count {
			t.Errorf("%d rows for each file: %d files with %d products, %d of them other, want %d with %d", tt.rows, len(files), total, len(seen), tt.files, count)
		}
		if !slices.IsSorted(names) {
			t.Errorf("names = %q", names)
		}
	}
	// All of them together are what there is.
	_, files := s.exportSplit(Split{Rows: 5000})
	plan, err := Preview(t.Context(), s.db, partsOf(files...), Choices{})
	if err != nil || plan.SameCount != count || len(plan.Rows) != 0 {
		t.Errorf("plan = %+v, err = %v", plan, err)
	}
}

// slowWriter does something in the middle of an export.
type slowWriter struct {
	bytes.Buffer
	first func()
}

func (w *slowWriter) Write(content []byte) (int, error) {
	if w.first != nil {
		w.first()
		w.first = nil
	}
	return w.Buffer.Write(content)
}

func TestAnExportIsOfOneMoment(t *testing.T) {
	const count = 20_000
	s := newShop(t)
	s.addMany(count)
	file := slowWriter{first: func() {
		s.exec("DELETE FROM products WHERE id > 'id-001000'")
		s.exec("UPDATE products SET quantity = 77")
	}}
	if _, err := WriteProducts(t.Context(), s.db, Split{}, &file); err != nil {
		t.Fatal(err)
	}
	rows := s.readSheet(file.Bytes(), productsSheet)[1:]
	changed := slices.ContainsFunc(rows, func(row xlsx.Row) bool { return row.Column(quantityAt).Text == "77" })
	if len(rows) != count || changed {
		t.Errorf("%d products, changed = %t, want the %d that there were", len(rows), changed, count)
	}
	if left := len(s.list()); left == count {
		t.Error("nothing changed meanwhile")
	}
}

// sellMany adds sales with the ticket as their number of the 1 on. All those of a day are of the same moment.
func (s shop) sellMany(count, perDay, items int) {
	s.Helper()
	s.exec(`WITH RECURSIVE numbers(value) AS (SELECT 0 UNION ALL SELECT value + 1 FROM numbers WHERE value < ? - 1)
		INSERT INTO sales (id, ticket_letter, ticket_number, sold_at, day, cancelled_at, is_example)
		SELECT printf('s%06d', value), 'A', value + 1, 1767268800000 + value / ?2 * 86400000, date('2026-01-01', (value / ?2) || ' days'),
			iif(value % 10 = 9, 1767268800000, NULL), 0 FROM numbers`, count, perDay)
	s.exec(`WITH RECURSIVE positions(value) AS (SELECT 0 UNION ALL SELECT value + 1 FROM positions WHERE value < ? - 1)
		INSERT INTO sale_items (sale_id, position, product_id, name, quantity, price_cents)
		SELECT id, value, 'x', 'Agua ' || value, 1, 100 FROM sales, positions`, items)
}

func (s shop) exportSales(split Split) (names []string, files [][]byte) {
	s.Helper()
	var file bytes.Buffer
	isZip, err := WriteSales(s.Context(), s.db, Period{"2026-01-01", "2026-12-31"}, split, &file)
	if err != nil {
		s.Fatal(err)
	}
	if !isZip {
		return []string{""}, [][]byte{file.Bytes()}
	}
	return s.unzip(file.Bytes())
}

func TestNoSaleIsLostNorCut(t *testing.T) {
	const count = 9000
	s := newShop(t)
	s.sellMany(count, 100, 3)
	for _, tt := range []struct {
		split Split
		files int
	}{
		{Split{}, 1}, {Split{Rows: 1000}, 25}, {Split{Rows: 8192}, 3}, {Split{ByMonth: true}, 3}, {Split{ByMonth: true, Rows: 5000}, 6},
	} {
		names, files := s.exportSales(tt.split)
		if len(files) != tt.files {
			t.Errorf("%+v: files = %q, want %d", tt.split, names, tt.files)
		}
		seen := make(map[string]int) // How many things of each ticket.
		sold, cancelled := 0, 0
		for _, file := range files {
			tickets := make(map[string]bool)
			months := make(map[string]bool)
			sales, details := s.readSheet(file, "Ventas")[1:], s.readSheet(file, "Detalle")[1:]
			if tt.split.Rows > 0 && max(len(sales), len(details)) > tt.split.Rows {
				t.Errorf("%+v: a file has %d sales and %d things", tt.split, len(sales), len(details))
			}
			for _, row := range sales {
				tickets[row.Column(2).Text] = true
				var days int
				fmt.Sscan(row.Column(0).Text, &days)
				months[firstDay.AddDate(0, 0, days).Format("2006-01")] = true
			}
			for _, row := range details {
				if ticket := row.Column(2).Text; !tickets[ticket] {
					t.Fatalf("%+v: %s is in another file than its things", tt.split, ticket)
				} else {
					seen[ticket]++
				}
			}
			if tt.split.ByMonth && len(months) != 1 {
				t.Errorf("a file has the months %v", months)
			}
			sold += len(sales)
			cancelled += len(s.readSheet(file, "Anuladas")) - 1
		}
		if sold != 8100 || cancelled != 900 || len(seen) != 8100 {
			t.Errorf("%+v: %d sold, %d cancelled, %d with things, want 8100, 900 and 8100", tt.split, sold, cancelled, len(seen))
		}
		for ticket, things := range seen {
			if things != 3 {
				t.Fatalf("%+v: %s has %d things, want 3", tt.split, ticket, things)
			}
		}
	}
}

func TestASaleLargerThanAFileIsWhole(t *testing.T) {
	s := newShop(t)
	s.sellMany(3, 1, 150)
	names, files := s.exportSales(Split{Rows: 100})
	if len(files) != 3 || len(s.readSheet(files[0], "Detalle")) != 151 || names[0] != "ventas (1 de 3) 2026-01-01 a 2026-01-01.xlsx" {
		t.Errorf("files = %q", names)
	}
}

func TestImportsTheParts(t *testing.T) {
	first := newShop(t)
	for i := range 250 {
		first.add(fmt.Sprintf("P%03d", i), fmt.Sprint(1000+i), "LAPICES")
	}
	_, files := first.exportSplit(Split{Rows: 100})
	if len(files) != 3 {
		t.Fatalf("%d files, want 3", len(files))
	}

	// One wrong row, in the last file, is of the file and not of all.
	broken := first.edit(files[2], sheet{"C3": xlsx.Text("mucho")})
	s := newShop(t)
	plan, err := Preview(t.Context(), s.db, partsOf(files[0], files[1], broken), Choices{})
	if err != nil {
		t.Fatal(err)
	}
	problem := slices.IndexFunc(plan.Rows, func(row Row) bool { return row.Kind == KindProblem })
	if plan.Counts[KindNew] != 249 || problem < 0 || plan.Rows[problem].File != 2 || plan.Rows[problem].Number != 3 || len(plan.Rows) != RowLimit+1 {
		t.Errorf("counts = %v, %d rows", plan.Counts, len(plan.Rows))
	}

	// What fails in the last one leaves nothing of the first ones.
	s.exec(`CREATE TRIGGER fails BEFORE INSERT ON products WHEN NEW.name = 'P240' BEGIN SELECT RAISE(ABORT, 'no room'); END`)
	parts := partsOf(files...)
	if plan, err = Preview(t.Context(), s.db, parts, Choices{}); err != nil {
		t.Fatal(err)
	}
	noCopy := func() error { return nil }
	if _, err := Import(t.Context(), s.db, parts, Choices{}, plan.Digest, noCopy); err == nil || len(s.list()) != 0 {
		t.Errorf("err = %v, %d products, want none", err, len(s.list()))
	}
	s.exec("DROP TRIGGER fails")
	result, err := Import(t.Context(), s.db, parts, Choices{}, plan.Digest, noCopy)
	if err != nil || result != (Result{Created: 250}) {
		t.Errorf("result = %+v, err = %v", result, err)
	}
	if list := s.list(); len(list) != 250 || list[249].Name != "P249" {
		t.Errorf("%d products", len(list))
	}
	if again, err := Preview(t.Context(), s.db, parts, Choices{}); err != nil || again.Digest == plan.Digest || again.SameCount != 250 {
		t.Errorf("plan = %+v, err = %v", again, err)
	}
	if _, err := Import(t.Context(), s.db, parts[:2], Choices{}, plan.Digest, noCopy); !errors.Is(err, ErrChanged) {
		t.Errorf("err = %v, want %v", err, ErrChanged)
	}
}

func TestTheSameProductInTwoParts(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "1", "LAPICES")
	file := s.export()
	// Somebody chose the old and the new version of a file. Only the new one has something else.
	changed := s.edit(file, sheet{"C2": xlsx.Number("2000"), "D2": xlsx.Formula("ROUND(C2*(1+LAPICES),2)", "2600")})
	for _, parts := range [][]Part{partsOf(file, changed), partsOf(changed, file)} {
		plan, err := Preview(t.Context(), s.db, parts, Choices{})
		if err != nil {
			t.Fatal(err)
		}
		// The first one counts, and the user sees that there is another.
		at := slices.IndexFunc(plan.Rows, func(row Row) bool { return row.Kind == KindProblem })
		if plan.Counts[KindProblem] != 1 || plan.SameCount+plan.Counts[KindChanged] != 1 {
			t.Errorf("counts = %v, %d stay", plan.Counts, plan.SameCount)
			continue
		}
		if problem := plan.Rows[at].Problem; problem.Code != ProblemRepeated || problem.Row != 2 || problem.File == plan.Rows[at].File {
			t.Errorf("problem = %+v", problem)
		}
	}
}

func TestThePartsOfAnotherProgram(t *testing.T) {
	s := newShop(t)
	titles := texts("Nombre", "Precio")
	first := s.foreign(titles, []xlsx.Cell{xlsx.Text("Agua"), xlsx.Number("10")})
	second := s.foreign(texts("Birome", "x"), []xlsx.Cell{xlsx.Text("Café"), xlsx.Number("20")})
	other := s.foreign(texts("Precio", "Nombre"), []xlsx.Cell{xlsx.Number("30"), xlsx.Text("Dulce")})

	// The second one was cut without its titles, so all its rows count.
	plan, err := Preview(t.Context(), s.db, partsOf(first, second), Choices{})
	if err != nil {
		t.Fatal(err)
	}
	s.checkRows(plan, "2 new", "1 problem formula", "2 new")
	again := s.foreign(titles, []xlsx.Cell{xlsx.Text("Café"), xlsx.Number("20")})
	if plan, err := Preview(t.Context(), s.db, partsOf(first, again), Choices{}); err != nil || plan.Counts[KindNew] != 2 || len(plan.Rows) != 2 {
		t.Errorf("plan = %+v, err = %v", plan, err)
	}
	for _, parts := range [][]Part{partsOf(first, other), partsOf(first, s.export())} {
		if _, err := Preview(t.Context(), s.db, parts, Choices{}); !errors.Is(err, ErrPartsDiffer) {
			t.Errorf("err = %v, want %v", err, ErrPartsDiffer)
		}
	}
}

func TestAnImportHasALimit(t *testing.T) {
	rows := func(yield func(xlsx.Row, error) bool) {
		for i := range 101 {
			if !yield(xlsx.Row{Number: i + 1, Values: []xlsx.Value{{Kind: xlsx.IsText, Text: "Agua"}}}, nil) {
				return
			}
		}
	}
	if _, err := readTable(rows, 100); !errors.Is(err, xlsx.ErrTooLarge) {
		t.Errorf("err = %v, want %v", err, xlsx.ErrTooLarge)
	}
	if read, err := readTable(rows, 101); err != nil || read.rowCount != 101 {
		t.Errorf("table = %+v, err = %v", read, err)
	}
}

func TestTheFolderHasOnlyWhatIsNeeded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "excel")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "old"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	folder, err := NewFolder(path)
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		files, err := os.ReadDir(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return len(files)
	}
	if count() != 0 {
		t.Error("what was of another time is still there")
	}

	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, name := range []string{"../../a.xlsx", "__MACOSX/._a.xlsx", "~$b.xlsx", "notas.txt", `partes\b.XLSX`} {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprint(file, name)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	uploads, err := folder.Add("lista.zip", bytes.NewReader(archive.Bytes()))
	if err != nil || len(uploads) != 2 || uploads[0].Name != "a.xlsx" || uploads[1].Name != "b.XLSX" || count() != 2 {
		t.Fatalf("uploads = %+v, err = %v, %d files", uploads, err, count())
	}
	parts, closeAll, err := folder.Open([]string{uploads[0].ID})
	if err != nil || parts[0].Size != int64(len("../../a.xlsx")) {
		t.Errorf("parts = %+v, err = %v", parts, err)
	}
	closeAll()
	for _, upload := range uploads {
		folder.Remove(upload.ID)
		if _, _, err := folder.Open([]string{upload.ID}); !errors.Is(err, ErrGone) {
			t.Errorf("err = %v, want %v", err, ErrGone)
		}
	}

	failing := io.MultiReader(strings.NewReader("half"), failingReader{})
	if _, err := folder.Add("a.xlsx", failing); err == nil {
		t.Error("half a file was kept")
	}
	_, closeAndDelete, err := folder.Create()
	if err != nil {
		t.Fatal(err)
	}
	closeAndDelete()
	if count() != 0 {
		t.Errorf("%d files are still there", count())
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("the client left") }

func TestChecksTheSplit(t *testing.T) {
	s := newShop(t)
	for _, split := range []Split{{Rows: -1}, {Rows: MinSplitRows - 1}, {Rows: xlsx.MaxRows}, {ByMonth: true}} {
		if _, err := WriteProducts(t.Context(), s.db, split, io.Discard); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err = %v, want %v", split, err, ErrInvalid)
		}
	}
}
