package events

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"pos/internal/store"
)

// Versions are those of each field of a record. They are what somebody was seeing when they changed it.
type Versions map[string][]Version

// ReadVersions returns the current ones of some records, by the ID that was asked for.
func ReadVersions(ctx context.Context, queries *store.Queries, recordIDs ...string) (map[string]Versions, error) {
	list, err := json.Marshal(recordIDs)
	if err != nil {
		return nil, fmt.Errorf("encode the IDs of the records: %w", err)
	}
	rows, err := queries.ListFieldVersions(ctx, string(list))
	if err != nil {
		return nil, fmt.Errorf("read the versions of %s: %w", list, err)
	}
	records := make(map[string]Versions)
	for _, row := range rows {
		if records[row.RecordID] == nil {
			records[row.RecordID] = make(Versions)
		}
		versions := records[row.RecordID]
		versions[row.Field] = append(versions[row.Field], Version{RunID: row.RunID, Number: row.Number})
	}
	return records, nil
}

// Known leaves out those of events that are not in this PC. What a user was seeing can have them, if an old
// copy was restored meanwhile. An event must not replace them: the other PCs would get it before them.
func (v Versions) Known(ctx context.Context, queries *store.Queries) (Versions, error) {
	known := make(Versions, len(v))
	for field, versions := range v {
		for _, version := range versions {
			isHere, err := version.IsHere(ctx, queries)
			if err != nil {
				return nil, err
			}
			if isHere {
				known[field] = append(known[field], version)
			}
		}
	}
	return known, nil
}

// Fields are the current changes of each field of a record, also those of the records that it was joined
// with. A field has more than one if they were made without seeing each other. Those that never changed are
// not there.
//
// They depend only on which events there are, and not on the order in which they arrived. So the PCs
// that have the same events show the same.
type Fields map[string][]fieldChange

type fieldChange struct {
	Version
	recordID   string
	occurredAt int64
	// change is the JSON of a Change.
	change json.RawMessage
}

// compare puts the changes from the first one to the last one by the clock, which may be wrong. It only
// chooses what to show when nobody could see both.
func (c fieldChange) compare(other fieldChange) int {
	return cmp.Or(cmp.Compare(c.occurredAt, other.occurredAt), c.Version.compare(other.Version))
}

// ReadFields returns no fields for a record that has no events.
func ReadFields(ctx context.Context, queries *store.Queries, recordID string) (Fields, error) {
	rows, err := queries.ListFieldChanges(ctx, recordID)
	if err != nil {
		return nil, fmt.Errorf("read the changes of %s: %w", recordID, err)
	}
	fields := make(Fields)
	for _, row := range rows {
		fields[row.Field] = append(fields[row.Field], fieldChange{
			Version: Version{RunID: row.RunID, Number: row.Number}, recordID: row.RecordID, occurredAt: row.OccurredAt,
			change: json.RawMessage(row.Change),
		})
	}
	return fields, nil
}

// Value is one of those that a field has now.
type Value[T any] struct {
	Version
	// RecordID is that of the event. It is another one than that of the fields if they were joined.
	RecordID string
	// OccurredAt is as in Event.
	OccurredAt int64
	Value      T
}

// Values returns what each current change of a field says. The last one is what Decode reads.
func Values[T any](fields Fields, field string) ([]Value[T], error) {
	values := make([]Value[T], 0, len(fields[field]))
	for _, current := range slices.SortedFunc(slices.Values(fields[field]), fieldChange.compare) {
		var change Change[T]
		if err := json.Unmarshal(current.change, &change); err != nil {
			return nil, fmt.Errorf("read a change of %s: %w", field, err)
		}
		values = append(values, Value[T]{
			Version: current.Version, RecordID: current.recordID, OccurredAt: current.occurredAt, Value: change.Value,
		})
	}
	return values, nil
}

// Convert returns the same values as something else.
func Convert[T, V any](values []Value[T], convert func(Value[T]) V) []Value[V] {
	converted := make([]Value[V], len(values))
	for i, value := range values {
		converted[i] = Value[V]{
			Version: value.Version, RecordID: value.RecordID, OccurredAt: value.OccurredAt, Value: convert(value),
		}
	}
	return converted
}

