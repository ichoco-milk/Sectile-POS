// Package xlsx reads and writes the files of Excel: only the values, the formulas and a few formats. It knows nothing about
// the shop.
//
// There is no library for this on purpose. An .xlsx is a zip with XML files, which the standard library of Go reads, and one
// that was tampered with would see all the costs and the sales.
package xlsx

import (
	"iter"
	"strings"
)

const (
	// MaxRows is how many rows a sheet of Excel has.
	MaxRows = 1_048_576
	// MaxTextChars is what fits in a cell of Excel.
	MaxTextChars = 32_767
)

// Workbook is a file to write.
type Workbook struct {
	Sheets []Sheet
	Names  []Name
}

// Name is what the formulas of any sheet can use instead of a reference.
type Name struct {
	Name string
	// Refers is a formula, such as Variables!$C$2.
	Refers string
}

// Sheet is one to write. The first row has the titles, which stay on the screen and have a filter.
type Sheet struct {
	Name    string
	Columns []Column
	// RowCount is how many Rows there are. If there are others, the file is not written.
	RowCount int
	// Rows are asked for as they are written, so they never have to be in memory together. An error stops the file.
	Rows iter.Seq2[[]Cell, error]
	// Note is a text below the rows. It is empty if there is none.
	Note string
	// IsLocked asks Excel to not let the user write in it. There is no password.
	IsLocked bool
}

type Column struct {
	Title    string
	Width    int
	Format   Format
	IsHidden bool
}

// Format is how Excel shows the cells of a column.
type Format int

const (
	General Format = iota
	// AsText keeps what is written as it is, such as the zeros at the start of a barcode.
	AsText
	Integer
	Money
	Percent
	Date
	Time
)

// Cell is what is written in one. The zero value is an empty one.
type Cell struct {
	// text is nil for a number.
	text *string
	// value is a number as in 1234.5. It is empty if the cell is, or if the result of the formula is not known.
	value   string
	formula string
}

func Text(text string) Cell { return Cell{text: &text} }

// Number is written with a point for the decimals.
func Number(value string) Cell { return Cell{value: value} }

// Formula is without the = that Excel shows. The value is its result, which any program can show without calculating it.
func Formula(formula, value string) Cell { return Cell{formula: formula, value: value} }

// ColumnLetters returns the name of a column, such as AB. The first one is 0.
func ColumnLetters(column int) string {
	letters := ""
	for column++; column > 0; column = (column - 1) / 26 {
		letters = string(rune('A'+(column-1)%26)) + letters
	}
	return letters
}

// columnNumber undoes ColumnLetters. It returns false for more letters than those of Excel.
func columnNumber(letters string) (int, bool) {
	if letters == "" || len(letters) > 3 {
		return 0, false
	}
	number := 0
	for _, letter := range strings.ToUpper(letters) {
		if letter < 'A' || letter > 'Z' {
			return 0, false
		}
		number = number*26 + int(letter-'A') + 1
	}
	return number - 1, true
}

// String returns what is written in the cell.
func (c Cell) String() string {
	switch {
	case c.text != nil:
		return *c.text
	case c.formula != "":
		return "=" + c.formula
	default:
		return c.value
	}
}
