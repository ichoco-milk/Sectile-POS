package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/store"
)

// ErrNotPending means that a product is not to be added, because somebody already added it or decided not to.
var ErrNotPending = errors.New("the product is not pending")

// Pending is something that was sold without being in the inventory, and that the user still has to add.
type Pending struct {
	// ID is the one that the product will have.
	ID string
	// Name and PriceCents are those of the last sale.
	Name       string
	PriceCents int64
	// Barcode is empty if nobody scanned it.
	Barcode string
	// Units are all those that were sold.
	Units int64
}

// ListPending returns them with what was sold last at the end.
func ListPending(ctx context.Context, db *sql.DB) ([]Pending, error) {
	return listPending(ctx, store.New(db))
}

func listPending(ctx context.Context, queries *store.Queries) ([]Pending, error) {
	rows, err := queries.ListPendingProducts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the pending products: %w", err)
	}
	list := make([]Pending, len(rows))
	for i, row := range rows {
		list[i] = Pending{ID: row.ProductID, Name: row.Name, PriceCents: row.PriceCents, Barcode: row.Barcode, Units: row.Units}
	}
	return list, nil
}

// AddPending adds a pending product to the inventory. It returns ErrNotPending if it is not one any more.
func AddPending(ctx context.Context, db *sql.DB, id string, details products.Details, image *products.Image) error {
	err := changePending(ctx, db, id, func(queries *store.Queries) error {
		return products.CreateSold(ctx, queries, id, details, image)
	})
	if err != nil {
		return fmt.Errorf("add the pending product %s: %w", id, err)
	}
	return nil
}

// DismissPending takes a product out of the pending ones, without adding it. Its sales stay as they are. Doing it with one that
// is not pending succeeds, since the result is the same.
func DismissPending(ctx context.Context, db *sql.DB, id string) error {
	err := changePending(ctx, db, id, func(queries *store.Queries) error {
		data := dismissed{ProductID: id}
		event, err := events.Record(ctx, queries, DismissedType, data)
		if err != nil {
			return err
		}
		return applyDismissed(ctx, queries, event, data)
	})
	if err != nil && !errors.Is(err, ErrNotPending) {
		return fmt.Errorf("dismiss the pending product %s: %w", id, err)
	}
	return nil
}

func changePending(ctx context.Context, db *sql.DB, id string, change func(*store.Queries) error) error {
	return events.InTransaction(ctx, db, func(queries *store.Queries) error {
		pending, err := listPending(ctx, queries)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(pending, func(product Pending) bool { return product.ID == id }) {
			return ErrNotPending
		}
		return change(queries)
	})
}

// applyDismissed does not need the sale, which may arrive later. If another PC added the product meanwhile, it stays.
func applyDismissed(ctx context.Context, queries *store.Queries, _ events.Event, data dismissed) error {
	return queries.DismissProduct(ctx, data.ProductID)
}
