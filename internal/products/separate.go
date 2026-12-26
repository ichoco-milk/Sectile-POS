package products

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"pos/internal/conflicts"
	"pos/internal/events"
	"pos/internal/store"
)

// Separation is a way to make two products again of those that somebody joined, because they are not the same one.
type Separation struct {
	// RecordID is what Separate asks for.
	RecordID string
	// Kept is how the product is left. It has all the units until somebody counts those of each one.
	Kept Product
	// Separated is the one that goes out of it, as it was before it was joined. It has no ID yet.
	Separated Product
}

// ListSeparations returns the ways to separate a product, with the most likely one first, and the revision that Separate
// asks for. There are none if it was never joined, or if somebody already separated it.
func ListSeparations(ctx context.Context, db *sql.DB, id string) (list []Separation, revision string, err error) {
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		product, err := findProduct(ctx, queries, id)
		if err != nil {
			return err
		}
		seen, err := readRevision(ctx, queries, product.ID)
		if err != nil {
			return err
		}
		if revision, err = seen.encode(); err != nil {
			return err
		}
		separations, err := readSeparations(ctx, queries, product)
		if err != nil {
			return err
		}
		rows := make([]store.Product, 0, 2*len(separations))
		for _, separation := range separations {
			rows = append(rows, separation.kept, separation.separated)
		}
		described, err := newProducts(ctx, queries, rows)
		if err != nil {
			return err
		}
		for i, separation := range separations {
			list = append(list, Separation{RecordID: separation.recordID, Kept: described[2*i], Separated: described[2*i+1]})
		}
		return nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("list how to separate product %s: %w", id, err)
	}
	return list, revision, nil
}

// CanSeparate tells whether ListSeparations may return any.
func CanSeparate(ctx context.Context, db *sql.DB, id string) (bool, error) {
	records, err := store.New(db).ListSeparableRecords(ctx, id)
	if err != nil {
		return false, fmt.Errorf("list what %s was joined with: %w", id, err)
	}
	return len(records) > 1, nil
}

// SeparationChoice is what the user decided about a product to separate.
type SeparationChoice struct {
	// RecordID is that of the Separation.
	RecordID string
	// These are how many units there are of each one.
	Kept, Separated int64
}

// Separate makes two products of one, as a Separation says. The one that goes out of it is a new product, whose ID it
// returns: what another PC still says about the old ID is about the one that stays. It returns conflicts.ErrSettled if
// somebody already separated them.
func Separate(ctx context.Context, db *sql.DB, id, revision string, choice SeparationChoice) (string, error) {
	newID := uuid.NewString()
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		product, err := findProduct(ctx, queries, id)
		if err != nil {
			return err
		}
		seen, err := decodeRevision(ctx, queries, revision)
		if err != nil {
			return err
		}
		separations, err := readSeparations(ctx, queries, product)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(separations, func(separation separation) bool { return separation.recordID == choice.RecordID })
		if i < 0 {
			return fmt.Errorf("%w: %s is not a part of it", conflicts.ErrSettled, choice.RecordID)
		}
		return separateProducts(ctx, queries, product, newID, separations[i], seen, choice)
	})
	if err != nil {
		return "", fmt.Errorf("separate product %s: %w", id, err)
	}
	return newID, nil
}

func separateProducts(
	ctx context.Context, queries *store.Queries, product store.Product, newID string, wanted separation, seen revision, choice SeparationChoice,
) error {
	// Another PC may get these events one by one. This one goes first, so that nobody is asked whether they are the same.
	event := separate{ID: product.ID, RecordID: wanted.recordID, NewID: newID}
	recorded, err := events.Record(ctx, queries, SeparateType, event)
	if err != nil {
		return err
	}
	if err := applySeparate(ctx, queries, recorded, event); err != nil {
		return err
	}

	createdAt, err := nextCreation(ctx, queries)
	if err != nil {
		return err
	}
	created := change{ID: newID, CreatedAt: createdAt, Changes: difference(store.Product{}, wanted.separated, nil)}
	if err := created.setQuantity(store.Product{}, true, &QuantityChange{QuantityCount, choice.Separated}, revision{}); err != nil {
		return err
	}
	if err := record(ctx, queries, created); err != nil {
		return err
	}

	changed := change{ID: product.ID, Changes: difference(product, wanted.kept, seen.Versions)}
	if err := changed.setQuantity(product, false, &QuantityChange{QuantityCount, choice.Kept}, seen); err != nil {
		return err
	}
	return record(ctx, queries, changed)
}

// separation is a Separation as it goes to the database.
type separation struct {
	recordID        string
	kept, separated store.Product
}

