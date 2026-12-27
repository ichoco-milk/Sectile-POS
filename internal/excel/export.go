package excel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"math/big"
	"strconv"
	"strings"
	"time"

	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/store"
	"pos/internal/variables"
	"pos/internal/xlsx"
)

// The columns of the products, in the order in which they are written.
const (
	barcodeAt = iota
	nameAt
	costAt
	priceAt
	quantityAt
	exportedAt
)

// WriteProducts writes every product, and the variables that their prices use. It tells whether there are several files, which go
// in a zip. Each of them can be imported alone, or together with the others.
//
// The products are read and written in batches, all of them as they were at one moment.
func WriteProducts(ctx context.Context, db *sql.DB, split Split, target io.Writer) (isZip bool, err error) {
	if err := split.check(); err != nil {
		return false, err
	}
	if split.ByMonth {
		return false, fmt.Errorf("%w: the products have no month", ErrInvalid)
	}
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		set, err := variables.Load(ctx, queries)
		if err != nil {
			return err
		}
		counts, err := set.CountProducts(ctx, queries)
		if err != nil {
			return err
		}
		total, err := products.Count(ctx, queries)
		if err != nil {
			return err
		}
		named, listed := newNames(set)
		next, stop := iter.Pull2(products.All(ctx, queries))
		defer stop()

		limit := split.limit()
		names := make([]string, max(1, (total+limit-1)/limit))
		for i := range names {
			names[i] = fmt.Sprintf("productos %s (%s).xlsx", time.Now().Format(time.DateOnly), position(i, len(names)))
		}
		isZip = len(names) > 1
		return writeFiles(target, names, func(file int, target io.Writer) error {
			count := min(limit, total-file*limit)
			sheet, defined := variablesPart(listed, counts)
			return xlsx.Write(target, xlsx.Workbook{
				Sheets: []xlsx.Sheet{{
					Name: productsSheet,
					Columns: []xlsx.Column{
						barcodeAt:  {Title: barcodeTitle, Width: 20, Format: xlsx.AsText},
						nameAt:     {Title: nameTitle, Width: 48},
						costAt:     {Title: costTitle, Width: 18, Format: xlsx.Money},
						priceAt:    {Title: priceTitle, Width: 18, Format: xlsx.Money},
						quantityAt: {Title: quantityTitle, Width: 12, Format: xlsx.Integer},
						exportedAt: {Title: exportedTitle, Width: 12, IsHidden: true},
					},
					RowCount: count,
					Rows: func(yield func([]xlsx.Cell, error) bool) {
						for i := range count {
							product, err, isThere := next()
							if !isThere {
								return
							}
							var row []xlsx.Cell
							if err == nil {
								row, err = productRow(product, set, named, i+2)
							}
							if !yield(row, err) {
								return
							}
						}
					},
				}, sheet},
				Names: defined,
			})
		})
	})
	if err != nil {
		return false, fmt.Errorf("export the products: %w", err)
	}
	return isZip, nil
}

func values(rows [][]xlsx.Cell) iter.Seq2[[]xlsx.Cell, error] {
	return func(yield func([]xlsx.Cell, error) bool) {
		for _, row := range rows {
			if !yield(row, nil) {
				return
			}
		}
	}
}

func productRow(product products.Product, set variables.Set, named names, number int) ([]xlsx.Cell, error) {
	price, key, err := priceCell(product, set, named, number)
	if err != nil {
		return nil, err
	}
	hidden, err := json.Marshal(exported{
		ID: product.ID, Name: product.Name, Barcode: product.Barcode, CostCents: product.CostCents, Price: key,
		PriceCents: product.PriceCents, Quantity: product.Quantity,
	})
	if err != nil {
		return nil, fmt.Errorf("write product %s: %w", product.ID, err)
	}
	row := []xlsx.Cell{
		nameAt:     xlsx.Text(product.Name),
		priceAt:    price,
		quantityAt: xlsx.Number(strconv.FormatInt(product.Quantity, 10)),
		exportedAt: xlsx.Text(string(hidden)),
	}
	if product.Barcode != "" {
		row[barcodeAt] = xlsx.Text(product.Barcode)
	}
	if product.CostCents != nil {
		row[costAt] = xlsx.Number(xlsx.Cents(*product.CostCents))
	}
	return row, nil
}

