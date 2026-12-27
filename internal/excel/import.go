package excel

import (
	"context"
	"database/sql"
	"fmt"

	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/store"
)

// Preview says what an import does, without saving anything. The parts are read as if they were one after the other.
func Preview(ctx context.Context, db *sql.DB, parts []Part, choices Choices) (Plan, error) {
	read, err := readSource(parts, choices)
	if err != nil {
		return Plan{}, err
	}
	return preview(ctx, db, read, choices)
}

func preview(ctx context.Context, db *sql.DB, read source, choices Choices) (plan Plan, err error) {
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) (err error) {
		plan, err = newPlan(ctx, queries, read, choices, nil)
		return err
	})
	if err != nil {
		return Plan{}, fmt.Errorf("plan the import: %w", err)
	}
	return plan, nil
}

// Result is how many products an import touched.
type Result struct{ Created, Changed int }

// Import does what a plan with that digest says, all or nothing, even with several parts. It returns ErrChanged if it would do
// something else by now, and then nothing changes. Before the first change it calls backUp, and stops if that fails.
func Import(ctx context.Context, db *sql.DB, parts []Part, choices Choices, digest string, backUp func() error) (Result, error) {
	read, err := readSource(parts, choices)
	if err != nil {
		return Result{}, err
	}
	// Otherwise there would be a copy for nothing.
	plan, err := preview(ctx, db, read, choices)
	if err != nil {
		return Result{}, err
	}
	if plan.Digest != digest {
		return Result{}, ErrChanged
	}
	if plan.Counts[KindQuestion] > 0 {
		return Result{}, fmt.Errorf("%w: some rows need an answer about their names", ErrInvalid)
	}
	if err := backUp(); err != nil {
		return Result{}, fmt.Errorf("copy the data before the import: %w", err)
	}
	result := Result{Created: plan.Counts[KindNew], Changed: plan.Counts[KindChanged]}
	err = events.InTransaction(ctx, db, func(queries *store.Queries) error {
		batch, err := products.NewBatch(ctx, queries, result.Created)
		if err != nil {
			return err
		}
		// Each row is saved as it is read. If in the end it was not the plan that the user saw, none of that stays.
		plan, err := newPlan(ctx, queries, read, choices, func(row Row) error {
			var err error
			if row.Kind == KindNew {
				err = batch.Create(ctx, row.details)
			} else {
				err = batch.Update(ctx, row.productID, row.details)
			}
			if err != nil {
				return fmt.Errorf("file %d, row %d: %w", row.File+1, row.Number, err)
			}
			return nil
		})
		if err != nil {
			return err
		}
		if plan.Digest != digest {
			return ErrChanged
		}
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("import the products: %w", err)
	}
	return result, nil
}
