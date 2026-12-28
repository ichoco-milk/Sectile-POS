package excel

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"pos/internal/products"
	"pos/internal/store"
	"pos/internal/xlsx"
)

type shop struct {
	*testing.T
	db *sql.DB
}

func newShop(t *testing.T) shop {
	db := openDatabase(t)
	createVariables(t, db, shopVariables...)
	return shop{t, db}
}

// add returns the ID of a product that costs $ 1000 and has 10 units.
func (s shop) add(name, barcode, price string) string {
	s.Helper()
	id, err := products.Create(s.Context(), s.db, "", products.Details{
		Name: &name, Barcode: &barcode, Price: &products.Price{CostCents: new(int64(100_000)), Formula: price},
		Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: 10},
	}, nil)
	if err != nil {
		s.Fatal(err)
	}
	return id
}

func (s shop) change(id string, details products.Details) {
	s.Helper()
	if err := products.Update(s.Context(), s.db, id, "", details, nil); err != nil {
		s.Fatal(err)
	}
}

func (s shop) export() []byte {
	s.Helper()
	var file bytes.Buffer
	if isZip, err := WriteProducts(s.Context(), s.db, Split{}, &file); err != nil || isZip {
		s.Fatal(isZip, err)
	}
	return file.Bytes()
}

// list returns every product, in the order of the inventory.
func (s shop) list() []products.Product {
	s.Helper()
	var list []products.Product
	for product, err := range products.All(s.Context(), store.New(s.db)) {
		if err != nil {
			s.Fatal(err)
		}
		list = append(list, product)
	}
	return list
}

func partsOf(files ...[]byte) []Part {
	var parts []Part
	for i, file := range files {
		parts = append(parts, Part{Name: fmt.Sprintf("%d.xlsx", i+1), Content: bytes.NewReader(file), Size: int64(len(file))})
	}
	return parts
}

