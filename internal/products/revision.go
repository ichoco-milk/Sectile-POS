package products

import (
	"context"
	"encoding/json"
	"fmt"

	"pos/internal/events"
	"pos/internal/store"
)

// revision is what a product had when somebody read it. What they change says so, and then nothing
// that another PC did meanwhile is taken for something that they saw.
type revision struct {
	Versions events.Versions `json:"versions"`
	// Moved and Of are as in count, but Of always has all the IDs.
	Moved int64    `json:"moved"`
	Of    []string `json:"of"`
}

// readRevision returns that of a product, or of several together.
func readRevision(ctx context.Context, queries *store.Queries, ids ...string) (revision, error) {
	read := revision{Versions: make(events.Versions)}
	versions, err := events.ReadVersions(ctx, queries, ids...)
	if err != nil {
		return revision{}, err
	}
	for _, id := range ids {
		for field, list := range versions[id] {
			read.Versions[field] = append(read.Versions[field], list...)
		}
		moves, err := readMoves(ctx, queries, id)
		if err != nil {
			return revision{}, err
		}
		read.Moved += moves.total()
		read.Of = append(read.Of, moves.ids()...)
	}
	return read, nil
}

// count returns the change that says how many units there are, for an event about the product with that ID.
func (r revision) count(id string, quantity int64) *events.Change[count] {
	counted := count{Quantity: quantity, Moved: r.Moved, Of: r.Of}
	if len(r.Of) == 1 && r.Of[0] == id {
		counted.Of = nil
	}
	return events.NewChange(counted, r.Versions["count"])
}

// encode returns the text that goes to the form, and comes back with what the user changed.
func (r revision) encode() (string, error) {
	text, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("encode the revision: %w", err)
	}
	return string(text), nil
}

func decodeRevision(ctx context.Context, queries *store.Queries, text string) (revision, error) {
	var read revision
	if err := json.Unmarshal([]byte(text), &read); err != nil {
		return revision{}, fmt.Errorf("%w: the revision cannot be read: %w", ErrInvalid, err)
	}
	var err error
	read.Versions, err = read.Versions.Known(ctx, queries)
	return read, err
}
