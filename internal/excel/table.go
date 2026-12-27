package excel

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"pos/internal/products"
	"pos/internal/xlsx"
)

// Field is a detail of a product that has a column.
type Field string

const (
	FieldBarcode  Field = "barcode"
	FieldName     Field = "name"
	FieldCost     Field = "cost"
	FieldPrice    Field = "price"
	FieldQuantity Field = "quantity"
)

// Fields are all of them.
var Fields = []Field{FieldBarcode, FieldName, FieldCost, FieldPrice, FieldQuantity}

// titles are those that a column of each field may have, with the most exact ones first. They are as plain writes them.
var titles = map[Field][]string{
	FieldBarcode: {plain(barcodeTitle), "codigo barras", "cod de barras", "cod barras", "codigo de barra", "barcode", "ean", "ean13", "ean 13",
		"gtin", "upc", "barras", "codigo", "cod"},
	FieldName: {plain(nameTitle), "nombre del producto", "nombre producto", "producto", "descripcion", "articulo", "detalle", "item", "mercaderia"},
	FieldCost: {plain(costTitle), "costo", "precio de costo", "precio costo", "precio de compra", "precio compra", "costo unitario", "compra",
		"p costo", "p compra"},
	FieldPrice: {plain(priceTitle), "precio venta", "precio final", "precio al publico", "precio publico", "pvp", "p venta", "precio unitario",
		"venta", "precio", "publico", "importe"},
	FieldQuantity: {plain(quantityTitle), "stock", "stock actual", "existencia", "existencias", "unidades", "cant", "en stock"},
}

// plain leaves only the letters and the digits, in lower case and without accents.
func plain(title string) string {
	return strings.Join(strings.FieldsFunc(products.Searchable(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// Columns says which column each field has. Those that have none are not there.
type Columns map[Field]int

// Column is one of a sheet, for the user to say what it has.
type Column struct {
	Index int
	// Letters are its name in Excel.
	Letters string
	// Title is empty if it has none.
	Title string
	// Example is the first value that it has.
	Example string
}

// table is a sheet with products.
type table struct {
	columns []Column
	// chosen are those that the titles tell, until the user says others.
	chosen Columns
	// exportedColumn is the hidden one, or -1 if the POS did not make the file.
	exportedColumn int
	// rows are those below the titles.
	rows []xlsx.Row
}

// titleSearch is how many rows with something may be before the titles, such as the name of the shop.
const titleSearch = 20

func newTable(rows []xlsx.Row) table {
	at, chosen := findTitles(rows)
	read := table{chosen: chosen, exportedColumn: -1, rows: rows}
	var header xlsx.Row
	if at >= 0 {
		header, read.rows = rows[at], rows[at+1:]
	}
	count := 0
	for _, row := range rows[max(0, at):] {
		count = max(count, len(row.Values))
	}
	for i := range count {
		title := strings.TrimSpace(header.Column(i).Text)
		if title == exportedTitle {
			read.exportedColumn = i
			continue
		}
		example := ""
		for _, row := range read.rows {
			if example = showValue(row.Column(i)); example != "" {
				break
			}
		}
		if title != "" || example != "" {
			read.columns = append(read.columns, Column{Index: i, Letters: xlsx.ColumnLetters(i), Title: title, Example: example})
		}
	}
	return read
}

func showValue(value xlsx.Value) string {
	text := strings.TrimSpace(value.Text)
	if value.Kind == xlsx.IsNumber {
		text = numberText(text)
	}
	const longest = 60
	if letters := []rune(text); len(letters) > longest {
		text = string(letters[:longest]) + "…"
	}
	return text
}

// findTitles returns the place of the row with the titles, or -1 if there is none, and the columns that they name.
func findTitles(rows []xlsx.Row) (int, Columns) {
	best, chosen := -1, Columns{}
	for i, row := range rows[:min(len(rows), titleSearch)] {
		if found := matchTitles(row); len(found) > len(chosen) {
			best, chosen = i, found
		}
	}
	// A single word may be there by chance.
	if len(chosen) > 1 {
		return best, chosen
	}
	for i, row := range rows[:min(len(rows), titleSearch)] {
		texts := 0
		for _, value := range row.Values {
			if value.Kind == xlsx.IsNumber {
				// Here the products already started.
				return -1, Columns{}
			}
			if value.Kind == xlsx.IsText {
				texts++
			}
		}
		if texts > 1 {
			return i, matchTitles(row)
		}
	}
	return -1, Columns{}
}

func matchTitles(row xlsx.Row) Columns {
	type match struct {
		field        Field
		column, rank int
	}
	var matches []match
	for column, value := range row.Values {
		if value.Kind != xlsx.IsText {
			continue
		}
		title := plain(value.Text)
		for _, field := range Fields {
			if rank := slices.Index(titles[field], title); rank >= 0 {
				matches = append(matches, match{field, column, rank})
			}
		}
	}
	slices.SortStableFunc(matches, func(a, b match) int { return cmp.Compare(a.rank, b.rank) })
	found := Columns{}
	for _, m := range matches {
		if _, isChosen := found[m.field]; !isChosen {
			found[m.field] = m.column
		}
	}
	return found
}

// chooseSheet returns the one that looks most like a list of products.
func chooseSheet(file *xlsx.File) (string, error) {
	sheets := file.Sheets()
	best, most := sheets[0], -1
	for _, sheet := range sheets {
		if sheet == variablesSheet && len(sheets) > 1 {
			continue
		}
		rows, err := file.Rows(sheet)
		if err != nil {
			return "", err
		}
		if _, found := findTitles(rows); len(found) > most && len(rows) > 0 {
			best, most = sheet, len(found)
		}
	}
	return best, nil
}
