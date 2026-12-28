// Package events keeps what the user did, one event for each operation. The other tables are
// what results from them.
//
// An event about a record, such as a product, says which version of each field it replaces.
// That is what tells a change made after another from two that were made without seeing each
// other, however wrong the clocks are.
package events

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"pos/internal/store"
)

// Event is something that happened, in this PC or in another one.
type Event struct {
	Version
	Type string
	// Data is JSON. The package that each type belongs to says what is in it.
	Data string
	// OccurredAt is in milliseconds since 1970, by the clock of the PC where it happened.
	OccurredAt int64
}

// Decode reads the data into target.
func (e Event) Decode(target any) error {
	if err := json.Unmarshal([]byte(e.Data), target); err != nil {
		return fmt.Errorf("read the data of %s: %w", e.Type, err)
	}
	return nil
}

// LostType is that of an event that could not be read from a damaged database. It holds the place of that one, which
// another PC may still have.
const LostType = "lost"

// Appliers are those of the events of this package.
var Appliers = []Applier{NewApplier(LostType, func(context.Context, *store.Queries, Event, struct{}) error { return nil })}

// ErrMissing means that an event changes something that is not here, because neither is the event that creates it.
var ErrMissing = errors.New("the event that creates it is not here")

// Applier does what the events of one type say.
type Applier struct {
	// Type is that of its events.
	Type string
	// Apply updates the tables with an event that was just added, of this PC or of another one. If it needs another event that is
	// not here, it returns ErrMissing, or sql.ErrNoRows for a row that comes from that one.
	Apply func(ctx context.Context, queries *store.Queries, event Event) error
	// Check returns an error if an event has something that this version of the app does not know, which Apply ignores.
	Check func(event Event) error
	// Data is the type of their data, which other PCs and later versions have to understand.
	Data reflect.Type
}

// NewApplier returns that of a type whose data are a T.
func NewApplier[T any](eventType string, apply func(context.Context, *store.Queries, Event, T) error) Applier {
	return Applier{
		Type: eventType,
		Data: reflect.TypeFor[T](),
		Apply: func(ctx context.Context, queries *store.Queries, event Event) error {
			var data T
			if err := event.Decode(&data); err != nil {
				return err
			}
			return apply(ctx, queries, event, data)
		},
		Check: func(event Event) error {
			decoder := json.NewDecoder(strings.NewReader(event.Data))
			decoder.DisallowUnknownFields()
			return decoder.Decode(new(T))
		},
	}
}

// Version names the event that gave a field its value. As a text it is "run ID:number".
type Version struct {
	RunID  string
	Number int64
}

func (v Version) String() string { return fmt.Sprintf("%s:%d", v.RunID, v.Number) }

func (v Version) MarshalText() ([]byte, error) { return []byte(v.String()), nil }

func (v *Version) UnmarshalText(text []byte) error {
	runID, digits, _ := strings.Cut(string(text), ":")
	number, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || number < 1 || runID == "" {
		return fmt.Errorf("%q does not name an event", text)
	}
	*v = Version{RunID: runID, Number: number}
	return nil
}

// IsHere tells whether this PC has the event.
func (v Version) IsHere(ctx context.Context, queries *store.Queries) (bool, error) {
	isHere, err := queries.HasEvent(ctx, store.HasEventParams{RunID: v.RunID, Number: v.Number})
	if err != nil {
		return false, fmt.Errorf("find the event %s: %w", v, err)
	}
	return isHere, nil
}

// IsApplied tells whether the tables have what the event says. One that this PC lost, and that another one gave back, is
// here for a while without that: see internal/rebuild.
func (v Version) IsApplied(ctx context.Context, queries *store.Queries) (bool, error) {
	isApplied, err := queries.IsEventApplied(ctx, store.IsEventAppliedParams{RunID: v.RunID, Number: v.Number})
	if err != nil {
		return false, fmt.Errorf("find whether the event %s was applied: %w", v, err)
	}
	return isApplied, nil
}

func (v Version) compare(other Version) int {
	return cmp.Or(strings.Compare(v.RunID, other.RunID), cmp.Compare(v.Number, other.Number))
}

