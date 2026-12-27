package excel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"

	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/sales"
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

// WriteProducts writes every product, and the variables that their prices use.
func WriteProducts(ctx context.Context, db *sql.DB, target io.Writer) error {
	var (
		list   []products.Product
		set    variables.Set
		counts map[string]int64
	)
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) (err error) {
		if list, err = products.ListAll(ctx, queries); err != nil {
			return err
		}
		if set, err = variables.Load(ctx, queries); err != nil {
			return err
		}
		counts, err = set.CountProducts(ctx, queries)
		return err
	})
	if err != nil {
		return fmt.Errorf("read the products: %w", err)
	}
	named, listed := newNames(set)
	rows := make([][]xlsx.Cell, len(list))
	for i, product := range list {
		if rows[i], err = productRow(product, set, named, i+2); err != nil {
			return err
		}
	}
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
			RowCount: len(rows),
			Rows:     values(rows),
		}, sheet},
		Names: defined,
	})
}

func values(rows [][]xlsx.Cell) func(yield func([]xlsx.Cell) bool) {
	return func(yield func([]xlsx.Cell) bool) {
		for _, row := range rows {
			if !yield(row) {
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

// Period goes from one day to another, both included. They are as in "2026-12-25".
type Period struct{ First, Last string }

func (p Period) check() error {
	for _, day := range []string{p.First, p.Last} {
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return fmt.Errorf("%w: a day must be a date, as in 2026-12-25, got %q", ErrInvalid, day)
		}
	}
	if p.First > p.Last {
		return fmt.Errorf("%w: the period ends before it starts", ErrInvalid)
	}
	return nil
}

// WriteSales writes what was sold in some days. Those that were cancelled are in their own sheet, so that adding up a whole
// column of the others is right.
func WriteSales(ctx context.Context, db *sql.DB, period Period, target io.Writer) error {
	if err := period.check(); err != nil {
		return err
	}
	var (
		list  []store.ListSalesBetweenRow
		items []store.ListItemsBetweenRow
	)
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) (err error) {
		if list, err = queries.ListSalesBetween(ctx, store.ListSalesBetweenParams{FirstDay: period.First, LastDay: period.Last}); err != nil {
			return err
		}
		items, err = queries.ListItemsBetween(ctx, store.ListItemsBetweenParams{FirstDay: period.First, LastDay: period.Last})
		return err
	})
	if err != nil {
		return fmt.Errorf("read the sales: %w", err)
	}
	if len(items) >= xlsx.MaxRows {
		return ErrTooManySales
	}
	var sold, cancelled, detail [][]xlsx.Cell
	for _, sale := range list {
		start := saleCells(sale.Day, sale.SoldAt, sale.TicketLetter, sale.TicketNumber)
		if sale.CancelledAt != nil {
			at := time.UnixMilli(*sale.CancelledAt)
			cancelled = append(cancelled, append(start, money(sale.PaidCents), dateCell(at.Format(time.DateOnly)), timeCell(*sale.CancelledAt)))
			continue
		}
		sold = append(sold, append(start,
			money(sale.PaidCents), money(sale.CashCents), money(sale.TransferCents), money(sale.TotalCents-sale.PaidCents)))
	}
	for _, item := range items {
		if item.CancelledAt != nil {
			continue
		}
		barcode := xlsx.Cell{}
		if item.Barcode != nil {
			barcode = xlsx.Text(*item.Barcode)
		}
		detail = append(detail, append(saleCells(item.Day, item.SoldAt, item.TicketLetter, item.TicketNumber),
			barcode, xlsx.Text(item.Name), xlsx.Number(strconv.FormatInt(item.Quantity, 10)), money(item.PriceCents), money(item.Quantity*item.PriceCents)))
	}
	day := []xlsx.Column{
		{Title: "Fecha", Width: 13, Format: xlsx.Date}, {Title: "Hora", Width: 9, Format: xlsx.Time}, {Title: "Ticket", Width: 12},
	}
	amount := func(title string) xlsx.Column { return xlsx.Column{Title: title, Width: 18, Format: xlsx.Money} }
	return xlsx.Write(target, xlsx.Workbook{Sheets: []xlsx.Sheet{
		{Name: "Ventas", RowCount: len(sold), Rows: values(sold), Columns: append(day[:3:3],
			amount("Cobrado"), amount("Efectivo"), amount("Transferencia"), amount("Descuento por redondeo"))},
		{Name: "Detalle", RowCount: len(detail), Rows: values(detail), Columns: append(day[:3:3],
			xlsx.Column{Title: barcodeTitle, Width: 20, Format: xlsx.AsText}, xlsx.Column{Title: "Producto", Width: 48},
			xlsx.Column{Title: quantityTitle, Width: 12, Format: xlsx.Integer}, amount("Precio por unidad"), amount("Subtotal"))},
		{Name: "Anuladas", RowCount: len(cancelled), Rows: values(cancelled), Columns: append(day[:3:3],
			amount("Importe"), xlsx.Column{Title: "Anulada el", Width: 13, Format: xlsx.Date}, xlsx.Column{Title: "A las", Width: 9, Format: xlsx.Time})},
	}})
}

func saleCells(day string, soldAt int64, letter string, number int64) []xlsx.Cell {
	return []xlsx.Cell{dateCell(day), timeCell(soldAt), xlsx.Text(sales.FormatTicket(letter, number))}
}

func money(cents int64) xlsx.Cell { return xlsx.Number(xlsx.Cents(cents)) }

// firstDay is the day 0 of Excel.
var firstDay = time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)

func dateCell(day string) xlsx.Cell {
	date, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return xlsx.Text(day)
	}
	return xlsx.Number(strconv.Itoa(int(date.Sub(firstDay).Hours() / 24)))
}

// timeCell is a part of a day, by the clock of this PC.
func timeCell(milliseconds int64) xlsx.Cell {
	at := time.UnixMilli(milliseconds)
	seconds := at.Hour()*3600 + at.Minute()*60 + at.Second()
	return xlsx.Number(strconv.FormatFloat(float64(seconds)/(24*3600), 'f', 10, 64))
}
