package excel

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"iter"
	"math"
	"strconv"
	"time"

	"pos/internal/events"
	"pos/internal/sales"
	"pos/internal/store"
	"pos/internal/xlsx"
)

// batchSize is how many rows of the sales are in memory at once.
const batchSize = 8192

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

// saleKey is the place of a sale in the order in which they were made.
type saleKey struct {
	day            string
	soldAt, ticket int64
	id             string
}

// salesFile has the sales after one until another one, which is the last that it has.
type salesFile struct {
	name                   string
	first                  string
	after, until           saleKey
	sold, cancelled, items int
}

// WriteSales writes what was sold in some days. Those that were cancelled are in their own sheet, so that adding up a whole
// column of the others is right. It tells whether there are several files, which go in a zip. A sale is always whole in one.
//
// The sales are read and written in batches, all of them as they were at one moment.
func WriteSales(ctx context.Context, db *sql.DB, period Period, split Split, target io.Writer) (isZip bool, err error) {
	if err := period.check(); err != nil {
		return false, err
	}
	if err := split.check(); err != nil {
		return false, err
	}
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		files, err := planSales(ctx, queries, period, split)
		if err != nil {
			return err
		}
		names := make([]string, len(files))
		for i, file := range files {
			names[i] = file.name
		}
		isZip = len(files) > 1
		return writeFiles(target, names, func(i int, target io.Writer) error { return files[i].write(ctx, queries, target) })
	})
	if err != nil {
		return false, fmt.Errorf("export the sales: %w", err)
	}
	return isZip, nil
}

// planSales says what goes in each file. There is always one, even without sales.
func planSales(ctx context.Context, queries *store.Queries, period Period, split Split) ([]salesFile, error) {
	last := saleKey{day: period.First, soldAt: math.MinInt64}
	current := salesFile{after: last, until: last}
	var files []salesFile
	for {
		sizes, err := queries.ListSaleSizesAfter(ctx, store.ListSaleSizesAfterParams{
			AfterDay: last.day, AfterSoldAt: last.soldAt, AfterTicket: last.ticket, AfterID: last.id, LastDay: period.Last, BatchSize: batchSize,
		})
		if err != nil {
			return nil, fmt.Errorf("count the sales: %w", err)
		}
		for _, sale := range sizes {
			sold, cancelled, items := 1, 0, int(sale.ItemCount)
			if sale.CancelledAt != nil {
				sold, cancelled, items = 0, 1, 0
			}
			isFull := max(current.sold+sold, current.cancelled+cancelled, current.items+items) > split.limit()
			isOtherMonth := split.ByMonth && current.first != "" && monthOf(current.first) != monthOf(sale.Day)
			if current.first != "" && (isFull || isOtherMonth) {
				files = append(files, current)
				current = salesFile{after: last}
			}
			if current.first == "" {
				current.first = sale.Day
			}
			last = saleKey{sale.Day, sale.SoldAt, sale.TicketNumber, sale.ID}
			current.until = last
			current.sold += sold
			current.cancelled += cancelled
			current.items += items
		}
		if len(sizes) < batchSize {
			break
		}
	}
	files = append(files, current)
	for i, file := range files {
		files[i].name = fmt.Sprintf("ventas (%s) %s a %s.xlsx", position(i, len(files)), file.first, file.until.day)
	}
	return files, nil
}

// monthOf returns the start of a day, as in "2026-12".
func monthOf(day string) string { return day[:len("2026-12")] }

