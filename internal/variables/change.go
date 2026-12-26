package variables

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
)

// The types of the events of this package.
const (
	ChangeType = "variable_changed"
	JoinType   = "variables_joined"
)

// Appliers are those of the events of this package.
var Appliers = []events.Applier{events.NewApplier(ChangeType, apply), events.NewApplier(JoinType, applyJoin)}

// change is the event of what an operation did to a variable. What it did not touch is left
// out. Other PCs will read these events, and they are never written again: a field can be
// added, but not renamed nor given another meaning. A migration writes them too.
type change struct {
	ID      string  `json:"id"`
	Changes changes `json:"changes"`
}

type changes struct {
	Name       *events.Change[string]           `json:"name,omitempty"`
	Definition *events.Change[storedDefinition] `json:"definition,omitempty"`
	Deleted    *events.Deletion                 `json:"deleted,omitempty"`
}

// storedDefinition goes together because both parts decide what the variable does to a price.
type storedDefinition struct {
	// Formula is as it is stored.
	Formula string `json:"formula"`
	IsTax   bool   `json:"isTax"`
}

// join is the event that says that two variables are the same one.
type join struct {
	ID      string `json:"id"`
	OtherID string `json:"otherId"`
	// Changes always have what it stands for.
	Changes changes `json:"changes"`
}

// check tells whether a formula can be read. Otherwise no price could be calculated.
func (c changes) check() error {
	if c.Definition == nil {
		return nil
	}
	if _, err := formula.Decode(c.Definition.Value.Formula); err != nil {
		return fmt.Errorf("read the formula: %w", err)
	}
	return nil
}

// record adds the event of a change, and does what it says.
func record(ctx context.Context, queries *store.Queries, changed change) error {
	event, err := events.Record(ctx, queries, ChangeType, changed)
	if err != nil {
		return err
	}
	return apply(ctx, queries, event, changed)
}

func apply(ctx context.Context, queries *store.Queries, _ events.Event, changed change) error {
	if err := changed.Changes.check(); err != nil {
		return err
	}
	// The one that every database starts with has no events until somebody changes it.
	variable, err := queries.GetVariable(ctx, changed.ID)
	if errors.Is(err, sql.ErrNoRows) {
		if changed.Changes.Name == nil || changed.Changes.Definition == nil {
			return events.ErrMissing
		}
		variable = store.Variable{ID: changed.ID}
	} else if err != nil {
		return fmt.Errorf("read what changes: %w", err)
	}
	return remake(ctx, queries, variable)
}

func applyJoin(ctx context.Context, queries *store.Queries, _ events.Event, joined join) error {
	if err := joined.Changes.check(); err != nil {
		return err
	}
	variable, err := queries.GetVariable(ctx, joined.ID)
	if err != nil {
		return fmt.Errorf("read what is joined: %w", err)
	}
	other, err := queries.GetVariable(ctx, joined.OtherID)
	if err != nil {
		return fmt.Errorf("read what it is joined with: %w", err)
	}
	root, err := events.Join(ctx, queries, variable.ID, other.ID)
	if err != nil {
		return err
	}
	if variable.ID != root {
		variable, other = other, variable
	}
	// They already were one if another PC joined them too.
	if other.ID != root {
		if err := queries.DeleteVariable(ctx, other.ID); err != nil {
			return fmt.Errorf("take out %s: %w", other.ID, err)
		}
	}
	return remake(ctx, queries, variable)
}

// remake saves a variable again, with what all its events say.
func remake(ctx context.Context, queries *store.Queries, variable store.Variable) error {
	fields, err := events.ReadFields(ctx, queries, variable.ID)
	if err != nil {
		return err
	}
	var current changes
	if err := fields.Decode(&current); err != nil {
		return err
	}
	if current.Name != nil {
		variable.Name = current.Name.Value
	}
	if current.Definition != nil {
		variable.Formula, variable.IsTax = current.Definition.Value.Formula, current.Definition.Value.IsTax
	}
	if variable.DeletedAt, err = fields.DeletedAt(); err != nil {
		return err
	}
	if err := queries.SaveVariable(ctx, store.SaveVariableParams(variable)); err != nil {
		return fmt.Errorf("save the variable: %w", err)
	}
	return nil
}
