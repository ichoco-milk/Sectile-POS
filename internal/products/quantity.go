package products

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"

	"pos/internal/events"
	"pos/internal/store"
)

const MaxQuantity = 1_000_000_000

// QuantityChange is what the user did with the units of a product.
type QuantityChange struct {
	Kind   QuantityChangeKind
	Amount int64
}

// QuantityChangeKind tells counting from moving, because they are not the same if something
// was sold meanwhile. A move adds to that, and a count is the last word on all that the user
// had seen.
type QuantityChangeKind string

const (
	// QuantityCount says how many units there are.
	QuantityCount QuantityChangeKind = "count"
	// QuantityMove says how many came in or, if it is negative, went out.
	QuantityMove QuantityChangeKind = "move"
)

// apply returns the quantity after the change, which is nil if there is none.
func (c *QuantityChange) apply(quantity int64) (int64, error) {
	if c == nil {
		return quantity, nil
	}
	var lowest int64
	switch c.Kind {
	case QuantityCount:
		quantity = c.Amount
	case QuantityMove:
		// Selling more than what was counted leaves it below 0. What comes in then may not be
		// enough to get out of there.
		lowest = min(0, quantity)
		quantity += c.Amount
	default:
		return 0, fmt.Errorf("%w: unknown change of quantity %q", ErrInvalid, c.Kind)
	}
	if quantity < lowest || quantity > MaxQuantity {
		return 0, fmt.Errorf("%w: the quantity must be between %d and %d", ErrInvalid, lowest, MaxQuantity)
	}
	return quantity, nil
}

// checkCount tells whether there can be that many units of a product. After selling more than what was counted
// there are less than 0, and the user can say that it is right.
func checkCount(quantity int64) error {
	if quantity < -MaxQuantity || quantity > MaxQuantity {
		return fmt.Errorf("%w: the quantity must be between %d and %d", ErrInvalid, -MaxQuantity, MaxQuantity)
	}
	return nil
}

// setQuantity adds to the event what the user did with the units. The first quantity of a
// product is a count, however it was written.
func (c *change) setQuantity(current store.Product, isNew bool, wanted *QuantityChange, seen revision) error {
	quantity, err := wanted.apply(current.Quantity)
	if err != nil {
		return err
	}
	switch {
	case isNew && quantity != seen.Moved, wanted != nil && wanted.Kind == QuantityCount:
		c.Changes.Count = seen.count(c.ID, quantity)
	case !isNew && wanted != nil:
		c.Moved = wanted.Amount
	}
	return nil
}

// readQuantity returns how many units of a product there are.
func readQuantity(ctx context.Context, queries *store.Queries, id string, fields events.Fields) (int64, error) {
	units, err := readStock(ctx, queries, id, fields)
	if err != nil {
		return 0, err
	}
	return units.quantity(), nil
}

// stock is what is known about the units of a product. If it was joined with others, those of each one are added,
// except for the ones that somebody counted together.
type stock struct {
	// counts are the ones that nobody replaced. Of those about the same units only one can be right, and the last one is
	// taken for it.
	counts []events.Value[count]
	moves  moves
}

func readStock(ctx context.Context, queries *store.Queries, id string, fields events.Fields) (stock, error) {
	counts, err := events.Values[count](fields, "count")
	if err != nil {
		return stock{}, err
	}
	// They come in the order in which they were made. But if somebody counted two products together while another PC
	// counted one of them, without knowing that they were joined, the first one knew more.
	slices.SortStableFunc(counts, func(a, b events.Value[count]) int { return cmp.Compare(len(countedIn(a)), len(countedIn(b))) })
	moves, err := readMoves(ctx, queries, id)
	if err != nil {
		return stock{}, err
	}
	return stock{counts, moves}, nil
}

func (s stock) quantity() int64 { return s.moves.after(s.counts) }

// quantityWith returns how many units there are if that count is a right one.
func (s stock) quantityWith(counted events.Value[count]) int64 {
	return s.moves.after(append(slices.Clone(s.counts), counted))
}

// countedIn returns the IDs of the products whose units somebody counted together.
func countedIn(counted events.Value[count]) []string {
	if len(counted.Value.Of) == 0 {
		return []string{counted.RecordID}
	}
	return counted.Value.Of
}

// moves are the units that came in and, below 0, went out of a product, by each of the IDs that it has. There is more
// than one if it was joined with others.
type moves map[string]int64

func readMoves(ctx context.Context, queries *store.Queries, id string) (moves, error) {
	rows, err := queries.ListStockMoves(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read what moved of %s: %w", id, err)
	}
	read := make(moves, len(rows))
	for _, row := range rows {
		read[row.ProductID] = row.Units
	}
	return read, nil
}

// ids returns those that the product has, with the one that the table has for it first.
func (m moves) ids() []string { return slices.Sorted(maps.Keys(m)) }

func (m moves) total() int64 {
	var units int64
	for _, moved := range m {
		units += moved
	}
	return units
}

// after returns how many units there are: what was counted, plus what moved after it. A count is left out if one that
// comes later in the list is about some of the same units.
func (m moves) after(counts []events.Value[count]) int64 {
	var units int64
	isAdded, isCounted := make(map[string]bool), make(map[string]bool)
	for _, counted := range slices.Backward(counts) {
		ids := countedIn(counted)
		isRepeated := slices.ContainsFunc(ids, func(id string) bool { return isAdded[id] })
		if !isRepeated {
			units += counted.Value.Quantity - counted.Value.Moved
		}
		for _, id := range ids {
			isCounted[id] = true
			if !isRepeated {
				units += m[id]
				isAdded[id] = true
			}
		}
	}
	for id, moved := range m {
		// Of one that is only in a count that was left out, nobody knows how many there are.
		if !isCounted[id] {
			units += moved
		}
	}
	return units
}

// Move adds units to a product, or takes them out if they are negative, as part of an operation
// that has its own event, such as a sale. It counts also if the product is not in this PC, because
// it may arrive later.
func Move(ctx context.Context, queries *store.Queries, id string, units int64) error {
	if err := queries.AddStockMove(ctx, store.AddStockMoveParams{ProductID: id, Units: units}); err != nil {
		return fmt.Errorf("move %d units of product %s: %w", units, id, err)
	}
	isJoined, err := queries.IsJoined(ctx, id)
	if err != nil {
		return fmt.Errorf("find whether %s was joined: %w", id, err)
	}
	if !isJoined {
		return moveQuantity(ctx, queries, id, units)
	}
	product, err := queries.GetProduct(ctx, id)
	if err != nil {
		return fmt.Errorf("read product %s: %w", id, err)
	}
	return remake(ctx, queries, product)
}

// RecordMove is like Move for an operation without an event. If the product has them, it needs
// one that says what moved.
func RecordMove(ctx context.Context, queries *store.Queries, id string, units int64) error {
	product, err := queries.GetProduct(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read product %s: %w", id, err)
	}
	if product.IsExample {
		return moveQuantity(ctx, queries, id, units)
	}
	return record(ctx, queries, change{ID: id, Moved: units})
}

func moveQuantity(ctx context.Context, queries *store.Queries, id string, units int64) error {
	if err := queries.MoveQuantity(ctx, store.MoveQuantityParams{ID: id, Units: units}); err != nil {
		return fmt.Errorf("change the quantity of product %s by %d: %w", id, units, err)
	}
	return nil
}
