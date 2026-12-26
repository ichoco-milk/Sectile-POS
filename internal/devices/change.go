package devices

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"pos/internal/events"
	"pos/internal/store"
)

// ChangeType is that of the events of this package.
const ChangeType = "device_changed"

// Appliers are those of the events of this package.
var Appliers = []events.Applier{events.NewApplier(ChangeType, apply)}

// change is the event of what an operation did to a PC. What it did not touch is left out. Other PCs will read
// these events, and they are never written again: a field can be added, but not renamed nor given another
// meaning.
type change struct {
	ID string `json:"id"`
	// AddedAt is only in the event that puts it in a network.
	AddedAt int64   `json:"addedAt,omitempty"`
	Changes changes `json:"changes"`
}

type changes struct {
	// Network is empty when the PC is taken out of the one that the replaced versions say. The view members tells
	// which PCs are in each one.
	Network *events.Change[string] `json:"network,omitempty"`
	Name    *events.Change[string] `json:"name,omitempty"`
	Letter  *events.Change[string] `json:"letter,omitempty"`
}

// record adds the event of a change, and does what it says.
func record(ctx context.Context, queries *store.Queries, changed change) (events.Version, error) {
	event, err := events.Record(ctx, queries, ChangeType, changed)
	if err != nil {
		return events.Version{}, err
	}
	return event.Version, apply(ctx, queries, event, changed)
}

func apply(ctx context.Context, queries *store.Queries, _ events.Event, changed change) error {
	if _, err := keyOf(changed.ID); err != nil {
		return err
	}
	device, err := queries.GetDevice(ctx, changed.ID)
	if errors.Is(err, sql.ErrNoRows) {
		if changed.Changes.Name == nil || changed.Changes.Letter == nil {
			return events.ErrMissing
		}
		device = store.Device{ID: changed.ID, AddedAt: changed.AddedAt}
	} else if err != nil {
		return fmt.Errorf("read what changes: %w", err)
	}
	// Two PCs may have let it in without seeing each other. The first time counts for both.
	if changed.AddedAt != 0 {
		device.AddedAt = min(device.AddedAt, changed.AddedAt)
	}

	fields, err := events.ReadFields(ctx, queries, changed.ID)
	if err != nil {
		return err
	}
	var current changes
	if err := fields.Decode(&current); err != nil {
		return err
	}
	if current.Name != nil {
		device.Name = current.Name.Value
	}
	if current.Letter != nil {
		device.Letter = current.Letter.Value
	}
	if err := queries.SaveDevice(ctx, store.SaveDeviceParams(device)); err != nil {
		return fmt.Errorf("save the PC: %w", err)
	}
	return nil
}
