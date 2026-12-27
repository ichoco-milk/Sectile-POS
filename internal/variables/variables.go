// Package variables manages the named pieces that the formulas of prices share.
package variables

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
)

const (
	// MaxCount keeps the list short enough to be returned whole.
	MaxCount     = 500
	maxNameChars = 50
)

// A formula that is wrong is reported as a *formula.Error.
var (
	ErrInvalidName = errors.New("the name must be a single word of up to 50 letters, digits and _")
	ErrNameTaken   = errors.New("another variable has that name")
	ErrNotFound    = errors.New("the variable does not exist")
	// ErrInvalidRevision means that a revision is not one of those of List.
	ErrInvalidRevision = errors.New("the revision cannot be read")
	ErrTooMany         = fmt.Errorf("there are already %d variables", MaxCount)
)

type Variable struct {
	ID   string
	Name string
	Definition
	// ProductCount is how many products use it, themselves or through other variables.
	ProductCount int64
	// Revision is what Update asks for, to know what the user was seeing.
	Revision string
}

// Definition is what a variable stands for.
type Definition struct {
	// Formula is as the user writes it, with the names of other variables.
	Formula string
	// IsTax tells whether it is part of the price but not of what the shop earns.
	IsTax bool
}

// Details are what the user decides about a variable. What they left as it was is nil.
type Details struct {
	// Name is kept in capitals, however it is written.
	Name       *string
	Definition *Definition
}

// List returns every variable, by name.
func List(ctx context.Context, db *sql.DB) ([]Variable, error) {
	queries := store.New(db)
	set, err := Load(ctx, queries)
	if err != nil {
		return nil, err
	}
	return set.list(ctx, queries)
}

func (s Set) list(ctx context.Context, queries *store.Queries) ([]Variable, error) {
	counts, err := s.CountProducts(ctx, queries)
	if err != nil {
		return nil, err
	}
	versions, err := events.ReadVersions(ctx, queries, slices.Collect(maps.Values(s.ids))...)
	if err != nil {
		return nil, err
	}
	list := make([]Variable, 0, len(s.ids))
	for name, id := range s.ids {
		revision, err := encodeRevision(versions[id])
		if err != nil {
			return nil, err
		}
		list = append(list, Variable{
			ID: id, Name: name, Definition: s.definitionOf(id), ProductCount: counts[id], Revision: revision,
		})
	}
	slices.SortFunc(list, func(a, b Variable) int {
		return strings.Compare(a.Name, b.Name)
	})
	return list, nil
}

func (s Set) definitionOf(id string) Definition {
	return Definition{Formula: s.Text(s.formulas[id]), IsTax: s.taxes[id]}
}

// CountProducts returns how many products use each variable, themselves or through others, by its ID.
func (s Set) CountProducts(ctx context.Context, queries *store.Queries) (map[string]int64, error) {
	rows, err := queries.CountProductsByFormula(ctx)
	if err != nil {
		return nil, fmt.Errorf("count products by formula: %w", err)
	}
	counts := make(map[string]int64, len(s.formulas))
	for _, row := range rows {
		value, err := formula.Decode(*row.Formula)
		if err != nil {
			return nil, fmt.Errorf("count products by formula: %w", err)
		}
		reached := make(map[string]bool)
		s.reach(value, reached)
		for id := range reached {
			counts[id] += row.ProductCount
		}
	}
	return counts, nil
}

// reach marks the variables that a formula uses, itself or through others.
func (s Set) reach(value formula.Formula, reached map[string]bool) {
	for _, id := range value.VariableIDs() {
		if id = s.currentID(id); !reached[id] {
			reached[id] = true
			s.reach(s.formulas[id], reached)
		}
	}
}

// Create returns the ID of the new variable.
func Create(ctx context.Context, db *sql.DB, details Details) (string, error) {
	// What is missing is wrong, as if the user had left it empty.
	details.Name = cmp.Or(details.Name, new(""))
	details.Definition = cmp.Or(details.Definition, &Definition{})
	id := uuid.NewString()
	err := inTransaction(ctx, db, func(queries *store.Queries, set Set) error {
		if len(set.ids) >= MaxCount {
			return ErrTooMany
		}
		return save(ctx, queries, set, store.Variable{ID: id}, nil, details)
	})
	if err != nil {
		return "", fmt.Errorf("create variable: %w", err)
	}
	return id, nil
}

