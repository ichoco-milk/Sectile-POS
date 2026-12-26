// Package merge puts together the data of two PCs that loaded their products on their own. It works in a copy, so that
// the user sees how it will be before anything changes.
package merge

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"path/filepath"

	"pos/internal/barcodes"
	"pos/internal/conflicts"
	"pos/internal/database"
	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/products"
	"pos/internal/replication"
	"pos/internal/store"
	"pos/internal/variables"
)

// Answer is which of the two PCs is right about all the products that are in both.
type Answer string

const (
	// Here is this PC, and There is the other one.
	Here  Answer = "here"
	There Answer = "there"
	// Neither adds the units of both, and leaves what else is different to be reviewed one by one.
	Neither Answer = "neither"
)

// ErrInvalid means that an answer is not one of those.
var ErrInvalid = errors.New("the answer is not one of those that there are")

// Choices are what the user decides about the products that are in both PCs.
type Choices struct {
	// Units is about how many there are.
	Units Answer
	// Details is about the name, the barcode, the price and the photo, if they are different.
	Details Answer
}

// Summary is how the data of both PCs are together.
type Summary struct {
	// Variables have to be settled first, because the prices depend on them.
	Variables []variables.Conflict
	// OnlyHere and OnlyThere are how many products are in one of the PCs.
	OnlyHere, OnlyThere int
	// Same are how many are in both with the same name, barcode and price, and Different those that have another one.
	Same, Different int
	// Doubtful are how many may be two products, because they have different names, and the same barcode is only one that
	// each PC made up.
	Doubtful int
	// HasUnitsInBoth tells whether there are units in both PCs of some of the ones that can be joined.
	HasUnitsInBoth bool
}

// fileName is that of the copy, which is beside the database.
const fileName = "merging.db"

// Merge is a copy of the data of this PC, to which those of the other one are added.
type Merge struct {
	path string
	db   *sql.DB
	// from is the database of this PC.
	from *sql.DB
	// position is that of the last event that was copied.
	position int64
	// own are the products that this PC had.
	own map[string]bool
}

// Start copies the data of this PC. The caller must call Discard.
func Start(ctx context.Context, connection *database.Connection) (*Merge, error) {
	db, err := connection.Get(ctx)
	if err != nil {
		return nil, err
	}
	m := &Merge{path: pathIn(connection), from: db, own: make(map[string]bool)}
	if m.position, err = store.New(db).GetLastPosition(ctx); err != nil {
		return nil, fmt.Errorf("read the last position: %w", err)
	}
	if err := Clean(connection); err != nil {
		return nil, err
	}
	if err := database.Copy(ctx, db, m.path); err != nil {
		return nil, fmt.Errorf("copy the data to merge them: %w", err)
	}
	if m.db, err = connection.OpenBeside(ctx, fileName); err != nil {
		return nil, errors.Join(err, Clean(connection))
	}
	ids, err := store.New(m.db).ListProductIDs(ctx)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("list the products of this PC: %w", err), m.Discard())
	}
	for _, id := range ids {
		m.own[id] = true
	}
	if err := variables.StateStart(ctx, m.db); err != nil {
		return nil, errors.Join(err, m.Discard())
	}
	return m, nil
}

func pathIn(connection *database.Connection) string {
	return filepath.Join(connection.Folder(), fileName)
}

// Clean deletes the copy that is left if the app was closed in the middle.
func Clean(connection *database.Connection) error {
	if err := database.Remove(pathIn(connection)); err != nil {
		return fmt.Errorf("delete the copy of a merge: %w", err)
	}
	return nil
}

// Discard deletes the copy, unless it is already in use.
func (m *Merge) Discard() error {
	return errors.Join(m.db.Close(), database.Remove(m.path))
}

// Database returns the copy, for what the user decides there. It belongs to the Merge.
func (m *Merge) Database() *sql.DB { return m.db }

// Add adds events of the other PC.
func (m *Merge) Add(ctx context.Context, batch replication.Batch) error {
	_, err := replication.Receive(ctx, m.db, batch)
	return err
}

// Compare returns how the data are together, once all those of the other PC were added. The variables that stand for the
// same in both PCs become one, because only then the prices that use them are the same.
func (m *Merge) Compare(ctx context.Context) (Summary, error) {
	var summary Summary
	var err error
	if summary.Variables, err = m.joinSameVariables(ctx); err != nil {
		return Summary{}, err
	}
	ids, err := store.New(m.db).ListProductIDs(ctx)
	if err != nil {
		return Summary{}, fmt.Errorf("list the products of both PCs: %w", err)
	}
	for _, id := range ids {
		if m.own[id] {
			summary.OnlyHere++
		} else {
			summary.OnlyThere++
		}
	}
	pairs, err := m.listPairs(ctx)
	if err != nil {
		return Summary{}, err
	}
	for _, pair := range pairs {
		summary.OnlyHere--
		summary.OnlyThere--
		switch pair.likeness {
		case same:
			summary.Same++
		case different:
			summary.Different++
		case doubtful:
			summary.Doubtful++
			continue
		}
		if pair.said(Here).Quantity != nil {
			summary.HasUnitsInBoth = true
		}
	}
	return summary, nil
}

