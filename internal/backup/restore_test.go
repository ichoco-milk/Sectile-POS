package backup

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pos/internal/database"
)

func TestRestoreInAnotherPC(t *testing.T) {
	folder := t.TempDir()
	broken, brokenDB := newKeeper(t)
	addProduct(t, brokenDB, "Lápiz")
	name := copyAs(t, broken, brokenDB, folder, "2026-03-01-090000")

	keeper, _ := newKeeper(t)
	if err := keeper.Restore(t.Context(), folder, name); err != nil {
		t.Fatal(err)
	}
	db := currentDB(t, keeper)
	if got := productNames(t, db); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}
	// It goes on there, with a copy of its own.
	if got := status(t, keeper, db); got.Folder != folder || !got.IsRunning {
		t.Errorf("status = %+v", got)
	}
	keeper.copyIf(always)
	if got := status(t, keeper, db); got.PendingChanges != 0 || got.Err != nil {
		t.Errorf("status = %+v", got)
	}
}

func TestRestoreCanBeUndone(t *testing.T) {
	keeper, db := newKeeper(t)
	folder := t.TempDir()
	addProduct(t, db, "Lápiz")
	before := copyAs(t, keeper, db, folder, "2026-03-01-090000")
	addProduct(t, db, "Goma")

	if err := keeper.Restore(t.Context(), folder, before); err != nil {
		t.Fatal(err)
	}
	if got := productNames(t, currentDB(t, keeper)); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}
	// Right after, there is a copy of the restored data too, maybe in the same second.
	keeper.copyIf(always)

	copies, err := List(folder)
	if err != nil {
		t.Fatal(err)
	}
	for _, copied := range copies {
		if slices.Equal(productsIn(t, filepath.Join(folder, copied.Name)), []string{"Goma", "Lápiz"}) {
			return
		}
	}
	t.Errorf("what there was is in none of %+v", copies)
}

func TestRestoreLeavesTheDataIfItCannot(t *testing.T) {
	keeper, db := newKeeper(t)
	folder := t.TempDir()
	addProduct(t, db, "Lápiz")
	const damaged = "pos-CAJA2-2026-03-01-090000.db"
	if err := os.WriteFile(filepath.Join(folder, damaged), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := map[string]error{
		damaged:                          database.ErrUnusable,
		"pos-CAJA2-2026-03-02-090000.db": ErrCopyNotFound,
		"../" + damaged:                  ErrCopyNotFound,
		"photo.jpg":                      ErrCopyNotFound,
	}
	for name, want := range tests {
		if err := keeper.Restore(t.Context(), folder, name); !errors.Is(err, want) {
			t.Errorf("Restore(%q) = %v, want %v", name, err, want)
		}
	}
	if got := productNames(t, currentDB(t, keeper)); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}
}

func TestRestoreWorksWithoutADatabase(t *testing.T) {
	folder := t.TempDir()
	good, goodDB := newKeeper(t)
	addProduct(t, goodDB, "Lápiz")
	name := copyAs(t, good, goodDB, folder, "2026-03-01-090000")

	dir := t.TempDir()
	path := filepath.Join(dir, "pos.db")
	if err := os.WriteFile(path, []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	connection := database.NewConnection(path, "pc")
	defer connection.Close()
	keeper := NewKeeper(connection, dir, good.logger)
	if err := keeper.Restore(t.Context(), folder, name); err != nil {
		t.Fatal(err)
	}
	if got := productNames(t, currentDB(t, keeper)); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}
}
