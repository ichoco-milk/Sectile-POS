package products

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/google/uuid"

	"pos/internal/events"
	"pos/internal/formula"
	"pos/internal/store"
	"pos/internal/variables"
)

// maxExamples are those that can be created at once.
const maxExamples = 1000

var exampleItems = []struct {
	name string
	// costCents is the usual one. Each example varies from it.
	costCents int64
	sizes     []string
}{
	{"Lápiz negro", 30000, []string{"HB", "2B", "x 12"}},
	{"Lápices de colores", 450000, []string{"x 12", "x 24", "x 36"}},
	{"Birome", 45000, []string{"azul", "negra", "roja"}},
	{"Cuaderno tapa dura", 380000, []string{"48 hojas", "98 hojas", "200 hojas"}},
	{"Resma A4", 600000, []string{"75 g", "80 g"}},
	{"Goma de borrar", 25000, []string{"chica", "grande"}},
	{"Yerba mate", 320000, []string{"500 g", "1 kg"}},
	{"Fideos tallarines", 110000, []string{"500 g"}},
	{"Arroz largo fino", 130000, []string{"500 g", "1 kg"}},
	{"Aceite de girasol", 260000, []string{"900 ml", "1,5 L"}},
	{"Gaseosa cola", 210000, []string{"500 ml", "1,5 L", "2,25 L"}},
	{"Agua mineral", 90000, []string{"500 ml", "2 L"}},
	{"Alfajor de chocolate", 70000, []string{"simple", "triple"}},
	{"Galletitas de agua", 95000, []string{"x 3", "300 g"}},
	{"Detergente", 170000, []string{"500 ml", "750 ml"}},
	{"Jabón de tocador", 80000, []string{"90 g", "x 3"}},
	{"Papel higiénico", 240000, []string{"x 4", "x 12"}},
	{"Shampoo", 390000, []string{"200 ml", "400 ml"}},
}

// Not real brands, so that nobody takes an example for the product of one.
var exampleBrands = []string{"Del Valle", "Don Tito", "La Ñata", "Norte", "Río Azul", "Sol"}

// CreateExamples adds made up products to try the app with many, either all or none.
func CreateExamples(ctx context.Context, db *sql.DB, count int) error {
	if count < 1 || count > maxExamples {
		return fmt.Errorf("%w: there must be 1 to %d examples, got %d", ErrInvalid, maxExamples, count)
	}
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		set, err := variables.Load(ctx, queries)
		if err != nil {
			return err
		}
		createdAt, err := nextCreation(ctx, queries)
		if err != nil {
			return err
		}
		price := examplePrice(set)
		for i := range count {
			details, quantity := newExample(price)
			example, err := details.row(set, store.Product{ID: uuid.NewString(), CreatedAt: createdAt + int64(i)})
			if err != nil {
				return err
			}
			example.SearchName, example.Quantity, example.IsExample = searchable(example.Name), quantity, true
			if err := queries.SaveProduct(ctx, store.SaveProductParams(example)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("create examples: %w", err)
	}
	return nil
}

// examplePrice uses the variable that the app starts with, unless the user deleted it.
func examplePrice(set variables.Set) string {
	const withTax = "30% + IVA"
	var formulaErr *formula.Error
	if _, err := set.ParsePrice(withTax, new(int64(100)), nil); errors.As(err, &formulaErr) {
		return "30%"
	}
	return withTax
}

func newExample(price string) (details Details, quantity int64) {
	item := exampleItems[rand.IntN(len(exampleItems))]
	brand := exampleBrands[rand.IntN(len(exampleBrands))]
	size := item.sizes[rand.IntN(len(item.sizes))]
	// Between 70% and 130% of the usual cost, in whole pesos.
	cost := item.costCents * (70 + rand.Int64N(61)) / 100 / 100 * 100
	details = Details{
		Name:  new(fmt.Sprintf("%s %s %s", item.name, brand, size)),
		Price: &Price{CostCents: &cost, Formula: price},
	}
	// Some have run out.
	return details, max(0, rand.Int64N(110)-10)
}

// DeleteExamples deletes the examples that nobody saved since they were created.
func DeleteExamples(ctx context.Context, db *sql.DB) error {
	if err := store.New(db).DeleteExampleProducts(ctx); err != nil {
		return fmt.Errorf("delete examples: %w", err)
	}
	return nil
}
