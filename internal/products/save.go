package products

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"pos/internal/barcodes"
	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
	"pos/internal/variables"
)

// Create adds a product, with an image unless it is nil, and returns its ID. It is the one given, or a new one if that is empty.
//
// If there is already one with that ID, the user is saving again because they did not hear that it was saved. It is left with
// these details, which they may have corrected meanwhile.
func Create(ctx context.Context, db *sql.DB, id string, details Details, image *Image) (string, error) {
	if id == "" {
		id = uuid.NewString()
	} else if _, err := uuid.Parse(id); err != nil {
		return "", fmt.Errorf("create product: %w: its ID: %w", ErrInvalid, err)
	}
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		batch, err := NewBatch(ctx, queries, 1)
		if err != nil {
			return err
		}
		saved, err := queries.GetProduct(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return batch.createAs(ctx, id, details, image)
		}
		if err != nil {
			return err
		}
		if units := details.Quantity; units != nil {
			// It had none, so what came in is all that there is. Moving it again would count it twice.
			details.Quantity = nil
			if units.Amount != saved.Quantity {
				details.Quantity = &QuantityChange{Kind: QuantityCount, Amount: units.Amount}
			}
		}
		return batch.update(ctx, id, "", details, image)
	})
	if err != nil {
		return "", fmt.Errorf("create product: %w", err)
	}
	return id, nil
}

// CreateSold adds a product that was sold before being in the inventory, with the ID that it has in the sales. So the units that
// were sold are already out of those that the user counts. The caller checks that there is none with that ID.
func CreateSold(ctx context.Context, queries *store.Queries, id string, details Details, image *Image) error {
	batch, err := NewBatch(ctx, queries, 1)
	if err != nil {
		return err
	}
	return batch.createAs(ctx, id, details, image)
}

// Batch saves several products in one transaction. It reads only once what is the same for all of them.
type Batch struct {
	queries *store.Queries
	set     variables.Set
	// createdAt is the date of the next new one.
	createdAt int64
}

// NewBatch is for creating that many products. They go in the inventory in the order in which they are created, before those that
// there were. The variables cannot change meanwhile.
func NewBatch(ctx context.Context, queries *store.Queries, creations int) (*Batch, error) {
	set, err := variables.Load(ctx, queries)
	if err != nil {
		return nil, err
	}
	createdAt, err := nextCreation(ctx, queries)
	if err != nil {
		return nil, err
	}
	return &Batch{queries, set, createdAt + int64(max(creations, 1)) - 1}, nil
}

// Create is like the function Create.
func (b *Batch) Create(ctx context.Context, details Details) error {
	_, err := b.create(ctx, details, nil)
	return err
}

// Update is like the function Update, on what there is now.
func (b *Batch) Update(ctx context.Context, id string, details Details) error {
	return b.update(ctx, id, "", details, nil)
}

func (b *Batch) create(ctx context.Context, details Details, image *Image) (string, error) {
	id := uuid.NewString()
	return id, b.createAs(ctx, id, details, image)
}

func (b *Batch) createAs(ctx context.Context, id string, details Details, image *Image) error {
	// Without a price it is wrong, as if the user had left it empty.
	details.Price = cmp.Or(details.Price, &Price{})
	createdAt := b.createdAt
	b.createdAt--
	return saveNew(ctx, b.queries, b.set, store.Product{ID: id, CreatedAt: createdAt}, details, image)
}

// Update changes a product. The revision is that of GetToChange, of when the user began. It is empty to
// change what there is now. A nil image leaves the current one.
func Update(ctx context.Context, db *sql.DB, id, revision string, details Details, image *Image) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		set, err := variables.Load(ctx, queries)
		if err != nil {
			return err
		}
		batch := Batch{queries: queries, set: set}
		return batch.update(ctx, id, revision, details, image)
	})
	if err != nil {
		return fmt.Errorf("update product %s: %w", id, err)
	}
	return nil
}

func (b *Batch) update(ctx context.Context, id, revision string, details Details, image *Image) error {
	queries := b.queries
	current, err := findProduct(ctx, queries, id)
	if err != nil {
		return err
	}
	if current.IsExample {
		return saveNew(ctx, queries, b.set, current, details, image)
	}
	seen, err := readRevision(ctx, queries, current.ID)
	if revision != "" {
		seen, err = decodeRevision(ctx, queries, revision)
	}
	if err != nil {
		return err
	}
	return save(ctx, queries, b.set, current, false, seen, details, image)
}

// Delete takes a product out of the inventory, from where it can be restored. Deleting one
// that is already gone succeeds, since the result is the same.
func Delete(ctx context.Context, db *sql.DB, id string) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		product, err := findProduct(ctx, queries, id)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		return setDeleted(ctx, queries, product, true)
	})
	if err != nil {
		return fmt.Errorf("delete product %s: %w", id, err)
	}
	return nil
}

// Restore brings back a deleted product as it was. It returns ErrBarcodeTaken if another one
// has its barcode since then.
func Restore(ctx context.Context, db *sql.DB, id string) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		product, err := queries.GetProduct(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if product.DeletedAt == nil {
			return nil
		}
		if err := checkBarcode(ctx, queries, product.Barcode, product.ID); err != nil {
			return err
		}
		return setDeleted(ctx, queries, product, false)
	})
	if err != nil {
		return fmt.Errorf("restore product %s: %w", id, err)
	}
	return nil
}

