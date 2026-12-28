package receipts

import (
	"context"
	"encoding/json"
	"fmt"

	"pos/internal/events"
	"pos/internal/store"
)

// The types of the events of this package.
const (
	ChangeType   = "receipt_design_changed"
	AddImageType = "receipt_image_added"
	// oldType is from before there were components. Some PCs that tried it have these events, which say nothing now.
	oldType = "receipt_settings_changed"

	// recordID is the same in every PC, because there is only one.
	recordID = "receipt_design"
)

// Appliers are those of the events of this package.
var Appliers = []events.Applier{
	events.NewApplier(ChangeType, apply),
	events.NewApplier(AddImageType, applyImage),
	events.NewApplier(oldType, func(context.Context, *store.Queries, events.Event, map[string]any) error { return nil }),
}

// change is the event of what the user did to the design. Other PCs will read these events, and they are never written again: a
// field can be added, but not renamed nor given another meaning.
type change struct {
	ID      string  `json:"id"`
	Changes changes `json:"changes"`
}

type changes struct {
	// Design goes together, because the place of a component only makes sense among the others.
	Design *events.Change[Design] `json:"design,omitempty"`
}

// image is the event that adds one. It is apart from the design so that changing a text does not send the images again.
type image struct {
	ID      string `json:"id"`
	Content []byte `json:"content"`
}

// record adds the event of a change, and does what it says.
func record(ctx context.Context, queries *store.Queries, changed change) error {
	event, err := events.Record(ctx, queries, ChangeType, changed)
	if err != nil {
		return err
	}
	return apply(ctx, queries, event, changed)
}

func recordImage(ctx context.Context, queries *store.Queries, added image) error {
	event, err := events.Record(ctx, queries, AddImageType, added)
	if err != nil {
		return err
	}
	return applyImage(ctx, queries, event, added)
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
	if current.Design == nil {
		return nil
	}
	design, err := json.Marshal(current.Design.Value)
	if err != nil {
		return fmt.Errorf("encode the design of the receipts: %w", err)
	}
	if err := queries.SaveReceiptDesign(ctx, string(design)); err != nil {
		return fmt.Errorf("save the design of the receipts: %w", err)
	}
	return nil
}

func applyImage(ctx context.Context, queries *store.Queries, _ events.Event, added image) error {
	if err := queries.CreateReceiptImage(ctx, store.CreateReceiptImageParams{ID: added.ID, Content: added.Content}); err != nil {
		return fmt.Errorf("save an image of the receipts: %w", err)
	}
	return nil
}
