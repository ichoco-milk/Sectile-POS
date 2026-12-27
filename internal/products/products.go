// Package products manages the items of the inventory.
package products

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"slices"

	"pos/internal/barcodes"
	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
	"pos/internal/variables"
)

const (
	PageSize = 24
	// MaxNameChars and MaxBarcodeChars are the longest ones.
	MaxNameChars    = 200
	MaxBarcodeChars = 200
)

// A formula that is wrong is reported as a *formula.Error.
var (
	// ErrInvalid means that the details break a rule, which the message explains.
	ErrInvalid  = errors.New("invalid product")
	ErrNotFound = errors.New("the product does not exist")
	// ErrBarcodeTaken means that another product has the same barcode.
	ErrBarcodeTaken = errors.New("another product has that barcode")
	ErrNoImage      = errors.New("the image does not exist")
)

type Product struct {
	ID   string
	Name string
	// Barcode is empty if it has none.
	Barcode string
	// CostCents is nil when it is unknown.
	CostCents *int64
	// Formula is as the user writes it. It is empty in the products from before there
	// were prices.
	Formula string
	// Quantity is how many units there are.
	Quantity int64
	// ImageHash is empty for a product without an image, or whose image is still to come from another PC.
	// Another image has another one.
	ImageHash string
	// UsesCost tells whether the price depends on the cost.
	UsesCost bool
	// PriceCents is what the formula gives. It is nil if there is none, or if a change
	// to a variable left it without a result.
	PriceCents *int64
	// ProfitCents is what is left of the price after its taxes and the cost. It is negative
	// for a loss, and nil if the price or the cost are unknown.
	ProfitCents *int64
}

// Details are what the user decides about a product. What they left as it was is nil.
type Details struct {
	Name *string
	// Barcode is empty to have none.
	Barcode  *string
	Price    *Price
	Quantity *QuantityChange
}

// Price is what the price of a product comes from.
type Price struct {
	// CostCents is nil when it is unknown.
	CostCents *int64
	// Formula is as the user writes it.
	Formula string
}

type Image struct {
	MediaType string
	Content   []byte
}

// NewImage recognizes the type of an image by its content.
func NewImage(content []byte) (Image, error) {
	switch mediaType := http.DetectContentType(content); mediaType {
	case "image/jpeg", "image/png", "image/webp":
		return Image{MediaType: mediaType, Content: content}, nil
	default:
		return Image{}, fmt.Errorf("%w: the image must be JPEG, PNG or WebP, got %s", ErrInvalid, mediaType)
	}
}

func (i Image) hash() string { return fmt.Sprintf("%x", sha256.Sum256(i.Content)) }

// Page is one page of the inventory, newest product first.
type Page struct {
	Products []Product
	// Number starts at 1.
	Number int64
	// Count is the number of pages. It is 1 for an empty inventory.
	Count int64
}

// List returns the requested page of the products that match a search, or the last one if
// there are fewer. Deleting the only product of the last page therefore leads to the page
// before it. A search matches the products whose name has its words, and the one that has
// it as its barcode. An empty one matches every product.
func List(ctx context.Context, db *sql.DB, search string, requested int64) (Page, error) {
	return list(ctx, db, false, search, requested)
}

// ListDeleted is like List for the products that were deleted, with the last one first.
func ListDeleted(ctx context.Context, db *sql.DB, search string, requested int64) (Page, error) {
	return list(ctx, db, true, search, requested)
}

func list(ctx context.Context, db *sql.DB, isDeleted bool, search string, requested int64) (Page, error) {
	words, err := searchWords(search)
	if err != nil {
		return Page{}, err
	}
	queries := store.New(db)
	barcode := barcodes.Normalize(search)
	total, err := queries.CountProducts(ctx, store.CountProductsParams{IsDeleted: isDeleted, Barcode: &barcode, Words: words})
	if err != nil {
		return Page{}, fmt.Errorf("count products: %w", err)
	}

	count := max(1, (total+PageSize-1)/PageSize)
	number := min(max(1, requested), count)

	rows, err := queries.ListProducts(ctx, store.ListProductsParams{
		IsDeleted: isDeleted,
		Barcode:   &barcode,
		Words:     words,
		PageSize:  PageSize,
		Skip:      (number - 1) * PageSize,
	})
	if err != nil {
		return Page{}, fmt.Errorf("list products, page %d: %w", number, err)
	}
	products, err := newProducts(ctx, queries, rows)
	if err != nil {
		return Page{}, err
	}
	return Page{Products: products, Number: number, Count: count}, nil
}