func readSeparations(ctx context.Context, queries *store.Queries, product store.Product) ([]separation, error) {
	records, err := queries.ListSeparableRecords(ctx, product.ID)
	if err != nil {
		return nil, fmt.Errorf("list what %s was joined with: %w", product.ID, err)
	}
	if len(records) < 2 {
		return nil, nil
	}
	rows, err := queries.ListProductEvents(ctx, product.ID)
	if err != nil {
		return nil, fmt.Errorf("read what was said of %s before it was joined: %w", product.ID, err)
	}
	joined, err := readJoined(rows)
	if err != nil {
		return nil, err
	}
	var separations []separation
	// The last one that was joined goes first: if nothing else tells, it is the most likely mistake.
	for _, record := range slices.Backward(joined) {
		// A damaged database may have lost the event that created one of them.
		if !slices.Contains(records, record.id) || record.said.Name == nil || record.other.Name == nil {
			continue
		}
		separated, kept := record.separate(product)
		separations = append(separations, separation{record.id, kept, separated})
	}
	// The one that goes out is the one with less of what the product has now.
	slices.SortStableFunc(separations, func(a, b separation) int {
		return cmp.Compare(differences(product, a.kept), differences(product, b.kept))
	})
	return separations, nil
}

// joinedRecord is a product until somebody joined it with another one.
type joinedRecord struct {
	id string
	// said is what was said of it, and other what was said of the one that it was joined with.
	said, other changes
}

// readJoined returns the products that were joined, in that order, from all that was said of them.
func readJoined(rows []store.Event) ([]joinedRecord, error) {
	// group are those that are already one.
	type group struct {
		ids  []string
		said changes
	}
	groups := make(map[string]*group)
	groupOf := func(id string) *group {
		if groups[id] == nil {
			groups[id] = &group{ids: []string{id}}
		}
		return groups[id]
	}
	var joined []joinedRecord
	for _, row := range rows {
		// It has the fields of a change too.
		var data join
		if err := json.Unmarshal([]byte(row.Data), &data); err != nil {
			return nil, fmt.Errorf("read an event of %s: %w", row.Type, err)
		}
		product := groupOf(data.ID)
		if other := product; row.Type == JoinType {
			other = groupOf(data.OtherID)
			if other != product {
				for _, pair := range [][2]*group{{product, other}, {other, product}} {
					if len(pair[0].ids) == 1 {
						joined = append(joined, joinedRecord{pair[0].ids[0], pair[0].said, pair[1].said})
					}
				}
				product.said = product.said.then(other.said)
				product.ids = append(product.ids, other.ids...)
				for _, id := range other.ids {
					groups[id] = product
				}
			}
		}
		product.said = product.said.then(data.Changes)
	}
	return joined, nil
}

// then returns all that was said, after saying something else.
func (c changes) then(said changes) changes {
	return changes{
		Name:    cmp.Or(said.Name, c.Name),
		Barcode: cmp.Or(said.Barcode, c.Barcode),
		Price:   cmp.Or(said.Price, c.Price),
		Image:   cmp.Or(said.Image, c.Image),
		Count:   cmp.Or(said.Count, c.Count),
		Deleted: cmp.Or(said.Deleted, c.Deleted),
	}
}

// separate returns the product as it was, and the one that it is a part of without it: what came from this one is again as
// the other one said.
func (r joinedRecord) separate(product store.Product) (separated, kept store.Product) {
	var other store.Product
	r.said.apply(&separated)
	r.other.apply(&other)
	kept = product
	if product.Name == separated.Name {
		kept.Name, kept.SearchName = other.Name, other.SearchName
	}
	if r.said.Barcode != nil && equal(product.Barcode, separated.Barcode) {
		kept.Barcode = other.Barcode
	}
	if r.said.Price != nil && hasSamePrice(product, separated) {
		kept.CostCents, kept.Formula = other.CostCents, other.Formula
	}
	if r.said.Image != nil && equal(product.ImageHash, separated.ImageHash) {
		kept.ImageHash = other.ImageHash
	}
	return separated, kept
}

// differences returns how many fields are not the same in two products.
func differences(a, b store.Product) int {
	count := 0
	for _, isSame := range []bool{a.Name == b.Name, equal(a.Barcode, b.Barcode), hasSamePrice(a, b), equal(a.ImageHash, b.ImageHash)} {
		if !isSame {
			count++
		}
	}
	return count
}

func hasSamePrice(a, b store.Product) bool {
	return equal(a.CostCents, b.CostCents) && equal(a.Formula, b.Formula)
}
