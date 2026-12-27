// Package excel takes the data of the shop out to files of Excel, and brings the products back from them.
//
// The cost and the price of a product are cells like any other. A price with a formula is a formula of Excel, whose variables
// are names of that file. So Excel calculates it by itself, and formulas.go turns it back into one of the POS.
package excel

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"

	"pos/internal/xlsx"
)

var (
	// ErrInvalid means that what is asked breaks a rule, which the message explains.
	ErrInvalid = errors.New("invalid request")
	// ErrChanged means that something changed since the user saw what an import does.
	ErrChanged = errors.New("the import is not what the user saw")
	// ErrPartsDiffer means that the files that were chosen together do not have the same columns.
	ErrPartsDiffer = errors.New("the files do not have the same columns")
)

// The file is for the user, so its texts are in Spanish like those of the app. What was already saved in the PCs of the users
// has these ones, so a change has to go on reading them: see titles in table.go.
const (
	productsSheet  = "Productos"
	variablesSheet = "Variables"

	barcodeTitle  = "Código de barras"
	nameTitle     = "Nombre"
	costTitle     = "Costo de compra"
	priceTitle    = "Precio de venta"
	quantityTitle = "Cantidad"
	// exportedTitle is that of the hidden column.
	exportedTitle = "Datos del POS (no tocar)"

	variablesNote = "Esta hoja es solo para consultar. Las variables se cambian en el POS."
)

// exported is what a product had when the file was made. It is in a hidden column, and tells which cells the user changed.
// Files that people still have were written with it: a field can be added, but not renamed nor given another meaning.
type exported struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Barcode string `json:"barcode"`
	// CostCents is null when it was unknown.
	CostCents *int64 `json:"costCents"`
	// Price is what cellKey says of its cell.
	Price string `json:"price"`
	// PriceCents is null if there was none.
	PriceCents *int64 `json:"priceCents"`
	Quantity   int64  `json:"quantity"`
}

// cellKey returns a text that is the same for two cells of a price that mean the same, although one is in another row or was
// saved by another program.
func cellKey(value xlsx.Value, costColumn, row int) string {
	if value.Formula != "" {
		return "=" + normalizeFormula(value.Formula, costColumn, row)
	}
	if value.Kind == xlsx.IsNumber {
		if cents, isRight := readCents(value.Text); isRight {
			return fmt.Sprintf("%dc", cents)
		}
	}
	return value.Text
}

// plainNumber leaves out the numbers whose exponent would make them huge.
var plainNumber = regexp.MustCompile(`^[+-]?[0-9]*\.?[0-9]+(?:[eE][+-]?[0-9]{1,2})?$`)

// readNumber reads a number as it is in a file.
func readNumber(text string) (*big.Rat, bool) {
	if len(text) > 50 || !plainNumber.MatchString(text) {
		return nil, false
	}
	return new(big.Rat).SetString(text)
}

// readCents rounds to the cent, because Excel keeps 0.1 + 0.2 as 0.30000000000000004.
func readCents(text string) (int64, bool) {
	number, isRight := readNumber(text)
	if !isRight {
		return 0, false
	}
	return toCents(number)
}

func toCents(number *big.Rat) (int64, bool) {
	rounded, isRight := new(big.Int).SetString(new(big.Rat).Mul(number, big.NewRat(100, 1)).FloatString(0), 10)
	if !isRight || !rounded.IsInt64() {
		return 0, false
	}
	return rounded.Int64(), true
}