// readSheet returns every row of a sheet.
func (s shop) readSheet(file []byte, name string) []xlsx.Row {
	s.Helper()
	read, err := xlsx.Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		s.Fatal(err)
	}
	var rows []xlsx.Row
	for row, err := range read.Rows(name) {
		if err != nil {
			s.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

// check compares the products, by name.
func (s shop) check(want ...string) {
	s.Helper()
	var got []string
	for _, p := range s.list() {
		cost, price := "-", "-"
		if p.CostCents != nil {
			cost = xlsx.Cents(*p.CostCents)
		}
		if p.PriceCents != nil {
			price = xlsx.Cents(*p.PriceCents)
		}
		got = append(got, fmt.Sprintf("%s|%s|%s|%s=%s|%d", p.Name, p.Barcode, cost, p.Formula, price, p.Quantity))
	}
	if !slices.Equal(got, want) {
		s.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (s shop) preview(file []byte, choices Choices) Plan {
	s.Helper()
	plan, err := Preview(s.Context(), s.db, partsOf(file), choices)
	if err != nil {
		s.Fatal(err)
	}
	return plan
}

func (s shop) run(file []byte, choices Choices) Plan {
	s.Helper()
	plan := s.preview(file, choices)
	copies := 0
	if _, err := Import(s.Context(), s.db, partsOf(file), choices, plan.Digest, func() error { copies++; return nil }); err != nil {
		s.Fatal(err)
	}
	if copies != 1 {
		s.Errorf("%d copies were made, want 1", copies)
	}
	return plan
}

// describe says what a plan does, one text for each row.
func describe(plan Plan) []string {
	var rows []string
	for _, row := range plan.Rows {
		text := fmt.Sprintf("%d %s", row.Number, row.Kind)
		if row.Problem != nil {
			text += " " + string(row.Problem.Code)
		}
		for _, warning := range row.Warnings {
			text += " !" + string(warning.Code)
		}
		rows = append(rows, text)
	}
	return rows
}

func (s shop) checkRows(plan Plan, want ...string) {
	s.Helper()
	if got := describe(plan); !slices.Equal(got, want) {
		s.Errorf("rows = %q, want %q", got, want)
	}
}

// sheet is what a test writes in a file: the cells by their name, such as B2.
type sheet map[string]xlsx.Cell

// edit changes some cells of the products, as Excel would.
func (s shop) edit(file []byte, changes sheet) []byte {
	s.Helper()
	read, err := xlsx.Open(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		s.Fatal(err)
	}
	var sheets []xlsx.Sheet
	for _, name := range read.Sheets() {
		var cells [][]xlsx.Cell
		for _, row := range s.readSheet(file, name) {
			for len(cells) < row.Number {
				cells = append(cells, make([]xlsx.Cell, 6))
			}
			for i, value := range row.Values {
				switch {
				case value.Formula != "":
					cells[row.Number-1][i] = xlsx.Formula(value.Formula, value.Text)
				case value.Kind == xlsx.IsNumber:
					cells[row.Number-1][i] = xlsx.Number(value.Text)
				case value.Kind == xlsx.IsText:
					cells[row.Number-1][i] = xlsx.Text(value.Text)
				}
			}
		}
		if name == productsSheet {
			cells = put(cells, changes)
		}
		sheets = append(sheets, newSheet(name, cells))
	}
	return s.write(sheets...)
}

func put(cells [][]xlsx.Cell, changes sheet) [][]xlsx.Cell {
	for name, cell := range changes {
		var letter rune
		var row int
		if _, err := fmt.Sscanf(name, "%c%d", &letter, &row); err != nil {
			panic(err)
		}
		for len(cells) < row {
			cells = append(cells, make([]xlsx.Cell, 6))
		}
		cells[row-1][letter-'A'] = cell
	}
	return cells
}

// newSheet has the titles in the first row of cells. The writer only takes texts there.
func newSheet(name string, cells [][]xlsx.Cell) xlsx.Sheet {
	result := xlsx.Sheet{Name: name, RowCount: len(cells) - 1, Rows: values(cells[1:])}
	width := 0
	for _, row := range cells {
		width = max(width, len(row))
	}
	for i := range width {
		text := ""
		if i < len(cells[0]) {
			text = cells[0][i].String()
		}
		result.Columns = append(result.Columns, xlsx.Column{Title: text, Width: 10})
	}
	return result
}

func (s shop) write(sheets ...xlsx.Sheet) []byte {
	s.Helper()
	var file bytes.Buffer
	if err := xlsx.Write(&file, xlsx.Workbook{Sheets: sheets}); err != nil {
		s.Fatal(err)
	}
	return file.Bytes()
}

// foreign is a file that somebody made by hand, with its rows from the first one.
func (s shop) foreign(rows ...[]xlsx.Cell) []byte {
	s.Helper()
	return s.write(newSheet("Hoja1", rows))
}

func texts(list ...string) []xlsx.Cell {
	cells := make([]xlsx.Cell, len(list))
	for i, text := range list {
		if text != "" {
			cells[i] = xlsx.Text(text)
		}
	}
	return cells
}

func TestAnExportedFileChangesNothing(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "7790001234567", "LAPICES + IVA")
	s.add("Birome", "0012", "50% - COMBO")
	s.add("Café", "", "1500")
	id := s.add("Dulce", "", "LAPICES + 100")
	if _, err := s.db.Exec("UPDATE products SET cost_cents = NULL, formula = NULL WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	file := s.export()
	for name, content := range map[string][]byte{"as it was": file, "saved again": s.edit(file, nil)} {
		plan := s.preview(content, Choices{})
		if len(plan.Rows) != 0 || plan.SameCount != 4 || !plan.IsExported || len(plan.ChangedVariables) != 0 || plan.OtherStockCount != 0 {
			t.Errorf("%s: plan = %+v", name, plan)
		}
	}
}

func TestImportsOnlyWhatTheUserChanged(t *testing.T) {
	s := newShop(t)
	agua := s.add("Agua", "7790001234567", "LAPICES + IVA")
	s.add("Birome", "0012", "LAPICES")
	cafe := s.add("Café", "", "1500")
	s.add("Dulce", "", "20% + 3000")
	s.add("Escoba", "", "LAPICES")
	file := s.export()

	// Meanwhile the shop goes on.
	s.change(agua, products.Details{Quantity: &products.QuantityChange{Kind: products.QuantityMove, Amount: -3}})
	s.change(cafe, products.Details{Price: &products.Price{CostCents: new(int64(90_000)), Formula: "1800"}})

	plan := s.run(s.edit(file, sheet{
		"C2": xlsx.Formula("1000*1.2", "1200"), // The price follows it.
		"E2": xlsx.Number("15"),
		"D3": xlsx.Formula("ROUND(C3*(1+LAPICES)*(1+IVA),2)", "1573"),
		"B4": xlsx.Text("Café molido"), // Its new price stays.
		"D5": xlsx.Number("5000"),
		"D6": xlsx.Formula("ROUNDUP(C6*1.33,-2)", "1400"),
		"B7": xlsx.Text("Fideos"), "C7": xlsx.Number("500"), "D7": xlsx.Formula("C7*1.5", "750"), "E7": xlsx.Number("4"),
	}), Choices{})
	s.checkRows(plan, "2 changed !other_price", "3 changed", "4 changed", "5 changed !formula_lost", "6 changed !formula_unknown", "7 new")
	s.check(
		"Agua|7790001234567|1200|LAPICES + IVA=1887.60|12",
		"Birome|0012|1000|LAPICES + IVA=1573|10",
		"Café molido||900|1800=1800|10",
		"Dulce||1000|5000=5000|10",
		"Escoba||1000|1400=1400|10",
		"Fideos||500|50%=750|4",
	)
}

func TestSortingAndDeletingRowsTouchesNothingElse(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "1", "LAPICES")
	s.add("Birome", "2", "IVA")
	s.add("Café", "3", "1500")
	file := s.export()
	rows := s.readSheet(file, productsSheet)
	// The second product goes to the first row, with its formula moved as Excel does, and the others are not there.
	plan := s.preview(s.edit(file, sheet{
		"A2": xlsx.Text("2"), "B2": xlsx.Text("Birome"), "D2": xlsx.Formula(xlsx.Move(rows[2].Column(priceAt).Formula, 0, -1), "1210"),
		"F2": xlsx.Text(rows[2].Column(exportedAt).Text),
		"A3": {}, "B3": {}, "C3": {}, "D3": {}, "E3": {}, "F3": {},
		"A4": {}, "B4": {}, "C4": {}, "D4": {}, "E4": {},
	}), Choices{})
	if len(plan.Rows) != 0 || plan.SameCount != 1 {
		t.Errorf("plan = %+v", plan)
	}
}

func TestACopiedRowIsAnotherProduct(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "1", "LAPICES")
	file := s.export()
	rows := s.readSheet(file, productsSheet)
	hidden := xlsx.Text(rows[1].Column(exportedAt).Text)
	// The copy went first.
	s.run(s.edit(file, sheet{
		"A2": xlsx.Text("9"), "B2": xlsx.Text("Agua con gas"), "D2": xlsx.Formula("ROUND(C2*(1+LAPICES),2)", "1300"),
		"A3": xlsx.Text("1"), "B3": xlsx.Text("Agua"), "C3": xlsx.Number("1000"), "D3": xlsx.Formula("ROUND(C3*(1+LAPICES),2)", "1300"),
		"E3": xlsx.Number("10"), "F3": hidden,
	}), Choices{})
	s.check("Agua|1|1000|LAPICES=1300|10", "Agua con gas|9|1000|LAPICES=1300|10")
}

func TestWarnsOfWhatChangedInThePOSToo(t *testing.T) {
	s := newShop(t)
	agua := s.add("Agua", "1", "LAPICES")
	s.add("Birome", "2", "LAPICES")
	cafe := s.add("Café", "3", "LAPICES")
	dulce := s.add("Dulce", "4", "LAPICES")
	file := s.export()
	s.change(agua, products.Details{Price: &products.Price{CostCents: new(int64(200_000)), Formula: "LAPICES"}})
	for _, id := range []string{cafe, dulce} {
		if err := products.Delete(t.Context(), s.db, id); err != nil {
			t.Fatal(err)
		}
	}
	plan := s.preview(s.edit(file, sheet{
		"C2": xlsx.Number("1500"), "D2": xlsx.Formula("ROUND(C2*(1+LAPICES),2)", "1950"),
		"E3": xlsx.Number("-1"),
		"C5": xlsx.Number("1500"),
	}), Choices{})
	s.checkRows(plan, "2 changed !changed_meanwhile", "3 problem quantity_low", "5 problem deleted")
}

func TestPastingTheValuesKeepsTheFormulas(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "", "LAPICES")
	s.add("Birome", "", "LAPICES")
	plan := s.run(s.edit(s.export(), sheet{"D2": xlsx.Number("1300"), "D3": xlsx.Number("1300"), "C3": xlsx.Number("2000")}), Choices{})
	s.checkRows(plan, "3 changed !other_price")
	s.check("Agua||1000|LAPICES=1300|10", "Birome||2000|LAPICES=2600|10")
}

func TestReadsTheFileOfSomebodyElse(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "0036000291452", "LAPICES")
	s.add("Birome", "7790001234567", "1500")
	s.add("Café", "", "1500")
	file := s.foreign(
		texts("Almacén Don José"),
		texts("Lista de precios", "", "Diciembre"),
		nil,
		texts("Descripción", "Stock", "CÓD. DE BARRAS", "Precio costo", "P. Venta"),
		[]xlsx.Cell{xlsx.Text("Agua"), xlsx.Number("3"), xlsx.Number("36000291452"), xlsx.Number("1100"), xlsx.Formula("D5*1.4", "1540")},
		[]xlsx.Cell{xlsx.Text("Birome"), xlsx.Number("7"), xlsx.Number("7.790001234567E12"), {}, xlsx.Text("$ 1.600,50")},
		[]xlsx.Cell{xlsx.Text("CAFE"), xlsx.Number("5"), {}, {}, xlsx.Number("1700")},
		[]xlsx.Cell{xlsx.Text("Dulce"), xlsx.Number("6"), xlsx.Text("7,79E+12"), {}, xlsx.Number("1")},
		[]xlsx.Cell{xlsx.Text("Escoba"), xlsx.Number("6"), {}, xlsx.Number("0.1"), xlsx.Number("0.30000000000000004")},
		[]xlsx.Cell{xlsx.Text("Fideos"), xlsx.Text("muchos"), {}, {}, xlsx.Number("1")},
		[]xlsx.Cell{xlsx.Text("Gaseosa")},
		[]xlsx.Cell{{}, xlsx.Number("1"), xlsx.Text("88")},
		[]xlsx.Cell{xlsx.Text("Agua de nuevo"), {}, xlsx.Text("036000291452"), {}, xlsx.Number("1")},
	)
	plan := s.preview(file, Choices{})
	s.checkRows(plan, "5 changed", "6 changed", "7 question", "8 problem barcode_damaged", "9 new", "10 problem quantity",
		"11 problem price_missing", "12 problem name_missing", "13 problem repeated")
	if plan.IsExported || plan.OtherStockCount != 2 || plan.SameNameCount != 1 || plan.Columns[2].Letters != "C" || plan.Columns[2].Example != "36000291452" {
		t.Errorf("plan = %+v", plan)
	}

	s.run(file, Choices{SameNames: SameNamesUpdate, CountsStock: true})
	s.check(
		"Agua|0036000291452|1100|40%=1540|3",
		"Birome|7790001234567|1000|1600,5=1600.50|7",
		"CAFE||1000|1700=1700|5",
		"Escoba||0.10|0,3=0.30|6",
	)
}

