// Package conflicts compares what several PCs said about something without seeing each other, so that somebody
// decides which one is right.
package conflicts

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"

	"pos/internal/events"
	"pos/internal/store"
)

// ErrSettled means that somebody else already decided, so what the user was choosing from is gone.
var ErrSettled = errors.New("somebody else already decided about it")

// Option is one of the things that the user can choose.
type Option[T any] struct {
	Value T
	// Version is what Pick asks for.
	Version events.Version
	// IsDefault tells whether it is what stays if nobody chooses.
	IsDefault bool
}

// Side is what one of the PCs said or, if two records are compared, what one of them has.
type Side[S any] struct {
	// DeviceID is the PC that said the last of it, at SaidAt, which is as in events.Event.
	DeviceID string
	SaidAt   int64
	// Said has an Option for each field. It is nil if nobody says another thing, or if this side does not say any.
	Said S
}

// Comparison puts each thing that was said in the side of who said it. S is what a side can say.
type Comparison[S any] struct {
	// devices are the PCs of each run.
	devices map[string]string
	// records are the ones that are compared, by each of the IDs that they had. It is empty for a single one.
	records map[string]string
	sides   []*Side[S]
	// owners are who each side is of: a PC or, if two records are compared, one of them.
	owners []string
}

// Compare returns a comparison without sides. There will be one for each PC that says something.
func Compare[S any](devices map[string]string) *Comparison[S] {
	return &Comparison[S]{devices: devices, records: make(map[string]string)}
}

// AddRecord makes a side for a record, so that the comparison is between records and not between PCs. The IDs are all
// those that it had, if it was joined with others.
func (c *Comparison[S]) AddRecord(ids []string, fields events.Fields) *Side[S] {
	for _, id := range ids {
		c.records[id] = ids[0]
	}
	last, saidAt := fields.Last()
	return c.add(ids[0], &Side[S]{DeviceID: c.devices[last.RunID], SaidAt: saidAt})
}

func (c *Comparison[S]) add(owner string, side *Side[S]) *Side[S] {
	c.sides, c.owners = append(c.sides, side), append(c.owners, owner)
	return side
}

// All goes through what the sides that there are until now say, to change it.
func (c *Comparison[S]) All() iter.Seq[*S] {
	return func(yield func(*S) bool) {
		for _, side := range c.sides {
			if !yield(&side.Said) {
				return
			}
		}
	}
}

// Sides returns those that say something. Those of the records come first, in the order in which they were added, and
// the rest from the last one that said something.
func (c *Comparison[S]) Sides() []Side[S] {
	sides := make([]Side[S], len(c.sides))
	for i, side := range c.sides {
		sides[i] = *side
	}
	if len(c.records) == 0 {
		slices.SortStableFunc(sides, func(a, b Side[S]) int { return cmp.Compare(b.SaidAt, a.SaidAt) })
	}
	return sides
}

// AddOptions adds the different things that were said of a field, unless there is only one. They come from the first to
// the last one, which is what stays if nobody chooses.
func AddOptions[S, T any](c *Comparison[S], said []events.Value[T], isSame func(a, b T) bool, fieldOf func(*S) **Option[T]) {
	var different []events.Value[T]
	for _, value := range slices.Backward(said) {
		// Of those that say the same, the last one is enough.
		if !slices.ContainsFunc(different, func(other events.Value[T]) bool { return isSame(other.Value, value.Value) }) {
			different = append(different, value)
		}
	}
	if len(different) < 2 {
		return
	}
	for i, value := range different {
		*fieldOf(&sideOf(c, value, fieldOf).Said) = &Option[T]{Value: value.Value, Version: value.Version, IsDefault: i == 0}
	}
}

// IsSame is for AddOptions, when only the very same value is the same.
func IsSame[T comparable](a, b T) bool { return a == b }

// sideOf returns the side for something that was said. An owner has another one if it said two things without knowing,
// which happens in a PC after restoring an old copy.
func sideOf[S, T any](c *Comparison[S], said events.Value[T], fieldOf func(*S) **Option[T]) *Side[S] {
	owner, isRecord := c.records[said.RecordID]
	if !isRecord {
		owner = c.devices[said.RunID]
	}
	for i, side := range c.sides {
		if c.owners[i] == owner && *fieldOf(&side.Said) == nil {
			side.SaidAt = max(side.SaidAt, said.OccurredAt)
			return side
		}
	}
	return c.add(owner, &Side[S]{DeviceID: c.devices[said.RunID], SaidAt: said.OccurredAt})
}

// Pick returns the change that leaves a field with the value of the chosen version, in the place of all those that the
// user was seeing. Without a choice, it is the last one. It returns nil if there was nothing to choose from, and
// ErrSettled if what was chosen is gone.
func Pick[T any](said events.Fields, field string, chosen *events.Version, seen events.Versions) (*events.Change[T], error) {
	if len(seen[field]) < 2 {
		return nil, nil
	}
	values, err := events.Values[T](said, field)
	if err != nil {
		return nil, err
	}
	for _, value := range slices.Backward(values) {
		if chosen != nil && value.Version == *chosen || chosen == nil && slices.Contains(seen[field], value.Version) {
			return events.NewChange(value.Value, seen[field]), nil
		}
	}
	return nil, fmt.Errorf("%w: its %s is another one", ErrSettled, field)
}

// ReadDevices returns the PC of each run, which Compare needs.
func ReadDevices(ctx context.Context, queries *store.Queries) (map[string]string, error) {
	runs, err := queries.ListRunDevices(ctx)
	if err != nil {
		return nil, fmt.Errorf("read which PC each run is of: %w", err)
	}
	devices := make(map[string]string, len(runs))
	for _, run := range runs {
		devices[run.ID] = run.DeviceID
	}
	return devices, nil
}