// joinSameVariables returns the conflicts that are left.
func (m *Merge) joinSameVariables(ctx context.Context) ([]variables.Conflict, error) {
	for {
		list, err := variables.ListConflicts(ctx, m.db)
		if err != nil {
			return nil, err
		}
		hasJoined := false
		for _, conflict := range list {
			if len(conflict.Variables) == 1 || conflict.Sides[0].Said.Definition != nil {
				continue
			}
			err := variables.Join(ctx, m.db, conflict.Variables[0].ID, conflict.Variables[1].ID, conflict.Revision)
			var formulaErr *formula.Error
			if errors.As(err, &formulaErr) {
				// The user will see what is wrong when they try to do the same.
				continue
			}
			if err != nil {
				return nil, err
			}
			hasJoined = true
		}
		// Those that use the ones that were joined may be the same now.
		if !hasJoined {
			return list, nil
		}
	}
}

// likeness is how much two products are alike.
type likeness int

const (
	same likeness = iota
	different
	doubtful
)

// pair is a product of this PC that may be one of the other PC.
type pair struct {
	conflict products.Conflict
	// here is the place of the one of this PC.
	here int
	likeness
}

// listPairs has each product only once. If one PC has it repeated, the rest is reviewed later.
func (m *Merge) listPairs(ctx context.Context) ([]pair, error) {
	list, _, err := products.ListConflicts(ctx, m.db, math.MaxInt)
	if err != nil {
		return nil, err
	}
	var pairs []pair
	for _, conflict := range list {
		if len(conflict.Products) == 1 || m.own[conflict.Products[0].ID] == m.own[conflict.Products[1].ID] {
			continue
		}
		found := pair{conflict: conflict, likeness: compare(conflict)}
		if !m.own[conflict.Products[0].ID] {
			found.here = 1
		}
		pairs = append(pairs, found)
	}
	return pairs, nil
}

func compare(conflict products.Conflict) likeness {
	first, second := conflict.Products[0], conflict.Products[1]
	hasOtherName, hasOtherPrice := false, false
	for _, side := range conflict.Sides {
		hasOtherName = hasOtherName || side.Said.Name != nil
		hasOtherPrice = hasOtherPrice || side.Said.Price != nil
	}
	switch {
	case hasOtherName && !barcodes.IsGlobal(first.Barcode):
		return doubtful
	case hasOtherName || hasOtherPrice || first.Barcode != second.Barcode:
		return different
	default:
		return same
	}
}

// said returns what the PC of an answer says, which is nothing for Neither.
func (p pair) said(answer Answer) products.Said {
	switch answer {
	case Here:
		return p.conflict.Sides[p.here].Said
	case There:
		return p.conflict.Sides[1-p.here].Said
	default:
		return products.Said{}
	}
}

func (p pair) choose(choices Choices) products.Choices {
	details := p.said(choices.Details)
	chosen := products.Choices{
		Name:    versionOf(details.Name),
		Barcode: versionOf(details.Barcode),
		Price:   versionOf(details.Price),
		Image:   versionOf(details.Image),
	}
	if units := p.said(choices.Units).Quantity; units != nil {
		chosen.Quantity = &units.Value
	}
	return chosen
}

func versionOf[T any](option *conflicts.Option[T]) *events.Version {
	if option == nil {
		return nil
	}
	return &option.Version
}

// Join makes one of each product that is in both PCs, as far as the choices settle it. It returns how many things are
// left to be reviewed.
func (m *Merge) Join(ctx context.Context, choices Choices) (int, error) {
	for _, answer := range []Answer{choices.Units, choices.Details} {
		if answer != Here && answer != There && answer != Neither {
			return 0, fmt.Errorf("%w: %q", ErrInvalid, answer)
		}
	}
	pairs, err := m.listPairs(ctx)
	if err != nil {
		return 0, err
	}
	for _, pair := range pairs {
		if pair.likeness == doubtful || pair.likeness == different && choices.Details == Neither {
			continue
		}
		first, second := pair.conflict.Products[0], pair.conflict.Products[1]
		if err := products.Join(ctx, m.db, first.ID, second.ID, pair.conflict.Revision, pair.choose(choices)); err != nil {
			return 0, err
		}
	}

	aboutVariables, err := variables.ListConflicts(ctx, m.db)
	if err != nil {
		return 0, err
	}
	aboutProducts, _, err := products.ListConflicts(ctx, m.db, math.MaxInt)
	return len(aboutVariables) + len(aboutProducts), err
}

// Use puts the copy in the place of the data of this PC, which stay in the folder of backups.
func (m *Merge) Use(ctx context.Context, connection *database.Connection) error {
	_, err := connection.Replace(ctx, fileName, m.from, func(ctx context.Context, path string) error {
		if err := m.catchUp(ctx, path); err != nil {
			return fmt.Errorf("add what happened during the merge: %w", err)
		}
		return m.db.Close()
	})
	return err
}

// catchUp adds what this PC did since the copy was made, or got from others of its network.
func (m *Merge) catchUp(ctx context.Context, path string) error {
	db, err := database.Read(path)
	if err != nil {
		return err
	}
	_, err = replication.Copy(ctx, db, m.db, m.position)
	return errors.Join(err, db.Close())
}
