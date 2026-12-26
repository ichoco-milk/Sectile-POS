// Package payments decides how the shop charges.
package payments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"pos/internal/events"
	"pos/internal/store"
)

// Method is how a customer pays. The sales keep it, so its values never change.
type Method string

const (
	MethodCash Method = "cash"
	// MethodTransfer goes to an account of the shop, as with an alias. The cashier is who sees
	// that it arrived.
	MethodTransfer Method = "transfer"
)

// cashSteps are what CashStepCents can be. The first one does not round.
var cashSteps = []int64{1, 1_000, 5_000, 10_000}

// MaxRoundingCents is the most that a customer is spared by the rounding.
const MaxRoundingCents = 9_999

// ErrInvalid means that the settings break a rule, which the message explains.
var ErrInvalid = errors.New("invalid settings of payments")

// Settings are the same in every PC of the shop.
type Settings struct {
	// CashStepCents is what the total is rounded down to a multiple of when it is paid in cash,
	// because there are no coins for the rest.
	CashStepCents int64
}

func Get(ctx context.Context, db *sql.DB) (Settings, error) {
	row, err := store.New(db).GetPaymentSettings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("read the settings of payments: %w", err)
	}
	return Settings{CashStepCents: row.CashStepCents}, nil
}

func Save(ctx context.Context, db *sql.DB, settings Settings) error {
	if !slices.Contains(cashSteps, settings.CashStepCents) {
		return fmt.Errorf("%w: cash can be rounded to one of %v cents, got %d", ErrInvalid, cashSteps, settings.CashStepCents)
	}
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		current, err := queries.GetPaymentSettings(ctx)
		if err != nil {
			return err
		}
		if settings.CashStepCents == current.CashStepCents {
			return nil
		}
		versions, err := events.ReadVersions(ctx, queries, recordID)
		if err != nil {
			return err
		}
		return record(ctx, queries, change{ID: recordID, Changes: changes{
			CashStepCents: events.NewChange(settings.CashStepCents, versions[recordID]["cashStepCents"]),
		}})
	})
	if err != nil {
		return fmt.Errorf("save the settings of payments: %w", err)
	}
	return nil
}