// Change is the new value of a field.
type Change[T any] struct {
	Value T `json:"value"`
	// Replaces are the versions that the user was seeing. It is empty for the first value.
	Replaces []Version `json:"replaces"`
}

// NewChange returns the change from the versions of a field that the user was seeing.
func NewChange[T any](value T, seen []Version) *Change[T] {
	return &Change[T]{Value: value, Replaces: append([]Version{}, seen...)}
}

// recordData is what the events that change the fields of a record have in common. A field is
// known by its key in the changes.
type recordData struct {
	ID      string `json:"id"`
	Changes map[string]struct {
		Replaces []Version `json:"replaces"`
	} `json:"changes"`
}

// InTransaction runs an operation whole or not at all: its event, and what results from it.
func InTransaction(ctx context.Context, db *sql.DB, run func(*store.Queries) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	if err := run(store.New(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// InSnapshot reads several things as they were at one moment, while others go on writing.
func InSnapshot(ctx context.Context, db *sql.DB, read func(*store.Queries) error) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()
	return read(store.New(tx))
}

// Record adds something that happened in this PC now. What it does to the other tables is up to
// the caller, in the same transaction.
func Record(ctx context.Context, queries *store.Queries, eventType string, data any) (Event, error) {
	encoded, err := json.Marshal(data)
	if err != nil {
		return Event{}, fmt.Errorf("encode %s: %w", eventType, err)
	}
	run, err := queries.GetCurrentRun(ctx)
	if err != nil {
		return Event{}, fmt.Errorf("read the current run: %w", err)
	}
	event := Event{
		Version:    Version{RunID: run.ID, Number: run.LastNumber + 1},
		Type:       eventType,
		Data:       string(encoded),
		OccurredAt: time.Now().UnixMilli(),
	}
	if err := Add(ctx, queries, event); err != nil {
		return Event{}, err
	}
	return event, ReplaceVersions(ctx, queries, event)
}

// Add saves an event, of this PC or of another one. Then it has to be applied.
func Add(ctx context.Context, queries *store.Queries, event Event) error {
	err := queries.CreateEvent(ctx, store.CreateEventParams{
		RunID: event.RunID, Number: event.Number, Type: event.Type, Data: event.Data, OccurredAt: event.OccurredAt,
	})
	if err != nil {
		return fmt.Errorf("save the event %s: %w", event.Type, err)
	}
	return nil
}

// ReplaceVersions is what applying any event starts with. If its data has the shape of recordData, as when it changes a
// product, it becomes the version of each field that it changes.
func ReplaceVersions(ctx context.Context, queries *store.Queries, event Event) error {
	var data recordData
	if err := event.Decode(&data); err != nil {
		return err
	}
	for field, change := range data.Changes {
		for _, replaced := range change.Replaces {
			if err := replaceVersion(ctx, queries, field, replaced); err != nil {
				return fmt.Errorf("replace a version of %s: %w", field, err)
			}
		}
		count, err := queries.DeleteReplacedVersion(ctx, store.DeleteReplacedVersionParams{RunID: event.RunID, Number: event.Number, Field: field})
		if err != nil {
			return fmt.Errorf("find whether the version of %s was replaced: %w", field, err)
		}
		if count > 0 {
			continue
		}
		err = queries.CreateFieldVersion(ctx, store.CreateFieldVersionParams{
			RecordID: data.ID, Field: field, RunID: event.RunID, Number: event.Number,
		})
		if err != nil {
			return fmt.Errorf("save the version of %s: %w", field, err)
		}
	}
	return nil
}

func replaceVersion(ctx context.Context, queries *store.Queries, field string, replaced Version) error {
	count, err := queries.DeleteFieldVersion(ctx, store.DeleteFieldVersionParams{Field: field, RunID: replaced.RunID, Number: replaced.Number})
	if err != nil || count > 0 {
		return err
	}
	// Somebody else replaced it too, or its event is still to come.
	isApplied, err := replaced.IsApplied(ctx, queries)
	if err != nil || isApplied {
		return err
	}
	return queries.SaveReplacedVersion(ctx, store.SaveReplacedVersionParams{RunID: replaced.RunID, Number: replaced.Number, Field: field})
}
