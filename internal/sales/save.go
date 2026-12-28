package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/payments"
	"pos/internal/products"
	"pos/internal/store"
	"pos/internal/variables"
)

const (
	// Nobody buys this much at once. They only stop what would be a mistake.
	maxItems    = 500
	maxQuantity = 100_000
	maxPayments = 10

	maxNameChars = 200

	maxTransferIDBytes = 64
)

// Save keeps a sale, and takes what it sold out of the stock. The screen makes the ID. If the
// answer is lost, it asks again with the same one, and gets the sale that was already saved.
func Save(ctx context.Context, db *sql.DB, id string, details Details) (Sale, error) {
	if err := details.check(); err != nil {
		return Sale{}, err
	}
	if err := uuid.Validate(id); err != nil {
		return Sale{}, fmt.Errorf("%w: the ID must be a UUID, got %q", ErrInvalid, id)
	}
	var sale Sale
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		saved, err := find(ctx, queries, id)
		if err == nil && !reflect.DeepEqual(saved.Details, details) {
			return ErrIDTaken
		}
		if errors.Is(err, ErrNotFound) {
			if err := create(ctx, queries, id, details); err != nil {
				return err
			}
			saved, err = find(ctx, queries, id)
		}
		sale = saved
		return err
	})
	if err != nil {
		return Sale{}, fmt.Errorf("save sale %s: %w", id, err)
	}
	return sale, nil
}

func (d Details) check() error {
	if len(d.Items) == 0 || len(d.Items) > maxItems {
		return fmt.Errorf("%w: it must have 1 to %d products, got %d", ErrInvalid, maxItems, len(d.Items))
	}
	var total int64
	for i, item := range d.Items {
		switch {
		case item.ProductID == "":
			return fmt.Errorf("%w: item %d has no product", ErrInvalid, i)
		case item.Name == "" || utf8.RuneCountInString(item.Name) > maxNameChars:
			return fmt.Errorf("%w: the name of item %d must have 1 to %d characters", ErrInvalid, i, maxNameChars)
		case item.Quantity < 1 || item.Quantity > maxQuantity:
			return fmt.Errorf("%w: item %d must have 1 to %d units, got %d", ErrInvalid, i, maxQuantity, item.Quantity)
		case item.PriceCents < 0 || item.PriceCents > formula.MaxCents:
			return fmt.Errorf("%w: the price of item %d must be between 0 and %d cents", ErrInvalid, i, formula.MaxCents)
		case item.IsUnlisted && uuid.Validate(item.ProductID) != nil:
			return fmt.Errorf("%w: the ID of item %d must be a UUID, got %q", ErrInvalid, i, item.ProductID)
		case !item.IsUnlisted && item.Barcode != "":
			return fmt.Errorf("%w: item %d is of the inventory, so its barcode is there", ErrInvalid, i)
		case utf8.RuneCountInString(item.Barcode) > products.MaxBarcodeChars:
			return fmt.Errorf("%w: the barcode of item %d must have up to %d characters", ErrInvalid, i, products.MaxBarcodeChars)
		}
		total += item.Quantity * item.PriceCents
	}
	if total > formula.MaxCents {
		return fmt.Errorf("%w: the total must be up to %d cents, got %d", ErrInvalid, formula.MaxCents, total)
	}
	return checkPayments(d.Payments, total)
}