func TestTheUserSaysWhatEachColumnIs(t *testing.T) {
	s := newShop(t)
	file := s.foreign(nil, []xlsx.Cell{xlsx.Text("Agua"), xlsx.Number("10"), xlsx.Number("20")}, []xlsx.Cell{xlsx.Text("Birome"), xlsx.Number("30"), xlsx.Number("40")})
	plan := s.preview(file, Choices{})
	if len(plan.Columns) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	s.run(file, Choices{Columns: Columns{FieldName: 0, FieldPrice: 2, FieldCost: 1}})
	s.check("Agua||10|20=20|0", "Birome||30|40=40|0")
}

func TestSameNames(t *testing.T) {
	for answer, want := range map[SameNames][]string{
		SameNamesUpdate: {"Agua|55|1000|1500=1500|10"},
		SameNamesCreate: {"Agua||1000|900=900|10", "Agua|55|-|1500=1500|0"},
		SameNamesSkip:   {"Agua||1000|900=900|10"},
	} {
		s := newShop(t)
		s.add("Agua", "", "900")
		s.run(s.foreign(texts("Nombre", "Precio", "Código"), []xlsx.Cell{xlsx.Text("agua"), xlsx.Number("1500"), xlsx.Text("55")}), Choices{SameNames: answer})
		list := s.list()
		var got []string
		for _, p := range list {
			got = append(got, p.Barcode)
		}
		if len(list) != len(want) {
			t.Errorf("%s: barcodes = %q, want %d products", answer, got, len(want))
		}
		if answer == SameNamesUpdate && list[0].Barcode != "55" {
			t.Errorf("%s: barcodes = %q", answer, got)
		}
	}
}