// batchSize is how many products are in memory while going through all of them.
const batchSize = 8192

// All goes through every product by name, also the examples, for an operation about all of them. It reads them in batches, so it
// needs a transaction for them to be as they were at one moment. After an error there are no more.
func All(ctx context.Context, queries *store.Queries) iter.Seq2[Product, error] {
	return func(yield func(Product, error) bool) {
		set, err := variables.Load(ctx, queries)
		if err != nil {
			yield(Product{}, err)
			return
		}
		next := store.ListProductsAfterParams{BatchSize: batchSize}
		for {
			rows, err := queries.ListProductsAfter(ctx, next)
			if err != nil {
				yield(Product{}, fmt.Errorf("list the products after %q: %w", next.AfterName, err))
				return
			}
			for _, row := range rows {
				product, err := newProduct(row, set)
				if !yield(product, err) || err != nil {
					return
				}
			}
			if len(rows) < batchSize {
				return
			}
			last := rows[len(rows)-1]
			next.AfterName, next.AfterID = last.SearchName, last.ID
		}
	}
}

// Count returns how many All goes through.
func Count(ctx context.Context, queries *store.Queries) (int, error) {
	count, err := queries.CountCurrentProducts(ctx)
	if err != nil {
		return 0, fmt.Errorf("count the products: %w", err)
	}
	return int(count), nil
}

// CurrentID returns the ID that a product has now, which is another one if it was joined. It returns ErrNotFound if it is not in
// this PC, and tells whether it was deleted.
func CurrentID(ctx context.Context, queries *store.Queries, id string) (currentID string, isDeleted bool, err error) {
	row, err := queries.GetProduct(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, ErrNotFound
	}
	if err != nil {
		return "", false, fmt.Errorf("read product %s: %w", id, err)
	}
	return row.ID, row.DeletedAt != nil, nil
}

// Get returns ErrNotFound if there is no such product, or if it was deleted.
func Get(ctx context.Context, db *sql.DB, id string) (Product, error) {
	queries := store.New(db)
	row, err := findProduct(ctx, queries, id)
	if err != nil {
		return Product{}, err
	}
	products, err := newProducts(ctx, queries, []store.Product{row})
	if err != nil {
		return Product{}, err
	}
	return products[0], nil
}

// GetToChange returns a product, like Get, and its revision, which Update asks for.
func GetToChange(ctx context.Context, db *sql.DB, id string) (product Product, revision string, err error) {
	// It is read first, because what arrives from another PC in between is then taken for something that the
	// user did not see. The other way around it would be lost.
	seen, err := readRevision(ctx, store.New(db), id)
	if err != nil {
		return Product{}, "", err
	}
	if revision, err = seen.encode(); err != nil {
		return Product{}, "", err
	}
	product, err = Get(ctx, db, id)
	return product, revision, err
}

// ListByBarcode returns the products that have a barcode, with the newest first. There is more than one if
// two PCs used it without knowing.
func ListByBarcode(ctx context.Context, db *sql.DB, barcode string) ([]Product, error) {
	queries := store.New(db)
	rows, err := queries.ListProductsByBarcode(ctx, new(barcodes.Normalize(barcode)))
	if err != nil {
		return nil, fmt.Errorf("list the products of a barcode: %w", err)
	}
	return newProducts(ctx, queries, rows)
}

func newProducts(ctx context.Context, queries *store.Queries, rows []store.Product) ([]Product, error) {
	set, err := variables.Load(ctx, queries)
	if err != nil {
		return nil, err
	}
	products := make([]Product, len(rows))
	hashes := make([]string, len(rows))
	for i, row := range rows {
		if products[i], err = newProduct(row, set); err != nil {
			return nil, err
		}
		hashes[i] = products[i].ImageHash
	}
	saved, err := queries.ListSavedImages(ctx, hashes)
	if err != nil {
		return nil, fmt.Errorf("list the images that there are: %w", err)
	}
	for i := range products {
		if !slices.Contains(saved, products[i].ImageHash) {
			products[i].ImageHash = ""
		}
	}
	return products, nil
}

