// Package sales keeps what the shop sells.
package sales

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"pos/internal/payments"
	"pos/internal/store"
	"pos/internal/variables"
)

const PageSize = 50

var (
	// ErrInvalid means that the sale breaks a rule, which the message explains.
	ErrInvalid  = errors.New("invalid sale")
	ErrNotFound = errors.New("the sale does not exist")
	// ErrIDTaken means that another sale was saved with that ID.
	ErrIDTaken = errors.New("another sale has that ID")
	// ErrTransferUsed means that the transfer already paid another sale.
	ErrTransferUsed = errors.New("the transfer paid another sale")
)

type Sale struct {
	ID string
	// Ticket is what people call it by, as in "A-0012".
	Ticket string
	SoldAt time.Time
	// CancelledAt is nil unless it was cancelled.
	CancelledAt *time.Time
	Details
}

// Details are what the user sold, and how it was paid.
type Details struct {
	Items    []Item
	Payments []Payment
}

// Item has the name and the price that the customer saw, even if the product has others by now.
type Item struct {
	ProductID string
	Name      string
	Quantity  int64
	// PriceCents is that of each unit.
	PriceCents int64
	// IsUnlisted tells that it was not in the inventory. Its ProductID is a new UUID, or that of the same thing if it is
	// pending since another sale. See ListPending.
	IsUnlisted bool
	// Barcode is what was scanned to sell something unlisted. It is empty in the rest.
	Barcode string
}

type Payment struct {
	Method payments.Method
	// AmountCents is what it pays of the sale. In cash it may be a bit less than what the items
	// add up to, because it is rounded.
	AmountCents int64
	// ReceivedCents is what the customer handed over, whose rest is the change. It is nil if nobody
	// wrote it.
	ReceivedCents *int64
	// TransferID is that of the transfer that the app saw arrive, from payments.Transfers. It is nil if
	// it saw none.
	TransferID *string
}

// Get returns ErrNotFound if there is no such sale.
func Get(ctx context.Context, db *sql.DB, id string) (Sale, error) {
	return find(ctx, store.New(db), id)
}

func find(ctx context.Context, queries *store.Queries, id string) (Sale, error) {
	row, err := queries.GetSale(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Sale{}, ErrNotFound
	}
	if err != nil {
		return Sale{}, fmt.Errorf("read sale %s: %w", id, err)
	}
	items, err := queries.ListSaleItems(ctx, id)
	if err != nil {
		return Sale{}, fmt.Errorf("read what sale %s sold: %w", id, err)
	}
	paid, err := queries.ListPayments(ctx, id)
	if err != nil {
		return Sale{}, fmt.Errorf("read how sale %s was paid: %w", id, err)
	}
	sale := Sale{
		ID:          row.ID,
		Ticket:      ticket{row.TicketLetter, row.TicketNumber}.String(),
		SoldAt:      time.UnixMilli(row.SoldAt),
		CancelledAt: optionalTime(row.CancelledAt),
	}
	for _, item := range items {
		sale.Items = append(sale.Items, Item{item.ProductID, item.Name, item.Quantity, item.PriceCents, item.IsUnlisted, item.Barcode})
	}
	for _, payment := range paid {
		sale.Payments = append(sale.Payments, Payment{payments.Method(payment.Method), payment.AmountCents, payment.ReceivedCents, payment.TransferID})
	}
	return sale, nil
}

func optionalTime(milliseconds *int64) *time.Time {
	if milliseconds == nil {
		return nil
	}
	return new(time.UnixMilli(*milliseconds))
}

// Day is what was sold on a date, one page at a time.
type Day struct {
	// Date is as in "2026-12-25".
	Date string
	// Previous and Next are the closest dates to go to, which are those with sales and today. They
	// are empty if there are none.
	Previous string
	Next     string
	// SaleCount and Totals are of the whole day, without the sales that were cancelled.
	SaleCount int64
	Totals    []Total
	// Sales start with the last one.
	Sales []Summary
	// Page starts at 1.
	Page int64
	// PageCount is 1 for a day without sales.
	PageCount int64
}

