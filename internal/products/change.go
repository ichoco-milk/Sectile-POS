package products

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
)

// The types of the events of this package.
const (
	ChangeType   = "product_changed"
	JoinType     = "products_joined"
	DistinctType = "products_distinct"
	SeparateType = "product_separated"
)

// Appliers are those of the events of this package.
var Appliers = []events.Applier{
	events.NewApplier(ChangeType, apply),
	events.NewApplier(JoinType, applyJoin),
	events.NewApplier(DistinctType, applyDistinct),
	events.NewApplier(SeparateType, applySeparate),
}

// change is the event of what an operation did to a product. What it did not touch is left
// out. Other PCs will read these events, and they are never written again: a field can be
// added, but not renamed nor given another meaning. A migration writes them too.
type change struct {
	ID string `json:"id"`
	// CreatedAt is only in the event that creates the product.
	CreatedAt int64   `json:"createdAt,omitempty"`
	Changes   changes `json:"changes"`
	// Moved is how many units came in or, if it is negative, went out. It replaces nothing,
	// because what two PCs move is added.
	Moved int64 `json:"moved,omitempty"`
}

type changes struct {
	Name *events.Change[string] `json:"name,omitempty"`
	// Barcode is empty to take it out.
	Barcode *events.Change[string] `json:"barcode,omitempty"`
	Price   *events.Change[price]  `json:"price,omitempty"`
	// Image is its hash. It is empty in one that has none.
	Image   *events.Change[string] `json:"image,omitempty"`
	Count   *events.Change[count]  `json:"count,omitempty"`
	Deleted *events.Deletion       `json:"deleted,omitempty"`
}

// price goes together because the cost and the formula only make sense with each other. If one
// PC raises the cost and another one the markup, adding both gives a price that nobody chose.
type price struct {
	// CostCents is null when it is unknown.
	CostCents *int64 `json:"costCents"`
	// Formula is as it is stored. It is null in the products from before there were prices.
	Formula *string `json:"formula"`
}

// count is how many units the user counted.
type count struct {
	Quantity int64 `json:"quantity"`
	// Moved is what all the units that the user knew about added up to, as in stock_moves. The
	// difference with what it is now is what moved without them knowing.
	Moved int64 `json:"moved"`
	// Of are the IDs of the products that were one by then, whose units were counted together. It is left
	// out if there was only that of the event.
	Of []string `json:"of,omitempty"`
}

// join is the event that says that two products are the same one.
type join struct {
	ID      string `json:"id"`
	OtherID string `json:"otherId"`
	// Changes settle what the two of them say in a different way. Without a count, the units of both are added.
	Changes changes `json:"changes"`
}

// distinct is the event that says that two products are not the same one, although it looks so.
type distinct struct {
	ID      string `json:"id"`
	OtherID string `json:"otherId"`
}

// separate is the event that says that one of the products that were joined was not the same one. What it was is now a new
// product. The changes of both are in other events.
type separate struct {
	ID string `json:"id"`
	// RecordID is the ID that it had before it was joined, and NewID the one that it has now.
	RecordID string `json:"recordId"`
	NewID    string `json:"newId"`
}

func (c change) isEmpty() bool { return c.Changes == changes{} && c.Moved == 0 }

// record adds the event of a change, and does what it says.
func record(ctx context.Context, queries *store.Queries, changed change) error {
	event, err := events.Record(ctx, queries, ChangeType, changed)
	if err != nil {
		return err
	}
	return apply(ctx, queries, event, changed)
}

func apply(ctx context.Context, queries *store.Queries, event events.Event, changed change) error {
	if err := changed.Changes.check(); err != nil {
		return err
	}
	product, err := queries.GetProduct(ctx, changed.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read what changes: %w", err)
	}
	// An example was never in an event, so this is the first one of the product.
	if err != nil || product.IsExample {
		if changed.CreatedAt == 0 {
			return events.ErrMissing
		}
		product = store.Product{ID: changed.ID, CreatedAt: changed.CreatedAt}
	}
	if changed.CreatedAt != 0 {
		// Two PCs can have the same example, if the folder of one was copied to the other, and both save it. Or both can add what
		// was sold without being in the inventory.
		product.CreatedAt = min(product.CreatedAt, changed.CreatedAt)
		product.CreatedIn = lowest(product.CreatedIn, &event.RunID)
	}
	if changed.Moved != 0 {
		if err := queries.AddStockMove(ctx, store.AddStockMoveParams{ProductID: changed.ID, Units: changed.Moved}); err != nil {
			return fmt.Errorf("move %d units: %w", changed.Moved, err)
		}
	}
	return remake(ctx, queries, product, product.ImageHash)
}