// nextCreation returns the date for a new product, which goes first in the inventory even if
// the clock of the PC went back.
func nextCreation(ctx context.Context, queries *store.Queries) (int64, error) {
	last, err := queries.GetLastCreation(ctx)
	if err != nil {
		return 0, fmt.Errorf("read the date of the newest product: %w", err)
	}
	return max(time.Now().UnixMilli(), last+1), nil
}

// saveNew records a product that has no events yet, which is what an example is too.
func saveNew(
	ctx context.Context, queries *store.Queries, set variables.Set, current store.Product, details Details, image *Image,
) error {
	// Nobody saw another version. But a sale may already have had this example, with others.
	seen, err := readRevision(ctx, queries, current.ID)
	if err != nil {
		return err
	}
	return save(ctx, queries, set, current, true, seen, details, image)
}

// save checks what the user wants, and records only what is different from the current
// product. A new one is recorded whole.
func save(
	ctx context.Context, queries *store.Queries, set variables.Set, current store.Product, isNew bool, seen revision,
	details Details, image *Image,
) error {
	wanted, err := details.row(set, current)
	if err != nil {
		return err
	}
	// Two PCs may have used the same barcode without knowing. That is no reason to reject another change.
	if !equal(wanted.Barcode, current.Barcode) {
		if err := checkBarcode(ctx, queries, wanted.Barcode, current.ID); err != nil {
			return err
		}
	}
	if image != nil {
		hash := image.hash()
		wanted.ImageHash = &hash
		err := queries.SaveImage(ctx, store.SaveImageParams{Hash: hash, MediaType: image.MediaType, Content: image.Content})
		if err != nil {
			return fmt.Errorf("save image: %w", err)
		}
	}

	event, before := change{ID: current.ID}, current
	if isNew {
		event.CreatedAt, before = current.CreatedAt, store.Product{}
	}
	event.Changes = difference(before, wanted, seen.Versions)
	if err := event.setQuantity(current, isNew, details.Quantity, seen); err != nil {
		return err
	}
	if event.isEmpty() {
		return nil
	}
	return record(ctx, queries, event)
}

// row returns the product with these details, or what is wrong with them. The quantity is not
// a detail like the others: see setQuantity.
func (d Details) row(set variables.Set, current store.Product) (store.Product, error) {
	row := current
	if d.Name != nil {
		row.Name = strings.TrimSpace(*d.Name)
	}
	if row.Name == "" || utf8.RuneCountInString(row.Name) > MaxNameChars {
		return store.Product{}, fmt.Errorf("%w: the name must have 1 to %d characters", ErrInvalid, MaxNameChars)
	}
	if d.Barcode != nil {
		barcode := barcodes.Normalize(*d.Barcode)
		if utf8.RuneCountInString(barcode) > MaxBarcodeChars {
			return store.Product{}, fmt.Errorf("%w: the barcode must have up to %d characters", ErrInvalid, MaxBarcodeChars)
		}
		row.Barcode = nil
		if barcode != "" {
			row.Barcode = &barcode
		}
	}
	if d.Price != nil {
		cost := d.Price.CostCents
		if cost != nil && (*cost < 0 || *cost > formula.MaxCents) {
			return store.Product{}, fmt.Errorf("%w: the cost must be between 0 and %d cents", ErrInvalid, formula.MaxCents)
		}
		parsed, err := set.ParsePrice(d.Price.Formula, cost, current.Formula)
		if err != nil {
			return store.Product{}, err
		}
		row.CostCents, row.Formula = cost, new(parsed.Encode())
	}
	return row, nil
}

// difference returns the fields that have to change to turn a product into the wanted one,
// except for its quantity. The versions are those that the user was seeing.
func difference(current, wanted store.Product, seen events.Versions) changes {
	var changed changes
	if wanted.Name != current.Name {
		changed.Name = events.NewChange(wanted.Name, seen["name"])
	}
	if !equal(wanted.Barcode, current.Barcode) {
		changed.Barcode = events.NewChange(orEmpty(wanted.Barcode), seen["barcode"])
	}
	if !hasSamePrice(wanted, current) {
		changed.Price = events.NewChange(price{CostCents: wanted.CostCents, Formula: wanted.Formula}, seen["price"])
	}
	if !equal(wanted.ImageHash, current.ImageHash) {
		changed.Image = events.NewChange(orEmpty(wanted.ImageHash), seen["image"])
	}
	return changed
}

// checkBarcode returns ErrBarcodeTaken if a product other than the one with that ID has
// the barcode.
func checkBarcode(ctx context.Context, queries *store.Queries, barcode *string, id string) error {
	owners, err := queries.ListProductsByBarcode(ctx, barcode)
	if err != nil {
		return fmt.Errorf("check the barcode: %w", err)
	}
	if slices.ContainsFunc(owners, func(owner store.Product) bool { return owner.ID != id }) {
		return ErrBarcodeTaken
	}
	return nil
}

func setDeleted(ctx context.Context, queries *store.Queries, product store.Product, isDeleted bool) error {
	if product.IsExample {
		product.DeletedAt = nil
		if isDeleted {
			product.DeletedAt = new(time.Now().UnixMilli())
		}
		return queries.SaveProduct(ctx, store.SaveProductParams(product))
	}
	versions, err := events.ReadVersions(ctx, queries, product.ID)
	if err != nil {
		return err
	}
	return record(ctx, queries, change{
		ID:      product.ID,
		Changes: changes{Deleted: events.NewDeletion(isDeleted, versions[product.ID])},
	})
}
