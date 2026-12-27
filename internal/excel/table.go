package excel

import (
	"cmp"
	"fmt"
	"iter"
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

// table says how the products are in a sheet.
type table struct {
	columns []Column
	// chosen are those that the titles tell, until the user says others.
	chosen Columns
	// titlesAt is the number of the row with the titles, or 0 if there is none. The products are below it.
	titlesAt int
	// exportedColumn is the hidden one, or -1 if the POS did not make the file.
	exportedColumn int
	// rowCount is how many rows with something there are below the titles.
	rowCount int
}

func (t table) hasTitlesOf(other table) bool {
	return slices.EqualFunc(t.columns, other.columns, func(a, b Column) bool { return a.Index == b.Index && a.Title == b.Title })
}

// titleSearch is how many rows with something may be before the titles, such as the name of the shop.
const titleSearch = 20

// readTable goes through the whole sheet, without keeping it. It returns xlsx.ErrTooLarge if there are more rows than those.
func readTable(rows iter.Seq2[xlsx.Row, error], maxRows int) (table, error) {
	read := table{exportedColumn: -1}
	var first []xlsx.Row
	var titles xlsx.Row
	var examples []string
	add := func(row xlsx.Row) {
		for i := range row.Values {
			if i == len(examples) {
				examples = append(examples, "")
			}
			if examples[i] == "" {
				examples[i] = showValue(row.Values[i])
			}
		}
		read.rowCount++
	}
	start := func() {
		at, chosen := findTitles(first)
		read.chosen = chosen
		if at >= 0 {
			titles, read.titlesAt = first[at], first[at].Number
		}
		for _, row := range first[at+1:] {
			add(row)
		}
	}
	isStarted := false
	for row, err := range rows {
		if err != nil {
			return table{}, err
		}
		if isStarted {
			add(row)
		} else if first = append(first, row); len(first) == titleSearch {
			start()
			isStarted = true
		}
		if read.rowCount > maxRows {
			return table{}, fmt.Errorf("%w: it has more than %d rows", xlsx.ErrTooLarge, maxRows)
		}
	}
	if !isStarted {
		start()
	}
	for i := range max(len(titles.Values), len(examples)) {
		title, example := strings.TrimSpace(titles.Column(i).Text), ""
		if i < len(examples) {
			example = examples[i]
		}
		if title == exportedTitle {
			read.exportedColumn = i
		} else if title != "" || example != "" {
			read.columns = append(read.columns, Column{Index: i, Letters: xlsx.ColumnLetters(i), Title: title, Example: example})
		}
	}
	return read, nil
}

// firstRows returns those among which the titles are.
func firstRows(file *xlsx.File, sheet string) ([]xlsx.Row, error) {
	var first []xlsx.Row
	for row, err := range file.Rows(sheet) {
		if err != nil {
			return nil, err
		}
		if first = append(first, row); len(first) == titleSearch {
			break
		}
	}
	return first, nil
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
		rows, err := firstRows(file, sheet)
		if err != nil {
			return "", err
		}
		if _, found := findTitles(rows); len(found) > most && len(rows) > 0 {
			best, most = sheet, len(found)
		}
	}
	return best, nil
}
