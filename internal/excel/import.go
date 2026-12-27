package excel

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/store"
)

// Preview says what an import does, without saving anything.
func Preview(ctx context.Context, db *sql.DB, content []byte, choices Choices) (Plan, error) {
	read, err := readSource(content, choices)
	if err != nil {
		return Plan{}, err
	}
	return preview(ctx, db, read, choices)
}

func preview(ctx context.Context, db *sql.DB, read source, choices Choices) (plan Plan, err error) {
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) (err error) {
		plan, err = newPlan(ctx, queries, read, choices)
		return err
	})
	if err != nil {
		return Plan{}, fmt.Errorf("plan the import: %w", err)
	}
	return plan, nil
}

// Result is how many products an import touched.
type Result struct{ Created, Changed int }

// Import does what a plan with that digest says, all or nothing. It returns ErrChanged if it would do something else by now, and
// then nothing changes. Before the first change it calls backUp, and stops if that fails.
func Import(ctx context.Context, db *sql.DB, content []byte, choices Choices, digest string, backUp func() error) (Result, error) {
	read, err := readSource(content, choices)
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
	if slices.ContainsFunc(plan.Rows, func(row Row) bool { return row.Kind == KindQuestion }) {
		return Result{}, fmt.Errorf("%w: some rows need an answer about their names", ErrInvalid)
	}
	if err := backUp(); err != nil {
		return Result{}, fmt.Errorf("copy the data before the import: %w", err)
	}
	var result Result
	err = events.InTransaction(ctx, db, func(queries *store.Queries) error {
		plan, err := newPlan(ctx, queries, read, choices)
		if err != nil {
			return err
		}
		if plan.Digest != digest {
			return ErrChanged
		}
		// From the last one, because the inventory starts with the newest product.
		for _, row := range slices.Backward(plan.Rows) {
			switch row.Kind {
			case KindNew:
				_, err = products.CreateIn(ctx, queries, row.details, nil)
				result.Created++
			case KindChanged:
				err = products.UpdateIn(ctx, queries, row.productID, "", row.details, nil)
				result.Changed++
			}
			if err != nil {
				return fmt.Errorf("row %d: %w", row.Number, err)
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, fmt.Errorf("import the products: %w", err)
	}
	return result, nil
}