func TestAnImportIsAllOrNothing(t *testing.T) {
	s := newShop(t)
	id := s.add("Agua", "", "LAPICES")
	file := s.edit(s.export(), sheet{"C2": xlsx.Number("2000"), "D2": xlsx.Formula("ROUND(C2*(1+LAPICES),2)", "2600")})
	plan := s.preview(file, Choices{})

	failed := errors.New("no room")
	if _, err := Import(t.Context(), s.db, partsOf(file), Choices{}, plan.Digest, func() error { return failed }); !errors.Is(err, failed) {
		t.Errorf("err = %v, want that of the copy", err)
	}
	s.check("Agua||1000|LAPICES=1300|10")

	// Selling something is no reason to look again, but changing the price is.
	s.change(id, products.Details{Quantity: &products.QuantityChange{Kind: products.QuantityMove, Amount: -1}})
	if again := s.preview(file, Choices{}); again.Digest != plan.Digest {
		t.Error("a sale changes the digest")
	}
	s.change(id, products.Details{Price: &products.Price{CostCents: new(int64(300_000)), Formula: "LAPICES"}})
	if _, err := Import(t.Context(), s.db, partsOf(file), Choices{}, plan.Digest, func() error { return nil }); !errors.Is(err, ErrChanged) {
		t.Errorf("err = %v, want %v", err, ErrChanged)
	}
	s.check("Agua||3000|LAPICES=3900|9")
}

func TestSaysWhichVariablesAreOthers(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "", "LAPICES")
	file := s.export()
	if _, err := s.db.Exec("UPDATE variables SET formula = '+4000bp' WHERE name = 'LAPICES'"); err != nil {
		t.Fatal(err)
	}
	plan := s.preview(file, Choices{})
	if !slices.Equal(plan.ChangedVariables, []string{"LAPICES"}) || len(plan.Rows) != 0 {
		t.Errorf("plan = %+v", plan)
	}
}