// checkPayments does not check that cash is rounded as the settings say, because they may have
// changed since the customer was told what to pay.
func checkPayments(list []Payment, total int64) error {
	if len(list) == 0 || len(list) > maxPayments {
		return fmt.Errorf("%w: it must have 1 to %d payments, got %d", ErrInvalid, maxPayments, len(list))
	}
	left, hasCash := total, false
	for i, payment := range list {
		if payment.AmountCents < 0 || payment.AmountCents > left {
			return fmt.Errorf("%w: payment %d must be of up to %d cents, got %d", ErrInvalid, i, left, payment.AmountCents)
		}
		left -= payment.AmountCents
		if id := payment.TransferID; id != nil && (payment.Method != payments.MethodTransfer || *id == "" || len(*id) > maxTransferIDBytes) {
			return fmt.Errorf("%w: payment %d cannot have the transfer %q", ErrInvalid, i, *id)
		}
		if id := payment.TransferID; id != nil && slices.ContainsFunc(list[:i], func(other Payment) bool { return other.TransferID != nil && *other.TransferID == *id }) {
			return fmt.Errorf("%w: payment %d has the same transfer as another one", ErrInvalid, i)
		}
		switch payment.Method {
		case payments.MethodCash:
			hasCash = true
			if received := payment.ReceivedCents; received != nil && (*received < payment.AmountCents || *received > formula.MaxCents) {
				return fmt.Errorf("%w: %d cents cannot be received to pay %d", ErrInvalid, *received, payment.AmountCents)
			}
		case payments.MethodTransfer:
			if payment.ReceivedCents != nil {
				return fmt.Errorf("%w: only cash has a change", ErrInvalid)
			}
		default:
			return fmt.Errorf("%w: unknown method of payment %q", ErrInvalid, payment.Method)
		}
	}
	if left > payments.MaxRoundingCents || left > 0 && !hasCash {
		return fmt.Errorf("%w: %d cents are not paid", ErrInvalid, left)
	}
	return nil
}

func create(ctx context.Context, queries *store.Queries, id string, details Details) error {
	letter, err := queries.GetTicketLetter(ctx)
	if err != nil {
		return fmt.Errorf("read the letter of the tickets: %w", err)
	}
	number, err := queries.GetLastTicketNumber(ctx, letter)
	if err != nil {
		return fmt.Errorf("read the number of the last ticket: %w", err)
	}
	set, err := variables.Load(ctx, queries)
	if err != nil {
		return err
	}
	_, offset := time.Now().Zone()
	sale := made{
		ID:        id,
		Ticket:    ticket{letter, number + 1},
		UTCOffset: int64(offset / 60),
		Items:     make([]madeItem, len(details.Items)),
		Payments:  make([]madePayment, len(details.Payments)),
	}
	onlyExamples := true
	for i, item := range details.Items {
		// A product that is not in this PC is unlisted, or was an example that was deleted, or newer than
		// the copy that was restored. The customer has it anyway.
		snapshot, err := products.TakeSnapshot(ctx, queries, set, item.ProductID)
		if err != nil && !errors.Is(err, products.ErrNotFound) {
			return err
		}
		onlyExamples = onlyExamples && snapshot.IsExample
		sale.Items[i] = newMadeItem(item, snapshot)
	}
	for i, payment := range details.Payments {
		if payment.TransferID != nil {
			isUsed, err := queries.IsTransferUsed(ctx, *payment.TransferID)
			if err != nil {
				return fmt.Errorf("look for the transfer in the other sales: %w", err)
			}
			if isUsed {
				return ErrTransferUsed
			}
		}
		sale.Payments[i] = madePayment(payment)
	}

	if onlyExamples {
		return add(ctx, queries, time.Now().UnixMilli(), sale, true)
	}
	event, err := events.Record(ctx, queries, MadeType, sale)
	if err != nil {
		return err
	}
	return applyMade(ctx, queries, event, sale)
}

// Cancel undoes a sale, which stays in the history, and puts what it sold back in the stock.
// Cancelling one that already was succeeds, and does nothing else.
func Cancel(ctx context.Context, db *sql.DB, id string) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		sale, err := queries.GetSale(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if sale.CancelledAt != nil {
			return nil
		}
		if sale.IsExample {
			return undo(ctx, queries, id, time.Now().UnixMilli(), moveOf(sale.IsExample))
		}
		data := cancelled{ID: id}
		event, err := events.Record(ctx, queries, CancelledType, data)
		if err != nil {
			return err
		}
		return applyCancelled(ctx, queries, event, data)
	})
	if err != nil {
		return fmt.Errorf("cancel sale %s: %w", id, err)
	}
	return nil
}

// DeleteExamples deletes the sales that only sold examples.
func DeleteExamples(ctx context.Context, db *sql.DB) error {
	if err := store.New(db).DeleteExampleSales(ctx); err != nil {
		return fmt.Errorf("delete the sales of examples: %w", err)
	}
	return nil
}
