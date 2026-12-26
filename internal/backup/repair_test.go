package backup

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pos/internal/database"
	"pos/internal/products"
	"pos/internal/rebuild"
)

// afterCut returns the keeper of a PC with the files as they are while the app uses them, as if the power went off.
func afterCut(t *testing.T, keeper *Keeper, change func(content []byte)) *Keeper {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"pos.db", "pos.db-wal"} {
		content, err := os.ReadFile(filepath.Join(keeper.dataDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "pos.db" {
			change(content)
		}
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	return NewKeeper(connection, dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestDamageIsFoundAfterACutAndRepaired(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	folder := t.TempDir()
	setFolder(t, keeper, folder)
	// All that there is goes to the file, and what comes after that only to the -wal.
	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	addProduct(t, db, "Goma")
	var page int64
	if err := db.QueryRow("SELECT rootpage FROM sqlite_schema WHERE name = 'payments'").Scan(&page); err != nil {
		t.Fatal(err)
	}

	whole := afterCut(t, keeper, func([]byte) {})
	whole.checkAfterCut(t.Context())
	if got := status(t, whole, currentDB(t, whole)); got.IsDamaged {
		t.Error("a whole database is damaged")
	}

	// Nobody has read that part yet.
	damaged := afterCut(t, keeper, func(content []byte) { clear(content[(page-1)*4096 : page*4096]) })
	if got := status(t, damaged, currentDB(t, damaged)); got.IsDamaged {
		t.Error("the damage is known before looking for it")
	}
	damaged.checkAfterCut(t.Context())
	if got := status(t, damaged, currentDB(t, damaged)); !got.IsDamaged {
		t.Error("the damage was not found")
	}
	loss, err := damaged.Repair(t.Context())
	if err != nil || loss != (rebuild.Loss{}) {
		t.Errorf("got %+v, %v, want nothing lost", loss, err)
	}
	repaired := currentDB(t, damaged)
	if got := status(t, damaged, repaired); got.IsDamaged || got.Folder != folder || !got.IsRunning {
		t.Errorf("after the repair: %+v", got)
	}
	if got := productNames(t, repaired); !slices.Equal(got, []string{"Goma", "Lápiz"}) {
		t.Errorf("products = %q", got)
	}
	damaged.Start()()
	if names := fileNames(t, folder); len(names) != 1 {
		t.Errorf("the copies after the repair are %q, want one", names)
	}
}

// Copying reads everything, so it finds the damage too.
func TestACopyThatFailsFindsTheDamage(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	setFolder(t, keeper, t.TempDir())
	var page int64
	if err := db.QueryRow("SELECT rootpage FROM sqlite_schema WHERE name = 'payments'").Scan(&page); err != nil {
		t.Fatal(err)
	}
	if err := keeper.connection.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(keeper.dataDir, "pos.db")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	clear(content[(page-1)*4096 : page*4096])
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	keeper.connection = database.NewConnection(path, "pc")
	defer keeper.connection.Close()
	keeper.copyIf(always)
	if got := status(t, keeper, currentDB(t, keeper)); !got.IsDamaged || got.Err == nil {
		t.Errorf("got %+v, want it damaged", got)
	}
}

func TestRepairTakesThePhotosOfTheFolder(t *testing.T) {
	keeper, db := newKeeper(t)
	photo := addPhoto(t, db, "Lápiz", 1)
	setFolder(t, keeper, t.TempDir())
	keeper.copyIf(always)
	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	damaged := afterCut(t, keeper, func(content []byte) {
		at := bytes.Index(content, photo.content[:100])
		if at < 0 {
			t.Fatal("the photo is not in the file")
		}
		clear(content[at : at+100])
	})
	loss, err := damaged.Repair(t.Context())
	if err != nil || loss != (rebuild.Loss{}) {
		t.Errorf("got %+v, %v, want nothing lost", loss, err)
	}
	if _, err := products.GetImage(t.Context(), currentDB(t, damaged), photo.hash); err != nil {
		t.Error(err)
	}
}
