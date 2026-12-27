package products

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"pos/internal/conflicts"
	"pos/internal/events"
	"pos/internal/store"
	"pos/internal/variables"
)

// Conflict is something that somebody has to decide, because several PCs did it without seeing each other: which of
// the things that they said about a product is right or, if there are two products, whether they are the same one.
type Conflict struct {
	// Products are as they are until somebody decides.
	Products []Product
	// Revision is what Settle and Join ask for, to know what the user was seeing.
	Revision string
	// Sides are at least two. If there are two products, the first ones are of them, in the same order.
	Sides []conflicts.Side[Said]
}

// Said is what a side can say about a product.
type Said struct {
	Name    *conflicts.Option[string]
	Barcode *conflicts.Option[string]
	Price   *conflicts.Option[PriceOption]
	// Image is a hash, which is empty if the image is still to come from another PC.
	Image *conflicts.Option[string]
	// Quantity is how many units there are, if this side is right.
	Quantity  *conflicts.Option[int64]
	IsDeleted *conflicts.Option[bool]
}

// PriceOption is a price, with what it comes from.
type PriceOption struct {
	Price
	// PriceCents is as in Product.
	PriceCents *int64
}

// ListConflicts returns the first ones by the name of their products, up to that many, and whether there are more.
func ListConflicts(ctx context.Context, db *sql.DB, limit int) (list []Conflict, hasMore bool, err error) {
	// Otherwise a product could be joined in between.
	err = events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		var err error
		list, hasMore, err = listConflicts(ctx, queries, limit)
		return err
	})
	if err != nil {
		return nil, false, fmt.Errorf("list the conflicts of the products: %w", err)
	}
	return list, hasMore, nil
}

func listConflicts(ctx context.Context, queries *store.Queries, limit int) (list []Conflict, hasMore bool, err error) {
	set, err := variables.Load(ctx, queries)
	if err != nil {
		return nil, false, err
	}
	devices, err := conflicts.ReadDevices(ctx, queries)
	if err != nil {
		return nil, false, err
	}
	reader := conflictReader{queries: queries, set: set, devices: devices}
	candidates, err := reader.listCandidates(ctx)
	if err != nil {
		return nil, false, err
	}
	slices.SortFunc(candidates, func(a, b []store.Product) int {
		return cmp.Or(strings.Compare(a[0].SearchName, b[0].SearchName), strings.Compare(a[0].ID, b[0].ID))
	})

	for _, rows := range candidates {
		sides, err := reader.compare(ctx, rows)
		if err != nil {
			return nil, false, fmt.Errorf("compare what was said of %s: %w", rows[0].ID, err)
		}
		if len(sides) == 0 {
			continue
		}
		if len(list) == limit {
			return list, true, nil
		}
		conflict, err := reader.describe(ctx, rows, sides)
		if err != nil {
			return nil, false, err
		}
		list = append(list, conflict)
	}
	return list, false, nil
}

type conflictReader struct {
	queries *store.Queries
	set     variables.Set
	// devices are the PCs of each run.
	devices map[string]string
}

// listCandidates returns the products that may be the same one, two by two, and those of which something was said more
// than once. Each product is there once, because what comes next depends on what is decided first.
func (r conflictReader) listCandidates(ctx context.Context) ([][]store.Product, error) {
	var candidates [][]store.Product
	isListed := make(map[string]bool)
	add := func(rows ...store.Product) {
		candidates = append(candidates, rows)
		for _, row := range rows {
			isListed[row.ID] = true
		}
	}

	distinct, err := r.readDistinct(ctx)
	if err != nil {
		return nil, err
	}
	// The rows with the same key come together.
	addPairs := func(rows []store.Product, keyOf func(store.Product) string, mayBeSame func(a, b store.Product) bool) {
		for i, a := range rows {
			for _, b := range rows[i+1:] {
				if isListed[a.ID] || keyOf(a) != keyOf(b) {
					break
				}
				if !isListed[b.ID] && !distinct[[2]string{a.ID, b.ID}] && mayBeSame(a, b) {
					add(a, b)
				}
			}
		}
	}
	rows, err := r.queries.ListProductsWithRepeatedBarcode(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the products with a repeated barcode: %w", err)
	}
	addPairs(rows, func(row store.Product) string { return *row.Barcode }, func(a, b store.Product) bool { return true })
	rows, err = r.queries.ListProductsWithRepeatedName(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the products with a repeated name: %w", err)
	}
	addPairs(rows, func(row store.Product) string { return row.SearchName }, func(a, b store.Product) bool {
		// Whoever repeats a name in one PC does it on purpose.
		return (a.Barcode == nil || b.Barcode == nil) && r.creatorOf(a) != r.creatorOf(b)
	})

	rows, err = r.queries.ListDisputedProducts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the products of which something was said more than once: %w", err)
	}
	for _, row := range rows {
		if !isListed[row.ID] {
			add(row)
		}
	}
	return candidates, nil
}

// readDistinct returns the products that somebody said that are not the same one, in both orders.
func (r conflictReader) readDistinct(ctx context.Context) (map[[2]string]bool, error) {
	rows, err := r.queries.ListDistinctProducts(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the products that are not the same: %w", err)
	}
	distinct := make(map[[2]string]bool, 2*len(rows))
	for _, row := range rows {
		distinct[[2]string{row.ProductID, row.OtherID}] = true
		distinct[[2]string{row.OtherID, row.ProductID}] = true
	}
	return distinct, nil
}

// creatorOf returns the PC where a product was created.
func (r conflictReader) creatorOf(row store.Product) string {
	if row.CreatedIn == nil {
		return ""
	}
	return r.devices[*row.CreatedIn]
}

