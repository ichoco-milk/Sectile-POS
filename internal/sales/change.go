package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"pos/internal/events"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/store"
)

// The types of the events of this package.
const (
	MadeType      = "sale_made"
	CancelledType = "sale_cancelled"
	DismissedType = "pending_product_dismissed"
)

// Appliers are those of the events of this package.
var Appliers = []events.Applier{
	events.NewApplier(MadeType, applyMade),
	events.NewApplier(CancelledType, applyCancelled),
	events.NewApplier(DismissedType, applyDismissed),
}

// made is the event of a sale. Other PCs will read these events, and they are never written
// again: a field can be added, but not renamed nor given another meaning.
//
// What the total is, how much was rounded and the change come out of the rest.
type made struct {
	ID     string `json:"id"`
	Ticket ticket `json:"ticket"`
	// UTCOffset is that of the PC, in minutes. It tells in which day it was for the shop.
	UTCOffset int64         `json:"utcOffset"`
	Items     []madeItem    `json:"items"`
	Payments  []madePayment `json:"payments"`
}

type ticket struct {
	// Letter is that of the PC.
	Letter string `json:"letter"`
	Number int64  `json:"number"`
}

func (t ticket) String() string { return fmt.Sprintf("%s-%04d", t.Letter, t.Number) }

type madeItem struct {
	ProductID string `json:"productId"`
	Name      string `json:"name"`
	Quantity  int64  `json:"quantity"`
	// PriceCents is that of each unit, like the cost and the taxes.
	PriceCents int64 `json:"priceCents"`
	// CostCents is null when it is unknown.
	CostCents *int64    `json:"costCents"`
	Taxes     []madeTax `json:"taxes"`
	// IsUnlisted and Barcode are as in Item.
	IsUnlisted bool   `json:"isUnlisted,omitempty"`
	Barcode    string `json:"barcode,omitempty"`
}

// madeTax is a tax that the price has in it. It is either a percentage or an amount.
type madeTax struct {
	Name        string `json:"name"`
	BasisPoints int64  `json:"basisPoints,omitempty"`
	Cents       int64  `json:"cents,omitempty"`
}

type madePayment struct {
	Method      payments.Method `json:"method"`
	AmountCents int64           `json:"amountCents"`
	// ReceivedCents is null if nobody wrote it.
	ReceivedCents *int64 `json:"receivedCents"`
	// TransferID is that of Mercado Pago. It is not there if the app did not see the transfer.
	TransferID *string `json:"transferId,omitempty"`
}

// cancelled is the event that undoes a sale.
type cancelled struct {
	ID string `json:"id"`
}

// dismissed is the event that says that the user will not add a pending product to the inventory.
type dismissed struct {
	ProductID string `json:"productId"`
}

func newMadeItem(item Item, snapshot products.Snapshot) madeItem {
	taxes := make([]madeTax, len(snapshot.Taxes))
	for i, tax := range snapshot.Taxes {
		taxes[i] = madeTax(tax)
	}
	return madeItem{
		ProductID: item.ProductID, Name: item.Name, Quantity: item.Quantity, PriceCents: item.PriceCents,
		CostCents: snapshot.CostCents, Taxes: taxes, IsUnlisted: item.IsUnlisted, Barcode: item.Barcode,
	}
}

func applyMade(ctx context.Context, queries *store.Queries, event events.Event, sale made) error {
	// Without them the list of the day could not be read.
	if len(sale.Items) == 0 || len(sale.Payments) == 0 {
		return errors.New("it has no products or no payments")
	}
	previous, err := queries.GetSale(ctx, sale.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return add(ctx, queries, event.OccurredAt, sale, false)
	}
	if err != nil {
		return fmt.Errorf("read the sale: %w", err)
	}

	// Somebody restored an old copy before losing the answer, and the screen asked again for a sale that this
	// PC no longer had. It is one sale, as the user left it the last time.
	last, err := queries.GetLastEventOfSale(ctx, sale.ID)
	if err != nil {
		return fmt.Errorf("read the last event of the sale: %w", err)
	}
	if events.Version(last) != event.Version {
		return nil
	}
	if previous.CancelledAt == nil {
		if err := giveBack(ctx, queries, sale.ID, products.Move); err != nil {
			return err
		}
	}
	if err := queries.DeleteSale(ctx, sale.ID); err != nil {
		return fmt.Errorf("delete the sale as it was: %w", err)
	}
	if err := add(ctx, queries, event.OccurredAt, sale, false); err != nil {
		return err
	}
	if previous.CancelledAt != nil {
		return undo(ctx, queries, sale.ID, *previous.CancelledAt, products.Move)
	}
	return nil
}

