package variables

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"pos/internal/conflicts"
	"pos/internal/events"
	"pos/internal/store"
)

// ErrNothingChosen means that the choices do not settle anything.
var ErrNothingChosen = errors.New("nothing was chosen")

// Choices are what the user decided about a Conflict. What they did not have to choose is nil.
type Choices struct {
	// These are the versions of the options.
	Name       *events.Version
	Definition *events.Version
	IsDeleted  *bool
}

// Settle leaves a variable with what the user chose among the things that several PCs said, and with it the prices of
// the products that use it. The revision is that of its Conflict.
func Settle(ctx context.Context, db *sql.DB, id, revision string, choices Choices) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		current, err := find(ctx, queries, id)
		if err != nil {
			return err
		}
		seen, err := decodeRevision(ctx, queries, revision)
		if err != nil {
			return err
		}
		if choices.IsDeleted != nil && *choices.IsDeleted {
			// Any other change would be one that the deletion did not see.
			return record(ctx, queries, change{ID: current.ID, Changes: changes{Deleted: events.NewDeletion(true, seen)}})
		}
		said, err := events.ReadFields(ctx, queries, current.ID)
		if err != nil {
			return err
		}
		var chosen changes
		if chosen.Name, err = conflicts.Pick[string](said, "name", choices.Name, seen); err != nil {
			return err
		}
		if chosen.Definition, err = conflicts.Pick[storedDefinition](said, "definition", choices.Definition, seen); err != nil {
			return err
		}
		if choices.IsDeleted != nil {
			chosen.Deleted = events.NewDeletion(false, seen)
		}
		if chosen == (changes{}) {
			return ErrNothingChosen
		}
		if err := record(ctx, queries, change{ID: current.ID, Changes: chosen}); err != nil {
			return err
		}
		return checkResult(ctx, queries, current.ID)
	})
	if err != nil {
		return fmt.Errorf("settle variable %s: %w", id, err)
	}
	return nil
}

// Join makes two variables one, because they are the same, and leaves what the first one stands for. The revision is that
// of their Conflict.
func Join(ctx context.Context, db *sql.DB, id, otherID, revision string) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		kept, err := find(ctx, queries, id)
		if err != nil {
			return err
		}
		other, err := find(ctx, queries, otherID)
		if err != nil {
			return err
		}
		if kept.ID == other.ID {
			return fmt.Errorf("%w: they were joined", conflicts.ErrSettled)
		}
		seen, err := decodeRevision(ctx, queries, revision)
		if err != nil {
			return err
		}
		return joinVariables(ctx, queries, kept, other, seen)
	})
	if err != nil {
		return fmt.Errorf("join variable %s with %s: %w", id, otherID, err)
	}
	return nil
}

func joinVariables(ctx context.Context, queries *store.Queries, kept, other store.Variable, seen events.Versions) error {
	event := join{ID: kept.ID, OtherID: other.ID, Changes: changes{
		Name:       events.NewChange(kept.Name, seen["name"]),
		Definition: events.NewChange(storedDefinition{Formula: kept.Formula, IsTax: kept.IsTax}, seen["definition"]),
	}}
	if len(seen["deleted"]) > 0 {
		event.Changes.Deleted = events.NewDeletion(false, seen)
	}
	recorded, err := events.Record(ctx, queries, JoinType, event)
	if err != nil {
		return err
	}
	if err := applyJoin(ctx, queries, recorded, event); err != nil {
		return err
	}
	return checkResult(ctx, queries, kept.ID)
}

// StateStart records what the variables that every database starts with stand for in this one, unless somebody already said
// it. So if they stand for something else in a PC that this one will be linked with, somebody has to decide. Otherwise, the
// prices of this one would change on their own.
func StateStart(ctx context.Context, db *sql.DB) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		rows, err := queries.ListVariables(ctx)
		if err != nil {
			return fmt.Errorf("list the variables: %w", err)
		}
		for _, row := range rows {
			versions, err := events.ReadVersions(ctx, queries, row.ID)
			if err != nil {
				return err
			}
			if len(versions[row.ID]["definition"]) > 0 || row.DeletedAt != nil {
				continue
			}
			definition := events.NewChange(storedDefinition{Formula: row.Formula, IsTax: row.IsTax}, nil)
			if err := record(ctx, queries, change{ID: row.ID, Changes: changes{Definition: definition}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("state what the variables stand for: %w", err)
	}
	return nil
}

// checkResult returns a *formula.Error if a variable leads back to itself, which can come out of two changes that were
// right in their PCs.
func checkResult(ctx context.Context, queries *store.Queries, id string) error {
	set, err := Load(ctx, queries)
	if err != nil {
		return err
	}
	id = set.currentID(id)
	_, err = set.expandAs(id, set.formulas[id])
	return err
}