// compare returns the sides of a product, or of two that may be the same one. There are none if nothing has to be
// decided.
func (r conflictReader) compare(ctx context.Context, rows []store.Product) ([]conflicts.Side[Said], error) {
	comparison := conflicts.Compare[Said](r.devices)
	var err error
	if len(rows) == 1 {
		err = r.compareVersions(ctx, comparison, rows[0])
	} else {
		err = r.compareProducts(ctx, comparison, rows)
	}
	if err != nil {
		return nil, err
	}
	sides := comparison.Sides()
	return sides, r.hideMissingImages(ctx, sides)
}

// compareVersions has a side for each PC that said something else of a product.
func (r conflictReader) compareVersions(ctx context.Context, comparison *conflicts.Comparison[Said], row store.Product) error {
	said, err := events.ReadFields(ctx, r.queries, row.ID)
	if err != nil {
		return err
	}
	if err := r.addFields(comparison, said); err != nil {
		return err
	}
	units, err := readStock(ctx, r.queries, row.ID, said)
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, events.Convert(units.counts, units.quantityWith), conflicts.IsSame, func(s *Said) **conflicts.Option[int64] { return &s.Quantity })
	deletions, err := said.Disagreement()
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, deletions, conflicts.IsSame, func(s *Said) **conflicts.Option[bool] { return &s.IsDeleted })
	for side := range comparison.All() {
		// The clock does not decide these two.
		if side.Quantity != nil {
			side.Quantity.IsDefault = side.Quantity.Value == row.Quantity
		}
		if side.IsDeleted != nil {
			side.IsDeleted.IsDefault = !side.IsDeleted.Value
		}
	}
	return nil
}

// compareProducts has a side for each product. If one has something that is still to be decided, there are more.
func (r conflictReader) compareProducts(ctx context.Context, comparison *conflicts.Comparison[Said], rows []store.Product) error {
	// Without units in one of them, those of the other are all that there are. Otherwise they may be the same units, or
	// may have to be added, and nobody but the user knows.
	asksQuantity := rows[0].Quantity != 0 && rows[1].Quantity != 0
	var saidOfBoth events.Fields
	for _, row := range rows {
		said, err := events.ReadFields(ctx, r.queries, row.ID)
		if err != nil {
			return err
		}
		saidOfBoth = saidOfBoth.Unite(said)
		moves, err := readMoves(ctx, r.queries, row.ID)
		if err != nil {
			return err
		}
		side := comparison.AddRecord(moves.ids(), said)
		if asksQuantity {
			side.Said.Quantity = &conflicts.Option[int64]{Value: row.Quantity}
		}
	}
	return r.addFields(comparison, saidOfBoth)
}

// addFields adds what is compared in the same way for one product and for two.
func (r conflictReader) addFields(comparison *conflicts.Comparison[Said], said events.Fields) error {
	names, err := events.Values[string](said, "name")
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, names, isSameName, func(s *Said) **conflicts.Option[string] { return &s.Name })

	barcodes, err := events.Values[string](said, "barcode")
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, barcodes, conflicts.IsSame, func(s *Said) **conflicts.Option[string] { return &s.Barcode })

	prices, err := events.Values[price](said, "price")
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, events.Convert(prices, r.describePrice), isSamePrice, func(s *Said) **conflicts.Option[PriceOption] { return &s.Price })

	images, err := events.Values[string](said, "image")
	if err != nil {
		return err
	}
	conflicts.AddOptions(comparison, images, conflicts.IsSame, func(s *Said) **conflicts.Option[string] { return &s.Image })
	return nil
}

func (r conflictReader) hideMissingImages(ctx context.Context, sides []conflicts.Side[Said]) error {
	var hashes []string
	for _, side := range sides {
		if side.Said.Image != nil {
			hashes = append(hashes, side.Said.Image.Value)
		}
	}
	if len(hashes) == 0 {
		return nil
	}
	saved, err := r.queries.ListSavedImages(ctx, hashes)
	if err != nil {
		return fmt.Errorf("list the images that there are: %w", err)
	}
	for _, side := range sides {
		if side.Said.Image != nil && !slices.Contains(saved, side.Said.Image.Value) {
			side.Said.Image.Value = ""
		}
	}
	return nil
}

func (r conflictReader) describePrice(said events.Value[price]) PriceOption {
	// The formula was checked when its event arrived.
	product, _ := newProduct(store.Product{CostCents: said.Value.CostCents, Formula: said.Value.Formula}, r.set)
	return PriceOption{Price: Price{CostCents: product.CostCents, Formula: product.Formula}, PriceCents: product.PriceCents}
}

func (r conflictReader) describe(ctx context.Context, rows []store.Product, sides []conflicts.Side[Said]) (Conflict, error) {
	products, err := newProducts(ctx, r.queries, rows)
	if err != nil {
		return Conflict{}, err
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	seen, err := readRevision(ctx, r.queries, ids...)
	if err != nil {
		return Conflict{}, err
	}
	revision, err := seen.encode()
	if err != nil {
		return Conflict{}, err
	}
	return Conflict{Products: products, Revision: revision, Sides: sides}, nil
}

func isSamePrice(a, b PriceOption) bool {
	return equal(a.CostCents, b.CostCents) && a.Formula == b.Formula
}

// isSameName ignores capitals, accents and the spaces that are left over.
func isSameName(a, b string) bool {
	return slices.Equal(strings.Fields(Searchable(a)), strings.Fields(Searchable(b)))
}