// Decode reads into target the last change of every field, as if a single event had made them all.
func (f Fields) Decode(target any) error {
	last := make(map[string]json.RawMessage, len(f))
	for field, list := range f {
		last[field] = slices.MaxFunc(list, fieldChange.compare).change
	}
	encoded, err := json.Marshal(last)
	if err == nil {
		err = json.Unmarshal(encoded, target)
	}
	if err != nil {
		return fmt.Errorf("read the changes: %w", err)
	}
	return nil
}

// deletedField is the key of a Deletion in the changes of any record.
const deletedField = "deleted"

// Deletion is the change of the field that tells whether a record is deleted.
type Deletion struct {
	Change[bool]
	// Saw are the versions that the other fields had. Without them, as in the first events that there
	// were, it saw everything.
	Saw []Version `json:"saw,omitzero"`
}

// NewDeletion returns the change that deletes a record that has those versions, or restores it.
func NewDeletion(isDeleted bool, seen Versions) *Deletion {
	deletion := &Deletion{Change: *NewChange(isDeleted, seen[deletedField])}
	if !isDeleted {
		return deletion
	}
	deletion.Saw = []Version{}
	for field, versions := range seen {
		if field != deletedField {
			deletion.Saw = append(deletion.Saw, versions...)
		}
	}
	// One event is often the version of several fields.
	slices.SortFunc(deletion.Saw, Version.compare)
	deletion.Saw = slices.Compact(deletion.Saw)
	return deletion
}

// DeletedAt returns when a record was deleted, or nil if it is not. It is not either if somebody
// changed it without knowing that it was being deleted, because that change would be lost.
func (f Fields) DeletedAt() (*int64, error) {
	values, err := Values[bool](f, deletedField)
	if err != nil || len(values) == 0 || !values[len(values)-1].Value {
		return nil, err
	}
	unseen, err := f.unseenByDeletions()
	if err != nil || len(unseen) > 0 {
		return nil, err
	}
	return &values[len(values)-1].OccurredAt, nil
}

// unseenByDeletions returns the changes that were made without knowing that the record was being deleted.
func (f Fields) unseenByDeletions() ([]fieldChange, error) {
	var saw []Version
	for _, change := range f[deletedField] {
		var deletion Deletion
		if err := json.Unmarshal(change.change, &deletion); err != nil {
			return nil, fmt.Errorf("read what a deletion saw: %w", err)
		}
		if deletion.Value && deletion.Saw == nil {
			return nil, nil
		}
		if deletion.Value {
			saw = append(saw, deletion.Saw...)
		}
	}
	var unseen []fieldChange
	for field, list := range f {
		for _, change := range list {
			if field != deletedField && !slices.Contains(saw, change.Version) {
				unseen = append(unseen, change)
			}
		}
	}
	return unseen, nil
}

// Disagreement returns who deleted a record that is still there, with true, and who restored it or changed it
// without knowing, with false. It is empty if nobody did both things.
func (f Fields) Disagreement() ([]Value[bool], error) {
	values, err := Values[bool](f, deletedField)
	if err != nil || !slices.ContainsFunc(values, func(value Value[bool]) bool { return value.Value }) {
		return nil, err
	}
	if deletedAt, err := f.DeletedAt(); err != nil || deletedAt != nil {
		return nil, err
	}
	unseen, err := f.unseenByDeletions()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(unseen, fieldChange.compare)
	for _, change := range unseen {
		// One event is often the version of several fields.
		if last := values[len(values)-1]; last.Version != change.Version {
			values = append(values, Value[bool]{Version: change.Version, RecordID: change.recordID, OccurredAt: change.occurredAt})
		}
	}
	return values, nil
}

// Last returns the last change of all, which has no version if there is none.
func (f Fields) Last() (Version, int64) {
	var last fieldChange
	for _, list := range f {
		for _, change := range list {
			if last.RunID == "" || change.compare(last) > 0 {
				last = change
			}
		}
	}
	return last.Version, last.occurredAt
}

// Unite returns the fields of two records together, as if they had been joined.
func (f Fields) Unite(other Fields) Fields {
	united := make(Fields, len(f))
	for _, fields := range []Fields{f, other} {
		for field, list := range fields {
			united[field] = append(united[field], list...)
		}
	}
	return united
}