// priceCell returns the cell with the price of a product, and what cellKey says of it when it is read.
func priceCell(product products.Product, set variables.Set, named names, number int) (xlsx.Cell, string, error) {
	if product.Formula == "" {
		return xlsx.Cell{}, "", nil
	}
	// A deleted variable is not in that text, but what it stood for.
	parsed, err := set.Parse(product.Formula)
	if err != nil {
		return xlsx.Cell{}, "", fmt.Errorf("read the price of product %s: %w", product.ID, err)
	}
	if terms := parsed.Terms(); len(terms) == 1 && terms[0].VariableID == "" && !terms[0].IsPercent && product.PriceCents != nil {
		return xlsx.Number(xlsx.Cents(*product.PriceCents)), fmt.Sprintf("%dc", *product.PriceCents), nil
	}
	written, isWritten := named.formulaForExcel(parsed, xlsx.ColumnLetters(costAt)+strconv.Itoa(number))
	if !isWritten || product.PriceCents == nil {
		// The import also reads one that is written as in the POS.
		return xlsx.Text(product.Formula), product.Formula, nil
	}
	return xlsx.Formula(written, xlsx.Cents(*product.PriceCents)), "=" + normalizeFormula(written, costAt, number), nil
}

// The columns of the variables. The formulas use the ones of the percentage and of the amount.
const (
	variableAt = iota
	formulaAt
	percentAt
	amountAt
	taxAt
	usedAt
)

func variablesPart(list []*variable, counts map[string]int64) (xlsx.Sheet, []xlsx.Name) {
	var defined []xlsx.Name
	rows := make([][]xlsx.Cell, len(list))
	for i, item := range list {
		row := []xlsx.Cell{
			variableAt: xlsx.Text(item.Name),
			formulaAt:  xlsx.Text(item.Formula),
			usedAt:     xlsx.Number(strconv.FormatInt(counts[item.ID], 10)),
		}
		if item.IsTax {
			row[taxAt] = xlsx.Text("Sí")
		}
		name := func(suffix string, column int) {
			refers := fmt.Sprintf("%s!$%s$%d", variablesSheet, xlsx.ColumnLetters(column), i+2)
			defined = append(defined, xlsx.Name{Name: item.name + suffix, Refers: refers})
		}
		if item.percentCount > 0 {
			row[percentAt] = xlsx.Number(aboveOne(item.factor))
			name("", percentAt)
		}
		if item.percentCount > 1 {
			defined = append(defined, xlsx.Name{Name: item.name + minusSuffix, Refers: aboveOne(item.minus)})
		}
		if item.amountCount > 0 {
			row[amountAt] = xlsx.Number(xlsx.Cents(item.cents))
			suffix := ""
			if item.percentCount > 0 {
				suffix = fixedSuffix
			}
			name(suffix, amountAt)
		}
		rows[i] = row
	}
	return xlsx.Sheet{
		Name: variablesSheet,
		Columns: []xlsx.Column{
			variableAt: {Title: "Variable", Width: 24},
			formulaAt:  {Title: "Fórmula", Width: 30, Format: xlsx.AsText},
			percentAt:  {Title: "Porcentaje", Width: 14, Format: xlsx.Percent},
			amountAt:   {Title: "Importe", Width: 16, Format: xlsx.Money},
			taxAt:      {Title: "Es un impuesto", Width: 16},
			usedAt:     {Title: "Productos que la usan", Width: 24, Format: xlsx.Integer},
		},
		RowCount: len(rows), Rows: values(rows), Note: variablesNote, IsLocked: true,
	}, defined
}

// percentDigits is as far as the numbers of Excel go.
const percentDigits = 15

// aboveOne writes what a factor adds, as in 0.21 for 1.21.
func aboveOne(factor *big.Rat) string {
	text := new(big.Rat).Sub(factor, big.NewRat(1, 1)).FloatString(percentDigits)
	return strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
}