// moveFunc is products.Move, or products.RecordMove in a sale without events.
type moveFunc func(ctx context.Context, queries *store.Queries, productID string, units int64) error

func moveOf(isExample bool) moveFunc {
	if isExample {
		return products.RecordMove
	}
	return products.Move
}

// add saves a sale, and takes what it sold out of the stock.
func add(ctx context.Context, queries *store.Queries, soldAt int64, sale made, isExample bool) error {
	day := time.UnixMilli(soldAt).UTC().Add(time.Duration(sale.UTCOffset) * time.Minute).Format(time.DateOnly)
	err := queries.CreateSale(ctx, store.CreateSaleParams{
		ID: sale.ID, TicketLetter: sale.Ticket.Letter, TicketNumber: sale.Ticket.Number, SoldAt: soldAt, Day: day, IsExample: isExample,
	})
	if err != nil {
		return fmt.Errorf("save the sale: %w", err)
	}
	move := moveOf(isExample)
	for i, item := range sale.Items {
		err := queries.CreateSaleItem(ctx, store.CreateSaleItemParams{
			SaleID: sale.ID, Position: int64(i), ProductID: item.ProductID, Name: item.Name, Quantity: item.Quantity, PriceCents: item.PriceCents,
			IsUnlisted: item.IsUnlisted, Barcode: item.Barcode,
		})
		if err != nil {
			return fmt.Errorf("save item %d: %w", i, err)
		}
		if err := move(ctx, queries, item.ProductID, -item.Quantity); err != nil {
			return err
		}
	}
	for i, payment := range sale.Payments {
		err := queries.CreatePayment(ctx, store.CreatePaymentParams{
			SaleID: sale.ID, Position: int64(i), Method: string(payment.Method), AmountCents: payment.AmountCents, ReceivedCents: payment.ReceivedCents,
			TransferID: payment.TransferID,
		})
		if err != nil {
			return fmt.Errorf("save payment %d: %w", i, err)
		}
	}
	return nil
}

// applyCancelled counts a sale only once if two PCs cancelled it without seeing each other.
func applyCancelled(ctx context.Context, queries *store.Queries, event events.Event, data cancelled) error {
	sale, err := queries.GetSale(ctx, data.ID)
	if err != nil {
		return fmt.Errorf("read the sale: %w", err)
	}
	if sale.CancelledAt == nil {
		return undo(ctx, queries, sale.ID, event.OccurredAt, products.Move)
	}
	// The first one was who cancelled it.
	return setCancelled(ctx, queries, sale.ID, min(*sale.CancelledAt, event.OccurredAt))
}

// undo marks a sale as cancelled, and puts what it sold back in the stock.
func undo(ctx context.Context, queries *store.Queries, id string, cancelledAt int64, move moveFunc) error {
	if err := setCancelled(ctx, queries, id, cancelledAt); err != nil {
		return err
	}
	return giveBack(ctx, queries, id, move)
}

func setCancelled(ctx context.Context, queries *store.Queries, id string, cancelledAt int64) error {
	if err := queries.CancelSale(ctx, store.CancelSaleParams{ID: id, CancelledAt: &cancelledAt}); err != nil {
		return fmt.Errorf("mark the sale as cancelled: %w", err)
	}
	return nil
}

func giveBack(ctx context.Context, queries *store.Queries, saleID string, move moveFunc) error {
	items, err := queries.ListSaleItems(ctx, saleID)
	if err != nil {
		return fmt.Errorf("read what the sale sold: %w", err)
	}
	for _, item := range items {
		if err := move(ctx, queries, item.ProductID, item.Quantity); err != nil {
			return err
		}
	}
	return nil
}