// findProduct returns ErrNotFound for a deleted product, as if it did not exist.
func findProduct(ctx context.Context, queries *store.Queries, id string) (store.Product, error) {
	row, err := queries.GetProduct(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && row.DeletedAt != nil {
		return store.Product{}, ErrNotFound
	}
	if err != nil {
		return store.Product{}, fmt.Errorf("read product %s: %w", id, err)
	}
	return row, nil
}

// Snapshot is what a sale has to keep of a product, besides what the customer saw, because by
// tomorrow it may have changed.
type Snapshot struct {
	// CostCents is nil when it is unknown.
	CostCents *int64
	// Taxes are those in the price.
	Taxes     []variables.Tax
	IsExample bool
}

// TakeSnapshot also works with a deleted product, because the customer may already have it. It
// returns ErrNotFound for one that is not in this PC.
func TakeSnapshot(ctx context.Context, queries *store.Queries, set variables.Set, id string) (Snapshot, error) {
	row, err := queries.GetProduct(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("read product %s: %w", id, err)
	}
	snapshot := Snapshot{CostCents: row.CostCents, IsExample: row.IsExample}
	if row.Formula != nil {
		parsed, err := formula.Decode(*row.Formula)
		if err != nil {
			return Snapshot{}, fmt.Errorf("read product %s: %w", id, err)
		}
		snapshot.Taxes = set.Taxes(parsed)
	}
	return snapshot, nil
}

func newProduct(row store.Product, set variables.Set) (Product, error) {
	product := Product{ID: row.ID, Name: row.Name, CostCents: row.CostCents, Quantity: row.Quantity}
	if row.Barcode != nil {
		product.Barcode = *row.Barcode
	}
	if row.ImageHash != nil {
		product.ImageHash = *row.ImageHash
	}
	if row.Formula == nil {
		return product, nil
	}
	parsed, err := formula.Decode(*row.Formula)
	if err != nil {
		return Product{}, fmt.Errorf("read product %s: %w", row.ID, err)
	}
	product.Formula = set.Text(parsed)
	product.UsesCost = set.UsesCost(parsed)
	if calculation, err := set.Price(parsed, row.CostCents); err == nil {
		product.PriceCents = &calculation.PriceCents
		if row.CostCents != nil {
			profit := calculation.PriceCents - *row.CostCents
			if calculation.TaxCents != nil {
				profit -= *calculation.TaxCents
			}
			product.ProfitCents = &profit
		}
	}
	return product, nil
}

// GetImage returns ErrNoImage if there is none with that hash.
func GetImage(ctx context.Context, db *sql.DB, hash string) (Image, error) {
	row, err := store.New(db).GetImage(ctx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, ErrNoImage
	}
	if err != nil {
		return Image{}, fmt.Errorf("read image %s: %w", hash, err)
	}
	return Image(row), nil
}

// ListMissingImages returns the hashes of those that are only in another PC.
func ListMissingImages(ctx context.Context, db *sql.DB) ([]string, error) {
	hashes, err := store.New(db).ListMissingImages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the missing images: %w", err)
	}
	return hashes, nil
}

// SaveMissingImage keeps one that came from another PC, unless its product got another one meanwhile. It returns ErrInvalid
// if the content is not that of the hash, because it is damaged.
func SaveMissingImage(ctx context.Context, db *sql.DB, hash string, content []byte) error {
	image, err := NewImage(content)
	if err != nil {
		return err
	}
	if image.hash() != hash {
		return fmt.Errorf("%w: the image has the hash %s, want %s", ErrInvalid, image.hash(), hash)
	}
	err = events.InTransaction(ctx, db, func(queries *store.Queries) error {
		isUsed, err := queries.IsImageUsed(ctx, &hash)
		if err != nil || !isUsed {
			return err
		}
		return queries.SaveImage(ctx, store.SaveImageParams{Hash: image.hash(), MediaType: image.MediaType, Content: image.Content})
	})
	if err != nil {
		return fmt.Errorf("save an image of another PC: %w", err)
	}
	return nil
}