func applyJoin(ctx context.Context, queries *store.Queries, _ events.Event, joined join) error {
	if err := joined.Changes.check(); err != nil {
		return err
	}
	product, err := queries.GetProduct(ctx, joined.ID)
	if err != nil {
		return fmt.Errorf("read what is joined: %w", err)
	}
	other, err := queries.GetProduct(ctx, joined.OtherID)
	if err != nil {
		return fmt.Errorf("read what it is joined with: %w", err)
	}
	root, err := events.Join(ctx, queries, product.ID, other.ID)
	if err != nil {
		return err
	}
	if product.ID != root {
		product, other = other, product
	}
	// They already were one if another PC joined them too.
	if other.ID != root {
		product.CreatedAt, product.CreatedIn = min(product.CreatedAt, other.CreatedAt), lowest(product.CreatedIn, other.CreatedIn)
		if err := queries.DeleteProduct(ctx, other.ID); err != nil {
			return fmt.Errorf("take out %s: %w", other.ID, err)
		}
	}
	// The image that was left out stays, because somebody may separate them.
	return remake(ctx, queries, product)
}

func applyDistinct(ctx context.Context, queries *store.Queries, _ events.Event, data distinct) error {
	return queries.SaveDistinctProducts(ctx, store.SaveDistinctProductsParams{
		ProductID: min(data.ID, data.OtherID), OtherID: max(data.ID, data.OtherID),
	})
}

func applySeparate(ctx context.Context, queries *store.Queries, event events.Event, data separate) error {
	count, err := queries.SeparateRecord(ctx, data.RecordID)
	if err != nil {
		return fmt.Errorf("take %s out of what it was joined with: %w", data.RecordID, err)
	}
	if count == 0 {
		return events.ErrMissing
	}
	return applyDistinct(ctx, queries, event, distinct{ID: data.ID, OtherID: data.NewID})
}

// remake saves a product again, with what all its events say. The images are those that it showed until now.
func remake(ctx context.Context, queries *store.Queries, product store.Product, previousImages ...*string) error {
	fields, err := events.ReadFields(ctx, queries, product.ID)
	if err != nil {
		return err
	}
	var current changes
	if err := fields.Decode(&current); err != nil {
		return err
	}
	current.apply(&product)
	if product.DeletedAt, err = fields.DeletedAt(); err != nil {
		return err
	}
	if product.Quantity, err = readQuantity(ctx, queries, product.ID, fields); err != nil {
		return err
	}
	if err := queries.SaveProduct(ctx, store.SaveProductParams(product)); err != nil {
		return fmt.Errorf("save the product: %w", err)
	}
	return deleteReplacedImages(ctx, queries, previousImages, fields)
}

// deleteReplacedImages keeps those that are to choose from, because no other PC may have them.
func deleteReplacedImages(ctx context.Context, queries *store.Queries, previous []*string, fields events.Fields) error {
	images, err := events.Values[string](fields, "image")
	if err != nil {
		return err
	}
	for _, hash := range previous {
		if hash == nil || slices.ContainsFunc(images, func(image events.Value[string]) bool { return image.Value == *hash }) {
			continue
		}
		if err := queries.DeleteUnusedImage(ctx, *hash); err != nil {
			return fmt.Errorf("delete an image that is not used: %w", err)
		}
	}
	return nil
}

// check tells whether a formula can be read. Otherwise neither could the list of products.
func (c changes) check() error {
	if c.Price == nil || c.Price.Value.Formula == nil {
		return nil
	}
	if _, err := formula.Decode(*c.Price.Value.Formula); err != nil {
		return fmt.Errorf("read the formula: %w", err)
	}
	return nil
}

// apply gives a product everything that depends on nothing else. What never changed stays as it is.
func (c changes) apply(product *store.Product) {
	if c.Name != nil {
		product.Name, product.SearchName = c.Name.Value, Searchable(c.Name.Value)
	}
	if c.Barcode != nil {
		product.Barcode = orNil(c.Barcode.Value)
	}
	if c.Image != nil {
		product.ImageHash = orNil(c.Image.Value)
	}
	if c.Price != nil {
		product.CostCents, product.Formula = c.Price.Value.CostCents, c.Price.Value.Formula
	}
}

func orNil(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func orEmpty(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// lowest returns the one that there is if the other one is nil.
func lowest(a, b *string) *string {
	if a == nil || b != nil && *b < *a {
		return b
	}
	return a
}

func equal[T comparable](a, b *T) bool {
	return a == b || a != nil && b != nil && *a == *b
}