// Total is what was paid with a method.
type Total struct {
	Method      payments.Method
	AmountCents int64
}

// Summary is what it takes to tell a sale from the others.
type Summary struct {
	ID          string
	Ticket      string
	SoldAt      time.Time
	IsCancelled bool
	// FirstItem is the name of the first thing that it sold, of ItemCount.
	FirstItem string
	ItemCount int64
	PaidCents int64
	Methods   []payments.Method
}

// GetDay returns a page of the sales of a date, or the last one if there are fewer. An empty date
// is today, by the clock of this PC.
func GetDay(ctx context.Context, db *sql.DB, date string, requested int64) (Day, error) {
	today := time.Now().Format(time.DateOnly)
	if date == "" {
		date = today
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return Day{}, fmt.Errorf("%w: the day must be a date, as in 2026-12-25, got %q", ErrInvalid, date)
	}
	queries := store.New(db)
	count, err := queries.CountSalesOfDay(ctx, date)
	if err != nil {
		return Day{}, fmt.Errorf("count the sales of %s: %w", date, err)
	}
	around, err := queries.GetDaysAround(ctx, date)
	if err != nil {
		return Day{}, fmt.Errorf("read the days around %s: %w", date, err)
	}
	totals, err := queries.SumSalesOfDay(ctx, date)
	if err != nil {
		return Day{}, fmt.Errorf("add up the sales of %s: %w", date, err)
	}

	day := Day{
		Date:      date,
		Previous:  around.Previous,
		Next:      around.Next,
		SaleCount: count.Total - count.Cancelled,
		PageCount: max(1, (count.Total+PageSize-1)/PageSize),
	}
	if date < today && (day.Next == "" || day.Next > today) {
		day.Next = today
	}
	if date > today && day.Previous < today {
		day.Previous = today
	}
	for _, total := range totals {
		day.Totals = append(day.Totals, Total{payments.Method(total.Method), total.AmountCents})
	}

	day.Page = min(max(1, requested), day.PageCount)
	rows, err := queries.ListSalesOfDay(ctx, store.ListSalesOfDayParams{Day: date, PageSize: PageSize, Skip: (day.Page - 1) * PageSize})
	if err != nil {
		return Day{}, fmt.Errorf("list the sales of %s, page %d: %w", date, day.Page, err)
	}
	for _, row := range rows {
		summary := Summary{
			ID:          row.ID,
			Ticket:      ticket{row.TicketLetter, row.TicketNumber}.String(),
			SoldAt:      time.UnixMilli(row.SoldAt),
			IsCancelled: row.CancelledAt != nil,
			FirstItem:   row.FirstItem,
			ItemCount:   row.ItemCount,
			PaidCents:   row.PaidCents,
		}
		if err := json.Unmarshal([]byte(row.Methods), &summary.Methods); err != nil {
			return Day{}, fmt.Errorf("read how sale %s was paid: %w", row.ID, err)
		}
		day.Sales = append(day.Sales, summary)
	}
	return day, nil
}

// Sold is something that a sale sold, with the taxes that its price had in it then.
type Sold struct {
	Item
	Taxes []variables.Tax
}

// ListSold returns what a sale sold, or nothing if it only sold examples.
func ListSold(ctx context.Context, queries *store.Queries, id string) ([]Sold, error) {
	data, err := queries.GetSaleEvent(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read what sale %s sold: %w", id, err)
	}
	var sale made
	if err := json.Unmarshal([]byte(data), &sale); err != nil {
		return nil, fmt.Errorf("read what sale %s sold: %w", id, err)
	}
	list := make([]Sold, len(sale.Items))
	for i, item := range sale.Items {
		list[i].Item = Item{item.ProductID, item.Name, item.Quantity, item.PriceCents, item.IsUnlisted, item.Barcode}
		for _, tax := range item.Taxes {
			list[i].Taxes = append(list[i].Taxes, variables.Tax(tax))
		}
	}
	return list, nil
}

// FormatTicket writes what people call a sale by, as in "A-0012".
func FormatTicket(letter string, number int64) string { return ticket{letter, number}.String() }