func (f salesFile) write(ctx context.Context, queries *store.Queries, target io.Writer) error {
	day := []xlsx.Column{
		{Title: "Fecha", Width: 13, Format: xlsx.Date}, {Title: "Hora", Width: 9, Format: xlsx.Time}, {Title: "Ticket", Width: 12},
	}
	amount := func(title string) xlsx.Column { return xlsx.Column{Title: title, Width: 18, Format: xlsx.Money} }
	return xlsx.Write(target, xlsx.Workbook{Sheets: []xlsx.Sheet{
		{Name: "Ventas", RowCount: f.sold, Rows: f.sales(ctx, queries, false), Columns: append(day[:3:3],
			amount("Cobrado"), amount("Efectivo"), amount("Transferencia"), amount("Descuento por redondeo"))},
		{Name: "Detalle", RowCount: f.items, Rows: f.soldItems(ctx, queries), Columns: append(day[:3:3],
			xlsx.Column{Title: barcodeTitle, Width: 20, Format: xlsx.AsText}, xlsx.Column{Title: "Producto", Width: 48},
			xlsx.Column{Title: quantityTitle, Width: 12, Format: xlsx.Integer}, amount("Precio por unidad"), amount("Subtotal"))},
		{Name: "Anuladas", RowCount: f.cancelled, Rows: f.sales(ctx, queries, true), Columns: append(day[:3:3],
			amount("Importe"), xlsx.Column{Title: "Anulada el", Width: 13, Format: xlsx.Date}, xlsx.Column{Title: "A las", Width: 9, Format: xlsx.Time})},
	}})
}

// sales reads those that were cancelled, or the others.
func (f salesFile) sales(ctx context.Context, queries *store.Queries, isCancelled bool) iter.Seq2[[]xlsx.Cell, error] {
	return func(yield func([]xlsx.Cell, error) bool) {
		next := store.ListSalesAfterParams{
			AfterDay: f.after.day, AfterSoldAt: f.after.soldAt, AfterTicket: f.after.ticket, AfterID: f.after.id,
			UntilDay: f.until.day, UntilSoldAt: f.until.soldAt, UntilTicket: f.until.ticket, UntilID: f.until.id,
			IsCancelled: isCancelled, BatchSize: batchSize,
		}
		for {
			list, err := queries.ListSalesAfter(ctx, next)
			if err != nil {
				yield(nil, fmt.Errorf("read the sales: %w", err))
				return
			}
			for _, sale := range list {
				row := append(saleCells(sale.Day, sale.SoldAt, sale.TicketLetter, sale.TicketNumber), money(sale.PaidCents))
				if sale.CancelledAt != nil {
					row = append(row, dateCell(time.UnixMilli(*sale.CancelledAt).Format(time.DateOnly)), timeCell(*sale.CancelledAt))
				} else {
					row = append(row, money(sale.CashCents), money(sale.TransferCents), money(sale.TotalCents-sale.PaidCents))
				}
				if !yield(row, nil) {
					return
				}
			}
			if len(list) < batchSize {
				return
			}
			last := list[len(list)-1]
			next.AfterDay, next.AfterSoldAt, next.AfterTicket, next.AfterID = last.Day, last.SoldAt, last.TicketNumber, last.ID
		}
	}
}

// soldItems reads what each sale had, without those that were cancelled.
func (f salesFile) soldItems(ctx context.Context, queries *store.Queries) iter.Seq2[[]xlsx.Cell, error] {
	return func(yield func([]xlsx.Cell, error) bool) {
		next := store.ListSoldItemsAfterParams{
			AfterDay: f.after.day, AfterSoldAt: f.after.soldAt, AfterTicket: f.after.ticket, AfterID: f.after.id,
			UntilDay: f.until.day, UntilSoldAt: f.until.soldAt, UntilTicket: f.until.ticket, UntilID: f.until.id,
			// All those of that sale are in the file before.
			AfterPosition: math.MaxInt64, BatchSize: batchSize,
		}
		for {
			list, err := queries.ListSoldItemsAfter(ctx, next)
			if err != nil {
				yield(nil, fmt.Errorf("read what was sold: %w", err))
				return
			}
			for _, item := range list {
				barcode := xlsx.Cell{}
				if item.Barcode != nil {
					barcode = xlsx.Text(*item.Barcode)
				}
				row := append(saleCells(item.Day, item.SoldAt, item.TicketLetter, item.TicketNumber), barcode, xlsx.Text(item.Name),
					xlsx.Number(strconv.FormatInt(item.Quantity, 10)), money(item.PriceCents), money(item.Quantity*item.PriceCents))
				if !yield(row, nil) {
					return
				}
			}
			if len(list) < batchSize {
				return
			}
			last := list[len(list)-1]
			next.AfterDay, next.AfterSoldAt, next.AfterTicket, next.AfterID = last.Day, last.SoldAt, last.TicketNumber, last.SaleID
			next.AfterPosition = last.Position
		}
	}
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
