package products

import (
	"errors"
	"testing"

	"pos/internal/variables"
)

func TestExamplesAreDeletedTogether(t *testing.T) {
	db := openDatabase(t)
	mine := create(t, db, Details{Name: new("Mío"), Price: &Price{Formula: "1"}}, nil)
	if err := CreateExamples(t.Context(), db, 50); err != nil {
		t.Fatal(err)
	}
	page, err := List(t.Context(), db, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Count != 3 {
		t.Errorf("pages = %d, want 3", page.Count)
	}
	for _, product := range page.Products {
		if product.PriceCents == nil || !product.UsesCost {
			t.Errorf("%q has no price from its cost", product.Name)
		}
	}

	// Saving an example makes it the user's.
	saved := page.Products[0].ID
	if err := Update(t.Context(), db, saved, "", Details{Name: new("Editado"), Price: &Price{Formula: "1"}}, nil); err != nil {
		t.Fatal(err)
	}
	if err := DeleteExamples(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	page, err = List(t.Context(), db, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Products) != 2 || page.Products[0].ID != saved || page.Products[1].ID != mine {
		t.Errorf("left %+v, want the saved example and the user's product", page.Products)
	}
}

func TestExamplesDoNotNeedVariables(t *testing.T) {
	db := openDatabase(t)
	list, err := variables.List(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	for _, variable := range list {
		if err := variables.Delete(t.Context(), db, variable.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := CreateExamples(t.Context(), db, 1); err != nil {
		t.Error(err)
	}
}

func TestCreateExamplesRejectsTheCount(t *testing.T) {
	db := openDatabase(t)
	for _, count := range []int{-1, 0, maxExamples + 1} {
		if err := CreateExamples(t.Context(), db, count); !errors.Is(err, ErrInvalid) {
			t.Errorf("CreateExamples(%d) = %v, want ErrInvalid", count, err)
		}
	}
}
