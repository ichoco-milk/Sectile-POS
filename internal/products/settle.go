package products

import (
	"context"
	"database/sql"
	"fmt"

	"pos/internal/conflicts"
	"pos/internal/events"
	"pos/internal/store"
)

// Choices are what the user decided about a Conflict. What they did not have to choose is nil.
type Choices struct {
	// These are the versions of the options.
	Name    *events.Version
	Barcode *events.Version
	Price   *events.Version
	Image   *events.Version
	// Quantity is how many units there are.
	Quantity  *int64
	IsDeleted *bool
}

// changes returns the changes that settle what was said more than once, as far as the user could see. What they did
// not choose stays as it was said the last time.
func (c Choices) changes(said events.Fields, seen events.Versions) (changes, error) {
	var chosen changes
	var err error
	if chosen.Name, err = conflicts.Pick[string](said, "name", c.Name, seen); err != nil {
		return changes{}, err
	}
	if chosen.Barcode, err = conflicts.Pick[string](said, "barcode", c.Barcode, seen); err != nil {
		return changes{}, err
	}
	if chosen.Price, err = conflicts.Pick[price](said, "price", c.Price, seen); err != nil {
		return changes{}, err
	}
	chosen.Image, err = conflicts.Pick[string](said, "image", c.Image, seen)
	return chosen, err
}

// Settle leaves a product with what the user chose among the things that several PCs said. The revision is that of
// its Conflict.
func Settle(ctx context.Context, db *sql.DB, id, revision string, choices Choices) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		product, err := findProduct(ctx, queries, id)
		if err != nil {
			return err
		}
		seen, err := decodeRevision(ctx, queries, revision)
		if err != nil {
			return err
		}
		event := change{ID: product.ID}
		if choices.IsDeleted != nil && *choices.IsDeleted {
			// Any other change would be one that the deletion did not see.
			event.Changes.Deleted = events.NewDeletion(true, seen.Versions)
			return record(ctx, queries, event)
		}
		said, err := events.ReadFields(ctx, queries, product.ID)
		if err != nil {
			return err
		}
		if event.Changes, err = choices.changes(said, seen.Versions); err != nil {
			return err
		}
		if choices.Quantity != nil {
			if err := checkCount(*choices.Quantity); err != nil {
				return err
			}
			event.Changes.Count = seen.count(product.ID, *choices.Quantity)
		}
		if choices.IsDeleted != nil {
			event.Changes.Deleted = events.NewDeletion(false, seen.Versions)
		}
		if event.isEmpty() {
			return fmt.Errorf("%w: nothing was chosen", ErrInvalid)
		}
		return record(ctx, queries, event)
	})
	if err != nil {
		return fmt.Errorf("settle product %s: %w", id, err)
	}
	return nil
}

// Join makes two products one, because they are the same. What the user did not have to choose stays as it was said the
// last time, and the units of both are added unless they say how many there are. The revision is that of their Conflict.
func Join(ctx context.Context, db *sql.DB, id, otherID, revision string, choices Choices) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		product, err := findProduct(ctx, queries, id)
		if err != nil {
			return err
		}
		other, err := findProduct(ctx, queries, otherID)
		if err != nil {
			return err
		}
		if product.ID == other.ID {
			return fmt.Errorf("%w: they were joined", conflicts.ErrSettled)
		}
		if product.IsExample || other.IsExample {
			return fmt.Errorf("%w: an example cannot be joined", ErrInvalid)
		}
		seen, err := decodeRevision(ctx, queries, revision)
		if err != nil {
			return err
		}
		return joinProducts(ctx, queries, product, other, seen, choices)
	})
	if err != nil {
		return fmt.Errorf("join product %s with %s: %w", id, otherID, err)
	}
	return nil
}

func joinProducts(ctx context.Context, queries *store.Queries, product, other store.Product, seen revision, choices Choices) error {
	said, err := events.ReadFields(ctx, queries, product.ID)
	if err != nil {
		return err
	}
	saidOfOther, err := events.ReadFields(ctx, queries, other.ID)
	if err != nil {
		return err
	}
	event := join{ID: product.ID, OtherID: other.ID}
	if event.Changes, err = choices.changes(said.Unite(saidOfOther), seen.Versions); err != nil {
		return err
	}
	if len(seen.Versions["deleted"]) > 0 {
		event.Changes.Deleted = events.NewDeletion(false, seen.Versions)
	}
	if choices.Quantity != nil {
		if err := checkCount(*choices.Quantity); err != nil {
			return err
		}
		event.Changes.Count = seen.count(product.ID, *choices.Quantity)
	}
	recorded, err := events.Record(ctx, queries, JoinType, event)
	if err != nil {
		return err
	}
	return applyJoin(ctx, queries, recorded, event)
}

// Distinguish records that two products are not the same one, although it looks so. Nobody is asked about them again.
func Distinguish(ctx context.Context, db *sql.DB, id, otherID string) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		product, err := findProduct(ctx, queries, id)
		if err != nil {
			return err
		}
		other, err := findProduct(ctx, queries, otherID)
		if err != nil {
			return err
		}
		if product.ID == other.ID {
			return fmt.Errorf("%w: they were joined", conflicts.ErrSettled)
		}
		event := distinct{ID: product.ID, OtherID: other.ID}
		recorded, err := events.Record(ctx, queries, DistinctType, event)
		if err != nil {
			return err
		}
		return applyDistinct(ctx, queries, recorded, event)
	})
	if err != nil {
		return fmt.Errorf("tell product %s from %s: %w", id, otherID, err)
	}
	return nil
}
