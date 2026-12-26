package backup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pos/internal/database"
	"pos/internal/products"
)

func TestRestoreInAnotherPC(t *testing.T) {
	folder := t.TempDir()
	broken, brokenDB := newKeeper(t)
	addProduct(t, brokenDB, "Lápiz")
	name := copyAs(t, broken, brokenDB, folder, "2026-03-01-090000")

	keeper, _ := newKeeper(t)
	if _, err := keeper.Restore(t.Context(), folder, name); err != nil {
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

	if _, err := keeper.Restore(t.Context(), folder, before); err != nil {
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
		if _, err := keeper.Restore(t.Context(), folder, name); !errors.Is(err, want) {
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
	if _, err := keeper.Restore(t.Context(), folder, name); err != nil {
		t.Fatal(err)
	}
	if got := productNames(t, currentDB(t, keeper)); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("products = %q", got)
	}
}

func TestRestoreBringsThePhotos(t *testing.T) {
	folder := t.TempDir()
	broken, brokenDB := newKeeper(t)
	first, second := addPhoto(t, brokenDB, "Lápiz", 1), addPhoto(t, brokenDB, "Goma", 2)
	name := copyAs(t, broken, brokenDB, folder, "2026-03-01-090000")

	restore := func(want int) *Keeper {
		t.Helper()
		keeper, _ := newKeeper(t)
		if missing, err := keeper.Restore(t.Context(), folder, name); err != nil || missing != want {
			t.Fatalf("got %d, %v, want %d missing", missing, err, want)
		}
		return keeper
	}
	db := currentDB(t, restore(0))
	for _, photo := range []photo{first, second} {
		if got, err := products.GetImage(t.Context(), db, photo.hash); err != nil || !slices.Equal(got.Content, photo.content) {
			t.Errorf("photo %s: %v", photo.hash, err)
		}
	}

	// The rest is worth having without them.
	photoPath := func(photo photo) string { return filepath.Join(folder, "pos-photos", photo.hash+".png") }
	if err := os.WriteFile(photoPath(first), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	restore(1)
	if err := os.RemoveAll(filepath.Join(folder, "pos-photos")); err != nil {
		t.Fatal(err)
	}
	if got := productNames(t, currentDB(t, restore(2))); len(got) != 2 {
		t.Errorf("products = %q", got)
	}

	// This PC still has them, so it does not need those of the folder, and gives them back.
	if missing, err := broken.Restore(t.Context(), folder, name); err != nil || missing != 0 {
		t.Errorf("got %d, %v, want none missing", missing, err)
	}
	if _, err := os.Stat(photoPath(first)); err != nil {
		t.Error(err)
	}
}

// Such as those from before the photos were apart.
func TestRestoreACopyWithItsPhotosInside(t *testing.T) {
	folder := t.TempDir()
	broken, brokenDB := newKeeper(t)
	photo := addPhoto(t, brokenDB, "Lápiz", 1)
	const name = "pos-CAJA1-2026-03-01-090000.db"
	if err := database.Copy(t.Context(), brokenDB, filepath.Join(folder, name)); err != nil {
		t.Fatal(err)
	}
	if err := broken.connection.Close(); err != nil {
		t.Fatal(err)
	}
	keeper, _ := newKeeper(t)
	if missing, err := keeper.Restore(t.Context(), folder, name); err != nil || missing != 0 {
		t.Fatalf("got %d, %v, want none missing", missing, err)
	}
	if _, err := products.GetImage(t.Context(), currentDB(t, keeper), photo.hash); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "pos-photos")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("there are photos before the next copy: %v", err)
	}
}