// Update changes a variable, and with it the prices of the products that use it. The revision is that of
// the variable that the user was seeing. It is empty to change what there is now.
func Update(ctx context.Context, db *sql.DB, id, revision string, details Details) error {
	err := inTransaction(ctx, db, func(queries *store.Queries, set Set) error {
		current, err := find(ctx, queries, id)
		if err != nil {
			return err
		}
		versions, err := events.ReadVersions(ctx, queries, id)
		if err != nil {
			return err
		}
		seen := versions[id]
		if revision != "" {
			if seen, err = decodeRevision(ctx, queries, revision); err != nil {
				return err
			}
		}
		return save(ctx, queries, set, current, seen, details)
	})
	if err != nil {
		return fmt.Errorf("update variable %s: %w", id, err)
	}
	return nil
}

// find returns ErrNotFound for a deleted variable, as if it did not exist.
func find(ctx context.Context, queries *store.Queries, id string) (store.Variable, error) {
	row, err := queries.GetVariable(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && row.DeletedAt != nil {
		return store.Variable{}, ErrNotFound
	}
	if err != nil {
		return store.Variable{}, fmt.Errorf("read variable %s: %w", id, err)
	}
	return row, nil
}

func encodeRevision(seen events.Versions) (string, error) {
	text, err := json.Marshal(seen)
	if err != nil {
		return "", fmt.Errorf("encode the revision: %w", err)
	}
	return string(text), nil
}

func decodeRevision(ctx context.Context, queries *store.Queries, text string) (events.Versions, error) {
	var seen events.Versions
	if err := json.Unmarshal([]byte(text), &seen); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRevision, err)
	}
	return seen.Known(ctx, queries)
}

// save checks what the user wants, and records only what is different from the current
// variable. The versions are those that the user was seeing.
func save(ctx context.Context, queries *store.Queries, set Set, current store.Variable, seen events.Versions, details Details) error {
	var changed changes
	if details.Name != nil {
		name, err := set.checkName(current.ID, *details.Name)
		if err != nil {
			return err
		}
		// It may be shown with a number, because another one has the same. Then the user can leave it so.
		if name != current.Name {
			changed.Name = events.NewChange(name, seen["name"])
		}
	}
	if details.Definition != nil {
		value, err := set.ParseVariable(current.ID, details.Definition.Formula)
		if err != nil {
			return err
		}
		wanted := storedDefinition{Formula: value.Encode(), IsTax: details.Definition.IsTax}
		if wanted != (storedDefinition{Formula: current.Formula, IsTax: current.IsTax}) {
			changed.Definition = events.NewChange(wanted, seen["definition"])
		}
	}
	if changed == (changes{}) {
		return nil
	}
	return record(ctx, queries, change{ID: current.ID, Changes: changed})
}

// checkName returns the name as it is kept.
func (s Set) checkName(id, name string) (string, error) {
	name = strings.ToUpper(strings.TrimSpace(name))
	if !formula.IsName(name) || utf8.RuneCountInString(name) > maxNameChars {
		return "", ErrInvalidName
	}
	if other, taken := s.idOf(name); taken && other != id {
		return "", ErrNameTaken
	}
	return name, nil
}

// Delete deletes a variable. Whatever used it goes on with its value, so no price changes.
// Deleting one that is already gone succeeds.
func Delete(ctx context.Context, db *sql.DB, id string) error {
	err := inTransaction(ctx, db, func(queries *store.Queries, set Set) error {
		if _, exists := set.names[id]; !exists {
			return nil
		}
		versions, err := events.ReadVersions(ctx, queries, id)
		if err != nil {
			return err
		}
		return record(ctx, queries, change{ID: id, Changes: changes{Deleted: events.NewDeletion(true, versions[id])}})
	})
	if err != nil {
		return fmt.Errorf("delete variable %s: %w", id, err)
	}
	return nil
}

// inTransaction loads the variables in the same transaction, so that those that it checks
// against are still the same when it writes.
func inTransaction(ctx context.Context, db *sql.DB, run func(*store.Queries, Set) error) error {
	return events.InTransaction(ctx, db, func(queries *store.Queries) error {
		set, err := Load(ctx, queries)
		if err != nil {
			return err
		}
		return run(queries, set)
	})
}
