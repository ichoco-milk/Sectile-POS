package variables

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"pos/internal/conflicts"
	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
)

// Conflict is something that somebody has to decide, because several PCs did it without seeing each other: which of
// the things that they said about a variable is right or, if there are two with the same name, whether they are the
// same one.
type Conflict struct {
	// Variables are as they are until somebody decides.
	Variables []Variable
	// Revision is what Settle and Join ask for, to know what the user was seeing.
	Revision string
	// Sides are at least two. If there are two variables, they are of them, in the same order.
	Sides []conflicts.Side[Said]
}

// Said is what a side can say about a variable.
type Said struct {
	Name *conflicts.Option[string]
	// Definition has no version if there are two variables. Then it is Join that is told which one stays.
	Definition *conflicts.Option[Definition]
	IsDeleted  *conflicts.Option[bool]
}

// ListConflicts returns those that there are, by name.
func ListConflicts(ctx context.Context, db *sql.DB) ([]Conflict, error) {
	var list []Conflict
	// Otherwise a variable could be joined in between.
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		var err error
		list, err = listConflicts(ctx, queries)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the conflicts of the variables: %w", err)
	}
	return list, nil
}

func listConflicts(ctx context.Context, queries *store.Queries) ([]Conflict, error) {
	candidates, err := listCandidates(ctx, queries)
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	set, err := Load(ctx, queries)
	if err != nil {
		return nil, err
	}
	devices, err := conflicts.ReadDevices(ctx, queries)
	if err != nil {
		return nil, err
	}
	all, err := set.list(ctx, queries)
	if err != nil {
		return nil, err
	}

	var list []Conflict
	for _, rows := range candidates {
		comparison := conflicts.Compare[Said](devices)
		if len(rows) == 1 {
			err = set.compareVersions(ctx, queries, comparison, rows[0])
		} else {
			err = set.compareVariables(ctx, queries, comparison, rows)
		}
		if err != nil {
			return nil, fmt.Errorf("compare what was said of %s: %w", rows[0].ID, err)
		}
		sides := comparison.Sides()
		if len(sides) == 0 {
			continue
		}
		conflict := Conflict{Sides: sides}
		seen := make(events.Versions)
		for _, row := range rows {
			versions, err := events.ReadVersions(ctx, queries, row.ID)
			if err != nil {
				return nil, err
			}
			for field, list := range versions[row.ID] {
				seen[field] = append(seen[field], list...)
			}
			i := slices.IndexFunc(all, func(variable Variable) bool { return variable.ID == row.ID })
			conflict.Variables = append(conflict.Variables, all[i])
		}
		if conflict.Revision, err = encodeRevision(seen); err != nil {
			return nil, err
		}
		list = append(list, conflict)
	}
	return list, nil
}

// listCandidates returns the variables that have the same name, two by two, and those of which something was said more
// than once. Each variable is there once, because what comes next depends on what is decided first.
func listCandidates(ctx context.Context, queries *store.Queries) ([][]store.Variable, error) {
	rows, err := queries.ListVariables(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the variables: %w", err)
	}
	rows = slices.DeleteFunc(rows, func(row store.Variable) bool { return row.DeletedAt != nil })
	slices.SortFunc(rows, func(a, b store.Variable) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID, b.ID))
	})
	disputed, err := queries.ListDisputedVariables(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the variables of which something was said more than once: %w", err)
	}
	var candidates [][]store.Variable
	for i := 0; i < len(rows); i++ {
		if i+1 < len(rows) && rows[i].Name == rows[i+1].Name {
			candidates = append(candidates, rows[i:i+2])
			i++
		} else if slices.ContainsFunc(disputed, func(row store.Variable) bool { return row.ID == rows[i].ID }) {
			candidates = append(candidates, rows[i:i+1])
		}
	}
	return candidates, nil
}

// compareVersions has a side for each PC that said something else of a variable.
func (s Set) compareVersions(
	ctx context.Context, queries *store.Queries, comparison *conflicts.Comparison[Said], row store.Variable,
) error {
	said, err := events.ReadFields(ctx, queries, row.ID)
	if err != nil {
		return err
	}
	names, err := events.Values[string](said, "name")
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, names, conflicts.IsSame, func(s *Said) **conflicts.Option[string] { return &s.Name })
	stored, err := events.Values[storedDefinition](said, "definition")
	if err != nil {
		return err
	}
	definitions := events.Convert(stored, func(value events.Value[storedDefinition]) Definition { return s.describe(value.Value) })
	conflicts.AddOptions(comparison, definitions, conflicts.IsSame, func(s *Said) **conflicts.Option[Definition] { return &s.Definition })
	deletions, err := said.Disagreement()
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, deletions, conflicts.IsSame, func(s *Said) **conflicts.Option[bool] { return &s.IsDeleted })
	for side := range comparison.All() {
		if side.IsDeleted != nil {
			// The clock does not decide it.
			side.IsDeleted.IsDefault = !side.IsDeleted.Value
		}
	}
	return nil
}

// compareVariables has a side for each variable.
func (s Set) compareVariables(
	ctx context.Context, queries *store.Queries, comparison *conflicts.Comparison[Said], rows []store.Variable,
) error {
	first, second := s.definitionOf(rows[0].ID), s.definitionOf(rows[1].ID)
	for _, row := range rows {
		said, err := events.ReadFields(ctx, queries, row.ID)
		if err != nil {
			return err
		}
		side := comparison.AddRecord([]string{row.ID}, said)
		if first != second {
			side.Said.Definition = &conflicts.Option[Definition]{Value: s.definitionOf(row.ID)}
		}
	}
	return nil
}

func (s Set) describe(stored storedDefinition) Definition {
	// The formula was checked when its event arrived.
	value, _ := formula.Decode(stored.Formula)
	return Definition{Formula: s.Text(value), IsTax: stored.IsTax}
}
