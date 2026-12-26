package payments

import (
	"context"
	"fmt"

	"pos/internal/events"
	"pos/internal/store"
)

const (
	// ChangeType is that of the events of this package.
	ChangeType = "payment_settings_changed"
	// recordID is the same in every PC, because there is only one.
	recordID = "payment_settings"
)

// Appliers are those of the events of this package.
var Appliers = []events.Applier{events.NewApplier(ChangeType, apply)}

// change is the event of what the user did to the settings. What they did not touch is left out.
// Other PCs will read these events, and they are never written again: a field can be added, but
// not renamed nor given another meaning.
type change struct {
	ID      string  `json:"id"`
	Changes changes `json:"changes"`
}

type changes struct {
	CashStepCents *events.Change[int64] `json:"cashStepCents,omitempty"`
}

// record adds the event of a change, and does what it says.
func record(ctx context.Context, queries *store.Queries, changed change) error {
	event, err := events.Record(ctx, queries, ChangeType, changed)
	if err != nil {
		return err
	}
	return apply(ctx, queries, event, changed)
}

func apply(ctx context.Context, queries *store.Queries, _ events.Event, _ change) error {
	fields, err := events.ReadFields(ctx, queries, recordID)
	if err != nil {
		return err
	}
	var current changes
	if err := fields.Decode(&current); err != nil {
		return err
	}
	if current.CashStepCents != nil {
		if err := queries.SavePaymentSettings(ctx, current.CashStepCents.Value); err != nil {
			return fmt.Errorf("save how cash is rounded: %w", err)
		}
	}
	return nil
}
